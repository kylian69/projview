package store

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

// Une base au schéma 19 contient des secrets que l'ancien masquage laissait
// passer. Après la migration 20, ils ne sont plus ni dans les tables, ni dans
// l'index de recherche, ni dans les octets du fichier.
func TestMigrationRedact20(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t)
	const secret = "Zq9hunterXyz"
	const cmd = "sshpass -p " + secret + " ssh root@10.0.0.1"
	const ts = "2026-12-20T10:00:00.000Z"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s : %v", q, err)
		}
	}
	doc := `{"text":"` + cmd + `","n":12345678901234567890}`
	exec(`INSERT INTO projects (id, key, name, description) VALUES (1, 'k', 'p', ?)`, cmd)
	exec(`INSERT INTO sessions (id, project_id, started_at, last_event_at, waiting_detail, error_detail, status_json, last_prompt)
		VALUES ('s1', 1, ?, ?, ?, ?, ?, ?)`, ts, ts, cmd, cmd, doc, "le mot de passe est "+secret)
	exec(`INSERT INTO events (session_id, type, ts, received_at, summary, content) VALUES ('s1', 'PreToolUse', ?, ?, ?, ?)`, ts, ts, cmd, doc)
	exec(`INSERT INTO events (session_id, type, ts, received_at, summary, content) VALUES ('s1', 'Stop', ?, ?, 'intact', '{ "a" : 1 }')`, ts, ts)
	exec(`INSERT INTO alerts (session_id, type, sent_at, detail) VALUES ('s1', 'x', ?, ?)`, ts, cmd)
	exec(`INSERT INTO snapshots (project_id, taken_at, detail) VALUES (1, ?, ?)`, ts, doc)
	exec(`INSERT INTO analyses (project_id, created_at, phase, summary, result) VALUES (1, ?, ?, ?, ?)`, ts, cmd, cmd, doc)
	exec(`INSERT INTO history_items (session_id, ts, kind, text, n) VALUES ('s1', ?, 'command', ?, 2)`, ts, cmd)
	// Deux longs textes identiques une fois masqués : la fusion en supprime un et
	// libère ses pages, que secure_delete doit effacer.
	long := strings.Repeat("ligne sans secret\n", 1500)
	for _, v := range []string{"A" + secret, "B" + secret} {
		exec(`INSERT INTO history_items (session_id, ts, kind, text) VALUES ('s1', ?, 'prompt', ?)`,
			ts, strings.Repeat(long+"sshpass -p "+v+" ssh x\n", 3))
	}
	exec(`DROP TABLE app_expiry`)
	exec(`DELETE FROM schema_migrations WHERE version >= 20`)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	needle := bytes.ToLower([]byte(secret))
	raw := func() []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.ToLower(b)
	}
	if !bytes.Contains(raw(), needle) {
		t.Fatal("le secret devrait être dans le fichier avant la migration")
	}

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := s.SchemaVersion(ctx); err != nil || v != 21 {
		t.Fatalf("version = %d, %v", v, err)
	}
	for _, c := range redactColumns {
		var n int
		q := "SELECT COUNT(*) FROM " + c.table + " WHERE instr(" + c.column + ", ?) > 0"
		if err := s.db.QueryRowContext(ctx, q, secret).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s.%s : %d lignes avec le secret (%v)", c.table, c.column, n, err)
		}
	}
	var got string
	if err := s.db.QueryRowContext(ctx, "SELECT content FROM events WHERE type = 'PreToolUse'").Scan(&got); err != nil ||
		got != `{"n":12345678901234567890,"text":"sshpass -p [MASQUÉ] ssh root@10.0.0.1"}` {
		t.Errorf("contenu : %s, %v", got, err)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT content FROM events WHERE type = 'Stop'").Scan(&got); err != nil || got != `{ "a" : 1 }` {
		t.Errorf("une ligne sans secret a été réécrite : %s, %v", got, err)
	}
	if pg, err := s.History(ctx, HistoryFilter{Query: secret}); err != nil || len(pg.Sessions) != 0 {
		t.Errorf("le secret se retrouve par la recherche : %+v, %v", pg, err)
	}
	if pg, err := s.History(ctx, HistoryFilter{Query: "sshpass"}); err != nil || len(pg.Sessions) != 1 {
		t.Errorf("la commande masquée ne se retrouve plus : %+v, %v", pg, err)
	}
	for _, q := range []string{"PRAGMA integrity_check", "PRAGMA quick_check"} {
		if err := s.db.QueryRowContext(ctx, q).Scan(&got); err != nil || got != "ok" {
			t.Errorf("%s : %s, %v", q, got, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw(), needle) {
		t.Error("le secret est encore dans les octets du fichier")
	}
}
