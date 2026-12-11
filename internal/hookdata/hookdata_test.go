package hookdata

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kylian69/projview/internal/redact"
)

func load(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "hooks", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSummarizeFixtures(t *testing.T) {
	cases := map[string]string{
		"taches/02-UserPromptSubmit.json":      "Fais exactement ceci",
		"taches/05-PreToolUse.json":            "Lister le dossier",
		"taches/06-TaskCreated.json":           "Lister le dossier",
		"taches/11-PreToolUse.json":            "tâche 1 → in_progress",
		"taches/13-PreToolUse.json":            "ls",
		"taches/26-PostToolUseFailure.json":    "Exit code 2 — ls /dossier-inexistant",
		"taches/27-Stop.json":                  "fini",
		"taches/28-SessionEnd.json":            "other",
		"permission/09-PermissionRequest.json": "ls -l fichier-test.txt && rm fichier-test.txt",
		"permission/10-Notification.json":      "Claude needs your permission",
		"permission/01-SessionStart.json":      "startup",
	}
	for f, want := range cases {
		m, _, err := Prepare(load(t, f))
		if err != nil {
			t.Fatalf("%s : %v", f, err)
		}
		if got := Summarize(m); !strings.HasPrefix(got, want) {
			t.Errorf("%s : résumé %q, attendu préfixe %q", f, got, want)
		}
	}
}

func TestPrepareTrimsAndRedacts(t *testing.T) {
	long := strings.Repeat("a", 5000)
	raw, _ := json.Marshal(map[string]any{
		"session_id":      "s1",
		"hook_event_name": "PostToolUse",
		"tool_input":      map[string]any{"command": "curl -H 'Authorization: Bearer abcdefghijklmnop' x", "content": long},
		"tool_response":   map[string]any{"file": map[string]any{"content": long}},
		"list":            make([]any, 300),
		"n":               json.Number("12345678901234567890"),
	})
	m, out, err := Prepare(raw)
	if err != nil {
		t.Fatal(err)
	}
	in := Obj(m, "tool_input")
	if got := len([]rune(Str(in, "content"))); got != MaxString {
		t.Errorf("tool_input.content : %d caractères", got)
	}
	if got := len([]rune(Str(Obj(Obj(m, "tool_response"), "file"), "content"))); got != MaxResponse {
		t.Errorf("tool_response : %d caractères", got)
	}
	if l := m["list"].([]any); len(l) != MaxItems+1 || l[MaxItems] != Cut {
		t.Errorf("tableau non limité : %d", len(l))
	}
	if strings.Contains(string(out), "abcdefghijklmnop") || !strings.Contains(string(out), redact.Mask) {
		t.Errorf("secret non masqué : %s", out)
	}
	if !strings.Contains(string(out), "12345678901234567890") {
		t.Error("grand nombre altéré")
	}
}

func TestPrepareHugeEvent(t *testing.T) {
	big := make([]any, 0, MaxItems)
	for range MaxItems {
		big = append(big, strings.Repeat("x", MaxString))
	}
	raw, _ := json.Marshal(map[string]any{"session_id": "s", "hook_event_name": "PreToolUse",
		"tool_input": map[string]any{"a": big, "b": big}})
	_, out, err := Prepare(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > MaxEventBytes {
		t.Fatalf("événement de %d octets", len(out))
	}
}

func TestPrepareInvalid(t *testing.T) {
	for _, in := range []string{"", "[]", "\"x\"", "{"} {
		if _, _, err := Prepare([]byte(in)); err == nil {
			t.Errorf("%q accepté", in)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("éééé", 3); got != "éé…" {
		t.Errorf("%q", got)
	}
	if got := Truncate("abc", 3); got != "abc" {
		t.Errorf("%q", got)
	}
}
