package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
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

// Un patch Codex : reconnu par son empreinte, son contenu quitte la base dès
// que la demande est close ou abandonnée.
func TestPermissionPatch(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	pid, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: now,
		Snap: snap("github.com/moi/p", "/home/u/p", "eeeeeee5", 0, "2026-12-14T10:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRemotePermissions(ctx, pid, true, now); err != nil {
		t.Fatal(err)
	}
	const sid = "codex-a"
	input := func(sum string, patch ...any) map[string]any {
		in := map[string]any{"files": []any{"a.txt"}, "patch_sha256": sum}
		if patch != nil {
			in["patch"] = patch
		}
		return map[string]any{"tool_input": in}
	}
	ask := func() Permission {
		t.Helper()
		p, _, err := s.CreatePermission(ctx, NewPermission{SessionID: sid, Machine: "vm", Cwd: "/home/u/p", Tool: "apply_patch",
			ToolInput: PermissionInput(input("aa", "+contenu <b>")), Now: now, Wait: time.Minute})
		if err != nil || p.Status != PermPending || !json.Valid([]byte(p.ToolInput)) {
			t.Fatalf("création : %+v %v", p, err)
		}
		return p
	}
	stored := func(id string) string {
		t.Helper()
		var in string
		if err := s.db.QueryRow("SELECT tool_input FROM permission_requests WHERE id = ?", id).Scan(&in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	p := ask()
	if held, err := permissionHeld(ctx, s.db, sid, "PostToolUse", input("bb"), now); err != nil || !held {
		t.Fatalf("autre patch : %v %v", held, err)
	}
	if held, err := permissionHeld(ctx, s.db, sid, "PostToolUse", input("aa"), now); err != nil || held {
		t.Fatalf("même patch : %v %v", held, err)
	}
	if closed, err := s.ClosePermissionsFor(ctx, sid, input("bb"), now); err != nil || len(closed) != 0 {
		t.Fatalf("clôture par un autre patch : %v %v", closed, err)
	}
	if !strings.Contains(stored(p.ID), "contenu") {
		t.Fatal("patch effacé avant la réponse")
	}
	if closed, err := s.ClosePermissionsFor(ctx, sid, input("aa"), now); err != nil || len(closed) != 1 {
		t.Fatalf("clôture : %v %v", closed, err)
	}
	if in := stored(p.ID); strings.Contains(in, "contenu") || !strings.Contains(in, "a.txt") {
		t.Fatalf("après clôture : %s", in)
	}
	p = ask()
	if _, err := s.AnswerPermission(ctx, p.ID, PermAllowed, "lan", now); err != nil || strings.Contains(stored(p.ID), "contenu") {
		t.Fatalf("après réponse : %v %s", err, stored(p.ID))
	}
	p = ask()
	if n, err := s.PurgePatches(ctx, now); err != nil || n != 0 {
		t.Fatalf("purge d'une demande ouverte : %d %v", n, err)
	}
	if n, err := s.PurgePatches(ctx, now.Add(time.Hour)); err != nil || n != 1 || strings.Contains(stored(p.ID), "contenu") {
		t.Fatalf("purge : %d %v", n, err)
	}
}
