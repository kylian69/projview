package transcript

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCodexIncremental(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-demo-01.jsonl")
	b, err := os.ReadFile("../../../tests/fixtures/codex/usage.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rd := Reader{Dir: dir, Codex: true, MaxRecords: 1}
	read := func(data []byte, want int) *Result {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		r, err := rd.Read("codex-demo-01", path, dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Commit(); err != nil {
			t.Fatal(err)
		}
		if r.Records() != want {
			t.Fatalf("%d au lieu de %d", r.Records(), want)
		}
		return r
	}
	// Le dernier enregistrement n'a pas encore son saut de ligne.
	r := read(b[:len(b)-1], 1)
	u := r.Usages[0]
	if u.Input != 80 || u.CacheRead != 40 || u.Output != 20 || u.Context() != 140 || u.CompactWindow != 258400 || u.Model != "gpt-test" {
		t.Fatal(u)
	}
	read(b[:len(b)-1], 0)
	if second := read(b, 1).Usages[0]; second.Context() != 230 || second.MessageID == u.MessageID {
		t.Fatal(second)
	}
	read(b, 0)
	read([]byte("{bad json}\n"), 0)
	read(b, 1)
	read(b, 1)
	read(b, 0)
}
