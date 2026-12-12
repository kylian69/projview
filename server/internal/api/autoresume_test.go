package api

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

func postEnv(t *testing.T, url string, ev []byte, at time.Time) (int, map[string]any) {
	t.Helper()
	env := hookdata.Envelope{UID: "u-" + at.Format("150405.000") + "-" + string(ev[len(ev)-12:]),
		Machine: "vm", User: "dev", SentAt: at.Format(time.RFC3339Nano), Event: ev}
	body, _ := json.Marshal(env)
	return do(t, "POST", url+"/api/events", writeTok, body)
}

func session(t *testing.T, url, id string) map[string]any {
	t.Helper()
	_, m := do(t, "GET", url+"/api/sessions/"+id, readTok, nil)
	s, _ := m["session"].(map[string]any)
	return s
}

func TestAutoresumeFlow(t *testing.T) {
	ts := newTestServer(t) // horloge du serveur : 11/12/2026 10:00 UTC
	stop := time.Date(2026, 12, 11, 9, 50, 0, 0, time.UTC)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", "stop_failure_rate_limit.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Levée annoncée à 11:40 UTC, après l'heure du serveur.
	raw = []byte(strings.Replace(string(raw), "resets 1:40am (UTC)", "resets 11:40am (UTC)", 1))
	const id = "00000000-0000-4000-8000-00000000c0de"
	if code, m := postEnv(t, ts.URL, raw, stop); code != 201 {
		t.Fatalf("StopFailure : %d %v", code, m)
	}
	s := session(t, ts.URL, id)
	if s["state"] != "limited" || s["limited_until"] != "2026-12-11T11:40:00.000Z" {
		t.Fatalf("pause : %v", s)
	}
	resume := func(fields string, at time.Time) (int, map[string]any) {
		return postEnv(t, ts.URL, []byte(`{"hook_event_name":"projview:resume","session_id":"`+id+`",`+fields+`}`), at)
	}
	if code, _ := resume(`"phase":"planned","resets_at":"2026-12-11T11:40:00Z","resume_at":"2026-12-11T11:41:00Z","attempt":1`,
		stop.Add(time.Second)); code != 201 {
		t.Fatalf("prévue : %d", code)
	}
	if s = session(t, ts.URL, id); s["state"] != "limited" || s["resume_at"] != "2026-12-11T11:41:00.000Z" {
		t.Fatalf("prévue : %v", s)
	}
	// Pas « à traiter » pendant la pause.
	if _, m := do(t, "GET", ts.URL+"/api/sessions", readTok, nil); m["todo"] != float64(0) {
		t.Fatalf("todo : %v", m["todo"])
	}
	// Événements mal formés refusés.
	for _, bad := range []string{`"phase":"bientôt"`, `"phase":"planned"`, `"phase":"skipped","reason":"x"`,
		`"phase":"fired","inconnu":1`, `"phase":"planned","resume_at":"demain"`} {
		if code, _ := resume(bad, stop.Add(2*time.Second)); code != 400 {
			t.Errorf("%s : %d", bad, code)
		}
	}

	// La machine consulte l'annulation avec son jeton d'écriture seulement.
	arURL := ts.URL + "/api/sessions/" + id + "/autoresume"
	if code, _ := do(t, "GET", arURL, readTok, nil); code != 401 {
		t.Fatalf("jeton de lecture : %d", code)
	}
	if code, m := do(t, "GET", arURL, writeTok, nil); code != 200 || m["cancelled"] != false {
		t.Fatalf("consultation : %d %v", code, m)
	}
	// Annulation depuis l'interface (cookie + en-tête, comme l'épingle).
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, _ := c.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"token":"`+readTok+`"}`))
	_ = resp.Body.Close()
	if code, _ := pinReq(t, c, "DELETE", arURL, nil); code != 403 {
		t.Fatalf("sans en-tête : %d", code)
	}
	if code, m := pinReq(t, c, "DELETE", arURL, map[string]string{HeaderUIWrite: "1"}); code != 200 ||
		m["session"].(map[string]any)["autoresume_cancelled"] != true {
		t.Fatalf("annulation : %d %v", code, m)
	}
	if _, m := do(t, "GET", arURL, writeTok, nil); m["cancelled"] != true {
		t.Fatalf("annulation non vue : %v", m)
	}
	if code, _ := resume(`"phase":"skipped","reason":"cancelled"`, stop.Add(3*time.Second)); code != 201 {
		t.Fatal("skipped refusé")
	}
	if s = session(t, ts.URL, id); s["state"] != "limited" || s["resume_at"] != nil {
		t.Fatalf("après annulation : %v", s)
	}

	// Activité manuelle, puis nouvelle limite : l'annulation ne vaut plus.
	postEnv(t, ts.URL, []byte(`{"session_id":"`+id+`","hook_event_name":"UserPromptSubmit","prompt":"continue"}`), stop.Add(4*time.Second))
	postEnv(t, ts.URL, raw, stop.Add(5*time.Second))
	if _, m := do(t, "GET", arURL, writeTok, nil); m["cancelled"] != false {
		t.Fatalf("nouvelle limite : %v", m)
	}
	resume(`"phase":"planned","resume_at":"2026-12-11T11:41:00Z","attempt":1`, stop.Add(6*time.Second))
	if code, _ := resume(`"phase":"fired","attempt":1`, stop.Add(7*time.Second)); code != 201 {
		t.Fatal("fired refusé")
	}
	if s = session(t, ts.URL, id); s["state"] != "working" || s["resumes"] != float64(1) || s["limited_until"] != nil {
		t.Fatalf("après reprise : %v", s)
	}
	// Le fil de la session décrit la reprise.
	_, m := do(t, "GET", ts.URL+"/api/sessions/"+id+"/events?limit=50", readTok, nil)
	var sums []string
	for _, e := range m["events"].([]any) {
		sums = append(sums, e.(map[string]any)["summary"].(string))
	}
	all := strings.Join(sums, " | ")
	for _, want := range []string{"reprise automatique lancée", "reprise automatique annulée", "resets 11:40am (UTC)"} {
		if !strings.Contains(all, want) {
			t.Errorf("fil sans %q : %s", want, all)
		}
	}
}
