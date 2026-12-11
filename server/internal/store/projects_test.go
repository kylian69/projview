package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kylian69/projview/internal/projectdata"
)

func snap(key, root, head string, checked int, ts string) projectdata.Snapshot {
	return projectdata.Snapshot{
		Event: projectdata.EventSnapshot, TS: ts, Key: key, Name: "p", Root: root, Git: true, Branch: "main",
		Head:        &projectdata.Commit{Hash: head, TS: ts, Subject: "s"},
		CommitCount: 2, FileCount: 10, Checked: checked, Total: 4, Stack: []string{"Go"},
		Commits: []projectdata.Commit{
			{Hash: head, TS: ts, Subject: "dernier"},
			{Hash: "aaaaaaa1", TS: "2026-12-01T10:00:00Z", Subject: "premier"},
		},
		Sections: []projectdata.Section{{File: "PLAN.md", Done: checked, Total: 4}},
	}
}

func event(t *testing.T, s *Store, id, machine, cwd, typ, ts string) Session {
	t.Helper()
	res, err := s.Ingest(context.Background(), NewEvent{SessionID: id, Type: typ, TS: parseTime(ts),
		ReceivedAt: parseTime(ts), Machine: machine, Cwd: cwd, Content: []byte(`{}`),
		Parsed: map[string]any{"hook_event_name": typ}})
	if err != nil {
		t.Fatal(err)
	}
	return res.Session
}

func TestIngestSnapshotProjectAndDedup(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	recv := parseTime("2026-12-11T12:00:00Z")
	ingest := func(sn projectdata.Snapshot) int64 {
		t.Helper()
		id, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", Snap: sn, ReceivedAt: recv})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id := ingest(snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 1, "2026-12-11T10:00:00Z"))
	// Identique, 10 min plus tard : fusionné. Commits sans doublon.
	if id2 := ingest(snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 1, "2026-12-11T10:10:00Z")); id2 != id {
		t.Fatalf("projet dupliqué : %d %d", id, id2)
	}
	// Une case cochée de plus : nouvel instantané, l'ancien perd son détail.
	ingest(snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 2, "2026-12-11T10:20:00Z"))
	// Rejeu d'un instantané plus ancien : ignoré.
	ingest(snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 0, "2026-12-11T09:00:00Z"))

	var rows, details, commits int
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*), SUM(detail != '') FROM snapshots").Scan(&rows, &details)
	_ = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM commits").Scan(&commits)
	if rows != 2 || details != 1 || commits != 2 {
		t.Fatalf("instantanés %d, détaillés %d, commits %d", rows, details, commits)
	}
	p, err := s.GetProject(ctx, id, recv)
	if err != nil {
		t.Fatal(err)
	}
	if p.Checked != 2 || p.Total != 4 || p.CommitCount != 2 || p.Registered || p.Branch != "main" ||
		len(p.Roots) != 1 || p.Roots[0].Snapshot == nil || p.LastCommit == nil || p.LastCommit.Hash != "bbbbbbb2" {
		t.Fatalf("projet : %+v", p)
	}
	var stack []string
	if json.Unmarshal(p.Stack, &stack) != nil || len(stack) != 1 {
		t.Fatalf("stack : %s", p.Stack)
	}
	// Enregistrement par la commande : le projet devient « enregistré » et le reste.
	sn := snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 2, "2026-12-11T10:30:00Z")
	sn.Register = true
	ingest(sn)
	ingest(snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 2, "2026-12-11T10:40:00Z"))
	list, err := s.ListProjects(ctx, recv)
	if err != nil || len(list) != 1 || !list[0].Registered {
		t.Fatalf("liste : %+v, %v", list, err)
	}
	tl, err := s.ProjectTimeline(ctx, id)
	if err != nil || len(tl.Commits) != 2 || tl.Commits[0].Subject != "premier" || len(tl.Progress) != 2 {
		t.Fatalf("frise : %+v, %v", tl, err)
	}
	if _, err := s.ProjectTimeline(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("projet inconnu : %v", err)
	}
}

func TestAttachSessionsLongestRoot(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	recv := parseTime("2026-12-11T12:00:00Z")
	// Session connue avant tout projet.
	early := event(t, s, "s-early", "vm", "/home/u/p/web", "SessionStart", "2026-12-11T09:00:00Z")
	if early.ProjectID != nil {
		t.Fatal("rattachée sans projet")
	}
	outer, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv,
		Snap: snap("vm:/home/u", "/home/u", "ccccccc3", 0, "2026-12-11T10:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv,
		Snap: snap("github.com/moi/p", "/home/u/p", "ddddddd4", 0, "2026-12-11T10:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetSession(ctx, "s-early")
	if got.ProjectID == nil || *got.ProjectID != inner || got.ProjectName != "p" {
		t.Fatalf("session ancienne : %v", got.ProjectID)
	}
	// Nouvelles sessions : la racine la plus longue gagne ; autre machine : rien.
	in := event(t, s, "s-in", "vm", "/home/u/p", "SessionStart", "2026-12-11T11:00:00Z")
	out := event(t, s, "s-out", "vm", "/home/u/autre", "SessionStart", "2026-12-11T11:00:00Z")
	near := event(t, s, "s-near", "vm", "/home/u/pp", "SessionStart", "2026-12-11T11:00:00Z")
	other := event(t, s, "s-other", "poste", "/home/u/p", "SessionStart", "2026-12-11T11:00:00Z")
	if in.ProjectID == nil || *in.ProjectID != inner || out.ProjectID == nil || *out.ProjectID != outer ||
		near.ProjectID == nil || *near.ProjectID != outer || other.ProjectID != nil {
		t.Fatalf("rattachement : in=%v out=%v near=%v other=%v", in.ProjectID, out.ProjectID, near.ProjectID, other.ProjectID)
	}
	list, err := s.ProjectSessions(ctx, inner, "", 10)
	if err != nil || len(list) != 2 {
		t.Fatalf("sessions du projet : %d, %v", len(list), err)
	}
	page, _ := s.ProjectSessions(ctx, inner, list[0].StartedAt, 10)
	if len(page) != 1 || page[0].ID != "s-early" {
		t.Fatalf("page suivante : %+v", page)
	}

	// Remote ajouté : la racine change de projet, les sessions suivent, l'ancien
	// projet vide disparaît.
	local, _ := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv,
		Snap: snap("vm:/home/u/q", "/home/u/q", "eeeeeee5", 0, "2026-12-11T10:00:00Z")})
	q := event(t, s, "s-q", "vm", "/home/u/q", "SessionStart", "2026-12-11T11:00:00Z")
	if q.ProjectID == nil || *q.ProjectID != local {
		t.Fatal("session q non rattachée")
	}
	remote, _ := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv,
		Snap: snap("github.com/moi/q", "/home/u/q", "eeeeeee5", 0, "2026-12-11T10:05:00Z")})
	q, _ = s.GetSession(ctx, "s-q")
	if q.ProjectID == nil || *q.ProjectID != remote {
		t.Fatalf("session q : %v", q.ProjectID)
	}
	if _, err := s.GetProject(ctx, local, recv); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ancien projet : %v", err)
	}
}

func TestWorktreeRoots(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	recv := parseTime("2026-12-11T12:00:00Z")
	wt := "/home/u/p/.claude/worktrees/b"
	// Session vue par le hook dans le worktree avant l'enregistrement : le hook
	// a créé un projet « non enregistré » à la racine du worktree.
	hookOnly, _ := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv,
		Snap: snap("vm:"+wt, wt, "bbbbbbb2", 0, "2026-12-11T09:00:00Z")})
	known := event(t, s, "s-wt", "vm", wt+"/pipeline", "SessionStart", "2026-12-11T09:30:00Z")
	if known.ProjectID == nil || *known.ProjectID != hookOnly {
		t.Fatal("session du worktree non rattachée au projet du hook")
	}
	sn := snap("github.com/moi/p", "/home/u/p", "ddddddd4", 0, "2026-12-11T10:00:00Z")
	sn.Register = true
	sn.Worktrees = []string{wt, "/home/u/p-wt2"}
	pid, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv, Snap: sn})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetSession(ctx, "s-wt")
	if got.ProjectID == nil || *got.ProjectID != pid {
		t.Fatalf("session du worktree : %v", got.ProjectID)
	}
	if _, err := s.GetProject(ctx, hookOnly, recv); !errors.Is(err, ErrNotFound) {
		t.Fatalf("projet du hook devenu vide : %v", err)
	}
	// Session importée après coup depuis l'autre worktree.
	later := event(t, s, "s-wt2", "vm", "/home/u/p-wt2/src", "SessionStart", "2026-12-11T11:00:00Z")
	if later.ProjectID == nil || *later.ProjectID != pid {
		t.Fatalf("session importée : %v", later.ProjectID)
	}
	p, err := s.GetProject(ctx, pid, recv)
	if err != nil || len(p.Roots) != 3 {
		t.Fatalf("racines : %+v %v", p.Roots, err)
	}
	// Le worktree garde sa branche et son instantané.
	for _, r := range p.Roots {
		if r.Path == wt && (r.Branch != "main" || r.LastSnapshotAt == "") {
			t.Fatalf("racine du worktree écrasée : %+v", r)
		}
	}
	// Un nouvel enregistrement ne duplique rien.
	if _, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv, Snap: sn}); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.GetProject(ctx, pid, recv); len(p.Roots) != 3 {
		t.Fatalf("racines après second enregistrement : %d", len(p.Roots))
	}
}

func TestIngestHistory(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	recv := parseTime("2026-12-11T12:00:00Z")
	pid, _ := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv,
		Snap: snap("github.com/moi/p", "/home/u/p", "bbbbbbb2", 0, "2026-12-11T10:00:00Z")})
	h := projectdata.History{Event: projectdata.EventHistory, SessionID: "old", Cwd: "/home/u/p",
		Start: "2026-11-27T10:00:00Z", End: "2026-11-27T11:00:00Z", Model: "claude-opus-5-5",
		Version: "2.1.332", Title: "Ancienne session"}
	sess, err := s.IngestHistory(ctx, NewHistory{Machine: "vm", H: h})
	if err != nil {
		t.Fatal(err)
	}
	if sess.State != "closed" || !sess.Imported || sess.Title != "Ancienne session" || sess.EndedAt == nil ||
		sess.ProjectID == nil || *sess.ProjectID != pid || sess.StartedAt != "2026-11-27T10:00:00.000Z" {
		t.Fatalf("session importée : %+v", sess)
	}
	// Une session vivante n'est pas écrasée : seul le titre vide est complété.
	event(t, s, "live", "vm", "/home/u/p", "UserPromptSubmit", "2026-12-11T11:00:00Z")
	h.SessionID = "live"
	h.Model = "autre"
	sess, err = s.IngestHistory(ctx, NewHistory{Machine: "vm", H: h})
	if err != nil {
		t.Fatal(err)
	}
	if sess.State == "closed" || sess.Imported || sess.Title != "Ancienne session" || sess.Model != "autre" || // modèle vide complété
		sess.StartedAt != "2026-11-27T10:00:00.000Z" {
		t.Fatalf("session vivante : %+v", sess)
	}
	tl, _ := s.ProjectTimeline(ctx, pid)
	if len(tl.Sessions) != 2 || tl.Sessions[0].Title != "Ancienne session" || tl.Sessions[1].Title != "Ancienne session" {
		t.Fatalf("frise : %+v", tl.Sessions)
	}

}
