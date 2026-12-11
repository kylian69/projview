package store

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/usagedata"
)

func usageRec(id, ts string, ctxTokens, out int64, side bool) *usagedata.Usage {
	return &usagedata.Usage{Event: usagedata.EventUsage, SessionID: "s1", Cwd: "/home/dev/p", MessageID: id, TS: ts,
		Model: "claude-opus-5-5", Version: "2.1.345", Sidechain: side, Input: 2, CacheRead: ctxTokens - 2,
		Output: out, ToolCalls: 1}
}

func TestIngestUsageTotals(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	ins := func(u *usagedata.Usage, cost float64, known bool) Session {
		t.Helper()
		sess, err := s.IngestUsage(ctx, NewUsage{Machine: "vm", Usage: u, Cost: cost, CostKnown: known})
		if err != nil {
			t.Fatal(err)
		}
		return sess
	}
	ins(usageRec("m1", "2026-12-11T10:00:00.000Z", 1000, 10, false), 0.01, true)
	ins(usageRec("m2", "2026-12-11T10:01:00.000Z", 2000, 20, false), 0.02, true)
	// Sous-agent plus récent : ne change pas le contexte de la session principale.
	ins(usageRec("a1", "2026-12-11T10:02:00.000Z", 50000, 5, true), 0.005, true)
	// Message plus ancien arrivé en retard : compté, contexte inchangé.
	ins(usageRec("m0", "2026-12-11T09:59:00.000Z", 500, 1, false), 0, false)
	// Relecture du même message avec plus d'appels d'outils : pas de double compte.
	again := usageRec("m2", "2026-12-11T10:01:00.000Z", 2000, 20, false)
	again.ToolCalls = 3
	sess := ins(again, 0.02, true)

	if sess.Messages != 4 || sess.TokensOut != 36 || sess.ToolCalls != 6 {
		t.Errorf("totaux : messages=%d sortie=%d outils=%d", sess.Messages, sess.TokensOut, sess.ToolCalls)
	}
	if sess.ContextTokens != 2000 || sess.ContextAt != "2026-12-11T10:01:00.000Z" {
		t.Errorf("contexte = %d à %s", sess.ContextTokens, sess.ContextAt)
	}
	if d := sess.CostUSD - 0.035; d > 1e-9 || d < -1e-9 || sess.CostUnknown != 1 {
		t.Errorf("coût = %v, inconnus = %d", sess.CostUSD, sess.CostUnknown)
	}
	if sess.ClaudeCodeVersion != "2.1.345" || sess.Model != "claude-opus-5-5" || sess.Machine != "vm" {
		t.Errorf("session : %+v", sess)
	}

	// Compaction : le contexte tombe à post_tokens.
	sess, err := s.IngestUsage(ctx, NewUsage{Compact: &usagedata.Compact{Event: usagedata.EventCompact,
		SessionID: "s1", UUID: "c1", TS: "2026-12-11T10:03:00Z", Trigger: "manual", Pre: 2000, Post: 300}})
	if err != nil {
		t.Fatal(err)
	}
	if sess.ContextTokens != 300 {
		t.Errorf("après compaction : %d", sess.ContextTokens)
	}
	_, _ = s.IngestUsage(ctx, NewUsage{Compact: &usagedata.Compact{Event: usagedata.EventCompact,
		SessionID: "s1", UUID: "c1", TS: "2026-12-11T10:03:00Z", Pre: 2000, Post: 300}})

	series, err := s.SessionUsage(ctx, "s1", 5000)
	if err != nil {
		t.Fatal(err)
	}
	if series.Total != 4 || len(series.Points) != 4 || len(series.Compactions) != 1 || series.Sampled {
		t.Fatalf("série : %+v", series)
	}
	last := series.Points[len(series.Points)-1]
	if last.CumOutput != 36 || series.Points[0].TS != "2026-12-11T09:59:00.000Z" {
		t.Errorf("cumuls : %+v", series.Points)
	}
	if _, err := s.SessionUsage(ctx, "absente", 10); err == nil {
		t.Error("session absente")
	}
}

func TestIngestStatus(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	cost, pct := 0.0096, 9.0
	now := time.Date(2026, 12, 11, 19, 36, 0, 0, time.UTC)
	st := &usagedata.Status{Event: usagedata.EventStatus, SessionID: "s2", TS: "2026-12-11T19:36:00Z",
		CostUSD: &cost, UsedPct: &pct, ContextTokens: 34520, ContextWindow: 1_000_000, Version: "2.1.345",
		FiveHour: &usagedata.RateLimit{UsedPercentage: 14, ResetsAt: 1797021600}}
	sess, err := s.IngestUsage(ctx, NewUsage{Status: st, ReceivedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	var v StatusView
	if err := json.Unmarshal(sess.Status, &v); err != nil || v.CostUSD == nil || *v.CostUSD != cost || v.FiveHour == nil {
		t.Fatalf("instantané : %s %v", sess.Status, err)
	}
	if sess.ContextWindow != 1_000_000 || sess.ClaudeCodeVersion != "2.1.345" {
		t.Errorf("session : %+v", sess)
	}
	// Un instantané plus ancien ne remplace pas le plus récent.
	old := 0.001
	st.CostUSD = &old
	sess, _ = s.IngestUsage(ctx, NewUsage{Status: st, ReceivedAt: now.Add(-time.Minute)})
	_ = json.Unmarshal(sess.Status, &v)
	if *v.CostUSD != cost {
		t.Error("instantané ancien appliqué")
	}
	got, err := s.GetSession(ctx, "s2")
	if err != nil || string(got.Status) != string(sess.Status) {
		t.Errorf("relu : %v", err)
	}
}

func TestDownsampleAndPurge(t *testing.T) {
	pts := make([]UsagePoint, 100)
	for i := range pts {
		pts[i].CumOutput = int64(i)
	}
	d := downsample(pts, 10)
	if len(d) != 10 || d[0].CumOutput != 0 || d[9].CumOutput != 99 {
		t.Errorf("downsample : %d points, %v…%v", len(d), d[0], d[len(d)-1])
	}
	s, _ := openTest(t)
	ctx := context.Background()
	old := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for i, at := range []time.Time{old, old.Add(60 * 24 * time.Hour)} {
		if _, err := s.Ingest(ctx, NewEvent{UID: string(rune('a' + i)), SessionID: "s3", Type: "Stop", TS: at, ReceivedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.PurgeEvents(ctx, old.Add(30*24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("purge : %d %v", n, err)
	}
	if _, err := s.GetSession(ctx, "s3"); err != nil {
		t.Error("la session doit rester")
	}
}
