package analyse

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/projectdata"
)

const okOutput = `{"type":"result","subtype":"success","is_error":false,"num_turns":4,"duration_ms":19000,
"total_cost_usd":0.1978,"modelUsage":{"claude-haiku-5-5":{"outputTokens":10},"claude-opus-5-5":{"outputTokens":2262}},
"structured_output":{"phase":"Phase 3","summary":"Résumé.","progress_pct":65,
"milestones":[{"title":"Socle","status":"done","evidence":"CI verte"}],"risks":["r"],"next_steps":["n"]}}`

func snap(t *testing.T) *projectdata.Snapshot {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &projectdata.Snapshot{
		Root: root, Name: "demo", Key: "github.com/x/demo", Branch: "main", Stack: []string{"Go"},
		Description: "Un projet de démonstration.", CommitCount: 2, FileCount: 10, Checked: 1, Total: 3,
		Sections: []projectdata.Section{{File: "PLAN.md", Title: "Phase 1", Done: 1, Total: 2}, {File: "PLAN.md", Title: "Phase 2", Total: 1}},
		Commits:  []projectdata.Commit{{TS: "2026-12-12T10:00:00+01:00", Subject: "Ajoute le socle avec ghp_" + strings.Repeat("b", 36)}},
		Todos:    []projectdata.Todo{{Path: "main.go", Line: 3, Text: "TODO vérifier"}},
	}
}

func TestPrompt(t *testing.T) {
	s := snap(t)
	p := Prompt(s, []Session{{Start: "2026-12-11T09:00:00Z", Title: "Phase 1"}}, &Previous{At: "2026-12-10T08:00:00Z", Phase: "Phase 1", Milestones: []string{"Socle"}})
	for _, want := range []string{"## Fichiers à lire\n\n- README.md\n- PLAN.md\n\n", "PLAN.md › Phase 1 : 1/2", "2026-12-12 Ajoute le socle", "main.go:3 TODO vérifier", "2026-12-11 Phase 1", "Analyse précédente (2026-12-10)", "- Socle", "progress_pct"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt sans %q", want)
		}
	}
	if strings.Contains(p, "ghp_bbbb") {
		t.Error("secret non masqué dans le prompt")
	}
}

func TestParse(t *testing.T) {
	out, err := Parse([]byte(okOutput))
	if err != nil {
		t.Fatal(err)
	}
	if out.Model != "claude-opus-5-5" || out.NumTurns != 4 || out.Result.ProgressPct != 65 || len(out.Result.Milestones) != 1 {
		t.Fatalf("%+v", out)
	}
	for name, data := range map[string]string{
		"budget":      `{"subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":1.1,"errors":["Reached maximum budget ($1)"]}`,
		"sans sortie": `{"subtype":"success","is_error":false}`,
		"invalide":    strings.Replace(okOutput, `"done"`, `"fini"`, 1),
		"illisible":   `pas du JSON`,
	} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	_, err = Parse([]byte(`{"subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":1.1,"errors":["Reached maximum budget ($1)"]}`))
	if err == nil || !strings.Contains(err.Error(), "maximum budget") {
		t.Fatalf("raison absente : %v", err)
	}
}

// fakeClaude écrit un faux claude qui note ses arguments, son environnement
// et son entrée, puis répond par le contenu de body.
func fakeClaude(t *testing.T, body string, sleep int) (string, string) {
	if runtime.GOOS == "windows" {
		t.Skip("script shell")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	resp := filepath.Join(dir, "resp")
	if err := os.WriteFile(resp, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > " + log + ".args\n" +
		"echo \"DISABLE=$PROJVIEW_DISABLE PWD=$(pwd)\" > " + log + ".env\n" +
		"cat > " + log + ".stdin\n" +
		"sleep " + string(rune('0'+sleep)) + "\n" +
		"cat " + resp + "\n"
	bin := filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func TestRun(t *testing.T) {
	bin, log := fakeClaude(t, okOutput, 0)
	root := t.TempDir()
	out, err := Run(context.Background(), "le prompt", Options{Claude: bin, Dir: root, Model: "opus", Budget: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	if out.Result.Phase != "Phase 3" || out.CostUSD != 0.1978 {
		t.Fatalf("%+v", out)
	}
	args, _ := os.ReadFile(log + ".args")
	for _, want := range []string{"-p\n--safe-mode\n", "--tools\nRead,Glob,Grep\n", "--max-budget-usd\n1.50\n", "--max-turns\n20\n", "--no-session-persistence\n", "--model\nopus\n", "--json-schema\n{"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("arguments sans %q :\n%s", want, args)
		}
	}
	env, _ := os.ReadFile(log + ".env")
	real, _ := filepath.EvalSymlinks(root)
	if !strings.Contains(string(env), "DISABLE=1") || !strings.Contains(string(env), "PWD="+real) {
		t.Errorf("environnement : %s", env)
	}
	if in, _ := os.ReadFile(log + ".stdin"); string(in) != "le prompt" {
		t.Errorf("entrée : %q", in)
	}
}

func TestRunErreurs(t *testing.T) {
	if _, err := Run(context.Background(), "x", Options{Claude: "claude-introuvable-xyz"}); !errors.Is(err, ErrNoClaude) {
		t.Fatalf("introuvable : %v", err)
	}
	bin, _ := fakeClaude(t, okOutput, 3)
	start := time.Now()
	_, err := Run(context.Background(), "x", Options{Claude: bin, Dir: t.TempDir(), Timeout: 300 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "délai") || time.Since(start) > 2500*time.Millisecond {
		t.Fatalf("délai : %v après %s", err, time.Since(start))
	}
	bin, _ = fakeClaude(t, `{"subtype":"error_max_turns","is_error":true,"total_cost_usd":0.5}`, 0)
	if _, err := Run(context.Background(), "x", Options{Claude: bin, Dir: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "error_max_turns") {
		t.Fatalf("échec : %v", err)
	}
}
