package store

import (
	"context"
	"testing"
	"time"
)

// Une base au schéma 18 : les sessions des worktrees Remote Control reçoivent
// leur identifiant, les autres restent sans lien.
func TestMigrationRemoteID(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t)
	const wt = "/home/dev/p/.claude/worktrees/"
	cases := []struct{ id, cwd, want string }{
		{"a", wt + "bridge-cse_01ExempleAbCdEfGh", "session_01ExempleAbCdEfGh"},
		{"b", wt + "bridge-cse_01ExempleAbCdEfGh/web/src", "session_01ExempleAbCdEfGh"},
		{"c", wt + "bridge-cse_01Exemple-AbCdEfGh", ""},
		{"d", wt + "bridge-cse_", ""},
		{"e", wt + "mon-essai", ""},
		{"f", "/home/dev/p", ""},
		{"codex-019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f23", wt + "bridge-cse_01ExempleAbCdEfGh", ""},
	}
	for _, c := range cases {
		if _, err := s.InsertEvent(ctx, NewEvent{SessionID: c.id, Type: "SessionStart", TS: time.Now(), ReceivedAt: time.Now(), Cwd: c.cwd}); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"ALTER TABLE sessions DROP COLUMN remote_id", "DROP TABLE app_expiry", "DELETE FROM schema_migrations WHERE version >= 19"} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	for _, c := range cases {
		sess, err := s.GetSession(ctx, c.id)
		if err != nil || sess.RemoteID != c.want {
			t.Errorf("%s : %q, %v ; attendu %q", c.cwd, sess.RemoteID, err, c.want)
		}
	}
}
