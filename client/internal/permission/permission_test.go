package permission

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/hook"
)

const event = `{"session_id":"s1","hook_event_name":"PermissionRequest","cwd":"/home/dev/p","tool_name":"Bash","tool_input":{"command":"echo ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}`

// fake simule le serveur : réponse à la création, puis suite d'états.
type fake struct {
	mu       sync.Mutex
	create   int  // code de POST
	disabled bool // POST répond disabled
	states   []string
	posted   []byte
	waits    int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(401)
		return
	}
	switch {
	case r.Method == "POST" && r.URL.Path == "/api/permissions":
		f.posted, _ = io.ReadAll(r.Body)
		if f.disabled {
			_, _ = w.Write([]byte(`{"status":"disabled"}`))
			return
		}
		w.WriteHeader(f.create)
		_, _ = w.Write([]byte(`{"id":"abc","status":"pending"}`))
	case r.Method == "GET" && r.URL.Path == "/api/permissions/abc/wait":
		st := "pending"
		if f.waits < len(f.states) {
			st = f.states[f.waits]
		}
		f.waits++
		if st == "404" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(`{"status":"` + st + `"}`))
	default:
		w.WriteHeader(404)
	}
}

func run(t *testing.T, url string, cfg func(*config.Config), wait time.Duration) string {
	t.Helper()
	c := config.Config{URL: url, Token: "tok", Machine: "vm", Permissions: true}
	if cfg != nil {
		cfg(&c)
	}
	var out bytes.Buffer
	code := Run(strings.NewReader(event), Options{
		Hook:   hook.Options{Cfg: c, Getenv: func(string) string { return "" }},
		Stdout: &out, Wait: wait, Poll: time.Second, Retry: time.Millisecond,
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	return out.String()
}

func decision(t *testing.T, s string) (string, string) {
	t.Helper()
	var d Decision
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		t.Fatalf("sortie illisible %q : %v", s, err)
	}
	if d.HookSpecificOutput.HookEventName != "PermissionRequest" {
		t.Fatalf("hookEventName : %q", s)
	}
	return d.HookSpecificOutput.Decision.Behavior, d.HookSpecificOutput.Decision.Message
}

func TestAllowDeny(t *testing.T) {
	f := &fake{create: 201, states: []string{"pending", "allowed"}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	if b, _ := decision(t, run(t, srv.URL, nil, time.Minute)); b != "allow" {
		t.Fatalf("allow attendu : %s", b)
	}
	// Envoi masqué, machine et délai transmis.
	var body struct {
		Machine string          `json:"machine"`
		WaitS   int             `json:"wait_s"`
		Event   json.RawMessage `json:"event"`
	}
	if err := json.Unmarshal(f.posted, &body); err != nil || body.Machine != "vm" || body.WaitS != 60 ||
		strings.Contains(string(body.Event), "ghp_aaaa") {
		t.Fatalf("envoi : %s", f.posted)
	}
	f.states, f.waits = []string{"denied"}, 0
	if b, m := decision(t, run(t, srv.URL, nil, time.Minute)); b != "deny" || m != DenyMessage {
		t.Fatalf("deny attendu : %s %s", b, m)
	}
}

func TestSilentCases(t *testing.T) {
	f := &fake{create: 201}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cases := map[string]struct {
		setup func()
		cfg   func(*config.Config)
		url   string
	}{
		"coupée sur la machine": {cfg: func(c *config.Config) { c.Permissions = false }},
		"dossier exclu":         {cfg: func(c *config.Config) { c.Excludes = []string{"/home/dev"} }},
		"coupée pour le projet": {setup: func() { f.disabled = true }},
		"serveur injoignable":   {url: "http://127.0.0.1:1"},
		"erreur du serveur":     {setup: func() { f.create = 500 }},
		"répondue ailleurs":     {setup: func() { f.states = []string{"answered_elsewhere"} }},
		"expirée":               {setup: func() { f.states = []string{"expired"} }},
		"demande disparue":      {setup: func() { f.states = []string{"404"} }},
		"sans réponse":          {},
	}
	for name, c := range cases {
		f.mu.Lock()
		f.disabled, f.create, f.states, f.waits = false, 201, nil, 0
		f.mu.Unlock()
		if c.setup != nil {
			c.setup()
		}
		url := srv.URL
		if c.url != "" {
			url = c.url
		}
		start := time.Now()
		if out := run(t, url, c.cfg, 1500*time.Millisecond); out != "" {
			t.Errorf("%s : sortie %q", name, out)
		}
		if time.Since(start) > 4*time.Second {
			t.Errorf("%s : trop long", name)
		}
	}
	// PROJVIEW_DISABLE=1 : rien n'est envoyé.
	f.posted = nil
	var out bytes.Buffer
	Run(strings.NewReader(event), Options{Hook: hook.Options{
		Cfg:    config.Config{URL: srv.URL, Token: "tok", Permissions: true},
		Getenv: func(k string) string { return map[string]string{"PROJVIEW_DISABLE": "1"}[k] },
	}, Stdout: &out})
	if f.posted != nil || out.Len() != 0 {
		t.Fatal("PROJVIEW_DISABLE ignoré")
	}
	// Autre événement : ignoré.
	if Run(strings.NewReader(`{"hook_event_name":"Stop","session_id":"s"}`), Options{Hook: hook.Options{
		Cfg: config.Config{URL: srv.URL, Token: "tok", Permissions: true}}, Stdout: &out}) != 0 || out.Len() != 0 {
		t.Fatal("événement Stop traité")
	}
}
