package project

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/projectdata"
	"github.com/kylian69/projview/internal/redact"
)

// Faux jeton construit à l'exécution : rien qui ressemble à un secret dans le dépôt.
var fakeToken = "ghp_" + strings.Repeat("a1", 18)

func TestNormalizeRemote(t *testing.T) {
	cases := []struct{ in, key, web string }{
		{"https://github.com/kylian69/projview.git", "github.com/kylian69/projview", "https://github.com/kylian69/projview"},
		{"https://" + fakeToken + "@github.com/kylian69/projview.git", "github.com/kylian69/projview", "https://github.com/kylian69/projview"},
		{"https://user:" + fakeToken + "@GitHub.com/kylian69/projview/", "github.com/kylian69/projview", "https://github.com/kylian69/projview"},
		{"git@github.com:kylian69/homelab_infra.git", "github.com/kylian69/homelab_infra", "https://github.com/kylian69/homelab_infra"},
		{"ssh://git@gitea.lan:2222/moi/outil.git", "gitea.lan/moi/outil", "https://gitea.lan/moi/outil"},
		{"ssh://git@forge.example:2222/moi/outil.git", "forge.example/moi/outil", ""},
		{"/srv/git/depot.git", "", ""},
		{"../depot", "", ""},
		{"file:///srv/git/depot.git", "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		key, web := NormalizeRemote(c.in)
		if key != c.key || web != c.web {
			t.Errorf("%q : %q %q, attendu %q %q", c.in, key, web, c.key, c.web)
		}
		if strings.Contains(key+web, fakeToken) || strings.Contains(key+web, "@") {
			t.Errorf("%q : identifiant conservé", c.in)
		}
	}
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v\n%s", args, err, out)
	}
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

const plan = "# Plan\n\n## Phase 1\n\n- [x] Socle\n- [X] Hooks\n- [ ] Barre d'état\n\n```\n- [ ] dans un bloc de code\n```\n\n## Phase 2\n\n1. [ ] Projets avec password=" + "s3cr3t-valeur\n"

// repo crée un dépôt d'exemple avec deux commits.
func repo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	root := t.TempDir()
	run(t, root, "init", "-q", "-b", "main")
	write(t, root, "README.md", "# Exemple\n\n[![CI](https://x/badge.svg)](https://x)\n\n> [!NOTE]\n> encadré\n\nUn **outil** de [démonstration](https://example.invalid).\nSur deux lignes.\n\nSecond paragraphe.\n")
	write(t, root, "go.mod", "module exemple\n")
	write(t, root, "web/package.json", `{"dependencies":{"svelte":"5"},"devDependencies":{"vite":"8"}}`)
	write(t, root, "PLAN.md", plan)
	write(t, root, "CLAUDE.md", "consignes\n")
	write(t, root, "a/b/c/d/e/profond.go", "package e // TODO: ranger ce fichier\n")
	write(t, root, "main.go", "package main\n// FIXME token="+fakeToken+"\n")
	write(t, root, "node_modules/x/index.js", "// TODO ignoré\n")
	write(t, root, ".gitignore", "")
	run(t, root, "add", "README.md", "go.mod", "web", "PLAN.md", "CLAUDE.md", "a", "main.go", ".gitignore")
	run(t, root, "add", "-f", "node_modules")
	run(t, root, "commit", "-q", "-m", "Premier commit")
	write(t, root, "main.go", "package main\n// FIXME token="+fakeToken+"\n// rien\n")
	run(t, root, "commit", "-q", "-am", "Change avec api_key="+fakeToken)
	return root
}

func TestDetectRepo(t *testing.T) {
	root := repo(t)
	run(t, root, "remote", "add", "origin", "https://"+fakeToken+"@github.com/moi/exemple.git")
	s, err := Detect(context.Background(), filepath.Join(root, "a", "b"), Options{Machine: "vm"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), fakeToken) || strings.Contains(string(b), "s3cr3t-valeur") {
		t.Fatalf("secret dans l'instantané : %s", b)
	}
	if s.Key != "github.com/moi/exemple" || s.WebURL != "https://github.com/moi/exemple" || s.Name != "exemple" {
		t.Fatalf("identité : %q %q %q", s.Key, s.WebURL, s.Name)
	}
	if real, _ := filepath.EvalSymlinks(root); s.Root != real && s.Root != root {
		t.Fatalf("racine %q, attendu %q", s.Root, root)
	}
	if !s.Git || s.Branch != "main" || s.CommitCount != 2 || len(s.Commits) != 2 || s.Head == nil || !strings.HasPrefix(s.Head.Subject, "Change avec api_key=") {
		t.Fatalf("dépôt : %+v", s)
	}
	if !strings.Contains(s.Head.Subject, redact.Mask) || s.Commits[1].Files != 9 { // node_modules compté dans le commit, pas dans les fichiers
		t.Fatalf("commits : %+v", s.Commits)
	}
	if s.FileCount != 8 { // node_modules ignoré
		t.Fatalf("fichiers : %d", s.FileCount)
	}
	var deep *projectdata.Dir
	for i := range s.Dirs {
		if s.Dirs[i].Path == "a/b/c" {
			deep = &s.Dirs[i]
		}
	}
	if deep == nil || deep.Files != 1 || deep.Bytes == 0 || deep.Recent != 1 {
		t.Fatalf("dossiers : %+v", s.Dirs)
	}
	want := map[string]bool{"Go": true, "Node": true, "Svelte": true, "Vite": true}
	for _, st := range s.Stack {
		delete(want, st)
	}
	if len(want) > 0 {
		t.Fatalf("stack %v, manque %v", s.Stack, want)
	}
	if s.Languages[0].Name != "Go" || s.Languages[0].Files != 2 {
		t.Fatalf("langages : %+v", s.Languages)
	}
	if s.Description != "Un outil de démonstration. Sur deux lignes." {
		t.Fatalf("description : %q", s.Description)
	}
	if !s.HasClaudeMD {
		t.Fatal("CLAUDE.md non vu")
	}
	if s.Checked != 2 || s.Total != 4 || len(s.Sections) != 2 || s.Sections[0].Title != "Phase 1" || s.Sections[0].Done != 2 || s.Sections[1].Items[0].Done {
		t.Fatalf("cases : %d/%d %+v", s.Checked, s.Total, s.Sections)
	}
	if s.TodoCount != 2 || len(s.Todos) != 2 {
		t.Fatalf("TODO : %d %+v", s.TodoCount, s.Todos)
	}
	if s.Partial {
		t.Fatal("instantané partiel")
	}
	// Le serveur l'accepte tel quel.
	if _, err := projectdata.ParseSnapshot(b); err != nil {
		t.Fatalf("refusé : %v", err)
	}
}

func TestWorktreeSameProject(t *testing.T) {
	root := repo(t)
	run(t, root, "remote", "add", "origin", "git@github.com:moi/exemple.git")
	wt := filepath.Join(t.TempDir(), "wt")
	run(t, root, "worktree", "add", "-q", "-b", "travail", wt)
	s, err := Detect(context.Background(), filepath.Join(wt, "a"), Options{Machine: "vm"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Key != "github.com/moi/exemple" || s.Branch != "travail" || !strings.HasSuffix(s.Root, "wt") {
		t.Fatalf("worktree : %q %q %q", s.Key, s.Branch, s.Root)
	}
	// Depuis l'un ou l'autre, la liste commence par la racine demandée et
	// contient l'autre worktree.
	for _, from := range []string{root, s.Root} {
		got := Worktrees(context.Background(), from, Options{Machine: "vm"})
		if len(got) != 2 || got[0] != from {
			t.Fatalf("Worktrees(%s) : %v", from, got)
		}
	}
}

func TestNoRemoteAndNotGit(t *testing.T) {
	root := repo(t)
	s, err := Detect(context.Background(), root, Options{Machine: "vm"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.Key, "vm:/") || s.WebURL != "" || s.Name != filepath.Base(root) {
		t.Fatalf("sans remote : %q %q %q", s.Key, s.WebURL, s.Name)
	}

	dir := t.TempDir()
	write(t, dir, "notes/PLAN.md", "- [x] fait\n- [ ] à faire\n")
	write(t, dir, ".cache/x.md", "- [ ] caché\n")
	write(t, dir, "node_modules/y.js", "")
	s, err = Detect(context.Background(), dir, Options{Machine: "vm"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Git || s.Key != "vm:"+filepath.ToSlash(dir) || s.FileCount != 1 || s.Checked != 1 || s.Total != 2 {
		t.Fatalf("hors Git : %+v", s)
	}
	if _, err := Detect(context.Background(), filepath.Join(dir, "absent"), Options{}); err == nil {
		t.Fatal("dossier absent accepté")
	}
}

func TestDeadlinePartial(t *testing.T) {
	root := repo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	s, err := Detect(ctx, root, Options{Machine: "vm"})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Partial || s.Git || time.Since(start) > time.Second {
		t.Fatalf("délai dépassé : partial=%v git=%v", s.Partial, s.Git)
	}
}

func TestFitCapsSize(t *testing.T) {
	s := &projectdata.Snapshot{Event: projectdata.EventSnapshot}
	long := strings.Repeat("x", projectdata.MaxItemText)
	for i := 0; i < projectdata.MaxSections; i++ {
		sec := projectdata.Section{File: "PLAN.md", Title: long, Total: 3}
		for j := 0; j < 3; j++ {
			sec.Items = append(sec.Items, projectdata.Item{Text: long})
		}
		s.Sections = append(s.Sections, sec)
	}
	for i := 0; i < projectdata.MaxCommits; i++ {
		s.Commits = append(s.Commits, projectdata.Commit{Hash: strings.Repeat("a", 40), TS: "2026-12-11T10:00:00Z", Subject: long})
	}
	Fit(s)
	b, _ := json.Marshal(s)
	if len(b) > projectdata.MaxSnapshotBytes || !s.Partial || len(s.Sections) == 0 {
		t.Fatalf("taille %d, partial %v, sections %d", len(b), s.Partial, len(s.Sections))
	}
}
