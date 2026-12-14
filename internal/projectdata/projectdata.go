// Package projectdata définit les événements synthétiques qui décrivent un
// projet : instantané du dépôt (projview:snapshot) et session passée importée
// depuis les transcriptions locales (projview:history). Ils voyagent par la
// même enveloppe et la même file que les hooks (D20, D26, D27).
//
// Les textes (sujets de commits, cases à cocher, TODO, description, titre de
// session) sont masqués par le client avant l'envoi et de nouveau par le
// serveur à l'ingestion.
package projectdata

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kylian69/projview/internal/redact"
)

// Noms d'événements synthétiques (champ hook_event_name).
const (
	EventSnapshot = "projview:snapshot"
	EventHistory  = "projview:history"
)

// Limites d'un instantané (D26). Le client les respecte ; le serveur rejette
// ce qui les dépasse.
const (
	MaxSnapshotBytes = 256 << 10
	MaxCommits       = 500
	MaxDirs          = 300
	MaxLanguages     = 12
	MaxStack         = 24
	MaxSections      = 300
	MaxItems         = 1000
	MaxTodos         = 30
	MaxDescription   = 300
	MaxSubject       = 160
	MaxItemText      = 160
	MaxTodoText      = 120
	MaxTitle         = 120
	MaxPath          = 1024
	MaxWorktrees     = 20
)

// Commit est un commit de la branche courante.
type Commit struct {
	Hash    string `json:"hash"`
	TS      string `json:"ts"`
	Subject string `json:"subject"`
	Files   int    `json:"files,omitempty"`
}

// Dir est un dossier du dépôt, coupé à 3 niveaux : les fichiers plus
// profonds comptent dans leur ancêtre de niveau 3. Path vaut "" pour la racine.
type Dir struct {
	Path   string `json:"path"`
	Files  int    `json:"files"`
	Bytes  int64  `json:"bytes,omitempty"`
	Recent int    `json:"recent,omitempty"` // modifications des 30 derniers jours
}

// Language est la part d'un langage, en nombre de fichiers.
type Language struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
}

// Item est une case à cocher.
type Item struct {
	Text string `json:"text"`
	Done bool   `json:"done,omitempty"`
}

// Section regroupe les cases d'un fichier sous un même titre.
type Section struct {
	File  string `json:"file"`
	Title string `json:"title,omitempty"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Items []Item `json:"items,omitempty"`
}

// Todo est une ligne TODO ou FIXME.
type Todo struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Snapshot est l'instantané d'un projet sur une machine.
type Snapshot struct {
	Event       string     `json:"hook_event_name"`
	SessionID   string     `json:"session_id,omitempty"` // session dont le hook l'a produit
	Cwd         string     `json:"cwd,omitempty"`
	TS          string     `json:"ts"`
	Register    bool       `json:"register,omitempty"` // lancé par la commande projview
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Root        string     `json:"root"`
	Worktrees   []string   `json:"worktrees,omitempty"` // autres worktrees, déclarés par la commande projview (D31)
	Git         bool       `json:"git"`
	WebURL      string     `json:"web_url,omitempty"`
	Branch      string     `json:"branch,omitempty"`
	Head        *Commit    `json:"head,omitempty"`
	CommitCount int        `json:"commit_count,omitempty"`
	Commits     []Commit   `json:"commits,omitempty"`
	FileCount   int        `json:"file_count"`
	Dirs        []Dir      `json:"dirs,omitempty"`
	Languages   []Language `json:"languages,omitempty"`
	Stack       []string   `json:"stack,omitempty"`
	Description string     `json:"description,omitempty"`
	HasClaudeMD bool       `json:"has_claude_md,omitempty"`
	Sections    []Section  `json:"sections,omitempty"`
	Checked     int        `json:"checked"`
	Total       int        `json:"total"`
	TodoCount   int        `json:"todo_count"`
	Todos       []Todo     `json:"todos,omitempty"`
	Partial     bool       `json:"partial,omitempty"` // délai dépassé ou plafond atteint
}

// History décrit une session passée, lue dans une transcription locale.
type History struct {
	Event     string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Model     string `json:"model,omitempty"`
	Version   string `json:"version,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Title     string `json:"title,omitempty"`
}

var (
	idRe   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	hashRe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	tsRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`)
	nameRe = regexp.MustCompile(`^[A-Za-z0-9._+#/ -]{1,40}$`)
	verRe  = regexp.MustCompile(`^[A-Za-z0-9._+-]{0,40}$`)
)

// Text nettoie un texte libre : caractères de contrôle retirés, espaces
// regroupés, secrets masqués, longueur bornée (en caractères).
func Text(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	out := redact.String(b.String())
	if utf8.RuneCountInString(out) > max {
		r := []rune(out)
		out = string(r[:max-1]) + "…"
	}
	return out
}

// pathOK accepte un chemin sans caractère de contrôle, de taille bornée.
func pathOK(p string, allowEmpty bool) bool {
	if p == "" {
		return allowEmpty
	}
	if len(p) > MaxPath || !utf8.ValidString(p) {
		return false
	}
	for _, r := range p {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// NormPath met en majuscule la lettre de lecteur d'un chemin Windows
// (c:\x → C:\x) : Claude Code et le shell ne l'écrivent pas toujours de la
// même façon, et le rattachement d'une session à sa racine compare les textes.
func NormPath(p string) string {
	if len(p) >= 2 && p[1] == ':' && p[0] >= 'a' && p[0] <= 'z' {
		return string(p[0]-'a'+'A') + p[1:]
	}
	return p
}

// absPath accepte un chemin absolu Unix ou Windows (C:\…), quelle que soit la
// plateforme du serveur.
func absPath(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') &&
		((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z'))
}

func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func textOK(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max
}

// ParseSnapshot décode et valide un instantané. Les textes sont de nouveau
// masqués (règle « masquer à l'ingestion »).
func ParseSnapshot(raw []byte) (Snapshot, error) {
	var s Snapshot
	if len(raw) > MaxSnapshotBytes+4096 {
		return s, errors.New("instantané trop gros")
	}
	if err := decodeStrict(raw, &s); err != nil {
		return s, fmt.Errorf("instantané : %w", err)
	}
	if s.Event != EventSnapshot {
		return s, errors.New("instantané : type inattendu")
	}
	if s.SessionID != "" && !idRe.MatchString(s.SessionID) {
		return s, errors.New("session_id invalide")
	}
	if !tsRe.MatchString(s.TS) {
		return s, errors.New("ts invalide")
	}
	if !pathOK(s.Key, false) || !pathOK(s.Root, false) || !pathOK(s.Cwd, true) {
		return s, errors.New("clé, racine ou cwd invalide")
	}
	if len(s.Worktrees) > MaxWorktrees {
		return s, errors.New("instantané : trop de worktrees")
	}
	s.Root, s.Cwd = NormPath(s.Root), NormPath(s.Cwd)
	for i := range s.Worktrees {
		s.Worktrees[i] = NormPath(s.Worktrees[i])
	}
	for _, w := range s.Worktrees {
		if !pathOK(w, false) || !absPath(w) || w == s.Root {
			return s, errors.New("worktree invalide")
		}
	}
	if !textOK(s.Name, 200) || s.Name == "" {
		return s, errors.New("nom invalide")
	}
	if s.WebURL != "" && (!strings.HasPrefix(s.WebURL, "https://") || !pathOK(s.WebURL, false) || strings.Contains(s.WebURL, "@")) {
		return s, errors.New("web_url invalide")
	}
	if !textOK(s.Branch, 250) {
		return s, errors.New("branche invalide")
	}
	if len(s.Commits) > MaxCommits || len(s.Dirs) > MaxDirs || len(s.Languages) > MaxLanguages ||
		len(s.Stack) > MaxStack || len(s.Sections) > MaxSections || len(s.Todos) > MaxTodos {
		return s, errors.New("instantané : liste trop longue")
	}
	if s.FileCount < 0 || s.Checked < 0 || s.Total < s.Checked || s.TodoCount < 0 || s.CommitCount < 0 {
		return s, errors.New("instantané : compteur hors bornes")
	}
	commits := append([]Commit{}, s.Commits...)
	if s.Head != nil {
		commits = append(commits, *s.Head)
	}
	for i := range commits {
		c := &commits[i]
		if !hashRe.MatchString(c.Hash) || !tsRe.MatchString(c.TS) || c.Files < 0 {
			return s, errors.New("commit invalide")
		}
	}
	for i := range s.Commits {
		s.Commits[i].Subject = Text(s.Commits[i].Subject, MaxSubject)
	}
	if s.Head != nil {
		s.Head.Subject = Text(s.Head.Subject, MaxSubject)
	}
	for _, d := range s.Dirs {
		if !pathOK(d.Path, true) || d.Files < 0 || d.Bytes < 0 || d.Recent < 0 {
			return s, errors.New("dossier invalide")
		}
	}
	for _, l := range s.Languages {
		if !nameRe.MatchString(l.Name) || l.Files < 0 {
			return s, errors.New("langage invalide")
		}
	}
	for _, st := range s.Stack {
		if !nameRe.MatchString(st) {
			return s, errors.New("stack invalide")
		}
	}
	items := 0
	for i := range s.Sections {
		sec := &s.Sections[i]
		if !pathOK(sec.File, false) || sec.Done < 0 || sec.Total < sec.Done {
			return s, errors.New("section invalide")
		}
		sec.Title = Text(sec.Title, MaxItemText)
		items += len(sec.Items)
		for j := range sec.Items {
			sec.Items[j].Text = Text(sec.Items[j].Text, MaxItemText)
		}
	}
	if items > MaxItems {
		return s, errors.New("instantané : trop de cases")
	}
	for i := range s.Todos {
		t := &s.Todos[i]
		if !pathOK(t.Path, false) || t.Line < 0 {
			return s, errors.New("TODO invalide")
		}
		t.Text = Text(t.Text, MaxTodoText)
	}
	s.Description = Text(s.Description, MaxDescription)
	s.Name = Text(s.Name, 200)
	s.Branch = Text(s.Branch, 250)
	return s, nil
}

// ParseHistory décode et valide une session passée.
func ParseHistory(raw []byte) (History, error) {
	var h History
	if err := decodeStrict(raw, &h); err != nil {
		return h, fmt.Errorf("historique : %w", err)
	}
	if h.Event != EventHistory {
		return h, errors.New("historique : type inattendu")
	}
	if !idRe.MatchString(h.SessionID) {
		return h, errors.New("session_id invalide")
	}
	if !tsRe.MatchString(h.Start) || !tsRe.MatchString(h.End) {
		return h, errors.New("dates invalides")
	}
	if !pathOK(h.Cwd, false) {
		return h, errors.New("cwd invalide")
	}
	h.Cwd = NormPath(h.Cwd)
	if !verRe.MatchString(h.Version) || !textOK(h.Model, 100) || !textOK(h.Branch, 250) {
		return h, errors.New("modèle, version ou branche invalide")
	}
	h.Model = Text(h.Model, 100)
	h.Branch = Text(h.Branch, 250)
	h.Title = Text(h.Title, MaxTitle)
	return h, nil
}
