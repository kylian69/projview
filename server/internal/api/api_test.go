package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kylian69/projview/internal/redact"
	"github.com/kylian69/projview/server/internal/pin"
	"github.com/kylian69/projview/server/internal/store"
)

const (
	writeTok = "jeton-ecriture-de-test-0123"
	readTok  = "jeton-lecture-de-test-4567"
	testPIN  = "482913"
)

// newTestPIN renvoie un vérificateur du PIN de test (peu de tours : tests rapides).
func newTestPIN(t *testing.T) *pin.Checker {
	t.Helper()
	h, err := pin.HashWith(testPIN, 1000)
	if err != nil {
		t.Fatal(err)
	}
	c, err := pin.Parse(h, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newTestServerWith(t, nil)
}

// newTestServerWith permet de modifier le serveur avant son démarrage.
func newTestServerWith(t *testing.T, change func(*Server)) *httptest.Server {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &Server{
		Store: st, WriteToken: writeTok, ReadToken: readTok, Version: "test",
		UI: fstest.MapFS{"index.html": {Data: []byte("<h1>projview</h1>")},
			"manifest.webmanifest": {Data: []byte(`{"name":"projview"}`)},
			"sw.js":                {Data: []byte("self.addEventListener('push', () => {});")}},
		Log: discardLogger(),
		Now: func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) },
		PIN: newTestPIN(t),
	}
	if change != nil {
		change(s)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func do(t *testing.T, method, url, token string, body []byte) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func TestHealth(t *testing.T) {
	ts := newTestServer(t)
	code, m := do(t, "GET", ts.URL+"/api/health", "", nil)
	if code != 200 || m["status"] != "ok" || m["db"] != "ok" || m["schema"] != float64(18) {
		t.Fatalf("health : %d %v", code, m)
	}
}

func TestPostEventAuth(t *testing.T) {
	ts := newTestServer(t)
	body := fixture(t, "pre_tool_use.json")
	for _, c := range []struct {
		name, token string
		want        int
	}{
		{"sans jeton", "", 401},
		{"mauvais jeton", "faux", 401},
		{"jeton de lecture", readTok, 401},
		{"jeton d'écriture", writeTok, 201},
	} {
		t.Run(c.name, func(t *testing.T) {
			if code, m := do(t, "POST", ts.URL+"/api/events", c.token, body); code != c.want {
				t.Errorf("code %d, attendu %d (%v)", code, c.want, m)
			}
		})
	}
}

func TestPostEventPuisLecture(t *testing.T) {
	ts := newTestServer(t)
	for i, f := range []string{"pre_tool_use.json", "notification_permission.json", "stop.json"} {
		code, m := do(t, "POST", ts.URL+"/api/events", writeTok, fixture(t, f))
		if code != 201 || m["id"] != float64(i+1) {
			t.Fatalf("%s : %d %v", f, code, m)
		}
	}
	if code, _ := do(t, "GET", ts.URL+"/api/events", writeTok, nil); code != 401 {
		t.Errorf("lecture avec le jeton d'écriture : %d, attendu 401", code)
	}
	code, m := do(t, "GET", ts.URL+"/api/events?limit=3", readTok, nil)
	if code != 200 {
		t.Fatalf("lecture : %d %v", code, m)
	}
	evs := m["events"].([]any)
	if len(evs) != 3 {
		t.Fatalf("%d événements", len(evs))
	}
	last := evs[2].(map[string]any)
	if last["type"] != "PreToolUse" || last["tool"] != "Bash" || last["machine"] != "vm-exemple" {
		t.Errorf("événement inattendu : %v", last)
	}
	raw, _ := json.Marshal(last)
	if strings.Contains(string(raw), "demo-secret-123") {
		t.Errorf("secret non masqué : %s", raw)
	}
	if !strings.Contains(last["summary"].(string), redact.Mask) {
		t.Errorf("résumé non masqué : %v", last["summary"])
	}
}

func TestPostEventInvalide(t *testing.T) {
	ts := newTestServer(t)
	big := `{"event":{"session_id":"s","hook_event_name":"X","pad":"` + strings.Repeat("a", MaxBodyBytes) + `"}}`
	for _, c := range []struct {
		name, body string
		want       int
	}{
		{"pas du json", "nope", 400},
		{"sans event", `{"machine":"m"}`, 400},
		{"event tableau", `{"event":[1]}`, 400},
		{"sans session_id", `{"event":{"hook_event_name":"Stop"}}`, 400},
		{"sans hook_event_name", `{"event":{"session_id":"s"}}`, 400},
		{"trop gros", big, 413},
		{"minimal", `{"event":{"session_id":"s","hook_event_name":"Stop"}}`, 201},
	} {
		t.Run(c.name, func(t *testing.T) {
			if code, m := do(t, "POST", ts.URL+"/api/events", writeTok, []byte(c.body)); code != c.want {
				t.Errorf("code %d, attendu %d (%v)", code, c.want, m)
			}
		})
	}
}

func TestLimit(t *testing.T) {
	ts := newTestServer(t)
	for _, q := range []string{"0", "501", "abc"} {
		if code, _ := do(t, "GET", ts.URL+"/api/events?limit="+q, readTok, nil); code != 400 {
			t.Errorf("limit=%s : %d", q, code)
		}
	}
}

func TestUIEtRouteInconnue(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "projview") {
		t.Errorf("UI : %d %s", resp.StatusCode, b)
	}
	if code, _ := do(t, "GET", ts.URL+"/api/inconnue", "", nil); code != 404 {
		t.Errorf("route inconnue : %d", code)
	}
}
