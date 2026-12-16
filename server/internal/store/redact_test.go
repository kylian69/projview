package store

import (
	"context"
	"strings"
	"testing"
)

// TestBackfillRedact sème des secrets non masqués dans chaque table (comme
// avant la revue du 16/12/2026), puis vérifie la reprise de la migration 12.
func TestBackfillRedact(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	const secret = "hunter2xyz"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s : %v", q, err)
		}
	}
	ts := "2026-12-16T10:00:00.000Z"
	exec(`INSERT INTO projects (id, key, name) VALUES (1, 'k', 'p')`)
	exec(`INSERT INTO sessions (id, project_id, started_at, last_event_at, title, current_task, last_summary, last_prompt)
		VALUES ('s1', 1, ?, ?, 'DB_PASS=`+secret+`', 'DB_PASS=`+secret+`', 'mysql -p`+secret+`', 'DB_PASS=`+secret+`')`, ts, ts)
	exec(`INSERT INTO events (session_id, type, ts, received_at, summary, content)
		VALUES ('s1', 'PreToolUse', ?, ?, 'cmd --password `+secret+`',
		'{"tool_input":{"command":"cmd --password `+secret+`"},"n":12345678901234567890}')`, ts, ts)
	exec(`INSERT INTO tasks (session_id, title, active_form, updated_at) VALUES ('s1', 'DB_PASS=`+secret+`', 'DB_PASS=`+secret+`', ?)`, ts)
	exec(`INSERT INTO permission_requests (id, session_id, project_id, machine, cwd, tool, summary, tool_input, created_at, expires_at)
		VALUES ('p1', 's1', 1, 'm', '/', 'Bash', 'curl -u a:`+secret+`', '{"command":"curl -u a:`+secret+` x"}', ?, ?)`, ts, ts)
	exec(`INSERT INTO commits (project_id, hash, ts, subject) VALUES (1, 'abc', ?, 'DB_PASS=`+secret+`')`, ts)
	exec(`INSERT INTO snapshots (project_id, taken_at, todos) VALUES (1, ?, '["DB_PASS=`+secret+`"]')`, ts)
	// Deux commandes qui deviennent identiques une fois masquées : fusion.
	exec(`INSERT INTO history_items (session_id, ts, kind, text, n) VALUES
		('s1', '2026-12-16T10:00:00.000Z', 'command', 'mysql -pAAAA1111', 2),
		('s1', '2026-12-16T11:00:00.000Z', 'command', 'mysql -pBBBB2222', 3),
		('s1', '2026-12-16T09:00:00.000Z', 'prompt', 'garde DB_PASS=` + secret + `', 1)`)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := backfillRedact(ctx, tx, s.loc); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	for _, c := range redactColumns {
		var n int
		q := "SELECT COUNT(*) FROM " + c.table + " WHERE " + c.column + " LIKE '%" + secret + "%'"
		if err := s.db.QueryRowContext(ctx, q).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s.%s : %d lignes avec le secret (%v)", c.table, c.column, n, err)
		}
	}
	var content string
	if err := s.db.QueryRowContext(ctx, "SELECT content FROM events").Scan(&content); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "12345678901234567890") || !strings.Contains(content, "[MASQUÉ]") {
		t.Errorf("contenu : %s", content)
	}
	want := `s1 command "mysql -p[MASQUÉ]" 5
s1 prompt "garde DB_PASS=[MASQUÉ]" 1
`
	if got := historyRows(t, s); got != want {
		t.Errorf("historique :\n%s\nattendu :\n%s", got, want)
	}
	var last string
	if err := s.db.QueryRowContext(ctx, "SELECT ts FROM history_items WHERE kind = 'command'").Scan(&last); err != nil || last != "2026-12-16T11:00:00.000Z" {
		t.Errorf("date de la ligne fusionnée : %q, %v", last, err)
	}
	pg, err := s.History(ctx, HistoryFilter{Query: secret})
	if err != nil || len(pg.Sessions) != 0 {
		t.Errorf("recherche du secret : %+v, %v", pg, err)
	}
	// Une deuxième reprise ne change plus rien.
	tx, _ = s.db.BeginTx(ctx, nil)
	if err := backfillRedact(ctx, tx, s.loc); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()
	if got := historyRows(t, s); got != want {
		t.Errorf("deuxième reprise :\n%s", got)
	}
}

func TestFixSynthetic(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	ts := "2026-12-16T10:00:00.000Z"
	for _, q := range []string{
		`INSERT INTO sessions (id, started_at, last_event_at, model) VALUES ('s1', '` + ts + `', '` + ts + `', 'synthetic')`,
		`INSERT INTO usage (session_id, message_id, ts, model, sidechain, cost_usd) VALUES
			('s1', 'm1', '2026-12-16T10:00:00.000Z', 'claude-opus-5-5', 0, 1.5),
			('s1', 'm2', '2026-12-16T10:01:00.000Z', 'synthetic', 0, NULL),
			('s1', 'm3', '2026-12-16T10:02:00.000Z', 'mystere', 0, NULL)`,
		`UPDATE sessions SET cost_unknown = 2`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s : %v", q, err)
		}
	}
	tx, _ := s.db.BeginTx(ctx, nil)
	if err := fixSynthetic(ctx, tx); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()
	var model string
	var unknown int
	if err := s.db.QueryRowContext(ctx, "SELECT model, cost_unknown FROM sessions").Scan(&model, &unknown); err != nil {
		t.Fatal(err)
	}
	if model != "mystere" || unknown != 1 {
		t.Errorf("session : modèle %q, sans tarif %d", model, unknown)
	}
}
