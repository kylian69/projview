// Package history repère les sessions passées d'un projet dans les
// transcriptions locales de Claude Code (~/.claude/projects/*/*.jsonl) pour
// les importer (D27). Seuls l'identifiant, le dossier, les dates, le modèle,
// la version, la branche et un titre court en sont tirés ; la consommation
// est lue ensuite par le lecteur de transcriptions habituel.
package history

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

	"github.com/kylian69/projview/internal/projectdata"
)

// Options règle la recherche.
type Options struct {
	ProjectsDir string    // ~/.claude/projects
	Roots       []string  // racines du projet (worktrees compris)
	Since       time.Time // sessions plus anciennes ignorées
	Max         int       // 200 par défaut
}

// Session est une session passée trouvée sur le disque.
type Session struct {
	Path string // transcription principale
	projectdata.History
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// Find renvoie les sessions dont le dossier de travail est sous l'une des
// racines, les plus récentes d'abord.
func Find(o Options) ([]Session, error) {
	if o.Max <= 0 {
		o.Max = 200
	}
	files, err := filepath.Glob(filepath.Join(o.ProjectsDir, "*", "*.jsonl"))
	if err != nil {
		return nil, err
	}
	var out []Session
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil || !st.Mode().IsRegular() || st.ModTime().Before(o.Since) {
			continue
		}
		id := strings.TrimSuffix(filepath.Base(f), ".jsonl")
		if !idRe.MatchString(id) {
			continue
		}
		s, err := scan(f)
		if err != nil || s.Cwd == "" || s.Start == "" || !under(s.Cwd, o.Roots) {
			continue
		}
		s.Path = f
		s.SessionID = id
		s.Event = projectdata.EventHistory
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start > out[j].Start })
	if len(out) > o.Max {
		out = out[:o.Max]
	}
	return out, nil
}

// under indique si p est l'une des racines ou se trouve dessous.
func under(p string, roots []string) bool {
	p = projectdata.NormPath(filepath.Clean(p))
	for _, r := range roots {
		r = projectdata.NormPath(filepath.Clean(r))
		if p == r || strings.HasPrefix(p, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

type line struct {
	Type      string `json:"type"`
	Cwd       string `json:"cwd"`
	Timestamp string `json:"timestamp"`
	GitBranch string `json:"gitBranch"`
	Version   string `json:"version"`
	AITitle   string `json:"aiTitle"`
	IsMeta    bool   `json:"isMeta"`
	Sidechain bool   `json:"isSidechain"`
	Message   *struct {
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

var tsRe = regexp.MustCompile(`"timestamp":"(\d{4}-\d{2}-\d{2}T[0-9:.]+(?:Z|[+-]\d{2}:\d{2}))"`)

// scan lit une transcription ligne à ligne. Seules les lignes utiles sont
// décodées ; les autres ne servent qu'aux dates.
func scan(path string) (Session, error) {
	var s Session
	f, err := os.Open(path) //nolint:gosec // transcription locale de Claude Code
	if err != nil {
		return s, err
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReaderSize(f, 256<<10)
	prompt := ""
	for {
		raw, err := r.ReadBytes('\n')
		if len(raw) > 0 {
			if m := tsRe.FindSubmatch(raw); m != nil {
				ts := string(m[1])
				if s.Start == "" || ts < s.Start {
					s.Start = ts
				}
				if ts > s.End {
					s.End = ts
				}
			}
			useful := (s.Cwd == "" && bytes.Contains(raw, []byte(`"cwd":`))) ||
				bytes.Contains(raw, []byte(`"type":"ai-title"`)) ||
				(s.Model == "" && bytes.Contains(raw, []byte(`"type":"assistant"`))) ||
				(prompt == "" && bytes.Contains(raw, []byte(`"type":"user"`)))
			if useful {
				var l line
				if json.Unmarshal(raw, &l) == nil {
					s.take(l, &prompt)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return s, err
		}
	}
	if s.Title == "" {
		s.Title = prompt
	}
	s.Title = projectdata.Text(s.Title, projectdata.MaxTitle)
	if s.End == "" {
		s.End = s.Start
	}
	return s, nil
}

func (s *Session) take(l line, prompt *string) {
	if s.Cwd == "" && l.Cwd != "" {
		s.Cwd = l.Cwd
		s.Branch = l.GitBranch
	}
	if l.Version != "" {
		s.Version = l.Version
	}
	switch l.Type {
	case "ai-title":
		if l.AITitle != "" {
			s.Title = l.AITitle
		}
	case "assistant":
		if l.Message != nil && s.Model == "" && !l.Sidechain && l.Message.Model != "" && !strings.HasPrefix(l.Message.Model, "<") {
			s.Model = l.Message.Model
		}
	case "user":
		if *prompt != "" || l.IsMeta || l.Sidechain || l.Message == nil {
			return
		}
		var text string
		if json.Unmarshal(l.Message.Content, &text) != nil {
			return // résultat d'outil ou contenu structuré
		}
		text = strings.TrimSpace(text)
		if text != "" && !strings.HasPrefix(text, "<") {
			*prompt = text
		}
	}
}
