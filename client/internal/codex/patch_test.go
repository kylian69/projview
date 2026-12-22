package codex

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/internal/redact"
)

func TestPatchFiles(t *testing.T) {
	patch := "*** Begin Patch\n*** Update File: a.go\n*** Move to: b.go\n@@\n-x\n+*** Add File: faux.txt\n" +
		"*** Add File: /srv/prive/c\n+y\n*** Delete File: d\n*** End Patch"
	files, complete := patchFiles(config.Config{}, "/w", patch)
	if !complete || !slices.Equal(files, []string{"a.go", "b.go", "/srv/prive/c", "d"}) {
		t.Fatalf("%v %v", files, complete)
	}
	files, complete = patchFiles(config.Config{Excludes: []string{"/srv/prive"}}, "/w", patch)
	if complete || !slices.Equal(files, []string{"a.go", "b.go", "d"}) {
		t.Fatalf("exclusion : %v %v", files, complete)
	}
}

func TestReviewablePatch(t *testing.T) {
	try := func(p string, extra ...string) (map[string]any, bool) {
		in := map[string]any{"command": p}
		for _, k := range extra {
			in[k] = "x"
		}
		return reviewablePatch(p, in, patchInput([]string{"a"}, p))
	}
	long := "*** Begin Patch\n*** Add File: a\n" + strings.Repeat("+une ligne de texte <b>\n", 200) + "*** End Patch"
	out, ok := try(long)
	if !ok {
		t.Fatal("patch de taille moyenne refusé")
	}
	var b strings.Builder
	for _, c := range out["patch"].([]any) {
		b.WriteString(c.(string))
	}
	if b.String() != long || len(out["patch"].([]any)) < 2 {
		t.Fatal("patch reconstruit différent")
	}
	for name, p := range map[string]string{
		"vide": "", "secret": "+DB_PASS=exemple_secret", "option secrète": "+--password exemple_secret", "contexte": " DB_PASS=exemple_secret", "retiré": "-DB_PASS=exemple_secret", "masque": "+" + redact.Mask, "invisible": "+a\u202eb",
		"contrôle": "+a\x1b[2J", "trop long": strings.Repeat("+ligne\n", 2000), "ligne trop longue": "+" + strings.Repeat("x", 2001),
	} {
		if _, ok := try(p); ok {
			t.Errorf("%s : décision distante", name)
		}
	}
	if _, ok := try("+a", "workdir"); ok {
		t.Error("champ inconnu accepté")
	}
}

type recorder struct {
	*httptest.Server
	bodies chan string
}

func record(t *testing.T) recorder {
	r := recorder{bodies: make(chan string, 20)}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		if q.Method == http.MethodPost {
			r.bodies <- string(b)
		}
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(r.Close)
	return r
}

func TestLimite(t *testing.T) {
	t.Setenv("PROJVIEW_DISABLE", "0")
	srv := record(t)
	dir := t.TempDir()
	var queued []string
	old := Queue
	Queue = func(thread, msg string) error { queued = append(queued, thread+"|"+msg); return nil }
	sleep = func(time.Duration) {}
	defer func() { Queue, sleep = old, time.Sleep }()
	raw, err := os.ReadFile("../../../tests/fixtures/codex/limit.json")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 22, 9, 35, 30, 0, time.UTC)
	o := hook.Options{Cfg: config.Config{Machine: "t", Token: "t", URL: srv.URL}, Queue: queue.New(filepath.Join(dir, "queue")),
		ResumeDir: filepath.Join(dir, "resume"), Now: func() time.Time { return start }}
	run := func(change map[string]any) {
		var ev map[string]any
		_ = json.Unmarshal(raw, &ev)
		ev["cwd"] = dir
		for k, v := range change {
			ev[k] = v
		}
		b, _ := json.Marshal(ev)
		Run(strings.NewReader(string(b)), io.Discard, o, true)
	}
	// Réponse réussie, autre erreur, sous-agent : rien ne part.
	run(map[string]any{"status": "completed", "error": nil})
	run(map[string]any{"error": "stream disconnected"})
	run(map[string]any{"agent_id": "a1"})
	if len(srv.bodies) != 0 {
		t.Fatal("envoi inattendu : ", <-srv.bodies)
	}
	// Limite sans reprise : un StopFailure, pas de relance.
	run(nil)
	if len(srv.bodies) != 1 || len(queued) != 0 {
		t.Fatalf("%d envois, relances %v", len(srv.bodies), queued)
	}
	body := <-srv.bodies
	for _, want := range []string{"codex-demo-01", "StopFailure", "rate_limit", "resets Dec 22, 10:35am (UTC)"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q absent de %s", want, body)
		}
	}
	// Avec la reprise : annonce, réveil, puis codex queue.
	o.Cfg.CodexAutoResume = true
	o.Now = clock(start)
	run(nil)
	if len(queued) != 1 || !strings.HasPrefix(queued[0], "demo-01|La limite d'usage est levée") {
		t.Fatalf("relances : %v", queued)
	}
	for _, want := range []string{"StopFailure", `"planned"`, `"fired"`} {
		if b := <-srv.bodies; !strings.Contains(b, want) {
			t.Errorf("%s attendu dans %s", want, b)
		}
	}
	if _, err := os.Stat(waitFile(o.ResumeDir, "codex-demo-01")); !os.IsNotExist(err) {
		t.Error("attente non retirée")
	}
	// Une réponse réussie annule l'attente en cours.
	if err := os.WriteFile(waitFile(o.ResumeDir, "codex-demo-01"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(map[string]any{"status": "completed", "error": nil})
	if _, err := os.Stat(waitFile(o.ResumeDir, "codex-demo-01")); !os.IsNotExist(err) {
		t.Error("attente gardée après une réponse réussie")
	}
}

// clock renvoie start aux premiers appels (annonce de la reprise), puis une
// heure postérieure à la levée.
func clock(start time.Time) func() time.Time {
	n := 0
	return func() time.Time {
		if n++; n > 5 {
			return start.Add(2 * time.Hour)
		}
		return start
	}
}
