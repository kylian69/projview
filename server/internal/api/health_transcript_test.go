package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/usagedata"
	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/store"
)

func healthEnv(sid, version string, unreadable int64) hookdata.Envelope {
	b, _ := json.Marshal(usagedata.Health{Event: usagedata.EventHealth, SessionID: sid, Cwd: "/home/dev/p",
		TS: "2026-12-11T09:00:00Z", Version: version, Read: 4, Unreadable: unreadable})
	return hookdata.Envelope{Machine: "vm", SentAt: "2026-12-11T09:00:00Z", Event: b}
}

func TestTranscriptHealthAlertOncePerVersion(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fd := &countingDiscord{}
	dsrv := httptest.NewServer(fd)
	t.Cleanup(dsrv.Close)
	al := &alerts.Alerter{Store: st, Webhook: dsrv.URL, PublicURL: "https://pv", Log: discardLogger()}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go al.Run(ctx)
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	s := &Server{Store: st, WriteToken: writeTok, ReadToken: readTok, Log: discardLogger(), Alerts: al,
		Now: func() time.Time { return now }}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	// Un hook d'abord, pour que la session existe ; puis deux signalements de
	// la même version, et un d'une autre version.
	postBatch(t, ts.URL, hookdata.Envelope{Machine: "vm", SentAt: "2026-12-11T08:59:00Z",
		Event: []byte(`{"session_id":"s-h","hook_event_name":"UserPromptSubmit","cwd":"/home/dev/p","prompt":"x"}`)})
	m := postBatch(t, ts.URL, healthEnv("s-h", "2.2.0", 3), healthEnv("s-h", "2.2.0", 2), healthEnv("s-h", "2.3.0", 1),
		healthEnv("s-h", "2.3.0", 0))
	if m["accepted"] != float64(3) || len(m["rejected"].([]any)) != 1 {
		t.Fatalf("lot : %v", m)
	}
	waitUntil(t, func() bool { return fd.count() == 2 })
	time.Sleep(100 * time.Millisecond)
	if fd.count() != 2 {
		t.Fatalf("%d alertes", fd.count())
	}
	fd.mu.Lock()
	first := fd.msgs[0]
	fd.mu.Unlock()
	if !strings.Contains(first, "`2.2.0`") || !strings.Contains(first, "3 ligne(s)") || !strings.HasSuffix(first, "https://pv/#/session/s-h") {
		t.Errorf("message : %s", first)
	}

	// Transcription muette : 3 fins de tour sans consommation, la première
	// depuis plus de 30 min.
	for i := range 3 {
		at := now.Add(time.Duration(-40+i*10) * time.Minute).Format(time.RFC3339)
		postBatch(t, ts.URL, hookdata.Envelope{UID: fmt.Sprintf("stop-%d", i), Machine: "vm", SentAt: at,
			Event: []byte(`{"session_id":"s-muette","hook_event_name":"Stop","cwd":"/home/dev/p"}`)})
	}
	for i := range 3 {
		at := now.Add(time.Duration(-40+i*10) * time.Minute).Format(time.RFC3339)
		postBatch(t, ts.URL, hookdata.Envelope{UID: fmt.Sprintf("codex-stop-%d", i), Machine: "vm", SentAt: at,
			Event: []byte(`{"session_id":"codex-demo","hook_event_name":"Stop","cwd":"/home/dev/p"}`)})
	}
	waitUntil(t, func() bool { return fd.count() == 3 })
	postBatch(t, ts.URL, hookdata.Envelope{UID: "stop-3", Machine: "vm", SentAt: now.Format(time.RFC3339),
		Event: []byte(`{"session_id":"s-muette","hook_event_name":"Stop","cwd":"/home/dev/p"}`)})
	time.Sleep(100 * time.Millisecond)
	fd.mu.Lock()
	last, n := fd.msgs[len(fd.msgs)-1], len(fd.msgs)
	fd.mu.Unlock()
	if n != 3 || !strings.Contains(last, "3 fins de tour") {
		t.Fatalf("%d alertes, dernière : %s", n, last)
	}

	// Session normale : une consommation après chaque fin de tour, aucune alerte.
	for i := range 4 {
		at := now.Add(time.Duration(-40+i*10) * time.Minute)
		postBatch(t, ts.URL, hookdata.Envelope{UID: fmt.Sprintf("ok-%d", i), Machine: "vm", SentAt: at.Format(time.RFC3339),
			Event: []byte(`{"session_id":"s-ok","hook_event_name":"Stop","cwd":"/home/dev/p"}`)})
		u, _ := json.Marshal(usagedata.Usage{Event: usagedata.EventUsage, SessionID: "s-ok", MessageID: fmt.Sprintf("m%d", i),
			TS: at.Add(-time.Second).Format(time.RFC3339), Model: "claude-opus-5-5", Input: 1, Output: 1})
		postBatch(t, ts.URL, hookdata.Envelope{Machine: "vm", SentAt: at.Format(time.RFC3339), Event: u})
	}
	time.Sleep(100 * time.Millisecond)
	if fd.count() != 3 {
		t.Fatalf("alerte pour une session normale : %d", fd.count())
	}
}
