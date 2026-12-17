package api

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

// Rejoue la séquence observée le 17/12 : PreToolUse de la commande demandée
// au même instant que la demande, puis une autre commande exécutée par Codex
// pendant l'attente. La session reste en attente et la demande ouverte ; seule
// la fin de la commande demandée la clôt (D41).
func TestCodexAutorisationEnParallele(t *testing.T) {
	ts := newTestServer(t)
	code, m := do(t, "POST", ts.URL+"/api/projects", writeTok, snapshotEnv(t, true, "x"))
	if code != 200 {
		t.Fatal(m)
	}
	if c, _ := uiDo(t, "PUT", fmt.Sprintf("%s/api/projects/%.0f/remote-permissions", ts.URL, m["id"]), nil, nil); c != 200 {
		t.Fatal(c)
	}
	const sid = "codex-para-01"
	mkdir := "mkdir -p /home/dev/test && test -d /home/dev/test"
	at := time.Date(2026, 12, 17, 11, 52, 53, 621_000_000, time.UTC)
	n := 0
	send := func(typ, command string, when time.Time) {
		t.Helper()
		n++
		ev := fmt.Sprintf(`{"session_id":%q,"hook_event_name":%q,"cwd":"/home/dev/p/sous","tool_name":"Bash","tool_input":{"command":%q}}`, sid, typ, command)
		body, _ := json.Marshal(hookdata.Envelope{UID: fmt.Sprintf("para-%d", n), Machine: "vm", User: "dev",
			SentAt: when.Format(time.RFC3339Nano), Event: []byte(ev)})
		if code, m := do(t, "POST", ts.URL+"/api/events", writeTok, body); code != 200 && code != 201 {
			t.Fatalf("%s : %d %v", typ, code, m)
		}
	}
	state := func() string {
		t.Helper()
		_, d := do(t, "GET", ts.URL+"/api/sessions/"+sid, readTok, nil)
		return d["session"].(map[string]any)["state"].(string)
	}
	status := func(id string) string {
		_, m := do(t, "GET", ts.URL+"/api/permissions/"+id+"/wait?timeout=0", writeTok, nil)
		return fmt.Sprint(m["status"])
	}

	send("UserPromptSubmit", "", at.Add(-4*time.Second))
	send("PermissionRequest", mkdir, at)
	send("PreToolUse", mkdir, at) // avant même l'enregistrement de la demande
	if s := state(); s != "waiting" {
		t.Fatalf("après PreToolUse simultané : %s", s)
	}
	code, m = do(t, "POST", ts.URL+"/api/permissions", writeTok, permBody(t, sid, mkdir, 600))
	if code != 201 {
		t.Fatal(code, m)
	}
	id := m["id"].(string)
	send("PreToolUse", mkdir, at.Add(time.Millisecond)) // ordre inverse, demande enregistrée
	later := at.Add(280 * time.Second)
	send("PreToolUse", "test -d /home/dev/test", later)
	send("PostToolUse", "test -d /home/dev/test", later.Add(100*time.Millisecond))
	if s, p := state(), status(id); s != "waiting" || p != "pending" {
		t.Fatalf("après une autre commande : session %s, demande %s", s, p)
	}
	send("PostToolUse", mkdir, later.Add(30*time.Second))
	if s, p := state(), status(id); s != "working" || p != "answered_elsewhere" {
		t.Fatalf("après la commande demandée : session %s, demande %s", s, p)
	}
}
