package api

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

// envelopes construit les enveloppes d'un dossier de captures réelles.
func envelopes(t *testing.T, dir string) []hookdata.Envelope {
	t.Helper()
	root := filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", dir)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	t0 := time.Date(2026, 12, 11, 9, 59, 0, 0, time.UTC)
	var out []hookdata.Envelope
	for i, n := range names {
		b, err := os.ReadFile(filepath.Join(root, n))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, hookdata.Envelope{UID: fmt.Sprintf("%s-%02d", dir, i), Machine: "vm", User: "dev",
			SentAt: t0.Add(time.Duration(i) * time.Second).Format(time.RFC3339Nano), Event: b})
	}
	return out
}

func TestBatchEtLecture(t *testing.T) {
	ts := newTestServer(t)
	evs := envelopes(t, "taches")
	body, _ := json.Marshal(hookdata.Batch{Events: append(evs, hookdata.Envelope{Event: []byte(`{"session_id":"x"}`)})})
	if code, _ := do(t, "POST", ts.URL+"/api/events/batch", readTok, body); code != 401 {
		t.Fatalf("lot avec le jeton de lecture : %d", code)
	}
	code, m := do(t, "POST", ts.URL+"/api/events/batch", writeTok, body)
	if code != 200 || m["accepted"] != float64(28) || m["duplicates"] != float64(0) {
		t.Fatalf("lot : %d %v", code, m)
	}
	if rej := m["rejected"].([]any); len(rej) != 1 || rej[0].(map[string]any)["index"] != float64(28) {
		t.Fatalf("rejets : %v", rej)
	}
	// Renvoi du même lot : tout est reconnu comme doublon.
	if _, m = do(t, "POST", ts.URL+"/api/events/batch", writeTok, body); m["duplicates"] != float64(28) {
		t.Fatalf("renvoi : %v", m)
	}

	code, m = do(t, "GET", ts.URL+"/api/sessions", readTok, nil)
	if code != 200 {
		t.Fatalf("sessions : %d", code)
	}
	list := m["sessions"].([]any)
	if len(list) != 1 {
		t.Fatalf("%d sessions", len(list))
	}
	sess := list[0].(map[string]any)
	id := sess["id"].(string)
	if sess["state"] != "closed" || sess["event_count"] != float64(28) {
		t.Errorf("session : %v", sess)
	}
	code, m = do(t, "GET", ts.URL+"/api/sessions/"+id, readTok, nil)
	if code != 200 || len(m["tasks"].([]any)) != 2 {
		t.Fatalf("détail : %d %v", code, m)
	}
	code, m = do(t, "GET", ts.URL+"/api/sessions/"+id+"/events?limit=10", readTok, nil)
	if code != 200 || len(m["events"].([]any)) != 10 {
		t.Fatalf("fil : %d %v", code, m)
	}
	if code, _ = do(t, "GET", ts.URL+"/api/sessions/inconnue", readTok, nil); code != 404 {
		t.Errorf("session inconnue : %d", code)
	}
	if code, _ = do(t, "GET", ts.URL+"/api/sessions/"+id+"/events?before=x", readTok, nil); code != 400 {
		t.Errorf("before invalide : %d", code)
	}
}

func TestBatchTropGros(t *testing.T) {
	ts := newTestServer(t)
	evs := make([]hookdata.Envelope, MaxBatchEvents+1)
	for i := range evs {
		evs[i] = hookdata.Envelope{Event: []byte(`{"session_id":"s","hook_event_name":"Stop"}`)}
	}
	body, _ := json.Marshal(hookdata.Batch{Events: evs})
	if code, _ := do(t, "POST", ts.URL+"/api/events/batch", writeTok, body); code != 413 {
		t.Fatalf("lot de %d : %d", len(evs), code)
	}
}

func TestLoginCookie(t *testing.T) {
	ts := newTestServer(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	get := func() int {
		resp, err := c.Get(ts.URL + "/api/sessions")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if get() != 401 {
		t.Fatal("accès sans connexion")
	}
	post := func(path, body string) *http.Response {
		resp, err := c.Post(ts.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp
	}
	if r := post("/api/login", `{"token":"faux"}`); r.StatusCode != 401 {
		t.Fatalf("mauvais jeton : %d", r.StatusCode)
	}
	if r := post("/api/login", `{"token":"`+writeTok+`"}`); r.StatusCode != 401 {
		t.Fatalf("jeton d'écriture accepté : %d", r.StatusCode)
	}
	r := post("/api/login", `{"token":"`+readTok+`"}`)
	ck := r.Header.Get("Set-Cookie")
	if r.StatusCode != 200 || !strings.Contains(ck, "HttpOnly") || !strings.Contains(ck, "SameSite=Strict") || strings.Contains(ck, readTok) {
		t.Fatalf("connexion : %d %q", r.StatusCode, ck)
	}
	if get() != 200 {
		t.Fatal("cookie refusé")
	}
	if strings.Contains(ck, "Secure") {
		t.Fatalf("cookie Secure en HTTP : %q", ck)
	}
	// Derrière le tunnel Cloudflare (D34), le navigateur parle en HTTPS.
	req, _ := http.NewRequest("POST", ts.URL+"/api/login", strings.NewReader(`{"token":"`+readTok+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	tr, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = tr.Body.Close()
	if ck := tr.Header.Get("Set-Cookie"); tr.StatusCode != 200 || !strings.Contains(ck, "Secure") {
		t.Fatalf("connexion par le tunnel : %d %q", tr.StatusCode, ck)
	}
	// Le cookie est révoqué côté serveur : le rejouer après la déconnexion échoue.
	var value string
	for _, c := range r.Cookies() {
		if c.Name == CookieName {
			value = c.Value
		}
	}
	replay := func(v string) int {
		req, _ := http.NewRequest("GET", ts.URL+"/api/sessions", nil)
		req.AddCookie(&http.Cookie{Name: CookieName, Value: v})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if value == "" || replay(value) != 200 {
		t.Fatal("cookie rejoué refusé avant la déconnexion")
	}
	post("/api/logout", "")
	if get() != 401 {
		t.Fatal("accès après déconnexion")
	}
	if replay(value) != 401 {
		t.Fatal("cookie rejoué accepté après la déconnexion")
	}
	// L'ancien cookie fixe (HMAC du jeton, avant D40) n'est plus accepté.
	m := hmac.New(sha256.New, []byte(readTok))
	m.Write([]byte("projview-ui-v1"))
	if replay(hex.EncodeToString(m.Sum(nil))) != 401 {
		t.Fatal("ancien cookie accepté")
	}
}

func TestStream(t *testing.T) {
	ts := newTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/stream", nil)
	req.Header.Set("Authorization", "Bearer "+readTok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); resp.StatusCode != 200 || ct != "text/event-stream" {
		t.Fatalf("%d %s", resp.StatusCode, ct)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	next := func() string { // renvoie le prochain type d'événement SSE
		for sc.Scan() {
			if typ, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				return typ
			}
		}
		t.Fatalf("flux interrompu : %v", sc.Err())
		return ""
	}
	if next() != "hello" {
		t.Fatal("pas de hello")
	}
	env := envelopes(t, "permission")[8] // PermissionRequest
	body, _ := json.Marshal(env)
	go func() { do(t, "POST", ts.URL+"/api/events", writeTok, body) }()
	if a, b := next(), next(); a != "event" || b != "session" {
		t.Fatalf("reçu %s puis %s", a, b)
	}
	for sc.Scan() {
		if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			var s map[string]any
			_ = json.Unmarshal([]byte(data), &s)
			if s["state"] != "waiting" || s["waiting_reason"] != "permission" {
				t.Fatalf("session diffusée : %v", s)
			}
			return
		}
	}
}

func TestStreamSansJeton(t *testing.T) {
	ts := newTestServer(t)
	if code, _ := do(t, "GET", ts.URL+"/api/stream", "", nil); code != 401 {
		t.Fatalf("%d", code)
	}
}
