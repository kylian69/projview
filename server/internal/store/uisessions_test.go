package store

import (
	"context"
	"testing"
	"time"
)

func TestUISessions(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	if err := s.CreateUISession(ctx, "a", now); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateUISession(ctx, "b", now); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.UISessionValid(ctx, "a", now.Add(48*time.Hour)); !ok || err != nil {
		t.Fatalf("a : %v %v", ok, err)
	}
	if ok, _ := s.UISessionValid(ctx, "inconnue", now); ok {
		t.Fatal("connexion inconnue acceptée")
	}
	// b n'a pas été vue depuis plus d'un jour : purgée ; a vient d'être vue.
	if n, err := s.PurgeUISessions(ctx, now.Add(24*time.Hour)); n != 1 || err != nil {
		t.Fatalf("purge : %d %v", n, err)
	}
	if err := s.DeleteUISession(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.UISessionValid(ctx, "a", now); ok {
		t.Fatal("connexion révoquée acceptée")
	}
}
