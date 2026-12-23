package resume

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/internal/hookdata"
)

// server simule projview : lots d'événements et état d'annulation.
type server struct {
	mu        sync.Mutex
	events    []map[string]any
	cancelled bool
	asked     int
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.URL.Path == "/api/events/batch":
		var b hookdata.Batch
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &b)
		for _, e := range b.Events {
			var m map[string]any
			_ = json.Unmarshal(e.Event, &m)
			s.events = append(s.events, m)
		}
		_, _ = w.Write([]byte(`{"accepted":1}`))
	case strings.HasSuffix(r.URL.Path, "/autoresume") && r.Header.Get("Authorization") == "Bearer jeton-test":
		s.asked++
		_ = json.NewEncoder(w).Encode(map[string]any{"cancelled": s.cancelled})
	default:
		w.WriteHeader(404)
	}
}

func (s *server) phases() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range s.events {
		p, _ := e["phase"].(string)
		if r, ok := e["reason"].(string); ok {
			p += ":" + r
		}
		out = append(out, p)
	}
	return out
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time        { return c.t }
func (c *clock) sleep(d time.Duration) { c.t = c.t.Add(d) }

// Arrêt réel du 11/12/2026 à 22:16:41 UTC, levée à 1:40.
var stopAt = time.Date(2026, 12, 11, 22, 16, 41, 0, time.UTC)

const limitEvent = `{"session_id":"s-1","hook_event_name":"StopFailure","cwd":"/home/dev/p","error":"rate_limit",
	"last_assistant_message":"You've hit your 5-hour limit · resets 1:40am (UTC)"}`

func setup(t *testing.T, url string) (Options, *clock, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	c := &clock{t: stopAt}
	var stderr bytes.Buffer
	return Options{
		Hook: hook.Options{
			Cfg:    config.Config{URL: url, Token: "jeton-test", Machine: "vm", User: "dev", AutoResume: true},
			Queue:  queue.New(filepath.Join(dir, "queue")),
			Log:    &hook.Logger{Path: filepath.Join(dir, "hook.log")},
			Getenv: func(string) string { return "" },
		},
		Dir: filepath.Join(dir, "resume"), Stderr: &stderr, Now: c.now, Sleep: c.sleep,
	}, c, &stderr
}

func TestWaitThenWake(t *testing.T) {
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o, c, stderr := setup(t, ts.URL)
	if code := Run(strings.NewReader(limitEvent), o); code != ExitWake {
		t.Fatalf("code %d", code)
	}
	want := time.Date(2026, 12, 12, 1, 41, 0, 0, time.UTC)
	if c.t.Before(want) || c.t.After(want.Add(time.Minute)) {
		t.Fatalf("réveil à %v, attendu %v", c.t, want)
	}
	if !strings.Contains(stderr.String(), "reprends la tâche") || !strings.Contains(stderr.String(), "essai 1 sur 3") {
		t.Fatalf("message : %q", stderr.String())
	}
	if got := strings.Join(srv.phases(), ","); got != "planned,fired" || srv.asked != 1 {
		t.Fatalf("événements : %s, consultations %d", got, srv.asked)
	}
	if e := srv.events[0]; e["resets_at"] != "2026-12-12T01:40:00Z" || e["session_id"] != "s-1" || e["hook_event_name"] != Event {
		t.Fatalf("prévue : %v", e)
	}
}

func TestCancelled(t *testing.T) {
	srv := &server{cancelled: true}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o, _, stderr := setup(t, ts.URL)
	if code := Run(strings.NewReader(limitEvent), o); code != 0 || stderr.Len() != 0 {
		t.Fatalf("code %d, %q", code, stderr.String())
	}
	if got := strings.Join(srv.phases(), ","); got != "planned,skipped:cancelled" {
		t.Fatalf("événements : %s", got)
	}
}

func TestServerDownStillWakes(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	_ = l.Close()
	o, _, _ := setup(t, "http://"+addr)
	if code := Run(strings.NewReader(limitEvent), o); code != ExitWake {
		t.Fatalf("code %d", code)
	}
	if o.Hook.Queue.Len() != 2 {
		t.Fatalf("événements mis en file : %d", o.Hook.Queue.Len())
	}
}

func TestMaxAttemptsAndReset(t *testing.T) {
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o, _, _ := setup(t, ts.URL)
	for i := 1; i <= MaxAttempts; i++ {
		if code := Run(strings.NewReader(limitEvent), o); code != ExitWake {
			t.Fatalf("essai %d : code %d", i, code)
		}
	}
	if code := Run(strings.NewReader(limitEvent), o); code != 0 {
		t.Fatalf("4e essai : code %d", code)
	}
	if p := srv.phases(); p[len(p)-1] != "skipped:max_attempts" {
		t.Fatalf("événements : %v", p)
	}
	// Un tour réussi (Stop vu par projview hook) efface le compteur.
	ho := o.Hook
	ho.ResumeDir = o.Dir
	hook.Run(strings.NewReader(`{"session_id":"s-1","hook_event_name":"Stop","cwd":"/home/dev/p"}`), ho)
	if _, err := os.Stat(filepath.Join(o.Dir, "s-1")); !os.IsNotExist(err) {
		t.Fatalf("compteur non effacé : %v", err)
	}
	if code := Run(strings.NewReader(limitEvent), o); code != ExitWake {
		t.Fatalf("après un tour réussi : code %d", code)
	}
}

func TestNoWake(t *testing.T) {
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	cases := map[string]struct {
		ev  string
		mut func(*Options)
		ph  string
	}{
		"autre erreur":    {strings.Replace(limitEvent, "rate_limit", "server_error", 1), nil, ""},
		"autre événement": {strings.Replace(limitEvent, "StopFailure", "Stop", 1), nil, ""},
		"identifiant":     {strings.Replace(limitEvent, "s-1", "../x", 1), nil, ""},
		"désactivée":      {limitEvent, func(o *Options) { o.Hook.Cfg.AutoResume = false }, "skipped:disabled"},
		"PROJVIEW_DISABLE": {limitEvent, func(o *Options) {
			o.Hook.Getenv = func(k string) string { return map[string]string{"PROJVIEW_DISABLE": "1"}[k] }
		}, ""},
		"exclu": {limitEvent, func(o *Options) { o.Hook.Cfg.Excludes = []string{"/home/dev"} }, ""},
		"trop loin": {strings.Replace(limitEvent, "resets 1:40am (UTC)", "resets Dec 20, 9am (UTC)", 1),
			nil, "skipped:too_far"},
		"JSON invalide": {"{pas du json", nil, ""},
	}
	for name, c := range cases {
		srv.mu.Lock()
		srv.events = nil
		srv.mu.Unlock()
		o, clk, stderr := setup(t, ts.URL)
		if c.mut != nil {
			c.mut(&o)
		}
		if code := Run(strings.NewReader(c.ev), o); code != 0 || stderr.Len() != 0 || !clk.t.Equal(stopAt) {
			t.Errorf("%s : code %d, attente %v", name, code, clk.t.Sub(stopAt))
		}
		if got := strings.Join(srv.phases(), ","); got != c.ph {
			t.Errorf("%s : événements %q, attendu %q", name, got, c.ph)
		}
	}
}

func TestUnreadableResetRetries(t *testing.T) {
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o, c, _ := setup(t, ts.URL)
	ev := strings.Replace(limitEvent, "You've hit your 5-hour limit · resets 1:40am (UTC)", "API Error: Rate limit reached", 1)
	if code := Run(strings.NewReader(ev), o); code != ExitWake {
		t.Fatalf("code %d", code)
	}
	if d := c.t.Sub(stopAt); d < Retry || d > Retry+2*Margin {
		t.Fatalf("attente %v", d)
	}
	if srv.events[0]["guessed"] != true {
		t.Fatalf("prévue : %v", srv.events[0])
	}
}

// Trois messages bloqués par la même limite : seule la dernière attente réveille.
func TestOneWakePerLimit(t *testing.T) {
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o, c, _ := setup(t, ts.URL)
	var codes []int
	depth := 0
	o.Sleep = func(d time.Duration) {
		if depth < 2 {
			depth++
			codes = append(codes, Run(strings.NewReader(limitEvent), o))
		}
		c.sleep(d)
	}
	codes = append(codes, Run(strings.NewReader(limitEvent), o))
	if len(codes) != 3 || codes[0] != ExitWake || codes[1] != 0 || codes[2] != 0 {
		t.Fatalf("codes %v", codes)
	}
	if got := strings.Join(srv.phases(), ","); got != "planned,planned,planned,fired" {
		t.Fatalf("événements : %s", got)
	}
	if _, err := os.Stat(WaitFile(o.Dir, "s-1")); !os.IsNotExist(err) {
		t.Fatalf("attente non retirée : %v", err)
	}
}

// Une autre session garde sa propre attente.
func TestOtherSessionStillWakes(t *testing.T) {
	o, _, _ := setup(t, "")
	stale, err := Claim(o.Dir, "s-2", stopAt)
	if err != nil {
		t.Fatal(err)
	}
	if code := Run(strings.NewReader(limitEvent), o); code != ExitWake || stale() {
		t.Fatalf("code %d, périmée %v", code, stale())
	}
}

// La conversation a repris pendant l'attente : pas de réveil.
func TestRestartedSession(t *testing.T) {
	const stop = `{"session_id":"s-1","hook_event_name":"Stop","cwd":"/home/dev/p"}`
	const tool = `{"session_id":"s-1","hook_event_name":"PostToolUse","tool_name":"Bash","cwd":"/home/dev/p"}`
	cases := map[string]struct {
		ev   string
		late bool // événement parti avant l'arrêt, traité après
		code int
	}{
		"tour réussi":        {stop, false, 0},
		"outil terminé":      {tool, false, 0},
		"outil d'avant":      {tool, true, ExitWake},
		"outil sous-agent":   {strings.Replace(tool, "{", `{"agent_id":"a1",`, 1), false, ExitWake},
		"autre session":      {strings.Replace(stop, "s-1", "s-2", 1), false, ExitWake},
		"message sans suite": {strings.Replace(stop, "Stop", "UserPromptSubmit", 1), false, ExitWake},
	}
	for name, tc := range cases {
		o, c, _ := setup(t, "")
		done := false
		o.Sleep = func(d time.Duration) {
			if !done {
				done = true
				at := time.Now().Add(-time.Minute)
				if tc.late {
					at = time.Now().Add(time.Minute)
				}
				if err := os.Chtimes(WaitFile(o.Dir, "s-1"), at, at); err != nil {
					t.Fatal(err)
				}
				ho := o.Hook
				ho.ResumeDir = o.Dir
				hook.Run(strings.NewReader(tc.ev), ho)
			}
			c.sleep(d)
		}
		if code := Run(strings.NewReader(limitEvent), o); code != tc.code {
			t.Errorf("%s : code %d, attendu %d", name, code, tc.code)
		}
	}
}
