package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"
)

func TestCloseSpan(t *testing.T) {
	t0 := base
	cases := []struct {
		name          string
		state, reason string
		start, last   time.Time
		end           time.Time
		ok            bool
		secs          float64
	}{
		{"travail", "working", "", t0, t0.Add(4 * time.Minute), t0.Add(5 * time.Minute), true, 300},
		{"travail sans nouvelle", "working", "", t0, t0.Add(10 * time.Minute), t0.Add(3 * time.Hour), true, 600},
		{"travail d'un seul événement", "working", "", t0, time.Time{}, t0.Add(2 * time.Hour), false, 0},
		{"attente", "waiting", "permission", t0, t0, t0.Add(40 * time.Second), true, 40},
		{"attente trop longue", "waiting", "permission", t0, t0, t0.Add(13 * time.Hour), false, 0},
		{"pause", "limited", "", t0, t0, t0.Add(3 * time.Hour), true, 3 * 3600},
		{"inactif", "idle", "", t0, t0, t0.Add(time.Hour), false, 0},
		{"fermé", "closed", "", t0, t0, t0.Add(time.Hour), false, 0},
		{"inconnu", "unknown", "", t0, t0, t0.Add(time.Hour), false, 0},
		{"sans début", "working", "", time.Time{}, t0, t0.Add(time.Hour), false, 0},
		{"à l'envers", "working", "", t0, t0, t0.Add(-time.Minute), false, 0},
	}
	for _, c := range cases {
		sp, ok := closeSpan(c.state, c.reason, c.start, c.last, c.end)
		if ok != c.ok || (ok && math.Abs(sp.Seconds-c.secs) > 1e-6) {
			t.Errorf("%s : %v %v, attendu %v %v", c.name, ok, sp.Seconds, c.ok, c.secs)
		}
		if ok && c.state != "waiting" && sp.Reason != "" {
			t.Errorf("%s : motif %q", c.name, sp.Reason)
		}
	}
}

// ingestMap enregistre un événement décrit par une table.
func ingestMap(t *testing.T, s *Store, sid string, ts time.Time, ev map[string]any) {
	t.Helper()
	ev["session_id"] = sid
	ev["cwd"] = "/p"
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	typ, _ := ev["hook_event_name"].(string)
	tool, _ := ev["tool_name"].(string)
	if _, err := s.Ingest(context.Background(), NewEvent{SessionID: sid, Type: typ, TS: ts, ReceivedAt: ts,
		Machine: "vm", OSUser: "dev", Cwd: "/p", Tool: tool, Content: raw, Parsed: ev}); err != nil {
		t.Fatal(err)
	}
}

func ev(typ string, kv ...any) map[string]any {
	m := map[string]any{"hook_event_name": typ}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[0+i].(string)] = kv[i+1]
	}
	return m
}

// sampleSession joue une session : un prompt, deux outils dont un échec,
// une autorisation attendue 30 s, une fin de tour, une limite.
func sampleSession(t *testing.T, s *Store, sid string, t0 time.Time) {
	at := func(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }
	ingestMap(t, s, sid, at(0), ev("SessionStart", "source", "startup"))
	ingestMap(t, s, sid, at(10), ev("UserPromptSubmit", "prompt", "bonjour"))
	ingestMap(t, s, sid, at(20), ev("PreToolUse", "tool_name", "Bash"))
	ingestMap(t, s, sid, at(30), ev("PostToolUse", "tool_name", "Bash"))
	ingestMap(t, s, sid, at(40), ev("PermissionRequest", "tool_name", "Write"))
	ingestMap(t, s, sid, at(70), ev("PostToolUseFailure", "tool_name", "Write", "is_interrupt", false))
	ingestMap(t, s, sid, at(100), ev("Stop"))
	ingestMap(t, s, sid, at(200), ev("UserPromptSubmit", "prompt", "encore"))
	ingestMap(t, s, sid, at(260), ev("StopFailure", "error", "rate_limit", "last_assistant_message", "limit"))
	ingestMap(t, s, sid, at(1260), ev("UserPromptSubmit", "prompt", "reprise"))
}

type spanRow struct {
	State, Reason, Start string
	Seconds              float64
}

func readSpans(t *testing.T, s *Store) []spanRow {
	t.Helper()
	rows, err := s.db.Query("SELECT state, reason, start, seconds FROM state_spans ORDER BY session_id, start, id")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []spanRow
	for rows.Next() {
		var r spanRow
		if err := rows.Scan(&r.State, &r.Reason, &r.Start, &r.Seconds); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func readCounts(t *testing.T, s *Store) map[string]int64 {
	t.Helper()
	rows, err := s.db.Query("SELECT day, kind, key, n FROM daily_counts")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int64{}
	for rows.Next() {
		var day, kind, key string
		var n int64
		if err := rows.Scan(&day, &kind, &key, &n); err != nil {
			t.Fatal(err)
		}
		out[day+" "+kind+" "+key] += n
	}
	return out
}

func TestStateSpansAndCounts(t *testing.T) {
	s, _ := openTest(t)
	sampleSession(t, s, "s1", base)
	spans := readSpans(t, s)
	want := []spanRow{
		{"working", "", fmtTime(base.Add(10 * time.Second)), 30},
		{"waiting", "permission", fmtTime(base.Add(40 * time.Second)), 30},
		{"working", "", fmtTime(base.Add(70 * time.Second)), 30},
		{"working", "", fmtTime(base.Add(200 * time.Second)), 60},
		{"limited", "", fmtTime(base.Add(260 * time.Second)), 1000},
	}
	if fmt.Sprint(spans) != fmt.Sprint(want) {
		t.Fatalf("états :\n%v\nattendu :\n%v", spans, want)
	}
	counts := readCounts(t, s)
	day := "2026-12-11"
	for k, n := range map[string]int64{
		day + " prompt ": 3, day + " tool Bash": 1, day + " tool Write": 1,
		day + " tool_fail Write": 1, day + " permission Write": 1, day + " limit ": 1,
	} {
		if counts[k] != n {
			t.Errorf("%q = %d, attendu %d (%v)", k, counts[k], n, counts)
		}
	}

	// La reprise des événements donne exactement les mêmes lignes.
	ctx := context.Background()
	if _, err := s.db.Exec("DELETE FROM state_spans; DELETE FROM daily_counts; UPDATE sessions SET span_start = ''"); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := backfillStats(ctx, tx, s.loc); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := readSpans(t, s); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("reprise, états :\n%v\nattendu :\n%v", got, want)
	}
	if got := readCounts(t, s); fmt.Sprint(got) != fmt.Sprint(counts) {
		t.Errorf("reprise, compteurs : %v, attendu %v", got, counts)
	}
	var start string
	if err := s.db.QueryRow("SELECT span_start FROM sessions WHERE id = 's1'").Scan(&start); err != nil || start != fmtTime(base.Add(1260*time.Second)) {
		t.Errorf("span_start = %q, %v", start, err)
	}
	// Le travail en cours continue de compter après la reprise.
	ingestMap(t, s, "s1", base.Add(1300*time.Second), ev("Stop"))
	if got := readSpans(t, s); len(got) != 6 || got[5].Seconds != 40 {
		t.Errorf("après la reprise : %v", got)
	}
}

func TestDailyCountsUseServerTimeZone(t *testing.T) {
	s, _ := openTest(t)
	// 23:30 UTC le 11/12 = 00:30 le 12/12 à Paris.
	ingestMap(t, s, "tz", time.Date(2026, 12, 11, 23, 30, 0, 0, time.UTC), ev("UserPromptSubmit"))
	if c := readCounts(t, s); c["2026-12-12 prompt "] != 1 {
		t.Errorf("compteurs : %v", c)
	}
}

func addUsage(t *testing.T, s *Store, sid string, ts time.Time, model string, cost any, side int) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO usage (session_id, ts, message_id, model, sidechain, cost_usd,
		input_tokens, output_tokens, cache_read_tokens, cache_write_tokens) VALUES (?, ?, ?, ?, ?, ?, 10, 20, 70, 20)`,
		sid, fmtTime(ts), fmt.Sprint(sid, ts.UnixNano()), model, side, cost); err != nil {
		t.Fatal(err)
	}
}

func TestStats(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	for _, p := range []struct {
		id   int64
		name string
	}{{1, "alpha"}, {2, "beta"}, {3, "gamma"}} {
		if _, err := s.db.Exec("INSERT INTO projects (id, key, name, registered) VALUES (?, ?, ?, 1)", p.id, p.name, p.name); err != nil {
			t.Fatal(err)
		}
	}
	sampleSession(t, s, "a1", base)                     // 11/12
	sampleSession(t, s, "b1", base.Add(48*time.Hour))   // 13/12
	sampleSession(t, s, "old", base.Add(-96*time.Hour)) // 07/12, période précédente
	ingestMap(t, s, "x1", base.Add(time.Hour), ev("UserPromptSubmit"))
	if _, err := s.db.Exec(`UPDATE sessions SET project_id = CASE id WHEN 'a1' THEN 1 WHEN 'b1' THEN 2 WHEN 'old' THEN 1 END,
		machine = CASE id WHEN 'b1' THEN 'mac' ELSE 'vm' END, claude_code_version = '2.1.345'`); err != nil {
		t.Fatal(err)
	}
	addUsage(t, s, "a1", base.Add(15*time.Second), "claude-opus-5-5", 1.5, 0)
	addUsage(t, s, "a1", base.Add(25*time.Second), "claude-haiku-5-5", 0.5, 1)
	addUsage(t, s, "b1", base.Add(48*time.Hour+15*time.Second), "claude-opus-5-5", 2.0, 0)
	addUsage(t, s, "b1", base.Add(48*time.Hour+16*time.Second), "synthetic", nil, 0)
	addUsage(t, s, "old", base.Add(-96*time.Hour), "claude-opus-5-5", 4.0, 0)
	if _, err := s.db.Exec(`UPDATE sessions SET cost_usd = (SELECT COALESCE(SUM(cost_usd), 0) FROM usage WHERE session_id = sessions.id)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO commits (project_id, hash, ts) VALUES (1, 'c1', ?), (2, 'c2', ?), (2, 'c3', ?)`,
		fmtTime(base), fmtTime(base.Add(time.Hour)), fmtTime(base.Add(-200*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO compactions (session_id, uuid, ts) VALUES ('a1', 'u', ?)`, fmtTime(base)); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	st, err := s.Stats(ctx, StatsFilter{From: "2026-12-10", To: "2026-12-14"}, now)
	if err != nil {
		t.Fatal(err)
	}
	tt := st.Totals
	if math.Abs(tt.CostUSD-4.0) > 1e-9 || tt.CostUnknown != 1 || tt.Messages != 4 || tt.Sessions != 2 {
		t.Errorf("totaux : %+v", tt)
	}
	if tt.Prompts != 7 || tt.WorkingSeconds != 2*120 || tt.WaitingSeconds != 60 || tt.Waits != 2 || tt.ResponseMedian != 30 {
		t.Errorf("prompts, travail, attentes : %+v", tt)
	}
	if math.Abs(tt.CacheRate-70.0/100.0) > 1e-9 {
		t.Errorf("cache : %v", tt.CacheRate)
	}
	if st.Previous == nil || st.Previous.CostUSD != 4.0 || st.Previous.Sessions != 1 {
		t.Errorf("période précédente : %+v", st.Previous)
	}
	if st.Bucket != "day" || len(st.Buckets) != 5 || st.Buckets[0] != "2026-12-10" || st.From != "2026-12-10" || st.To != "2026-12-14" {
		t.Errorf("découpage : %s %v", st.Bucket, st.Buckets)
	}
	// Projets : couleurs stables (les trois projets coûteux, par identifiant).
	byName := map[string]ProjectStats{}
	for _, p := range st.Projects {
		byName[p.Name] = p
	}
	a, b := byName["alpha"], byName["beta"]
	if a.Slot != 1 || b.Slot != 2 || a.CostUSD != 2.0 || b.CostUSD != 2.0 || a.Commits != 1 || b.Commits != 1 {
		t.Errorf("projets : %+v", st.Projects)
	}
	if a.CostByBucket[1] != 2.0 || b.CostByBucket[3] != 2.0 || a.Prompts != 3 || a.WorkingSeconds != 120 {
		t.Errorf("projet alpha : %+v, beta : %+v", a, b)
	}
	if h, ok := byName["Hors projet"]; !ok || h.Prompts != 1 {
		t.Errorf("hors projet : %+v", st.Projects)
	}
	var sumProjects float64
	for _, p := range st.Projects {
		sumProjects += p.CostUSD
	}
	if math.Abs(sumProjects-tt.CostUSD) > 1e-9 {
		t.Errorf("somme des projets %v ≠ total %v", sumProjects, tt.CostUSD)
	}
	if st.SubagentCost != 0.5 || len(st.Models) != 3 || st.Models[0].Model != "claude-opus-5-5" {
		t.Errorf("modèles : %+v, sous-agents %v", st.Models, st.SubagentCost)
	}
	if len(st.Tools) != 2 || st.Tools[0].Tool != "Bash" || st.Tools[1].Failures != 2 {
		t.Errorf("outils : %+v", st.Tools)
	}
	hl := st.Highlights
	if hl.Compactions != 1 || hl.Limits != 2 || hl.Permissions != 2 || len(hl.Versions) != 1 || hl.Versions[0].Count != 3 {
		t.Errorf("faits marquants : %+v", hl)
	}
	// Vendredi 11/12, 10 h UTC = 11 h à Paris.
	if st.Heatmap[4][11] != 2 {
		t.Errorf("carte de chaleur : %v", st.Heatmap[4])
	}
	if fmt.Sprint(st.Machines) != "[mac vm]" || st.CountsSince != "2026-12-07" {
		t.Errorf("machines %v, depuis %q", st.Machines, st.CountsSince)
	}

	// Filtres : projet, machine, hors projet.
	st, err = s.Stats(ctx, StatsFilter{From: "2026-12-10", To: "2026-12-14", ProjectID: 2}, now)
	if err != nil || st.Totals.CostUSD != 2.0 || st.Totals.Sessions != 1 || len(st.Projects) != 1 {
		t.Errorf("filtre projet : %+v, %v", st.Totals, err)
	}
	st, err = s.Stats(ctx, StatsFilter{From: "2026-12-10", To: "2026-12-14", Machine: "vm"}, now)
	if err != nil || st.Totals.CostUSD != 2.0 || st.Totals.Prompts != 4 {
		t.Errorf("filtre machine : %+v, %v", st.Totals, err)
	}
	st, err = s.Stats(ctx, StatsFilter{From: "2026-12-10", To: "2026-12-14", ProjectID: -1}, now)
	if err != nil || st.Totals.Prompts != 1 || st.Totals.CostUSD != 0 {
		t.Errorf("hors projet : %+v, %v", st.Totals, err)
	}

	// Tout : depuis la première donnée, sans période précédente.
	st, err = s.Stats(ctx, StatsFilter{}, now)
	if err != nil || st.From != "2026-12-07" || st.To != "2026-12-14" || st.Previous != nil || st.Totals.CostUSD != 8.0 {
		t.Errorf("tout : %s → %s, %+v, %v", st.From, st.To, st.Totals, err)
	}
	// Au-delà de 92 jours : par semaine, du lundi.
	st, err = s.Stats(ctx, StatsFilter{From: "2026-06-01", To: "2026-12-14"}, now)
	if err != nil || st.Bucket != "week" || st.Buckets[0] != "2026-06-01" || st.Buckets[len(st.Buckets)-1] != "2026-12-14" {
		t.Errorf("semaines : %s %v, %v", st.Bucket, st.Buckets, err)
	}
	for _, f := range []StatsFilter{{From: "2026-12-14", To: "2026-12-10"}, {From: "12/10/2026"}, {To: "x"}} {
		if _, err := s.Stats(ctx, f, now); !errors.Is(err, ErrBadDate) {
			t.Errorf("%+v : %v", f, err)
		}
	}
}
