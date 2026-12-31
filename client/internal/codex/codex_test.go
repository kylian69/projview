package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/internal/redact"
)

func TestSuivi(t *testing.T) {
	t.Setenv("PROJVIEW_DISABLE", "0")
	dir := t.TempDir()
	input := map[string]any{"cwd": dir, "session_id": "abc", "model": "test", "tool_name": "Bash", "transcript_path": "interdit", "tool_response": "interdit", "tool_input": map[string]string{"command": "echo password=exemple_secret"}}
	sent := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events/batch" {
			t.Error("autorisation inattendue")
		}
		body, _ := io.ReadAll(r.Body)
		sent <- string(body)
		_, _ = io.WriteString(w, `{"accepted":1,"duplicates":0,"rejected":[]}`)
	}))
	defer srv.Close()
	o := hook.Options{Cfg: config.Config{Machine: "test", Token: "test", URL: srv.URL, Permissions: true}, Queue: queue.New(filepath.Join(dir, "queue"))}
	run := func(name string) {
		input["hook_event_name"] = name
		data, _ := json.Marshal(input)
		var out bytes.Buffer
		Run(bytes.NewReader(data), &out, o, true)
		if out.Len() != 0 {
			t.Fatal("décision inattendue")
		}
	}
	for _, name := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PostToolUse", "Interrupt", "Stop", "SessionEnd"} {
		run(name)
		if len(sent) != 1 {
			t.Fatal(name)
		}
		body := <-sent
		if name == "Interrupt" {
			name = "Stop"
		}
		if !strings.Contains(body, "codex-abc") || !strings.Contains(body, name) || strings.Contains(body, "exemple_secret") || strings.Contains(body, "interdit") {
			t.Fatal(body)
		}
		if name == "PermissionRequest" && !strings.Contains(body, redact.Mask) {
			t.Fatal(body)
		}
	}
	for _, tool := range []string{"apply_patch", "mcp__test__lire"} {
		input["tool_name"] = tool
		input["tool_input"] = map[string]string{"command": "contenu privé"}
		run("PermissionRequest")
		if len(sent) != 1 || strings.Contains(<-sent, "contenu privé") {
			t.Fatal(tool)
		}
	}
	run("Inconnu")
	o.Cfg.Excludes = []string{dir}
	run("SessionStart")
	o.Cfg.Excludes = nil
	t.Setenv("PROJVIEW_DISABLE", "1")
	run("Stop")
	if len(sent) != 0 || o.Queue.Len() != 0 {
		t.Fatal("événement interdit")
	}
	t.Setenv("PROJVIEW_DISABLE", "0")
	srv.Close()
	run("SessionEnd")
	if o.Queue.Len() != 1 {
		t.Fatal("mise en file absente")
	}
}

func TestLimites(t *testing.T) {
	for _, s := range []string{"", "   ", "echo \u202etexte", "echo \x00", strings.Repeat("x", 2001), "echo " + redact.Mask} {
		if reviewable(s, nil) {
			t.Errorf("décision distante sur %q", s)
		}
	}
	if reviewable("ls", map[string]any{"scope": "all"}) {
		t.Fatal("champ inconnu accepté")
	}
	Run(strings.NewReader("{"), os.Stdout, hook.Options{}, true)
}

func TestTraceLocale(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "sessions")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	name := "rollout-test-abc.jsonl"
	good, out := filepath.Join(dir, name), filepath.Join(home, name)
	for _, file := range []string{good, out} {
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if rollout(good, "abc") != good || rollout(good, "def") != "" || rollout(out, "abc") != "" || rollout(name, "abc") != "" {
		t.Fatal("validation de la trace")
	}
	link := filepath.Join(dir, "rollout-link-abc.jsonl")
	if os.Symlink(out, link) == nil && rollout(link, "abc") != "" {
		t.Fatal("lien externe accepté")
	}
}

// Sans le lanceur `projview codex`, la demande reste à Codex (serveur partagé).
func TestServeurPartage(t *testing.T) {
	dir := t.TempDir()
	paths := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		_, _ = io.WriteString(w, "{}")
	}))
	defer srv.Close()
	data, _ := json.Marshal(map[string]any{"cwd": dir, "session_id": "abc", "hook_event_name": "PermissionRequest",
		"tool_name": "Bash", "tool_input": map[string]string{"command": "ls"}})
	o := hook.Options{Cfg: config.Config{Machine: "test", Token: "test", URL: srv.URL, Permissions: true},
		Queue: queue.New(filepath.Join(dir, "queue")), Getenv: func(string) string { return "" }}
	var out bytes.Buffer
	Run(bytes.NewReader(data), &out, o, true)
	close(paths)
	for p := range paths {
		if p != "/api/events/batch" {
			t.Fatalf("demande distante hors du lanceur : %s", p)
		}
	}
	if out.Len() != 0 {
		t.Fatal("décision inattendue")
	}
}
