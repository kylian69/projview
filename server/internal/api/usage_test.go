package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/usagedata"
	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/store"
)

func usageEnv(t *testing.T, i int, ctxTokens int64, side bool) hookdata.Envelope {
	t.Helper()
	u := usagedata.Usage{Event: usagedata.EventUsage, SessionID: "s-usage", Cwd: "/home/dev/p",
		MessageID: fmt.Sprintf("msg_%03d", i), TS: time.Date(2026, 12, 11, 9, 0, i, 0, time.UTC).Format(time.RFC3339Nano),
		Model: "claude-opus-5-5", Version: "2.1.345", Sidechain: side, Input: 2, CacheRead: ctxTokens - 2, Output: 100, ToolCalls: 1}
	b, _ := json.Marshal(u)
	return hookdata.Envelope{Machine: "vm", User: "dev", SentAt: "2026-12-11T09:00:00Z", Event: b}
}

func postBatch(t *testing.T, url string, envs ...hookdata.Envelope) map[string]any {
	t.Helper()
	body, _ := json.Marshal(hookdata.Batch{Events: envs})
	code, m := do(t, "POST", url+"/api/events/batch", writeTok, body)
	if code != 200 {
		t.Fatalf("lot : %d %v", code, m)
	}
	return m
}

func TestUsageIngestionEtCourbe(t *testing.T) {
	ts := newTestServer(t)
	hook := hookdata.Envelope{UID: "h1", Machine: "vm", SentAt: "2026-12-11T08:59:59Z",
		Event: []byte(`{"session_id":"s-usage","hook_event_name":"Stop","cwd":"/home/dev/p","context_window":{"context_window_size":1000000}}`)}
	bad := hookdata.Envelope{Event: []byte(`{"hook_event_name":"projview:usage","session_id":"s-usage","message_id":"m","ts":"x"}`)}
	text := hookdata.Envelope{Event: []byte(`{"hook_event_name":"projview:usage","session_id":"s-usage","message_id":"m","ts":"2026-12-11T09:00:00Z","prompt":"secret"}`)}
	unknown := hookdata.Envelope{Event: []byte(`{"hook_event_name":"projview:autre","session_id":"s-usage"}`)}
	m := postBatch(t, ts.URL, hook, usageEnv(t, 1, 100_000, false), usageEnv(t, 2, 200_000, false),
		usageEnv(t, 3, 50_000, true), bad, text, unknown)
	if m["accepted"] != float64(4) || len(m["rejected"].([]any)) != 3 {
		t.Fatalf("lot : %v", m)
	}
	code, m := do(t, "GET", ts.URL+"/api/sessions/s-usage", readTok, nil)
	if code != 200 {
		t.Fatalf("session : %d", code)
	}
	s := m["session"].(map[string]any)
	// 200 000 / 400 000 (fenêtre « auto » d'un modèle à 1 M) = 50 %.
	if s["context_tokens"] != float64(200_000) || s["context_limit"] != float64(400_000) || s["context_pct"] != float64(50) {
		t.Errorf("jauge : %v %v %v", s["context_tokens"], s["context_limit"], s["context_pct"])
	}
	if s["messages"] != float64(3) || s["tokens_out"] != float64(300) || s["claude_code_version"] != "2.1.345" {
		t.Errorf("totaux : %v", s)
	}
	if s["cost_usd"].(float64) <= 0 || s["context_estimated"] != nil {
		t.Errorf("coût : %v, estimé : %v", s["cost_usd"], s["context_estimated"])
	}
	// Événements de consommation absents du fil.
	_, m = do(t, "GET", ts.URL+"/api/sessions/s-usage/events", readTok, nil)
	if n := len(m["events"].([]any)); n != 1 {
		t.Errorf("fil : %d événements", n)
	}
	code, m = do(t, "GET", ts.URL+"/api/sessions/s-usage/usage", readTok, nil)
	if code != 200 || len(m["points"].([]any)) != 3 || m["total"] != float64(3) {
		t.Fatalf("courbe : %d %v", code, m)
	}
	if code, _ := do(t, "GET", ts.URL+"/api/sessions/absente/usage", readTok, nil); code != 404 {
		t.Errorf("absente : %d", code)
	}
	if code, _ := do(t, "GET", ts.URL+"/api/sessions/s-usage/usage", "", nil); code != 401 {
		t.Errorf("sans jeton : %d", code)
	}
}

type countingDiscord struct {
	mu   sync.Mutex
	msgs []string
}

func (c *countingDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Content string `json:"content"`
	}
	_ = json.NewDecoder(r.Body).Decode(&p)
	c.mu.Lock()
	c.msgs = append(c.msgs, p.Content)
	c.mu.Unlock()
	w.WriteHeader(204)
}

func (c *countingDiscord) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.msgs)
}

func TestContextAlert(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fd := &countingDiscord{}
	dsrv := httptest.NewServer(fd)
	t.Cleanup(dsrv.Close)
	al := &alerts.Alerter{Store: st, Webhook: dsrv.URL, Log: discardLogger()}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go al.Run(ctx)
	s := &Server{Store: st, WriteToken: writeTok, ReadToken: readTok, Log: discardLogger(), Alerts: al, ContextAlert: 80,
		Now: func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) }}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	// 330 000 / 400 000 = 82,5 % : alerte ; 340 000 : pas de seconde alerte.
	postBatch(t, ts.URL, usageEnv(t, 1, 100_000, false), usageEnv(t, 2, 330_000, false), usageEnv(t, 3, 340_000, false))
	waitUntil(t, func() bool { return fd.count() == 1 })
	// Compaction : 270 000 (67,5 %) < 70 : réarmée ; nouveau franchissement : seconde alerte.
	postBatch(t, ts.URL, usageEnv(t, 4, 270_000, false), usageEnv(t, 5, 325_000, false))
	waitUntil(t, func() bool { return fd.count() == 2 })
	time.Sleep(100 * time.Millisecond)
	if fd.count() != 2 {
		t.Fatalf("%d alertes", fd.count())
	}
	fd.mu.Lock()
	msg := fd.msgs[0]
	fd.mu.Unlock()
	if want := "contexte à 82 %"; !contains(msg, want) && !contains(msg, "contexte à 83 %") {
		t.Errorf("message : %q", msg)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("délai dépassé")
}
