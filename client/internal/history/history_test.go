package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/redact"
)

var fixture = filepath.Join("..", "..", "..", "tests", "fixtures", "transcripts", "00000000-0000-4000-8000-000000000020.jsonl")

func put(t *testing.T, dir, sub, name, content string, mod time.Time) string {
	t.Helper()
	p := filepath.Join(dir, sub, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFind(t *testing.T) {
	base, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	now := time.Now()
	token := "ghp_" + strings.Repeat("c3", 18)
	// Session du projet, avec un premier prompt et un titre ajouté plus loin.
	prompt := `{"type":"user","isSidechain":false,"timestamp":"2026-12-11T11:45:30.000Z","cwd":"/home/dev/exemple","gitBranch":"main","message":{"role":"user","content":"Corrige le déploiement token=` + token + `"}}` + "\n"
	title := `{"type":"ai-title","aiTitle":"Déploiement corrigé","sessionId":"x"}` + "\n"
	put(t, dir, "-home-dev-exemple", "00000000-0000-4000-8000-000000000020.jsonl", prompt+string(base)+title, now)
	// Sans titre : le premier prompt sert de titre, masqué.
	put(t, dir, "-home-dev-exemple", "11111111-0000-4000-8000-000000000001.jsonl", prompt, now)
	// Sous-dossier du projet (worktree), autre projet, trop ancienne, sous-agent.
	sub := strings.ReplaceAll(prompt, "/home/dev/exemple", "/home/dev/exemple/.claude/worktrees/w/pipeline")
	sub = strings.Replace(sub, "11:45:30", "12:00:00", 1)
	put(t, dir, "-home-dev-exemple-wt", "22222222-0000-4000-8000-000000000002.jsonl", sub, now)
	put(t, dir, "-home-dev-autre", "33333333-0000-4000-8000-000000000003.jsonl", strings.ReplaceAll(prompt, "/home/dev/exemple", "/home/dev/exemple-bis"), now)
	put(t, dir, "-home-dev-exemple", "44444444-0000-4000-8000-000000000004.jsonl", prompt, now.Add(-200*24*time.Hour))
	put(t, dir, "-home-dev-exemple/00000000-0000-4000-8000-000000000020/subagents", "agent-a1.jsonl", prompt, now)

	got, err := Find(Options{ProjectsDir: dir, Roots: []string{"/home/dev/exemple"}, Since: now.Add(-90 * 24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("%d sessions : %+v", len(got), got)
	}
	if got[0].SessionID != "22222222-0000-4000-8000-000000000002" {
		t.Fatalf("ordre : %s", got[0].SessionID)
	}
	var main *Session
	for i := range got {
		if got[i].SessionID == "00000000-0000-4000-8000-000000000020" {
			main = &got[i]
		}
		if strings.Contains(got[i].Title, token) {
			t.Fatalf("jeton dans le titre : %q", got[i].Title)
		}
	}
	if main == nil {
		t.Fatal("session principale absente")
	}
	h := main.History
	if h.Title != "Déploiement corrigé" || h.Model != "claude-opus-5-5" || h.Version != "2.1.345" || h.Branch != "main" ||
		h.Start != "2026-12-11T11:45:30.000Z" || h.End != "2026-12-11T11:50:10.113Z" || h.Cwd != "/home/dev/exemple" {
		t.Fatalf("session : %+v", h)
	}
	for _, s := range got {
		if s.SessionID == "11111111-0000-4000-8000-000000000001" && !strings.HasPrefix(s.Title, "Corrige le déploiement token="+redact.Mask) {
			t.Fatalf("titre de repli : %q", s.Title)
		}
	}
	// Limite du nombre de sessions.
	got, _ = Find(Options{ProjectsDir: dir, Roots: []string{"/home/dev/exemple"}, Max: 1})
	if len(got) != 1 {
		t.Fatalf("limite : %d", len(got))
	}
}
