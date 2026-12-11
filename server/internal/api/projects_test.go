package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/projectdata"
)

func snapshotEnv(t *testing.T, register bool, secret string) []byte {
	t.Helper()
	sn := projectdata.Snapshot{
		Event: projectdata.EventSnapshot, TS: "2026-12-11T09:30:00Z", Register: register,
		Key: "github.com/moi/p", Name: "p", Root: "/home/dev/p", Git: true, Branch: "main",
		WebURL: "https://github.com/moi/p", CommitCount: 1, FileCount: 3, Checked: 1, Total: 2,
		Commits: []projectdata.Commit{{Hash: "0123456789abcdef", TS: "2026-12-11T09:00:00Z", Subject: "Ajoute " + secret}},
		Stack:   []string{"Go"},
	}
	b, _ := json.Marshal(sn)
	env, _ := json.Marshal(hookdata.Envelope{Machine: "vm", User: "dev", SentAt: "2026-12-11T09:30:00Z", Event: b})
	return env
}

func TestProjectsAPI(t *testing.T) {
	ts := newTestServer(t)
	secret := "token=" + strings.Repeat("z9", 12)

	// Écriture : jeton d'écriture seulement.
	if code, _ := do(t, "POST", ts.URL+"/api/projects", readTok, snapshotEnv(t, true, secret)); code != 401 {
		t.Fatalf("jeton de lecture accepté : %d", code)
	}
	if code, m := do(t, "POST", ts.URL+"/api/projects", writeTok, []byte(`{"event":{"hook_event_name":"Stop"}}`)); code != 400 {
		t.Fatalf("événement quelconque accepté : %d %v", code, m)
	}
	code, m := do(t, "POST", ts.URL+"/api/projects", writeTok, snapshotEnv(t, true, secret))
	if code != 200 || m["id"] == nil {
		t.Fatalf("enregistrement : %d %v", code, m)
	}
	id := int64(m["id"].(float64))

	// Par le lot : session en cours, instantané du hook, session passée.
	hookEv := hookdata.Envelope{UID: "e1", Machine: "vm", SentAt: "2026-12-11T09:40:00Z",
		Event: []byte(`{"session_id":"s-live","hook_event_name":"UserPromptSubmit","cwd":"/home/dev/p/web","prompt":"go"}`)}
	var snapEnv hookdata.Envelope
	_ = json.Unmarshal(snapshotEnv(t, false, secret), &snapEnv)
	hist := hookdata.Envelope{Machine: "vm", Event: []byte(`{"hook_event_name":"projview:history","session_id":"s-old",` +
		`"cwd":"/home/dev/p","start":"2026-11-27T10:00:00Z","end":"2026-11-27T11:00:00Z","title":"Ancienne"}`)}
	badHist := hookdata.Envelope{Machine: "vm", Event: []byte(`{"hook_event_name":"projview:history","session_id":"x","texte":"?"}`)}
	badSnap := hookdata.Envelope{Machine: "vm", Event: []byte(`{"hook_event_name":"projview:snapshot","key":""}`)}
	r := postBatch(t, ts.URL, hookEv, snapEnv, hist, badHist, badSnap)
	if r["accepted"] != float64(3) || len(r["rejected"].([]any)) != 2 {
		t.Fatalf("lot : %v", r)
	}

	// Lecture : jeton de lecture.
	if code, _ := do(t, "GET", ts.URL+"/api/projects", "", nil); code != 401 {
		t.Fatalf("lecture sans jeton : %d", code)
	}
	code, m = do(t, "GET", ts.URL+"/api/projects", readTok, nil)
	list := m["projects"].([]any)
	if code != 200 || len(list) != 1 {
		t.Fatalf("liste : %d %v", code, m)
	}
	p := list[0].(map[string]any)
	if p["registered"] != true || p["sessions"] != float64(2) || p["active_sessions"] != float64(1) || p["checked"] != float64(1) {
		t.Fatalf("projet : %v", p)
	}
	code, m = do(t, "GET", fmt.Sprintf("%s/api/projects/%d", ts.URL, id), readTok, nil)
	raw, _ := json.Marshal(m)
	if code != 200 || strings.Contains(string(raw), secret) || !strings.Contains(string(raw), `"roots"`) {
		t.Fatalf("projet : %d %s", code, raw)
	}
	code, m = do(t, "GET", fmt.Sprintf("%s/api/projects/%d/timeline", ts.URL, id), readTok, nil)
	if code != 200 || len(m["commits"].([]any)) != 1 || len(m["sessions"].([]any)) != 2 {
		t.Fatalf("frise : %d %v", code, m)
	}
	code, m = do(t, "GET", fmt.Sprintf("%s/api/projects/%d/sessions?limit=1", ts.URL, id), readTok, nil)
	sessions := m["sessions"].([]any)
	if code != 200 || len(sessions) != 1 || sessions[0].(map[string]any)["project_name"] != "p" {
		t.Fatalf("sessions : %d %v", code, m)
	}
	// La session vivante porte son projet dans /api/sessions.
	_, m = do(t, "GET", ts.URL+"/api/sessions/s-live", readTok, nil)
	if s := m["session"].(map[string]any); s["project_id"] != float64(id) {
		t.Fatalf("session : %v", s)
	}
	for _, u := range []string{"/api/projects/999", "/api/projects/abc", "/api/projects/999/timeline"} {
		if code, _ := do(t, "GET", ts.URL+u, readTok, nil); code != 404 {
			t.Errorf("%s : %d", u, code)
		}
	}
	if code, _ := do(t, "GET", fmt.Sprintf("%s/api/projects/%d/sessions?before=hier", ts.URL, id), readTok, nil); code != 400 {
		t.Errorf("before invalide : %d", code)
	}
}
