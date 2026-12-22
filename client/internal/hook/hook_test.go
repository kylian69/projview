package hook

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/client/internal/transcript"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/usagedata"
)

// fakeServer enregistre les lots reçus.
type fakeServer struct {
	mu      sync.Mutex
	batches [][]hookdata.Envelope
	status  int
	auth    string
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = r.Header.Get("Authorization")
	var b hookdata.Batch
	raw, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(raw, &b); err != nil || r.URL.Path != "/api/events/batch" {
		w.WriteHeader(400)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	f.batches = append(f.batches, b.Events)
	_, _ = w.Write([]byte(`{"accepted":1,"duplicates":0,"rejected":[]}`))
}

func (f *fakeServer) all() []hookdata.Envelope {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []hookdata.Envelope
	for _, b := range f.batches {
		out = append(out, b...)
	}
	return out
}

func fixture(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func opts(t *testing.T, url string) Options {
	t.Helper()
	dir := t.TempDir()
	return Options{
		Cfg:    config.Config{URL: url, Token: "jeton-test", Machine: "vm", User: "dev"},
		Queue:  queue.New(filepath.Join(dir, "queue")),
		Log:    &Logger{Path: filepath.Join(dir, "hook.log")},
		Getenv: func(string) string { return "" },
	}
}

// deadURL renvoie une adresse où rien n'écoute.
func deadURL(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return "http://" + addr
}

func TestSendNowWithSecretMasked(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	ev := `{"session_id":"s1","hook_event_name":"PreToolUse","cwd":"/home/dev/p","tool_name":"Bash",
		"tool_input":{"command":"mysql --password=tres-secret-42"}}`
	Run(strings.NewReader(ev), o)
	got := fs.all()
	if len(got) != 1 || fs.auth != "Bearer jeton-test" {
		t.Fatalf("%d envois, auth %q", len(got), fs.auth)
	}
	e := got[0]
	if e.UID == "" || e.Machine != "vm" || e.User != "dev" || !strings.HasSuffix(e.SentAt, "Z") {
		t.Errorf("enveloppe : %+v", e)
	}
	if strings.Contains(string(e.Event), "tres-secret-42") {
		t.Errorf("secret envoyé : %s", e.Event)
	}
	if o.Queue.Len() != 0 {
		t.Error("file non vide")
	}
}

func TestServerDownThenUp(t *testing.T) {
	o := opts(t, deadURL(t))
	names := []string{"permission/07-UserPromptSubmit.json", "permission/08-PreToolUse.json", "permission/09-PermissionRequest.json"}
	for _, n := range names {
		start := time.Now()
		Run(strings.NewReader(fixture(t, n)), o)
		if d := time.Since(start); d > time.Second {
			t.Errorf("serveur coupé : %v", d)
		}
	}
	if o.Queue.Len() != 3 {
		t.Fatalf("file : %d", o.Queue.Len())
	}
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o.Cfg.URL = srv.URL
	Run(strings.NewReader(fixture(t, "permission/11-PostToolUse.json")), o)
	got := fs.all()
	if len(got) != 4 || o.Queue.Len() != 0 {
		t.Fatalf("%d reçus, %d en file", len(got), o.Queue.Len())
	}
	want := []string{"UserPromptSubmit", "PreToolUse", "PermissionRequest", "PostToolUse"}
	uids := map[string]bool{}
	for i, e := range got {
		var m map[string]any
		_ = json.Unmarshal(e.Event, &m)
		if m["hook_event_name"] != want[i] {
			t.Errorf("ordre : %d = %v", i, m["hook_event_name"])
		}
		uids[e.UID] = true
	}
	if len(uids) != 4 {
		t.Error("uid en double")
	}
	// L'horodatage est celui de la capture, pas celui de l'envoi.
	if got[0].SentAt >= got[3].SentAt {
		t.Errorf("horodatages : %s / %s", got[0].SentAt, got[3].SentAt)
	}
}

func TestHangingServerWithinBudget(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	o := opts(t, srv.URL) // délai réel : Budget (2 s)
	start := time.Now()
	Run(strings.NewReader(fixture(t, "permission/12-Stop.json")), o)
	if d := time.Since(start); d > 2100*time.Millisecond {
		t.Fatalf("durée %v", d)
	}
	if o.Queue.Len() != 1 {
		t.Fatal("événement perdu")
	}
}

func TestNothingSent(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	ev := fixture(t, "permission/12-Stop.json") // cwd : /home/dev/exemple
	cases := map[string]func(*Options) string{
		"vide":          func(*Options) string { return "" },
		"JSON invalide": func(*Options) string { return "{pas du json" },
		"tableau":       func(*Options) string { return "[1,2]" },
		"sans session":  func(*Options) string { return `{"hook_event_name":"Stop"}` },
		"PROJVIEW_DISABLE=1": func(o *Options) string {
			o.Getenv = func(k string) string {
				if k == "PROJVIEW_DISABLE" {
					return "1"
				}
				return ""
			}
			return ev
		},
		"dossier exclu": func(o *Options) string { o.Cfg.Excludes = []string{"/home/dev"}; return ev },
	}
	for name, prep := range cases {
		t.Run(name, func(t *testing.T) {
			o := opts(t, srv.URL)
			Run(strings.NewReader(prep(&o)), o)
			if o.Queue.Len() != 0 {
				t.Error("mis en file")
			}
		})
	}
	if n := len(fs.all()); n != 0 {
		t.Fatalf("%d envois", n)
	}
}

func TestUnauthorizedKeepsQueueAndBadRequestDrops(t *testing.T) {
	fs := &fakeServer{status: 401}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	Run(strings.NewReader(fixture(t, "permission/12-Stop.json")), o)
	if o.Queue.Len() != 1 {
		t.Fatal("événement perdu sur 401")
	}
	log, _ := os.ReadFile(o.Log.Path)
	if !strings.Contains(string(log), "401") || strings.Contains(string(log), "jeton-test") {
		t.Fatalf("journal : %s", log)
	}
	fs.mu.Lock()
	fs.status = 400
	fs.mu.Unlock()
	Run(strings.NewReader(fixture(t, "permission/12-Stop.json")), o)
	if o.Queue.Len() != 0 {
		t.Fatal("lot refusé en bloc gardé en file")
	}
}

func TestNotConfiguredQueues(t *testing.T) {
	o := opts(t, "")
	o.Cfg.Token = ""
	Run(strings.NewReader(fixture(t, "permission/12-Stop.json")), o)
	if o.Queue.Len() != 1 {
		t.Fatal("événement perdu sans configuration")
	}
}

func TestFlush(t *testing.T) {
	o := opts(t, deadURL(t))
	for range 3 {
		Run(strings.NewReader(fixture(t, "permission/12-Stop.json")), o)
	}
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o.Cfg.URL = srv.URL
	if n, err := Flush(t.Context(), o); err != nil || n != 1 || o.Queue.Len() != 0 || len(fs.all()) != 3 {
		t.Fatalf("n=%d err=%v file=%d reçus=%d", n, err, o.Queue.Len(), len(fs.all()))
	}
}

// transcriptCopy copie la transcription de fixture et renvoie son chemin.
func transcriptCopy(t *testing.T) string {
	t.Helper()
	const sid = "00000000-0000-4000-8000-000000000020"
	src := filepath.Join("..", "..", "..", "tests", "fixtures", "transcripts", sid+".jsonl")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), sid+".jsonl")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func countTypes(envs []hookdata.Envelope) map[string]int {
	n := map[string]int{}
	for _, e := range envs {
		var m map[string]any
		_ = json.Unmarshal(e.Event, &m)
		n[m["hook_event_name"].(string)]++
	}
	return n
}

func TestHookSendsTranscriptUsage(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	o.Transcripts = &transcript.Reader{Dir: filepath.Join(t.TempDir(), "tr")}
	p := transcriptCopy(t)
	ev := `{"session_id":"00000000-0000-4000-8000-000000000020","hook_event_name":"Stop","cwd":"/home/dev/p","transcript_path":` + jsonStr(p) + `}`
	Run(strings.NewReader(ev), o)
	n := countTypes(fs.all())
	if n["Stop"] != 1 || n["projview:usage"] != 8 || n["projview:compact"] != 1 {
		t.Fatalf("envoyés : %v", n)
	}
	// Second appel : seulement le nouvel événement.
	Run(strings.NewReader(strings.Replace(ev, "Stop", "UserPromptSubmit", 1)), o)
	n = countTypes(fs.all())
	if n["projview:usage"] != 8 || n["UserPromptSubmit"] != 1 {
		t.Fatalf("relecture : %v", n)
	}
	// Événement qui ne déclenche pas de lecture.
	Run(strings.NewReader(strings.Replace(ev, "Stop", "PreToolUse", 1)), o)
	if n := countTypes(fs.all()); len(fs.all()) != 12 {
		t.Fatalf("PreToolUse : %v", n)
	}
}

func TestHookTranscriptQueuedWhenDown(t *testing.T) {
	o := opts(t, deadURL(t))
	o.Transcripts = &transcript.Reader{Dir: filepath.Join(t.TempDir(), "tr")}
	p := transcriptCopy(t)
	ev := `{"session_id":"00000000-0000-4000-8000-000000000020","hook_event_name":"Stop","cwd":"/home/dev/p","transcript_path":` + jsonStr(p) + `}`
	Run(strings.NewReader(ev), o)
	if o.Queue.Len() != 10 {
		t.Fatalf("file : %d", o.Queue.Len())
	}
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o.Cfg.URL = srv.URL
	Run(strings.NewReader(strings.Replace(ev, "Stop", "PostToolUse", 1)), o)
	n := countTypes(fs.all())
	if n["projview:usage"] != 8 || n["Stop"] != 1 || n["PostToolUse"] != 1 || o.Queue.Len() != 0 {
		t.Fatalf("après reprise : %v, file %d", n, o.Queue.Len())
	}
}

// À Stop, la réponse finale est écrite après le déclenchement du hook : le
// hook l'attend au lieu de la laisser pour le prompt suivant.
func TestHookStopWaitsForLateWrite(t *testing.T) {
	// Sans attente, le dernier message manque (témoin) ; avec, il est envoyé.
	if n := stopWithLateWrite(t, 0); n != 7 {
		t.Fatalf("témoin sans attente : %d messages", n)
	}
	if n := stopWithLateWrite(t, time.Second); n != 8 {
		t.Fatalf("avec attente : %d messages", n)
	}
}

func stopWithLateWrite(t *testing.T, settle time.Duration) int {
	t.Helper()
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	o.Transcripts = &transcript.Reader{Dir: filepath.Join(t.TempDir(), "tr")}
	o.SettleQuiet, o.SettleMax = 60*time.Millisecond, settle
	full := transcriptCopy(t)
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	// Couper avant la dernière ligne « assistant » ; l'ajouter 100 ms plus tard.
	cut := bytes.LastIndex(data, []byte(`"type":"assistant"`))
	cut = bytes.LastIndexByte(data[:cut], '\n') + 1
	if err := os.WriteFile(full, data[:cut], 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(100 * time.Millisecond)
		_ = os.WriteFile(full, data, 0o600)
	}()
	defer func() { <-done }()
	ev := `{"session_id":"00000000-0000-4000-8000-000000000020","hook_event_name":"Stop","cwd":"/home/dev/p","transcript_path":` + jsonStr(full) + `}`
	Run(strings.NewReader(ev), o)
	return countTypes(fs.all())["projview:usage"]
}

func TestAnalyseAutoAtSessionEnd(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	var got []string
	run := func(event string, auto bool, excluded bool) {
		o := opts(t, srv.URL)
		o.Cfg.AnalyseAuto = auto
		if excluded {
			o.Cfg.Excludes = []string{"/home/dev"}
		}
		o.Analyse = func(cwd string) error { got = append(got, cwd); return nil }
		Run(strings.NewReader(`{"session_id":"s1","hook_event_name":"`+event+`","cwd":"/home/dev/p"}`), o)
	}
	run("SessionEnd", false, false) // désactivée par défaut
	run("Stop", true, false)        // seulement à SessionEnd
	run("SessionEnd", true, true)   // dossier exclu
	if len(got) != 0 {
		t.Fatalf("analyse lancée à tort : %v", got)
	}
	run("SessionEnd", true, false)
	if len(got) != 1 || got[0] != "/home/dev/p" {
		t.Fatalf("analyse : %v", got)
	}
}

// jsonStr encode une chaîne JSON : les chemins Windows contiennent des \.
func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestHookSendsTranscriptHealth(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	o.Transcripts = &transcript.Reader{Dir: filepath.Join(t.TempDir(), "tr")}
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "transcripts", "format-change.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "00000000-0000-4000-8000-000000000020.jsonl")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	ev := `{"session_id":"00000000-0000-4000-8000-000000000020","hook_event_name":"Stop","cwd":"/home/dev/p","transcript_path":` + jsonStr(p) + `}`
	Run(strings.NewReader(ev), o)
	var health *usagedata.Health
	for _, e := range fs.all() {
		if h, err := usagedata.ParseHealth(e.Event); err == nil {
			health = &h
		}
	}
	if health == nil || health.Unreadable != 3 || health.Read != 1 || health.Version != "2.1.345" {
		t.Fatalf("santé : %+v (envoyés %v)", health, countTypes(fs.all()))
	}
}

func TestRemoteIDSent(t *testing.T) {
	fs := &fakeServer{}
	srv := httptest.NewServer(fs)
	defer srv.Close()
	o := opts(t, srv.URL)
	o.SessionsDir = t.TempDir()
	const id = "session_01ExempleAbCdEfGhIjKlMn"
	file := filepath.Join(o.SessionsDir, "42.json")
	if err := os.WriteFile(file, []byte(`{"sessionId":"s1","bridgeSessionId":"`+id+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ session, event, want string }{
		{"s1", "SessionStart", id},
		{"s1", "PreToolUse", ""}, // cherché seulement après les événements de readTriggers
		{"s2", "SessionStart", ""},
	} {
		Run(strings.NewReader(`{"session_id":"`+c.session+`","hook_event_name":"`+c.event+`","cwd":"/home/dev/p"}`), o)
		got := fs.all()
		if last := got[len(got)-1]; last.RemoteID != c.want {
			t.Errorf("%s %s : %q, attendu %q", c.session, c.event, last.RemoteID, c.want)
		}
	}
	if err := os.WriteFile(file, []byte("{abîmé"), 0o600); err != nil {
		t.Fatal(err)
	}
	Run(strings.NewReader(`{"session_id":"s1","hook_event_name":"Stop","cwd":"/home/dev/p"}`), o)
	if got := fs.all(); len(got) != 4 || got[3].RemoteID != "" {
		t.Errorf("fichier abîmé : %+v", got)
	}
}
