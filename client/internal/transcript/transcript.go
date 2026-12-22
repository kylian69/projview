// Package transcript lit de façon incrémentale les transcriptions de Claude
// Code (~/.claude/projects/<dossier>/<session>.jsonl et les sous-agents dans
// <session>/subagents/) et en tire la consommation de chaque message API et
// les compactions (D20). Aucun texte de conversation n'en sort.
package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/usagedata"
)

const (
	// MaxBytes est le volume lu au plus par appel, tous fichiers confondus.
	MaxBytes = 8 << 20
	// MaxRecords est le nombre d'enregistrements produits au plus par appel.
	MaxRecords = 300
	// LockStale est l'âge au-delà duquel un verrou est jugé abandonné.
	LockStale = 30 * time.Second
	// MaxSubagents borne le nombre de fichiers de sous-agents suivis.
	MaxSubagents = 200
)

// ErrLocked signale qu'une autre lecture est en cours pour la session.
var ErrLocked = errors.New("lecture déjà en cours")

// FileState est la position de lecture d'un fichier.
type FileState struct {
	Model  string `json:"codex_model,omitempty"`
	Window int64  `json:"codex_window,omitempty"`
	Offset int64  `json:"offset"`
	LastID string `json:"last_id,omitempty"`
	// LastTools est le nombre d'appels d'outils déjà vus pour LastID : un
	// message peut s'étaler sur deux lectures.
	LastTools int64 `json:"last_tools,omitempty"`
}

// State est l'état de lecture d'une session.
type State struct {
	Files map[string]*FileState `json:"files"`
}

// Reader lit les transcriptions d'une session.
type Reader struct {
	Codex bool // fichier rollout unique, sans les transcriptions Claude
	// Dir contient les fichiers d'état et les verrous (droits 700).
	Dir      string
	MaxBytes int
	// MaxRecords borne le nombre d'enregistrements par appel.
	MaxRecords int
	Now        func() time.Time
	// CompactWindow, s'il est non nul, est recopié dans chaque usage.
	CompactWindow int64
}

// Result regroupe ce qu'une lecture a produit.
type Result struct {
	Usages   []usagedata.Usage
	Compacts []usagedata.Compact
	// Status porte les derniers quotas lus dans une trace Codex.
	Status *usagedata.Status
	// Progress est le nombre d'octets avancés par cette lecture, Remaining
	// ce qui restait à lire ensuite (lignes incomplètes comprises).
	Progress, Remaining int64
	// Read compte les messages et compactions lus, Unreadable ceux que la
	// lecture n'a pas compris (format changé ?), Version la dernière version
	// de Claude Code vue (D37).
	Read, Unreadable int64
	Version          string
	// commit enregistre la nouvelle position ; à appeler une fois les
	// enregistrements envoyés ou mis en file.
	commit func() error
	unlock func()
}

// Records renvoie le nombre total d'enregistrements.
func (r *Result) Records() int { return len(r.Usages) + len(r.Compacts) }

// Commit enregistre la position de lecture et libère le verrou.
func (r *Result) Commit() error {
	if r == nil {
		return nil
	}
	defer r.Close()
	if r.commit == nil {
		return nil
	}
	err := r.commit()
	r.commit = nil
	return err
}

// Close libère le verrou sans enregistrer la position.
func (r *Result) Close() {
	if r != nil && r.unlock != nil {
		r.unlock()
		r.unlock = nil
	}
}

var sessionRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func (rd *Reader) defaults() {
	if rd.MaxBytes <= 0 {
		rd.MaxBytes = MaxBytes
	}
	if rd.MaxRecords <= 0 {
		rd.MaxRecords = MaxRecords
	}
	if rd.Now == nil {
		rd.Now = time.Now
	}
}

// Read lit la suite de la transcription principale et des sous-agents de la
// session. Le verrou reste pris jusqu'à Commit ou Close.
func (rd *Reader) Read(sessionID, transcriptPath, cwd string) (*Result, error) {
	rd.defaults()
	if !sessionRe.MatchString(sessionID) || sessionID == "." || sessionID == ".." {
		return nil, errors.New("session_id inutilisable")
	}
	if transcriptPath == "" || !filepath.IsAbs(transcriptPath) || filepath.Ext(transcriptPath) != ".jsonl" {
		return nil, errors.New("transcript_path inutilisable")
	}
	if err := os.MkdirAll(rd.Dir, 0o700); err != nil {
		return nil, err
	}
	unlock, err := rd.lock(sessionID)
	if err != nil {
		return nil, err
	}
	res := &Result{unlock: unlock}
	st := rd.load(sessionID)

	files := []string{transcriptPath}
	if !rd.Codex {
		sub, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(transcriptPath, ".jsonl"), "subagents", "agent-*.jsonl"))
		sort.Strings(sub)
		if len(sub) > MaxSubagents {
			sub = sub[len(sub)-MaxSubagents:]
		}
		files = append(files, sub...)
	}
	budget := rd.MaxBytes
	for _, f := range files {
		if budget <= 0 || res.Records() >= rd.MaxRecords {
			break
		}
		fs := st.Files[f]
		if fs == nil {
			fs = &FileState{}
			st.Files[f] = fs
		}
		// Un fichier illisible (absent, droits) est ignoré : le suivant est lu.
		before := fs.Offset
		n, _ := rd.readFile(f, fs, sessionID, cwd, budget, res)
		budget -= n
		res.Progress += max(0, fs.Offset-before)
	}
	for _, f := range files {
		if fs := st.Files[f]; fs != nil {
			if info, err := os.Stat(f); err == nil && info.Size() > fs.Offset {
				res.Remaining += info.Size() - fs.Offset
			}
		}
	}
	res.commit = func() error { return rd.save(sessionID, st) }
	return res, nil
}

func (rd *Reader) statePath(session string) string {
	return filepath.Join(rd.Dir, session+".json")
}

func (rd *Reader) load(session string) *State {
	st := &State{}
	if b, err := os.ReadFile(rd.statePath(session)); err == nil {
		_ = json.Unmarshal(b, st)
	}
	if st.Files == nil {
		st.Files = map[string]*FileState{}
	}
	return st
}

func (rd *Reader) save(session string, st *State) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(rd.Dir, ".state-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), rd.statePath(session))
}

func (rd *Reader) lock(session string) (func(), error) {
	p := filepath.Join(rd.Dir, session+".lock")
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(p) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, serr := os.Stat(p)
		if serr != nil || rd.Now().Sub(info.ModTime()) < LockStale {
			return nil, ErrLocked
		}
		_ = os.Remove(p)
	}
	return nil, ErrLocked
}

// readFile lit au plus budget octets de lignes complètes ; renvoie le nombre
// d'octets consommés.
func (rd *Reader) readFile(path string, fs *FileState, session, cwd string, budget int, res *Result) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if info.Size() < fs.Offset { // fichier réécrit ou tronqué
		*fs = FileState{}
	}
	avail := info.Size() - fs.Offset
	if avail <= 0 {
		return 0, nil
	}
	want := min(avail, int64(budget))
	buf := make([]byte, want)
	n, err := f.ReadAt(buf, fs.Offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	buf = buf[:n]
	end := bytes.LastIndexByte(buf, '\n')
	if end < 0 {
		if int64(n) < avail {
			// Ligne plus longue que le budget : la sauter jusqu'au prochain saut de ligne.
			skip, ok := skipLine(f, fs.Offset+int64(n))
			if ok {
				fs.Offset = skip
				fs.LastID, fs.LastTools = "", 0
			}
		}
		return n, nil
	}
	consumed := 0
	for start := 0; start <= end; {
		nl := bytes.IndexByte(buf[start:end+1], '\n')
		line := buf[start : start+nl]
		if !rd.parseLine(line, fs, session, cwd, res) {
			break // assez d'enregistrements : reprendre à cette ligne
		}
		start += nl + 1
		consumed = start
	}
	fs.Offset += int64(consumed)
	return consumed, nil
}

func skipLine(f *os.File, from int64) (int64, bool) {
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return 0, false
	}
	br := bufio.NewReaderSize(f, 64<<10)
	pos := from
	for {
		chunk, err := br.ReadSlice('\n')
		pos += int64(len(chunk))
		if err == nil {
			return pos, true
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return 0, false
		}
	}
}

type line struct {
	Type        string `json:"type"`
	Subtype     string `json:"subtype"`
	UUID        string `json:"uuid"`
	Timestamp   string `json:"timestamp"`
	Version     string `json:"version"`
	IsSidechain bool   `json:"isSidechain"`
	AgentID     string `json:"agentId"`
	Message     *struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Content []struct {
			Type string `json:"type"`
		} `json:"content"`
		Usage *struct {
			Input         int64 `json:"input_tokens"`
			Output        int64 `json:"output_tokens"`
			CacheRead     int64 `json:"cache_read_input_tokens"`
			CacheCreation int64 `json:"cache_creation_input_tokens"`
			Creation      *struct {
				OneHour int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
	CompactMetadata *struct {
		Trigger string `json:"trigger"`
		Pre     int64  `json:"preTokens"`
		Post    int64  `json:"postTokens"`
	} `json:"compactMetadata"`
}

var (
	markAssistant = []byte(`"type":"assistant"`)
	markCompact   = []byte(`"compact_boundary"`)
)

// parseLine renvoie false si la limite d'enregistrements empêche de traiter
// la ligne (elle sera relue au prochain appel).
func (rd *Reader) parseLine(raw []byte, fs *FileState, session, cwd string, res *Result) bool {
	if rd.Codex {
		return rd.parseCodex(raw, fs, session, cwd, res)
	}
	isAssistant := bytes.Contains(raw, markAssistant)
	if !isAssistant && !bytes.Contains(raw, markCompact) {
		return true
	}
	var l line
	if json.Unmarshal(raw, &l) != nil {
		// Un message d'un autre type peut contenir le marqueur dans son texte :
		// ne compter que les lignes réellement de type assistant ou system.
		var head struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
		}
		if json.Unmarshal(raw, &head) == nil && wantedLine(head.Type, head.Subtype) {
			res.Unreadable++
		}
		return true
	}
	if v := usagedata.Clean(l.Version); v != "" {
		res.Version = v
	}
	switch {
	case l.Type == "assistant" && l.Message != nil && l.Message.Usage != nil && l.Message.ID != "":
		tools := int64(0)
		for _, c := range l.Message.Content {
			if c.Type == "tool_use" {
				tools++
			}
		}
		if l.Message.ID == fs.LastID {
			if tools == 0 {
				return true
			}
			tools += fs.LastTools
		} else if res.Records() >= rd.MaxRecords {
			return false
		}
		u := l.Message.Usage
		rec := usagedata.Usage{
			Event: usagedata.EventUsage, SessionID: session, Cwd: cwd,
			MessageID: l.Message.ID, TS: l.Timestamp,
			Model: usagedata.Clean(l.Message.Model), Version: usagedata.Clean(l.Version),
			Sidechain: l.IsSidechain, AgentID: usagedata.Clean(l.AgentID),
			Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, CacheWrite: u.CacheCreation,
			ToolCalls: tools, CompactWindow: rd.CompactWindow,
		}
		if u.Creation != nil {
			rec.CacheWrite1h = min(u.Creation.OneHour, u.CacheCreation)
		}
		// Un même message peut déjà figurer dans ce lot (lignes successives) :
		// remplacer l'enregistrement plutôt qu'en ajouter un.
		if k := len(res.Usages) - 1; k >= 0 && res.Usages[k].MessageID == rec.MessageID {
			res.Usages[k] = rec
		} else {
			res.Usages = append(res.Usages, rec)
		}
		fs.LastID, fs.LastTools = l.Message.ID, tools
		res.Read++
	case l.Type == "system" && l.Subtype == "compact_boundary" && l.CompactMetadata != nil && l.UUID != "":
		if res.Records() >= rd.MaxRecords {
			return false
		}
		res.Compacts = append(res.Compacts, usagedata.Compact{
			Event: usagedata.EventCompact, SessionID: session, Cwd: cwd,
			UUID: l.UUID, TS: l.Timestamp, Trigger: usagedata.Clean(l.CompactMetadata.Trigger),
			Pre: l.CompactMetadata.Pre, Post: l.CompactMetadata.Post,
		})
		res.Read++
	case wantedLine(l.Type, l.Subtype):
		res.Unreadable++
	}
	return true
}

// wantedLine indique une ligne que la lecture devrait comprendre : un message
// de l'assistant ou une compaction.
func wantedLine(typ, subtype string) bool {
	return typ == "assistant" || (typ == "system" && subtype == "compact_boundary")
}

// CompactWindow renvoie la fenêtre d'auto-compaction réglée par l'utilisateur
// (CLAUDE_CODE_AUTO_COMPACT_WINDOW, sinon autoCompactWindow dans settings.json),
// ou 0 si elle est laissée à « auto ».
func CompactWindow(getenv func(string) string, settingsPath string) int64 {
	if v := ParseTokens(getenv("CLAUDE_CODE_AUTO_COMPACT_WINDOW")); v > 0 {
		return v
	}
	b, err := os.ReadFile(settingsPath)
	if err != nil || len(b) > 4<<20 {
		return 0
	}
	var s struct {
		AutoCompactWindow json.RawMessage `json:"autoCompactWindow"`
	}
	if json.Unmarshal(b, &s) != nil || len(s.AutoCompactWindow) == 0 {
		return 0
	}
	var n float64
	if json.Unmarshal(s.AutoCompactWindow, &n) == nil && n >= 100_000 {
		return int64(n)
	}
	var str string
	if json.Unmarshal(s.AutoCompactWindow, &str) == nil {
		return ParseTokens(str)
	}
	return 0
}

// ParseTokens lit « 400000 », « 400k » ou « 1M » ; 0 si invalide ou < 100 000.
func ParseTokens(s string) int64 {
	s = strings.ToLower(strings.TrimSpace(s))
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "k"):
		mult, s = 1e3, strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "m"):
		mult, s = 1e6, strings.TrimSuffix(s, "m")
	}
	var f float64
	if s == "" || json.Unmarshal([]byte(s), &f) != nil {
		return 0
	}
	v := int64(f * mult)
	if v < 100_000 || v > 100_000_000 {
		return 0
	}
	return v
}

// WaitWrites attend que Claude Code ait fini d'écrire la fin du tour dans la
// transcription. Il écrit ses lignes avec retard : à l'événement Stop, la
// réponse finale n'est souvent pas encore dans le fichier, ni la frontière de
// compaction à PostCompact (constaté avec Claude Code 2.1.345) ; les lire tout
// de suite laisserait la jauge un message en retard jusqu'au prompt suivant. L'attente dure jusqu'à ce que le
// fichier ait grossi puis soit resté stable pendant quiet, sans dépasser max.
// Les hooks sont asynchrones : elle ne ralentit pas la session.
func WaitWrites(path string, quiet, max time.Duration) {
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	deadline := time.Now().Add(max)
	size, grown := st.Size(), false
	changed := time.Now()
	step := quiet / 6
	if step < 5*time.Millisecond {
		step = 5 * time.Millisecond
	}
	for time.Now().Add(step).Before(deadline) {
		time.Sleep(step)
		st, err := os.Stat(path)
		if err != nil {
			return
		}
		if st.Size() != size {
			size, grown, changed = st.Size(), true, time.Now()
			continue
		}
		if grown && time.Since(changed) >= quiet {
			return
		}
	}
}
