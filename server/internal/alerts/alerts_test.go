package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/store"
)

type fakeDiscord struct {
	mu       sync.Mutex
	bodies   []payload
	statuses []int // réponses successives (200 ensuite)
}

func (f *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var p payload
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &p)
	f.bodies = append(f.bodies, p)
	code := 204
	if len(f.statuses) > 0 {
		code, f.statuses = f.statuses[0], f.statuses[1:]
	}
	if code == 429 {
		w.Header().Set("Retry-After", "0.01")
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"retry_after":0.01}`))
		return
	}
	w.WriteHeader(code)
}

func (f *fakeDiscord) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.bodies)
}

// syncBuffer est un tampon de journal lisible pendant que l'alerteur écrit.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func setup(t *testing.T, statuses ...int) (*Alerter, *store.Store, *fakeDiscord, *syncBuffer) {
	return setupWith(t, nil, statuses...)
}

func setupWith(t *testing.T, edit func(*Alerter), statuses ...int) (*Alerter, *store.Store, *fakeDiscord, *syncBuffer) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fd := &fakeDiscord{statuses: statuses}
	srv := httptest.NewServer(fd)
	t.Cleanup(srv.Close)
	logs := &syncBuffer{}
	a := &Alerter{Store: st, Webhook: srv.URL + "/api/webhooks/123/secret-du-webhook", PublicURL: "http://pv.lan:8090",
		Delay: 50 * time.Millisecond, Reasons: map[string]bool{"permission": true},
		Log: slog.New(slog.NewTextHandler(logs, nil))}
	a.backoff = func(int) time.Duration { return 10 * time.Millisecond }
	if edit != nil {
		edit(a)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go a.Run(ctx)
	return a, st, fd, logs
}

func ingest(t *testing.T, st *store.Store, typ string, ts time.Time, extra map[string]any) store.IngestResult {
	t.Helper()
	m := map[string]any{"session_id": "abcdef0123456789", "hook_event_name": typ, "cwd": "/home/dev/exemple"}
	for k, v := range extra {
		m[k] = v
	}
	r, err := st.Ingest(context.Background(), store.NewEvent{SessionID: "abcdef0123456789", Type: typ, TS: ts,
		ReceivedAt: ts, Machine: "vm27", Cwd: "/home/dev/exemple", Tool: "Bash", Summary: "rm -rf `x` @everyone",
		Content: []byte("{}"), Parsed: m})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("délai dépassé")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAlertSentOncePerEpisode(t *testing.T) {
	a, st, fd, logs := setup(t, 429, 500)
	now := time.Now()
	r := ingest(t, st, "PermissionRequest", now, map[string]any{"tool_name": "Bash"})
	a.Notify(r.Session)
	a.Notify(r.Session) // deuxième notification du même épisode
	waitFor(t, func() bool {
		ok, _ := st.AlertSent(context.Background(), r.Session.ID, r.Session.WaitingSince)
		return ok
	})
	time.Sleep(150 * time.Millisecond)
	if n := fd.count(); n != 3 { // 429, 500, puis succès ; pas de second envoi
		t.Fatalf("%d requêtes", n)
	}
	fd.mu.Lock()
	msg, mentions := fd.bodies[2].Content, fd.bodies[2].AllowedMentions.Parse
	fd.mu.Unlock()
	for _, want := range []string{"`abcdef01`", "`exemple`", "vm27", "attend ta permission", "http://pv.lan:8090/#/session/abcdef0123456789"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message sans %q : %s", want, msg)
		}
	}
	if strings.Contains(msg, "`x`") {
		t.Errorf("backticks non neutralisés : %s", msg)
	}
	if mentions == nil {
		t.Error("allowed_mentions absent")
	}
	if strings.Contains(logs.String(), "secret-du-webhook") {
		t.Errorf("URL du webhook dans le journal : %s", logs)
	}
}

func TestNoAlertIfAnsweredQuickly(t *testing.T) {
	a, st, fd, _ := setup(t)
	now := time.Now()
	r := ingest(t, st, "PermissionRequest", now, map[string]any{"tool_name": "Bash"})
	a.Notify(r.Session)
	ingest(t, st, "PostToolUse", now.Add(10*time.Millisecond), nil)
	time.Sleep(200 * time.Millisecond)
	if fd.count() != 0 {
		t.Fatal("alerte envoyée alors que la permission a été accordée")
	}
}

func TestReasonFilterAndDisabled(t *testing.T) {
	a, st, fd, _ := setup(t)
	r := ingest(t, st, "Notification", time.Now(), map[string]any{"notification_type": "idle_prompt"})
	a.Notify(r.Session) // motif « idle » non retenu
	time.Sleep(150 * time.Millisecond)
	if fd.count() != 0 {
		t.Fatal("alerte pour un motif exclu")
	}
	var off *Alerter
	off.Notify(r.Session) // pas de panique sans configuration
	if off.Enabled() {
		t.Fatal("activé sans webhook")
	}
}

func TestPermanentErrorAndLogs(t *testing.T) {
	a, st, fd, logs := setup(t, 404)
	r := ingest(t, st, "PermissionRequest", time.Now(), map[string]any{"tool_name": "Bash"})
	a.Notify(r.Session)
	waitFor(t, func() bool { return strings.Contains(logs.String(), "non envoyée") })
	if fd.count() != 1 {
		t.Fatalf("%d essais après un 404", fd.count())
	}
	if strings.Contains(logs.String(), "secret-du-webhook") {
		t.Fatal("URL du webhook dans le journal")
	}
}

func TestUnreachableWebhookNotLogged(t *testing.T) {
	a, st, _, logs := setupWith(t, func(a *Alerter) {
		a.Webhook = "https://127.0.0.1:1/api/webhooks/1/secret-du-webhook"
		a.MaxAttempts = 1
	})
	r := ingest(t, st, "PermissionRequest", time.Now(), map[string]any{"tool_name": "Bash"})
	a.Notify(r.Session)
	waitFor(t, func() bool { return strings.Contains(logs.String(), "non envoyée") })
	if strings.Contains(logs.String(), "secret-du-webhook") {
		t.Fatalf("URL du webhook dans le journal : %s", logs)
	}
}

func TestResumeMessage(t *testing.T) {
	s := store.Session{ID: "0123456789ab", Cwd: "/home/dev/projet", Machine: "vm", ProjectName: "projview",
		ResumeAt: "2026-12-12T01:41:00.000Z"}
	paris, _ := time.LoadLocation("Europe/Paris")
	m := ResumeMessage(s, ResumePlanned, "http://srv:8090", paris)
	if !strings.Contains(m, "`01234567`") || !strings.Contains(m, "`projview`") ||
		!strings.Contains(m, "reprise automatique prévue à 02:41 CET") || !strings.HasSuffix(m, "/#/session/0123456789ab") {
		t.Fatalf("prévue : %q", m)
	}
	if m := ResumeMessage(s, ResumeFired, "", time.UTC); !strings.Contains(m, "reprise automatique lancée") {
		t.Fatalf("lancée : %q", m)
	}
	s.ResumeAt = ""
	if m := ResumeMessage(s, ResumePlanned, "", time.UTC); !strings.Contains(m, "à une heure inconnue") {
		t.Fatalf("sans heure : %q", m)
	}
}

func TestPermissionMessage(t *testing.T) {
	s := store.Session{ID: "0123456789ab", Cwd: "/home/u/projview", Machine: "vm27",
		WaitingReason: "permission", WaitingDetail: "make test"}
	m := PermissionMessage(s, "https://projview.lumero.fr/")
	if !strings.Contains(m, "attend ta permission pour : `make test`\n👉 Autoriser ou refuser sur projview :\nhttps://projview.lumero.fr/#/session/0123456789ab") {
		t.Fatalf("message : %q", m)
	}
	if m := PermissionMessage(s, ""); strings.Contains(m, "projview :") {
		t.Fatalf("invitation sans lien : %q", m)
	}
	if m := Message(s, "http://x"); strings.Contains(m, "Autoriser") {
		t.Fatalf("message ordinaire : %q", m)
	}
}

func TestCodexPermissionMessage(t *testing.T) {
	s := store.Session{ID: "codex-12345678abc", Machine: "vm", Cwd: "/tmp/demo", WaitingReason: "permission"}
	msg := PermissionMessage(s, "https://pv")
	if !strings.Contains(msg, "Codex 12345678") || !strings.HasSuffix(msg, "/#/session/codex-12345678abc") {
		t.Fatal(msg)
	}
}
