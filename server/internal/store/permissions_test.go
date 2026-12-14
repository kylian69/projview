package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPermissionExpiry(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	pid, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: now,
		Snap: snap("github.com/moi/p", "/home/u/p", "eeeeeee5", 0, "2026-12-14T10:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRemotePermissions(ctx, pid, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRemotePermissions(ctx, 999, true, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("projet inconnu : %v", err)
	}
	// Dossier sous la racine, session encore inconnue du serveur.
	p, _, err := s.CreatePermission(ctx, NewPermission{SessionID: "s", Machine: "vm", Cwd: "/home/u/p/x",
		Tool: "Bash", Summary: "ls", ToolInput: `{"command":"ls"}`, Now: now, Wait: time.Minute})
	if err != nil || p.Status != PermPending || p.ProjectID != pid {
		t.Fatalf("création : %+v %v", p, err)
	}
	// Autre machine : pas de projet, fonction considérée comme coupée.
	if q, _, _ := s.CreatePermission(ctx, NewPermission{SessionID: "t", Machine: "mac", Cwd: "/home/u/p",
		Now: now, Wait: time.Minute}); q.Status != PermDisabled {
		t.Fatalf("autre machine : %+v", q)
	}
	if ok, err := s.HasPendingPermission(ctx, "s", now); err != nil || !ok {
		t.Fatalf("demande en attente non vue : %v %v", ok, err)
	}
	if ok, _ := s.HasPendingPermission(ctx, "t", now); ok {
		t.Fatal("demande coupée vue en attente")
	}
	if list, _ := s.PendingPermissions(ctx, now); len(list) != 1 {
		t.Fatalf("en attente : %v", list)
	}
	later := now.Add(61 * time.Second)
	if list, _ := s.PendingPermissions(ctx, later); len(list) != 0 {
		t.Fatalf("expirée encore listée : %v", list)
	}
	if ok, _ := s.HasPendingPermission(ctx, "s", later); ok {
		t.Fatal("demande expirée vue en attente")
	}
	if got, _ := s.GetPermission(ctx, p.ID, later); got.Status != PermExpired {
		t.Fatalf("expiration : %+v", got)
	}
	if _, err := s.AnswerPermission(ctx, p.ID, PermAllowed, "lan", later); !errors.Is(err, ErrConflict) {
		t.Fatalf("réponse tardive : %v", err)
	}
}
