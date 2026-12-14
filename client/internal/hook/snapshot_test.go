package hook

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git absent")
	}
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"commit", "-q", "--allow-empty", "-m", "début"},
	} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid", "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "PLAN.md"), []byte("- [x] a\n- [ ] b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHookSnapshotRateLimited(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	now := time.Now()
	o.Now = func() time.Time { return now }
	o.Snapshots = &Snapshots{Dir: filepath.Join(t.TempDir(), "sn")}
	root := gitRepo(t)
	sub := filepath.Join(root, "x")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	ev := func(name, cwd string) string {
		return `{"session_id":"s1","hook_event_name":"` + name + `","cwd":` + jsonStr(cwd) + `}`
	}
	snaps := func() int { return countTypes(fs.all())["projview:snapshot"] }

	Run(strings.NewReader(ev("SessionStart", sub)), o)
	if snaps() != 1 {
		t.Fatalf("SessionStart : %v", countTypes(fs.all()))
	}
	Run(strings.NewReader(ev("Stop", root)), o) // même racine, moins de 5 min
	Run(strings.NewReader(ev("PreToolUse", root)), o)
	if snaps() != 1 {
		t.Fatalf("limite : %d instantanés", snaps())
	}
	now = now.Add(6 * time.Minute)
	Run(strings.NewReader(ev("Stop", root)), o)
	if snaps() != 2 {
		t.Fatalf("après 6 min : %d instantanés", snaps())
	}
	// Hors dépôt Git, ou dossier exclu : rien.
	now = now.Add(6 * time.Minute)
	Run(strings.NewReader(ev("SessionEnd", t.TempDir())), o)
	o.Cfg.Excludes = []string{root}
	Run(strings.NewReader(ev("SessionEnd", root)), o)
	if snaps() != 2 {
		t.Fatalf("hors Git ou exclu : %d instantanés", snaps())
	}
	for _, e := range fs.all() {
		if strings.Contains(string(e.Event), "projview:snapshot") && !strings.Contains(string(e.Event), `"checked":1`) {
			t.Fatalf("instantané incomplet : %s", e.Event)
		}
	}
}
