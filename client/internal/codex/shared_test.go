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
	const human = `{"type":"turn_context","payload":{"turn_id":"t","approvals_reviewer":"user"}}` + "\n"
	const auto = `{"type":"turn_context","payload":{"turn_id":"t","approvals_reviewer":"auto_review"}}` + "\n"
	const missing = `{"type":"turn_context","payload":{"turn_id":"t"}}` + "\n"
	app := fmt.Sprintf(meta, "vscode")
	terminal := strings.Replace(app, `"source"`, `"originator":"codex_chatgpt_ios_remote","source"`, 1) + fmt.Sprintf(event, "user")
	start := fmt.Sprintf(event, "remote_ios")
	ios := start + human
	for _, tt := range []struct {
		name, data string
		want       bool
	}{
		{"terminal du démon partagé", terminal + human, true},
		{"terminal du démon en revue automatique", terminal + auto, false},
		{"guardian", app + fmt.Sprintf(event, "guardian_review") + human, false},
		{"création de fil", app + fmt.Sprintf(event, "app_tool_create_thread") + human, false},
		{"ios", app + ios, true},
		{"cli repris sur iPhone", fmt.Sprintf(meta, "cli") + ios, true},
		{"bureau", app + fmt.Sprintf(event, "composer") + human, true},
		{"sans contexte", app + start, false},
		{"revue automatique", app + start + auto, false},
		{"changement vers auto", app + ios + auto, false},
		{"changement vers utilisateur", app + start + auto + human, true},
		{"champ absent", app + start + missing, false},
		{"champ retiré", app + ios + missing, false},
		{"contexte autre tour", app + ios + strings.Replace(auto, `"t"`, `"autre"`, 1), true},
		{"contexte tronqué", app + ios + strings.TrimSpace(auto), false},
		{"long contexte", app + ios + strings.Replace(auto, `"turn_id"`, `"pad":"`+strings.Repeat("x", 100000)+`","turn_id"`, 1), false},
		{"cli", fmt.Sprintf(meta, "cli") + fmt.Sprintf(event, "user") + human, true},
		{"exec", fmt.Sprintf(meta, "exec") + fmt.Sprintf(event, "exec") + human, false},
		{"reprise exec", fmt.Sprintf(meta, "cli") + strings.ReplaceAll(ios, `"t"`, `"ancien"`) + fmt.Sprintf(event, "exec") + human, false},
		{"automatisation", app + fmt.Sprintf(event, "automation") + human, false},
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
			if got := readTurn(path, "abc", map[string]any{"turn_id": "t"}).shared(); got != tt.want {
				t.Fatalf("obtenu %v", got)
			}
			if readTurn(path, "abc", map[string]any{"turn_id": "t", "agent_id": "x"}).shared() {
				t.Fatal("sous-agent accepté")
			}
		})
	}
}
