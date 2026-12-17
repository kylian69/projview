package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToursPartages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout-test-abc.jsonl")
	const meta = `{"type":"session_meta","payload":{"id":"abc","source":"%s","thread_source":"user"}}` + "\n"
	const event = `{"type":"event_msg","payload":{"type":"task_started","turn_id":"t","turn_attribution":{"turn_id":"t","root_turn_id":"t","parent_turn_id":null,"turn_trigger":"%s"}}}` + "\n"
	app := fmt.Sprintf(meta, "vscode")
	ios := fmt.Sprintf(event, "remote_ios")
	for _, tt := range []struct {
		name, data string
		want       bool
	}{
		{"ios", app + ios, true},
		{"cli repris sur iPhone", fmt.Sprintf(meta, "cli") + ios, true},
		{"bureau", app + fmt.Sprintf(event, "composer"), true},
		{"web simulé", app + fmt.Sprintf(event, "remote_web"), true},
		{"cli", fmt.Sprintf(meta, "cli") + fmt.Sprintf(event, "user"), true},
		{"exec", fmt.Sprintf(meta, "exec") + fmt.Sprintf(event, "exec"), false},
		{"reprise exec", app + strings.ReplaceAll(ios, `"t"`, `"ancien"`) + fmt.Sprintf(event, "exec"), false},
		{"automatisation", app + fmt.Sprintf(event, "automation"), false},
		{"autre tour", app + strings.ReplaceAll(ios, `"t"`, `"ancien"`), false},
		{"autre fil", strings.Replace(app, "abc", "def", 1) + ios, false},
		{"enfant", app + strings.Replace(ios, "null", `"parent"`, 1), false},
		{"hors limite", app + ios + strings.Repeat("x", 4<<20), false},
		{"longue ligne", app + strings.Repeat("x", 100000) + "\n" + ios, true},
		{"incomplet", app + strings.TrimSpace(ios), false},
		{"texte", app + `{"type":"response_item","payload":{"type":"task_started"}}` + "\n", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tt.data), 0600); err != nil {
				t.Fatal(err)
			}
			if got := interactiveTurn(path, "abc", map[string]any{"turn_id": "t"}); got != tt.want {
				t.Fatalf("obtenu %v", got)
			}
			if interactiveTurn(path, "abc", map[string]any{"turn_id": "t", "agent_id": "x"}) {
				t.Fatal("sous-agent accepté")
			}
		})
	}
}
