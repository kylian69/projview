package transcript

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const sid = "00000000-0000-4000-8000-000000000020"

func fixtures(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "..", "tests", "fixtures", "transcripts")
}

// copyTree copie la transcription de fixture (et ses sous-agents) dans un
// dossier temporaire ; renvoie le chemin de la transcription principale.
func copyTree(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	src := fixtures(t)
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dst, sid+".jsonl")
}

// expected calcule à part le nombre de messages distincts d'un fichier.
func expected(t *testing.T, path string) (msgs int, tools map[string]int64, compacts int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	tools = map[string]int64{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		var l line
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		if l.Type == "assistant" && l.Message != nil {
			if _, ok := tools[l.Message.ID]; !ok {
				msgs++
				tools[l.Message.ID] = 0
			}
			for _, c := range l.Message.Content {
				if c.Type == "tool_use" {
					tools[l.Message.ID]++
				}
			}
		}
		if l.Subtype == "compact_boundary" {
			compacts++
		}
	}
	return msgs, tools, compacts
}

func newReader(t *testing.T) *Reader {
	return &Reader{Dir: filepath.Join(t.TempDir(), "state")}
}

func TestReadFixtures(t *testing.T) {
	main := copyTree(t)
	sub := filepath.Join(strings.TrimSuffix(main, ".jsonl"), "subagents", "agent-a0000000000000001.jsonl")
	wantMain, toolsMain, wantCompacts := expected(t, main)
	wantSub, toolsSub, _ := expected(t, sub)
	if wantMain != 8 || wantSub != 3 || wantCompacts != 1 {
		t.Fatalf("fixtures inattendues : %d %d %d", wantMain, wantSub, wantCompacts)
	}
	rd := newReader(t)
	res, err := rd.Read(sid, main, "/home/dev/exemple")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Usages) != wantMain+wantSub || len(res.Compacts) != 1 {
		t.Fatalf("usages=%d compacts=%d", len(res.Usages), len(res.Compacts))
	}
	seen := map[string]bool{}
	var sidechain int
	for _, u := range res.Usages {
		if seen[u.MessageID] {
			t.Fatalf("message %s compté deux fois", u.MessageID)
		}
		seen[u.MessageID] = true
		want := toolsMain[u.MessageID]
		if u.Sidechain {
			sidechain++
			want = toolsSub[u.MessageID]
			if u.AgentID != "a0000000000000001" {
				t.Errorf("agent_id = %q", u.AgentID)
			}
		}
		if u.ToolCalls != want {
			t.Errorf("%s : tool_calls = %d, attendu %d", u.MessageID, u.ToolCalls, want)
		}
		if u.SessionID != sid || u.Version != "2.1.345" || u.Model == "" || u.TS == "" {
			t.Errorf("champs manquants : %+v", u)
		}
	}
	if sidechain != wantSub {
		t.Errorf("sidechain = %d", sidechain)
	}
	c := res.Compacts[0]
	if c.Trigger == "" || c.Pre <= c.Post || c.Post == 0 {
		t.Errorf("compaction : %+v", c)
	}
	if err := res.Commit(); err != nil {
		t.Fatal(err)
	}
	// Relecture : rien de nouveau.
	res2, err := rd.Read(sid, main, "")
	if err != nil {
		t.Fatal(err)
	}
	if res2.Records() != 0 {
		t.Fatalf("relecture : %d enregistrements", res2.Records())
	}
	res2.Close()
}

func TestNoTextLeaves(t *testing.T) {
	main := copyTree(t)
	rd := newReader(t)
	res, err := rd.Read(sid, main, "")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Close()
	b, _ := json.Marshal(res.Usages)
	if strings.Contains(string(b), "…") || strings.Contains(string(b), "thinking") {
		t.Fatalf("du texte de conversation est sorti : %s", b)
	}
}

// Une ligne coupée en cours d'écriture est reprise au prochain appel, et un
// message réparti sur deux lectures n'est pas compté deux fois.
func TestResumeMidLine(t *testing.T) {
	main := copyTree(t)
	full, _ := os.ReadFile(main)
	_ = os.RemoveAll(strings.TrimSuffix(main, ".jsonl"))
	want, tools, _ := expected(t, main)
	rd := newReader(t)
	got := map[string]int64{}
	var calls int
	// Écrire le fichier par morceaux de 700 octets, en lisant après chacun.
	for i := 700; ; i += 700 {
		n := min(i, len(full))
		if err := os.WriteFile(main, full[:n], 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := rd.Read(sid, main, "")
		if err != nil {
			t.Fatal(err)
		}
		calls++
		for _, u := range res.Usages {
			got[u.MessageID] = u.ToolCalls // le serveur remplace (upsert)
		}
		if err := res.Commit(); err != nil {
			t.Fatal(err)
		}
		if n == len(full) {
			break
		}
	}
	if len(got) != want {
		t.Fatalf("%d messages, attendu %d (%d lectures)", len(got), want, calls)
	}
	for id, n := range tools {
		if got[id] != n {
			t.Errorf("%s : tool_calls %d, attendu %d", id, got[id], n)
		}
	}
}

func TestDamagedFile(t *testing.T) {
	dir := t.TempDir()
	src, _ := os.ReadFile(filepath.Join(fixtures(t), "abime.jsonl"))
	p := filepath.Join(dir, sid+".jsonl")
	if err := os.WriteFile(p, src, 0o600); err != nil {
		t.Fatal(err)
	}
	rd := newReader(t)
	res, err := rd.Read(sid, p, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Commit(); err != nil {
		t.Fatal(err)
	}
	st := rd.load(sid)
	last := strings.LastIndexByte(string(src), '\n') + 1
	if st.Files[p].Offset != int64(last) {
		t.Fatalf("offset = %d, attendu %d (début de la ligne incomplète)", st.Files[p].Offset, last)
	}
}

func TestTruncatedRestarts(t *testing.T) {
	main := copyTree(t)
	rd := newReader(t)
	res, _ := rd.Read(sid, main, "")
	_ = res.Commit()
	full, _ := os.ReadFile(main)
	first := full[:strings.IndexByte(string(full), '\n')+1]
	// Fichier réécrit, plus court : on repart de 0.
	if err := os.WriteFile(main, first, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := rd.Read(sid, main, "")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Close()
	_ = res.Commit()
	if st := rd.load(sid); st.Files[main].Offset != int64(len(first)) {
		t.Fatalf("offset = %d", st.Files[main].Offset)
	}
}

func TestLimits(t *testing.T) {
	main := copyTree(t)
	rd := newReader(t)
	rd.MaxRecords = 3
	total := 0
	for i := 0; i < 20; i++ {
		res, err := rd.Read(sid, main, "")
		if err != nil {
			t.Fatal(err)
		}
		if res.Records() > 3 {
			t.Fatalf("%d enregistrements > 3", res.Records())
		}
		total += res.Records()
		_ = res.Commit()
		if res.Records() == 0 {
			break
		}
	}
	if total != 8+3+1 {
		t.Fatalf("total = %d", total)
	}
}

func TestLongLineSkipped(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, sid+".jsonl")
	full, _ := os.ReadFile(filepath.Join(fixtures(t), sid+".jsonl"))
	long := `{"type":"user","message":{"content":"` + strings.Repeat("x", 5000) + `"}}` + "\n"
	if err := os.WriteFile(p, append([]byte(long), full...), 0o600); err != nil {
		t.Fatal(err)
	}
	rd := newReader(t)
	rd.MaxBytes = 2000
	ids := map[string]bool{}
	for i := 0; i < 200; i++ {
		res, err := rd.Read(sid, p, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range res.Usages {
			ids[u.MessageID] = true
		}
		_ = res.Commit()
		if st := rd.load(sid); st.Files[p].Offset == int64(len(long)+len(full)) {
			break
		}
	}
	if len(ids) != 8 {
		t.Fatalf("messages = %d", len(ids))
	}
}

func TestLock(t *testing.T) {
	main := copyTree(t)
	rd := newReader(t)
	now := time.Now()
	rd.Now = func() time.Time { return now }
	res, err := rd.Read(sid, main, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rd.Read(sid, main, ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("deuxième lecture : %v", err)
	}
	res.Close()
	// Verrou abandonné : repris après LockStale.
	_, err = rd.Read(sid, main, "")
	if err != nil {
		t.Fatal(err)
	}
	rd.Now = func() time.Time { return now.Add(LockStale + time.Second) }
	if _, err := rd.Read(sid, main, ""); err != nil {
		t.Fatalf("verrou périmé non repris : %v", err)
	}
}

func TestConcurrentNoDuplicate(t *testing.T) {
	main := copyTree(t)
	dir := filepath.Join(t.TempDir(), "state")
	var mu sync.Mutex
	ids := map[string]int{}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rd := &Reader{Dir: dir}
			res, err := rd.Read(sid, main, "")
			if err != nil {
				return
			}
			mu.Lock()
			for _, u := range res.Usages {
				ids[u.MessageID]++
			}
			mu.Unlock()
			_ = res.Commit()
		}()
	}
	wg.Wait()
	for id, n := range ids {
		if n > 1 {
			t.Errorf("%s lu %d fois", id, n)
		}
	}
}

func TestInvalidInputs(t *testing.T) {
	rd := newReader(t)
	for _, c := range [][2]string{
		{"../x", "/a/b.jsonl"},
		{sid, "relatif.jsonl"},
		{sid, "/a/b.txt"},
		{sid, ""},
	} {
		if _, err := rd.Read(c[0], c[1], ""); err == nil {
			t.Errorf("%v accepté", c)
		}
	}
	// Fichier absent : pas d'erreur, rien produit.
	res, err := rd.Read(sid, filepath.Join(t.TempDir(), "nexiste", sid+".jsonl"), "") // absolu sur chaque système
	if err != nil || res.Records() != 0 {
		t.Fatalf("absent : %v %d", err, res.Records())
	}
	res.Close()
}

func TestCompactWindow(t *testing.T) {
	cases := map[string]int64{"400000": 400000, "400k": 400000, "1M": 1000000, "1.5m": 1500000, "50k": 0, "abc": 0, "": 0}
	for in, want := range cases {
		if got := ParseTokens(in); got != want {
			t.Errorf("ParseTokens(%q) = %d, attendu %d", in, got, want)
		}
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	_ = os.WriteFile(p, []byte(`{"autoCompactWindow": 500000}`), 0o600)
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := CompactWindow(get, p); got != 500000 {
		t.Errorf("settings : %d", got)
	}
	env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] = "300k"
	if got := CompactWindow(get, p); got != 300000 {
		t.Errorf("env : %d", got)
	}
	if got := CompactWindow(func(string) string { return "" }, filepath.Join(dir, "absent")); got != 0 {
		t.Errorf("absent : %d", got)
	}
}

func BenchmarkLargeTranscript(b *testing.B) {
	full, _ := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "transcripts", sid+".jsonl"))
	dir := b.TempDir()
	p := filepath.Join(dir, sid+".jsonl")
	f, _ := os.Create(p)
	for written := 0; written < 25<<20; written += len(full) {
		_, _ = f.Write(full)
	}
	_ = f.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rd := &Reader{Dir: filepath.Join(dir, "s", string(rune('a'+i%26)))}
		res, _ := rd.Read(sid, p, "")
		_ = res.Commit()
	}
}

func TestWaitWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Écriture tardive : l'attente doit la voir, puis attendre le calme.
	go func() {
		time.Sleep(100 * time.Millisecond)
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, _ = f.WriteString("{\"type\":\"assistant\"}\n")
			_ = f.Close()
		}
	}()
	start := time.Now()
	WaitWrites(path, 80*time.Millisecond, time.Second)
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "assistant") {
		t.Fatal("la ligne tardive n'a pas été attendue")
	}
	if d := time.Since(start); d < 180*time.Millisecond || d > 600*time.Millisecond {
		t.Fatalf("durée inattendue : %v", d)
	}
	// Sans écriture : on rend la main au plus tard à max.
	start = time.Now()
	WaitWrites(path, 50*time.Millisecond, 200*time.Millisecond)
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("max non respecté : %v", d)
	}
	// Fichier absent : retour immédiat (bien avant le délai d'une seconde).
	// Le dossier temporaire est créé avant la mesure : sous Windows, sa
	// création peut prendre plusieurs dizaines de millisecondes.
	absent := filepath.Join(t.TempDir(), "absent")
	start = time.Now()
	WaitWrites(absent, time.Second, time.Second)
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("fichier absent : %v", d)
	}
}

func TestFormatChangeCounted(t *testing.T) {
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join(fixtures(t), "format-change.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, sid+".jsonl")
	if err := os.WriteFile(p, src, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := newReader(t).Read(sid, p, "")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Close()
	if res.Read != 1 || res.Unreadable != 3 || len(res.Usages) != 1 || res.Version != "2.1.345" {
		t.Fatalf("lu=%d illisible=%d usages=%d version=%q", res.Read, res.Unreadable, len(res.Usages), res.Version)
	}
}

func TestFixturesFullyReadable(t *testing.T) {
	res, err := newReader(t).Read(sid, copyTree(t), "")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Close()
	if res.Unreadable != 0 || res.Read == 0 {
		t.Fatalf("lu=%d illisible=%d", res.Read, res.Unreadable)
	}
}
