package store

import (
	"context"
	"testing"

	"github.com/kylian69/projview/internal/projectdata"
)

func wtSnap(root, branch string, commits ...projectdata.Commit) projectdata.Snapshot {
	sn := snap("github.com/k/p", root, commits[0].Hash, 1, "2026-12-17T13:00:00Z")
	sn.Branch, sn.Commits, sn.WebURL = branch, commits, "https://github.com/k/p"
	sn.Head = &commits[0]
	return sn
}

func TestCommitsAttachedToSessions(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	const main, wt = "/home/dev/p", "/home/dev/p/.claude/worktrees/w"

	// Deux sessions qui se chevauchent : le dépôt principal et un worktree placé dessous.
	event(t, s, "principale", "vm", main, "SessionStart", "2026-12-17T10:00:00Z")
	event(t, s, "principale", "vm", main, "Stop", "2026-12-17T10:30:00Z")
	event(t, s, "worktree", "vm", wt, "SessionStart", "2026-12-17T10:05:00Z")
	event(t, s, "worktree", "vm", wt, "Stop", "2026-12-17T10:40:00Z")
	event(t, s, "ailleurs", "mac", main, "SessionStart", "2026-12-17T10:00:00Z")
	event(t, s, "ailleurs", "mac", main, "Stop", "2026-12-17T11:00:00Z")

	c1 := projectdata.Commit{Hash: "c1", TS: "2026-12-17T10:20:00Z", Subject: "dans le principal"}
	c2 := projectdata.Commit{Hash: "c2", TS: "2026-12-17T10:41:30Z", Subject: "dans le worktree, juste après le Stop"}
	c3 := projectdata.Commit{Hash: "c3", TS: "2026-12-17T12:00:00Z", Subject: "hors de toute session"}

	sn := wtSnap(main, "main", c1)
	sn.Worktrees = []string{wt} // déclaré par la commande projview (D31)
	recv := parseTime("2026-12-17T13:00:00Z")
	pid, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv, Snap: sn})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv, Snap: wtSnap(wt, "phase-10", c2, c3)}); err != nil {
		t.Fatal(err)
	}
	// Plus tard, le principal fusionne le worktree : c2 reste au worktree.
	if _, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: recv, Snap: wtSnap(main, "main", c2, c1)}); err != nil {
		t.Fatal(err)
	}

	for sid, want := range map[string][]string{"principale": {"c1"}, "worktree": {"c2"}, "ailleurs": {}} {
		got, err := s.SessionCommits(ctx, sid)
		if err != nil {
			t.Fatal(err)
		}
		var hashes []string
		for _, c := range got {
			hashes = append(hashes, c.Hash)
		}
		if len(hashes) != len(want) || (len(want) > 0 && hashes[0] != want[0]) {
			t.Errorf("%s : %v, attendu %v", sid, hashes, want)
		}
	}
	// Branche affichée par l'interface : celle de la racine la plus longue.
	for sid, want := range map[string][2]any{"principale": {"main", false}, "worktree": {"phase-10", true}, "ailleurs": {"", false}} {
		se, err := s.GetSession(ctx, sid)
		if err != nil {
			t.Fatal(err)
		}
		if se.Branch != want[0] || se.Worktree != want[1] {
			t.Errorf("%s : branche %q worktree %v, attendu %v", sid, se.Branch, se.Worktree, want)
		}
	}
	tl, err := s.ProjectTimeline(ctx, pid)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]string{}
	for _, c := range tl.Commits {
		by[c.Hash] = c.SessionID
	}
	if by["c1"] != "principale" || by["c2"] != "worktree" || by["c3"] != "" {
		t.Fatalf("frise : %v", by)
	}
}

func TestBackfillCommits(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	event(t, s, "seule", "vm", "/home/dev/q", "SessionStart", "2026-12-17T10:00:00Z")
	event(t, s, "seule", "vm", "/home/dev/q", "Stop", "2026-12-17T10:30:00Z")
	pid, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: parseTime("2026-12-17T13:00:00Z"),
		Snap: wtSnap("/home/dev/q", "main", projectdata.Commit{Hash: "x", TS: "2026-12-17T09:00:00Z", Subject: "avant"})})
	if err != nil {
		t.Fatal(err)
	}
	// Commits d'avant la migration : ni machine ni session.
	for _, c := range [][2]string{{"ancien1", "2026-12-17T10:10:00Z"}, {"ancien2", "2026-12-17T08:00:00Z"}} {
		if _, err := s.db.ExecContext(ctx, "INSERT INTO commits (project_id, hash, ts) VALUES (?, ?, ?)", pid, c[0], c[1]); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := backfillCommits(ctx, tx, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got, _ := s.SessionCommits(ctx, "seule")
	if len(got) != 1 || got[0].Hash != "ancien1" || got[0].URL != "https://github.com/k/p/commit/ancien1" {
		t.Fatalf("reprise : %+v", got)
	}
}

func TestSessionFiles(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	const root = "/home/dev/p"
	edit := func(ts, file string) {
		_, err := s.Ingest(ctx, NewEvent{SessionID: "s1", Type: "PreToolUse", TS: parseTime(ts), ReceivedAt: parseTime(ts),
			Machine: "vm", Cwd: root + "/web", Tool: "Edit", Content: []byte(`{}`),
			Parsed: map[string]any{"hook_event_name": "PreToolUse", "tool_name": "Edit", "cwd": root + "/web",
				"tool_input": map[string]any{"file_path": file}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	edit("2026-12-17T10:00:00Z", root+"/web/src/App.svelte")
	edit("2026-12-17T10:05:00Z", root+"/web/src/App.svelte")
	edit("2026-12-17T10:06:00Z", root+"/web/a b.js")
	edit("2026-12-17T10:07:00Z", "/etc/hosts")
	if _, err := s.IngestSnapshot(ctx, NewSnapshot{Machine: "vm", ReceivedAt: parseTime("2026-12-17T11:00:00Z"),
		Snap: wtSnap(root, "phase-10", projectdata.Commit{Hash: "h", TS: "2026-12-17T10:10:00Z", Subject: "x"})}); err != nil {
		t.Fatal(err)
	}
	files, err := s.SessionFiles(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].Path != "src/App.svelte" || files[0].Count != 2 {
		t.Fatalf("fichiers : %+v", files)
	}
	urls := map[string]string{}
	for _, f := range files {
		urls[f.Path] = f.URL
	}
	if urls["src/App.svelte"] != "https://github.com/k/p/blob/phase-10/web/src/App.svelte" ||
		urls["a b.js"] != "https://github.com/k/p/blob/phase-10/web/a%20b.js" || urls["/etc/hosts"] != "" {
		t.Fatalf("liens : %v", urls)
	}
	if _, err := s.SessionFiles(ctx, "inconnue"); err == nil {
		t.Fatal("session inconnue acceptée")
	}
}
