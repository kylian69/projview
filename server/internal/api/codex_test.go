//go:build linux

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/alerts"
)

// Branche le vrai client sur une base temporaire, sans configuration personnelle.
func TestCodexMobile(t *testing.T) {
	home := t.TempDir()
	exe := filepath.Join(home, "projview")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", exe, "../../../client/cmd/projview")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("construction: %v %s", err, b)
	}
	ts := newTestServerWith(t, func(s *Server) { s.Now = time.Now })
	code, m := do(t, "POST", ts.URL+"/api/projects", writeTok, snapshotEnv(t, true, "x"))
	if code != 200 {
		t.Fatal(m)
	}
	path := fmt.Sprintf("%s/api/projects/%.0f/remote-permissions", ts.URL, m["id"])
	data, err := os.ReadFile("../../../tests/fixtures/codex/permission.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".codex", "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(dir, "rollout-test-demo-01.jsonl")
	const meta = `{"type":"session_meta","payload":{"id":"demo-01","source":"vscode","thread_source":"agent_created_thread"}}` + "\n"
	const event = `{"type":"event_msg","payload":{"type":"task_started","turn_id":"tour-1","turn_attribution":{"turn_id":"tour-1","root_turn_id":"tour-1","turn_trigger":"%s"}}}` + "\n"
	const turnContext = `{"type":"turn_context","payload":{"turn_id":"tour-1","approvals_reviewer":"%s"}}` + "\n"
	setTurn := func(trigger, reviewer string) {
		t.Helper()
		if err := os.WriteFile(trace, []byte(meta+fmt.Sprintf(event, trigger)+fmt.Sprintf(turnContext, reviewer)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data = []byte(strings.Replace(string(data), "/home/dev/.codex/exemple.jsonl", trace, 1))
	start := func(mode string) <-chan string {
		ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
		cmd := exec.CommandContext(ctx, exe, "codex-hook", "--permissions")
		cmd.Env = []string{"HOME=" + home, "PROJVIEW_MACHINE=vm", "PROJVIEW_PERMISSIONS=1", mode, "PROJVIEW_URL=" + ts.URL, "PROJVIEW_TOKEN=" + writeTok}
		cmd.Stdin = strings.NewReader(string(data))
		done := make(chan string, 1)
		go func() {
			defer cancel()
			b, err := cmd.CombinedOutput()
			if err != nil {
				done <- err.Error()
				return
			}
			done <- string(b)
		}()
		return done
	}
	if result := <-start("PROJVIEW_CODEX_TERMINAL=1"); result != "" {
		t.Fatalf("désactivé: %q", result)
	}
	if c, _ := uiDo(t, "PUT", path, nil, nil); c != 200 {
		t.Fatal(c)
	}
	const shared = "PROJVIEW_CODEX_SHARED=1"
	setTurn("remote_ios", "user")
	if result := <-start("PROJVIEW_CODEX_SHARED=0"); result != "" {
		t.Fatalf("partage désactivé : %q", result)
	}
	setTurn("composer", "auto_review")
	if result := <-start(shared); result != "" {
		t.Fatalf("revue automatique : %q", result)
	}
	setTurn("exec", "user")
	if result := <-start(shared); result != "" {
		t.Fatalf("reprise non interactive : %q", result)
	}
	for _, tc := range []struct{ mode, trigger, decision string }{
		{"PROJVIEW_CODEX_TERMINAL=1", "user", "allow"},
		{"PROJVIEW_CODEX_TERMINAL=1", "user", "deny"},
		{shared, "remote_ios", "allow"},
		{shared, "composer", "deny"},
		{shared, "user", "allow"},
	} {
		decision := tc.decision
		setTurn(tc.trigger, "user")
		done := start(tc.mode)
		var id string
		for limit := time.Now().Add(5 * time.Second); time.Now().Before(limit); {
			_, resp := do(t, "GET", ts.URL+"/api/permissions", readTok, nil)
			list, _ := resp["permissions"].([]any)
			if len(list) > 0 {
				p := list[0].(map[string]any)
				if p["session_id"] != "codex-demo-01" || !strings.Contains(p["tool_input"].(string), "printf bonjour") {
					t.Fatal(p)
				}
				id = p["id"].(string)
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if id == "" {
			t.Fatalf("demande absente, sortie : %s", <-done)
		}
		_, detail := do(t, "GET", ts.URL+"/api/sessions/codex-demo-01", readTok, nil)
		if s, ok := detail["session"].(map[string]any); !ok || s["state"] != "waiting" {
			t.Fatalf("session: %v", detail)
		}
		url := ts.URL + "/api/permissions/" + id
		body := []byte(`{"decision":"deny"}`)
		if decision == "allow" {
			if c, _ := uiDo(t, "PUT", url, []byte(`{"decision":"allow","pin":"000000"}`), nil); c != 403 {
				t.Fatalf("mauvais PIN: %d", c)
			}
			body = []byte(`{"decision":"allow","pin":"` + testPIN + `"}`)
		}
		if c, _ := uiDo(t, "PUT", url, body, map[string]string{"X-Forwarded-Proto": "https"}); c != 200 {
			t.Fatal(c)
		}
		result := <-done
		var got struct {
			HookSpecificOutput struct {
				HookEventName string
				Decision      struct{ Behavior string }
			}
		}
		if json.Unmarshal([]byte(result), &got) != nil || got.HookSpecificOutput.HookEventName != "PermissionRequest" || got.HookSpecificOutput.Decision.Behavior != decision {
			t.Fatalf("sortie: %q", result)
		}
		t.Logf("Codex reçoit %s", decision)
	}
	// Un patch : montré en entier dans la demande, jamais dans l'activité.
	const src = "/home/dev/.codex/exemple.jsonl"
	if data, err = os.ReadFile("../../../tests/fixtures/codex/permission_patch.json"); err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), src, trace, 1))
	done := start("PROJVIEW_CODEX_TERMINAL=1")
	var p map[string]any
	waitUntil(t, func() bool {
		_, resp := do(t, "GET", ts.URL+"/api/permissions", readTok, nil)
		list, _ := resp["permissions"].([]any)
		if len(list) == 0 {
			return false
		}
		p = list[0].(map[string]any)
		return true
	})
	var shown struct {
		Files []string
		Patch []string
	}
	if err := json.Unmarshal([]byte(p["tool_input"].(string)), &shown); err != nil || len(shown.Files) != 1 || shown.Files[0] != "essai.txt" ||
		strings.Join(shown.Patch, "") != "*** Begin Patch\n*** Add File: essai.txt\n+bonjour\n*** End Patch" {
		t.Fatalf("patch : %v %v", err, p)
	}
	if _, detail := do(t, "GET", ts.URL+"/api/sessions/codex-demo-01", readTok, nil); strings.Contains(fmt.Sprint(detail), "+bonjour") {
		t.Fatal("contenu du patch dans l'activité")
	}
	if c, _ := uiDo(t, "PUT", ts.URL+"/api/permissions/"+p["id"].(string), []byte(`{"decision":"allow","pin":"`+testPIN+`"}`), nil); c != 200 {
		t.Fatal(c)
	}
	if out := <-done; !strings.Contains(out, `"allow"`) {
		t.Fatalf("sortie : %q", out)
	}
	// Une limite d'usage met la session en pause ; Codex n'envoie pas de Stop.
	if data, err = os.ReadFile("../../../tests/fixtures/codex/limit.json"); err != nil {
		t.Fatal(err)
	}
	if out := <-start("PROJVIEW_CODEX_TERMINAL=1"); out != "" {
		t.Fatalf("limite : %q", out)
	}
	_, detail := do(t, "GET", ts.URL+"/api/sessions/codex-demo-01", readTok, nil)
	if s := detail["session"].(map[string]any); s["state"] != "limited" || s["limited_until"] == nil {
		t.Fatalf("limite : %v", s)
	}
	testCodexUsage(t, exe, home, ts.URL)
	testCodexAlerts(t, exe)
}

// Une reprise ou une perte du curseur ne doit pas compter deux fois
// l'entrée en cache, la sortie, ni le couple usage_record/token_count.
func testCodexUsage(t *testing.T, exe, home, url string) {
	t.Helper()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "16")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-demo-01.jsonl")
	b, err := os.ReadFile("../../../tests/fixtures/codex/usage.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	for i, event := range []string{"Stop", "SessionEnd"} {
		cmd := exec.CommandContext(t.Context(), exe, "codex-hook")
		cmd.Env = []string{"HOME=" + home, "XDG_CACHE_HOME=" + t.TempDir(), "PROJVIEW_MACHINE=vm", "PROJVIEW_URL=" + url, "PROJVIEW_TOKEN=" + writeTok}
		cmd.Stdin = strings.NewReader(fmt.Sprintf(`{"session_id":"demo-01","hook_event_name":%q,"cwd":"/home/dev/p/sous","transcript_path":%q}`, event, path))
		if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
			t.Fatal(err, string(out))
		}
		_, detail := do(t, "GET", url+"/api/sessions/codex-demo-01", readTok, nil)
		s := detail["session"].(map[string]any)
		for k, n := range map[string]int{"tokens_in": 200, "cache_read": 110, "cache_write": 10, "tokens_out": 50, "context_tokens": 230, "context_limit": 258400, "messages": 2} {
			if s[k] != float64(n) {
				t.Errorf("%s %s: %v au lieu de %d", event, k, s[k], n)
			}
		}
		if s["state"] != []string{"idle", "closed"}[i] {
			t.Errorf("état après %s : %v", event, s["state"])
		}
		if strings.Contains(fmt.Sprint(detail), path) {
			t.Fatal("chemin privé transmis")
		}
	}
}

// Le vrai hook pilote une session locale. Seul un serveur HTTP de test reçoit
// les alertes, même si le partage des décisions est désactivé.
func testCodexAlerts(t *testing.T, exe string) {
	t.Helper()
	const userContext = `{"type":"turn_context","payload":{"turn_id":"turn","approvals_reviewer":"user"}}` + "\n"
	const autoContext = `{"type":"turn_context","payload":{"turn_id":"turn","approvals_reviewer":"auto_review"}}` + "\n"
	const missingContext = `{"type":"turn_context","payload":{"turn_id":"turn"}}` + "\n"
	for _, tc := range []struct {
		name, shared, contexts, state string
	}{
		{"automatique", "1", userContext + autoContext, "working"},
		{"automatique sans partage", "0", autoContext, "working"},
		{"utilisateur", "0", autoContext + userContext, "waiting"},
		{"champ retiré", "1", autoContext + missingContext, "waiting"},
		{"trace incomplète", "1", autoContext + "{", "waiting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			trace := filepath.Join(home, ".codex", "sessions", "rollout-test-alert.jsonl")
			if err := os.MkdirAll(filepath.Dir(trace), 0700); err != nil {
				t.Fatal(err)
			}
			const header = `{"type":"session_meta","payload":{"id":"alert","source":"vscode","thread_source":"user"}}` + "\n"
			const start = `{"type":"event_msg","payload":{"type":"task_started","turn_id":"turn","turn_attribution":{"turn_id":"turn","root_turn_id":"turn","turn_trigger":"user"}}}` + "\n"
			if err := os.WriteFile(trace, []byte(header+start+tc.contexts), 0600); err != nil {
				t.Fatal(err)
			}
			discord := &countingDiscord{}
			mock := httptest.NewServer(discord)
			t.Cleanup(mock.Close)
			ts := newTestServerWith(t, func(s *Server) {
				s.Now = time.Now
				s.Alerts = &alerts.Alerter{Store: s.Store, Webhook: mock.URL, Reasons: map[string]bool{"permission": true}, Log: discardLogger()}
				go s.Alerts.Run(t.Context())
			})
			for _, event := range []string{"PreToolUse", "PermissionRequest"} {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				cmd := exec.CommandContext(ctx, exe, "codex-hook", "--permissions")
				cmd.Env = []string{"HOME=" + home, "PROJVIEW_MACHINE=vm", "PROJVIEW_URL=" + ts.URL, "PROJVIEW_TOKEN=" + writeTok, "PROJVIEW_PERMISSIONS=1", "PROJVIEW_CODEX_SHARED=" + tc.shared}
				cmd.Stdin = strings.NewReader(fmt.Sprintf(`{"session_id":"alert","turn_id":"turn","cwd":"/home/dev/p","hook_event_name":%q,"tool_name":"Bash","tool_input":{"command":"ls"},"transcript_path":%q}`, event, trace))
				out, err := cmd.CombinedOutput()
				cancel()
				if err != nil || len(out) != 0 {
					t.Fatalf("%s : %v, %q", event, err, out)
				}
				_, detail := do(t, "GET", ts.URL+"/api/sessions/codex-alert", readTok, nil)
				want := "working"
				if event == "PermissionRequest" {
					want = tc.state
				}
				if s, ok := detail["session"].(map[string]any); !ok || s["state"] != want {
					t.Fatalf("%s : attendu %s, obtenu %v", event, want, detail)
				}
			}
			if tc.state == "waiting" {
				waitUntil(t, func() bool { return discord.count() == 1 })
			} else if discord.count() != 0 {
				t.Fatal("alerte automatique inattendue")
			}
		})
	}
}
