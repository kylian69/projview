package store

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// Un envoi ne doit jamais recopier le journal WAL dans la base : sur un disque
// saturé, cette recopie bloquait tous les envois plus de 2 s (22/12/2026).
func TestEnvoisSansRecopieDuJournal(t *testing.T) {
	s, path := openTest(t)
	ctx := context.Background()
	if _, _, err := s.Checkpoint(ctx); err != nil {
		t.Fatal(err)
	}
	before := fileSize(t, path)
	content := json.RawMessage(`{"a":"` + strings.Repeat("x", 40_000) + `"}`)
	now := time.Now()
	for i := range 200 {
		if _, err := s.InsertEvent(ctx, NewEvent{UID: "u" + strconv.Itoa(i), SessionID: "s", Type: "PostToolUse",
			TS: now, ReceivedAt: now, Machine: "vm27", Content: content}); err != nil {
			t.Fatal(err)
		}
	}
	if after := fileSize(t, path); after != before {
		t.Fatalf("base passée de %d à %d octets : un envoi a recopié le journal", before, after)
	}
	// Bien au-delà du seuil par défaut de SQLite (1 000 blocs, 4 Mo).
	if n := fileSize(t, path+"-wal"); n < 8_000_000 {
		t.Fatalf("journal de %d octets : l'essai n'écrit pas assez", n)
	}
	pages, copied, err := s.Checkpoint(ctx)
	if err != nil || pages < 2000 || copied != pages {
		t.Fatalf("Checkpoint = %d blocs, %d recopiés, %v", pages, copied, err)
	}
	if after := fileSize(t, path); after < before+8_000_000 {
		t.Errorf("base de %d octets après la recopie, %d avant", after, before)
	}
}

// Checkpoint n'attend pas la connexion des envois, et ne les bloque pas.
func TestCheckpointPendantUnEnvoi(t *testing.T) {
	s, _ := openTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "INSERT INTO digests (day, sent_at) VALUES ('2026-12-22', '')"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Checkpoint(ctx); err != nil {
		t.Fatalf("Checkpoint pendant une écriture : %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("écriture après Checkpoint : %v", err)
	}
}
