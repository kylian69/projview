package store

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open : %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func TestMigrationsAppliquees(t *testing.T) {
	s, path := openTest(t)
	ctx := context.Background()
	v, err := s.SchemaVersion(ctx)
	if err != nil || v != 21 {
		t.Fatalf("version = %d, %v ; attendu 21", v, err)
	}
	for _, table := range []string{"projects", "project_roots", "snapshots", "sessions", "events", "tasks", "usage", "analyses", "alerts", "compactions", "commits", "permission_requests", "transcript_health", "state_spans", "daily_counts", "history_items", "history_fts", "push_subscriptions", "push_deliveries", "digests", "app_expiry"} {
		var n int
		if err := s.db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&n); err != nil || n != 1 {
			t.Errorf("table %s absente", table)
		}
	}
	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v", mode, err)
	}
	var temp int
	if err := s.db.QueryRowContext(ctx, "PRAGMA temp_store").Scan(&temp); err != nil || temp != 2 {
		t.Errorf("temp_store = %d, %v ; attendu 2 (mémoire)", temp, err)
	}
	var fk int
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d, %v", fk, err)
	}

	// Réouverture : rien n'est réappliqué.
	_ = s.Close()
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("réouverture : %v", err)
	}
	defer func() { _ = s2.Close() }()
	var n int
	if err := s2.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil || n != 21 {
		t.Errorf("schema_migrations = %d lignes, %v", n, err)
	}
}

func TestInsertEtLecture(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Now()
	for i, typ := range []string{"SessionStart", "PreToolUse", "Stop"} {
		id, err := s.InsertEvent(ctx, NewEvent{
			SessionID: "sess-1", Type: typ, TS: now.Add(time.Duration(i) * time.Second),
			ReceivedAt: now, Machine: "vm27", Content: json.RawMessage(`{"a":1}`),
		})
		if err != nil || id != int64(i+1) {
			t.Fatalf("InsertEvent %s : id=%d, %v", typ, id, err)
		}
	}
	evs, err := s.RecentEvents(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[0].Type != "Stop" || evs[1].Type != "PreToolUse" {
		t.Fatalf("ordre ou nombre inattendu : %+v", evs)
	}
	var sessions int
	var last string
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*), MAX(last_event_at) FROM sessions").Scan(&sessions, &last); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 || last != now.Add(2*time.Second).UTC().Format(TimeFormat) {
		t.Errorf("sessions=%d last=%s", sessions, last)
	}
}
