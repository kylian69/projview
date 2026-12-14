package projectdata

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kylian69/projview/internal/redact"
)

var fakeToken = "ghp_" + strings.Repeat("b2", 18)

func valid() Snapshot {
	return Snapshot{
		Event: EventSnapshot, TS: "2026-12-11T10:00:00.000Z", Key: "github.com/moi/x",
		Name: "x", Root: "/home/moi/x", Git: true, Branch: "main", FileCount: 3,
		Head:    &Commit{Hash: "0123456789abcdef", TS: "2026-12-11T09:00:00Z", Subject: "ok"},
		Commits: []Commit{{Hash: "0123456789abcdef", TS: "2026-12-11T09:00:00Z", Subject: "Ajoute token=" + fakeToken}},
		Sections: []Section{{File: "PLAN.md", Title: "Phase", Done: 1, Total: 2,
			Items: []Item{{Text: "password=" + "abcdef123", Done: true}, {Text: "reste"}}}},
		Checked: 1, Total: 2,
		Todos: []Todo{{Path: "main.go", Line: 3, Text: "FIXME " + fakeToken}},
	}
}

func TestParseSnapshotMasksAgain(t *testing.T) {
	raw, _ := json.Marshal(valid())
	s, err := ParseSnapshot(raw)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(s)
	if strings.Contains(string(out), fakeToken) || strings.Contains(string(out), "abcdef123") {
		t.Fatalf("secret conservé : %s", out)
	}
	if !strings.Contains(s.Commits[0].Subject, redact.Mask) {
		t.Fatalf("sujet : %q", s.Commits[0].Subject)
	}
}

func TestParseSnapshotWorktrees(t *testing.T) {
	s := valid()
	s.Worktrees = []string{s.Root + "/.claude/worktrees/x", `C:\\src\\wt`}
	raw, _ := json.Marshal(s)
	got, err := ParseSnapshot(raw)
	if err != nil || len(got.Worktrees) != 2 {
		t.Fatalf("worktrees : %v %v", got.Worktrees, err)
	}
}

func TestParseSnapshotRejects(t *testing.T) {
	cases := map[string]func(*Snapshot){
		"type":             func(s *Snapshot) { s.Event = "Stop" },
		"ts":               func(s *Snapshot) { s.TS = "hier" },
		"clé vide":         func(s *Snapshot) { s.Key = "" },
		"contrôle":         func(s *Snapshot) { s.Root = "/a\x00b" },
		"web_url":          func(s *Snapshot) { s.WebURL = "https://" + fakeToken + "@github.com/x" },
		"web http":         func(s *Snapshot) { s.WebURL = "javascript:alert(1)" },
		"hash":             func(s *Snapshot) { s.Commits[0].Hash = "zz" },
		"compteurs":        func(s *Snapshot) { s.Checked = 3 },
		"section":          func(s *Snapshot) { s.Sections[0].Done = 5 },
		"stack":            func(s *Snapshot) { s.Stack = []string{"<script>"} },
		"trop commit":      func(s *Snapshot) { s.Commits = make([]Commit, MaxCommits+1) },
		"worktree relatif": func(s *Snapshot) { s.Worktrees = []string{"wt/a"} },
		"worktree racine":  func(s *Snapshot) { s.Worktrees = []string{s.Root} },
		"trop worktrees":   func(s *Snapshot) { s.Worktrees = make([]string, MaxWorktrees+1) },
	}
	for name, mut := range cases {
		s := valid()
		mut(&s)
		raw, _ := json.Marshal(s)
		if _, err := ParseSnapshot(raw); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if _, err := ParseSnapshot([]byte(`{"hook_event_name":"projview:snapshot","inconnu":1}`)); err == nil {
		t.Error("champ inconnu accepté")
	}
}

func TestParseHistory(t *testing.T) {
	h := History{Event: EventHistory, SessionID: "abc-123", Cwd: "/home/moi/x", Start: "2026-12-10T10:00:00.000Z",
		End: "2026-12-10T11:00:00Z", Model: "claude-opus-5-5", Version: "2.1.345", Branch: "main",
		Title: "Corrige le déploiement avec token=" + fakeToken + strings.Repeat(" long", 100)}
	raw, _ := json.Marshal(h)
	got, err := ParseHistory(raw)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Title, fakeToken) || len([]rune(got.Title)) > MaxTitle {
		t.Fatalf("titre : %q", got.Title)
	}
	h.SessionID = "../x"
	raw, _ = json.Marshal(h)
	if _, err := ParseHistory(raw); err == nil {
		t.Fatal("session_id invalide accepté")
	}
}

func TestText(t *testing.T) {
	if got := Text("  a\n\tb  c\x07 ", 50); got != "a b c" {
		t.Fatalf("%q", got)
	}
	if got := Text("éééééé", 4); got != "ééé…" {
		t.Fatalf("%q", got)
	}
}

func TestNormPath(t *testing.T) {
	for in, want := range map[string]string{
		`c:\Users\dev\x`: `C:\Users\dev\x`,
		`C:\Users\dev`:   `C:\Users\dev`,
		"d:/src":         "D:/src",
		"/home/dev":      "/home/dev",
		"":               "",
		"c":              "c",
	} {
		if got := NormPath(in); got != want {
			t.Errorf("NormPath(%q) = %q, attendu %q", in, got, want)
		}
	}
}
