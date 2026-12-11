package statusline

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
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/usagedata"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "statusline", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type server struct {
	mu     sync.Mutex
	events []json.RawMessage
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var b hookdata.Batch
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &b)
	s.mu.Lock()
	for _, e := range b.Events {
		s.events = append(s.events, e.Event)
	}
	s.mu.Unlock()
	_, _ = w.Write([]byte(`{"accepted":1}`))
}

func (s *server) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

func opts(t *testing.T, url string) Options {
	dir := t.TempDir()
	return Options{
		Dir: filepath.Join(dir, "sl"),
		Hook: hook.Options{
			Cfg:    config.Config{URL: url, Token: "jeton-test", Machine: "vm", User: "dev"},
			Log:    &hook.Logger{Path: filepath.Join(dir, "hook.log")},
			Getenv: func(string) string { return "" },
		},
	}
}

func TestLineAndSnapshot(t *testing.T) {
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o := opts(t, ts.URL)
	var out bytes.Buffer
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if got := out.String(); got != "projview · ctx 9 % · 0,01 $ · Haiku 5.5\n" {
		t.Errorf("ligne : %q", got)
	}
	if srv.count() != 1 {
		t.Fatalf("%d envois", srv.count())
	}
	st, err := usagedata.ParseStatus(srv.events[0])
	if err != nil {
		t.Fatalf("instantané invalide pour le serveur : %v", err)
	}
	if st.ContextTokens != 34520 || st.ContextWindow != 1_000_000 || *st.UsedPct != 9 || st.FiveHour == nil || st.Version != "2.1.345" {
		t.Errorf("instantané : %+v", st)
	}
	// Moins de 5 s plus tard : pas de nouvel envoi.
	out.Reset()
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if srv.count() != 1 || out.Len() == 0 {
		t.Errorf("limite d'envoi : %d envois", srv.count())
	}
	// Plus de 5 s plus tard : envoi.
	later := time.Now().Add(6 * time.Second)
	o.Hook.Now = func() time.Time { return later }
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if srv.count() != 2 {
		t.Errorf("après 6 s : %d envois", srv.count())
	}
}

func TestBeginningAndGarbage(t *testing.T) {
	var out bytes.Buffer
	o := opts(t, "")
	Run(bytes.NewReader(fixture(t, "01-debut.json")), &out, o)
	if got := out.String(); got != "projview · Haiku 5.5\n" {
		t.Errorf("début : %q", got)
	}
	out.Reset()
	Run(strings.NewReader("pas du json"), &out, o)
	if got := out.String(); got != "projview\n" {
		t.Errorf("entrée invalide : %q", got)
	}
}

func TestServerHangsStillFast(t *testing.T) {
	block := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer ts.Close()
	defer close(block)
	o := opts(t, ts.URL)
	var out bytes.Buffer
	start := time.Now()
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if d := time.Since(start); d > 1200*time.Millisecond {
		t.Errorf("durée : %v", d)
	}
	if out.Len() == 0 {
		t.Error("rien d'affiché")
	}
}

func TestDeadServerAndDisabled(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	_ = l.Close()
	o := opts(t, "http://"+addr)
	var out bytes.Buffer
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if out.Len() == 0 {
		t.Error("rien d'affiché")
	}
	srv := &server{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	o = opts(t, ts.URL)
	o.Hook.Getenv = func(k string) string {
		if k == "PROJVIEW_DISABLE" {
			return "1"
		}
		return ""
	}
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	o = opts(t, ts.URL)
	o.Hook.Cfg.Excludes = []string{"/home/dev"}
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if srv.count() != 0 {
		t.Errorf("envoyé malgré PROJVIEW_DISABLE ou l'exclusion : %d", srv.count())
	}
}

func TestWrapped(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("sh absent")
	}
	o := opts(t, "")
	o.Wrap = `printf 'barre: '; grep -c session_id`
	var out bytes.Buffer
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if got := out.String(); got != "barre: 1\n" {
		t.Errorf("barre enveloppée : %q", got)
	}
	// Barre enveloppée en échec ou trop lente : ligne projview.
	o.Wrap = "exit 3"
	out.Reset()
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if !strings.HasPrefix(out.String(), "projview") {
		t.Errorf("échec : %q", out.String())
	}
	o.Wrap = "sleep 5"
	out.Reset()
	start := time.Now()
	Run(bytes.NewReader(fixture(t, "02-apres-outil.json")), &out, o)
	if d := time.Since(start); d > 1500*time.Millisecond || !strings.HasPrefix(out.String(), "projview") {
		t.Errorf("trop lente : %v %q", d, out.String())
	}
}
