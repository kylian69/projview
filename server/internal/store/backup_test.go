package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestBackup(t *testing.T) {
	s, path := openTest(t)
	ctx := context.Background()
	ingestMap(t, s, "b1", time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC), ev("UserPromptSubmit", "prompt", "bonjour"))
	dst := filepath.Join(t.TempDir(), "copie.db")
	if err := Backup(ctx, path, dst); err != nil {
		t.Fatal(err)
	}
	if err := Backup(ctx, path, dst); err == nil {
		t.Error("destination existante écrasée")
	}
	c, err := Open(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.GetSession(ctx, "b1"); err != nil {
		t.Errorf("session absente de la copie : %v", err)
	}
	if err := Backup(ctx, filepath.Join(t.TempDir(), "absente.db"), filepath.Join(t.TempDir(), "x.db")); err == nil {
		t.Error("base absente acceptée")
	}
}
