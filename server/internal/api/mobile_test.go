package api

import (
	"bytes"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/store"
)

const mobileTok = "jeton-mobile-de-test-89ab-0123456789"

// go test ./server/internal/api -run TestMobileFixture -update-fixtures
var updateFixtures = flag.Bool("update-fixtures", false, "réécrit tests/fixtures/mobile-summary.json")

func pct(v float64) *float64 { return &v }

// mobileCases couvre chaque forme du contrat : attentes, limite avec et sans
// reprise, reprise annulée, worktree, Codex, projet sans nom.
func mobileCases() []store.Session {
	return []store.Session{
		{ID: "4d2c1b0a-9f8e-4d7c-b6a5-4f3e2d1c0b9a", ProjectName: "projview", State: "idle", ContextPct: pct(35),
			TokensIn: 95000, CostUSD: 1.154, StartedAt: "2026-12-21T08:00:00.000Z", LastEventAt: "2026-12-21T10:20:03.456Z"},
		{ID: "7a6b5c4d-1111-4222-8333-944455566677", ProjectName: "projview", Branch: "worktree-essai", Worktree: true, RemoteID: "session_01ExempleAbCdEfGhIjKlMn",
			State: "working", ContextPct: pct(12.34), TokensIn: 1, TokensOut: 20, CacheRead: 300, CacheWrite: 4000, CostUSD: 0.5,
			StartedAt: "2026-12-21T10:10:00.000Z", LastEventAt: "2026-12-21T10:29:59.000Z"},
		{ID: "codex-019b2a7e-5c4d-7e10-8f3a-2b6c9d0e1f23", Cwd: "/home/dev/site-vitrine/", State: "working", ContextPct: pct(18),
			TokensIn: 41200, CostUSD: 9, StartedAt: "2026-12-21T10:05:00.000Z", LastEventAt: "2026-12-21T10:29:58.000Z"},
		{ID: "8e1f0a3b-2c4d-4e5f-9a6b-7c8d9e0f1a2b", ProjectName: "outils-maison", State: "limited", ContextPct: pct(81),
			TokensIn: 402118, CostUSD: 7.9, StartedAt: "2026-12-21T07:40:00.000Z", LastEventAt: "2026-12-21T09:58:12.000Z",
			LimitedUntil: "2026-12-21T12:00:00.000Z", ResumeAt: "2026-12-21T12:01:00.000Z"},
		{ID: "9f2e1d0c-3b4a-4968-8776-655443322110", ProjectName: "archives", State: "limited",
			TokensIn: 1000, StartedAt: "2026-12-21T07:00:00.000Z", LastEventAt: "2026-12-21T09:50:00.000Z",
			LimitedUntil: "2026-12-21T12:00:00.000Z", ResumeAt: "2026-12-21T12:01:00.000Z", AutoresumeCancelled: true},
		{ID: "a1b2c3d4-5e6f-4071-8293-a4b5c6d7e8f9", ProjectName: "documentation", State: "idle", PinnedAt: "2026-12-20T10:00:00.000Z",
			StartedAt: "2026-12-21T06:00:00.000Z", LastEventAt: "2026-12-21T10:05:00.000Z"},
		{ID: "0b7c2f4e-6a1d-4c39-9e2a-5f8d1b3c7a90", ProjectName: "projview", State: "waiting", WaitingReason: "permission",
			WaitingDetail: "Bash : rm -rf secret", LastPrompt: "prompt secret", Machine: "vm-secret", Cwd: "/home/secret/projview",
			ContextPct: pct(62.5), TokensIn: 184230, CostUSD: 3.42, StartedAt: "2026-12-21T09:12:00.000Z", LastEventAt: "2026-12-21T10:29:41.000Z"},
		{ID: "ferme", State: "closed", PinnedAt: "2026-12-20T10:00:00.000Z", LastEventAt: "2026-12-21T10:29:00.000Z"},
		{ID: "silencieuse", State: "silent", LastEventAt: "2026-12-21T09:00:00.000Z"},
	}
}

var mobileNow = time.Date(2026, 12, 21, 11, 30, 0, 123456789, time.FixedZone("CET", 3600))

func TestMobileFixture(t *testing.T) {
	m := buildMobile(mobileCases(), 2, mobileNow)
	ids := []string{}
	for _, s := range m.Sessions {
		ids = append(ids, s.ID[:4])
	}
	// À traiter (attente, puis limite à la reprise annulée), épinglée, en pause, au travail, au repos.
	if want := []string{"0b7c", "9f2e", "a1b2", "8e1f", "7a6b", "code", "4d2c"}; !slices.Equal(ids, want) || m.Active != 7 {
		t.Fatalf("ordre %v, attendu %v ; actives %d", ids, want, m.Active)
	}
	raw, err := encodeMobile(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"secret", "/home", ".456Z", "cwd", "prompt", "machine", "detail"} {
		if bytes.Contains(raw, []byte(bad)) {
			t.Errorf("%q dans le résumé : %s", bad, raw)
		}
	}
	var got bytes.Buffer
	if err := json.Indent(&got, raw, "", "  "); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "..", "tests", "fixtures", "mobile-summary.json")
	if *updateFixtures {
		if err := os.WriteFile(path, got.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Fatalf("tests/fixtures/mobile-summary.json a changé : prévenir l'app iOS, puis -update-fixtures\n%s", got.String())
	}
}

func TestMobileFields(t *testing.T) {
	by := map[string]mobileSession{}
	for _, s := range buildMobile(mobileCases(), 2, mobileNow).Sessions {
		by[s.ID[:4]] = s
	}
	if s := by["code"]; s.Agent != "codex" || s.CostUSD != 0 || s.Project != "site-vitrine" {
		t.Errorf("codex : %+v", s)
	}
	if s := by["7a6b"]; s.Branch != "worktree-essai" || s.Tokens != 4021 || *s.ContextPct != 12.3 {
		t.Errorf("worktree : %+v", s)
	}
	if s := by["8e1f"]; s.LimitedUntil != "2026-12-21T12:00:00Z" || s.ResumeAt != "2026-12-21T12:01:00Z" {
		t.Errorf("limite : %+v", s)
	}
	if s := by["9f2e"]; s.LimitedUntil == "" || s.ResumeAt != "" {
		t.Errorf("reprise annulée : %+v", s)
	}
	for cwd, want := range map[string]string{"": "?", "/": "?", `C:\Users\dev\appli`: "appli", "/a/" + strings.Repeat("é", 50): strings.Repeat("é", 39) + "…"} {
		if got := mobileProject(store.Session{Cwd: cwd}); got != want {
			t.Errorf("projet de %q : %q", cwd, got)
		}
	}
	// Dates manquantes : l'app exige started_at et last_event_at.
	if s := toMobile(store.Session{ID: "x"}, mobileNow); s.StartedAt != "2026-12-21T10:30:00Z" || s.LastEventAt != s.StartedAt || s.State != "unknown" {
		t.Errorf("dates manquantes : %+v", s)
	}
}

func TestMobileSize(t *testing.T) {
	full := func(name string) []store.Session {
		var l []store.Session
		for range 12 {
			l = append(l, store.Session{ID: "4d2c1b0a-9f8e-4d7c-b6a5-4f3e2d1c0b9a", RemoteID: "session_01ExempleAbCdEfGhIjKlMn", ProjectName: name, Branch: name, Worktree: true,
				State: "limited", ContextPct: pct(100), TokensIn: 1_234_567_890, StartedAt: "2026-12-21T07:40:00.000Z",
				LastEventAt: "2026-12-21T09:58:12.000Z", LimitedUntil: "2026-12-21T12:00:00.000Z", ResumeAt: "2026-12-21T12:01:00.000Z",
				PinnedAt: "2026-12-20T10:00:00.000Z"})
		}
		return l
	}
	for name, want := range map[string]int{strings.Repeat("a", 40): MaxMobileSessions, strings.Repeat("🚀", 60): 0} {
		raw, err := encodeMobile(buildMobile(full(name), 12, mobileNow))
		if err != nil {
			t.Fatal(err)
		}
		var m mobileSummary
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if len(raw) >= MaxMobileBytes || m.Active != 12 || m.Waiting != 12 || len(m.Sessions) == 0 {
			t.Errorf("%d octets, %d sessions, %+v", len(raw), len(m.Sessions), m)
		}
		if want > 0 && len(m.Sessions) != want {
			t.Errorf("%d sessions, attendu %d", len(m.Sessions), want)
		}
	}
}

func TestMobileAccess(t *testing.T) {
	off := newTestServer(t)
	if code, _ := do(t, "GET", off.URL+"/api/mobile/summary", readTok, nil); code != 404 {
		t.Fatalf("sans jeton configuré : %d", code)
	}

	ts := newTestServerWith(t, func(s *Server) { s.MobileToken = mobileTok })
	u := ts.URL + "/api/mobile/summary"
	for _, tok := range []string{"", readTok, writeTok, mobileTok + "x"} {
		if code, _ := do(t, "GET", u, tok, nil); code != 401 {
			t.Errorf("jeton %q : %d", tok, code)
		}
	}
	// Cookie de l'interface : valable ailleurs, refusé ici.
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	resp, err := c.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"token":"`+readTok+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if code, _ := pinReq(t, c, "GET", ts.URL+"/api/sessions", nil); code != 200 {
		t.Fatalf("cookie : %d", code)
	}
	if code, _ := pinReq(t, c, "GET", u, nil); code != 401 {
		t.Errorf("cookie de l'interface accepté : %d", code)
	}
	// Le jeton mobile n'ouvre rien d'autre.
	for _, p := range []string{"/api/sessions", "/api/history", "/api/badge", "/api/events", "/api/stream", "/api/me"} {
		if code, _ := do(t, "GET", ts.URL+p, mobileTok, nil); code != 401 {
			t.Errorf("%s avec le jeton mobile : %d", p, code)
		}
	}
	if code, _ := do(t, "POST", ts.URL+"/api/events", mobileTok, []byte("{}")); code != 401 {
		t.Errorf("écriture avec le jeton mobile : %d", code)
	}

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	postAt(t, ts.URL, "travaille", "UserPromptSubmit", now.Add(-time.Minute))
	postAt(t, ts.URL, "echoue", "PermissionRequest", now.Add(-time.Minute))
	postAt(t, ts.URL, "fermee", "SessionStart", now.Add(-2*time.Minute))
	postAt(t, ts.URL, "fermee", "SessionEnd", now.Add(-time.Minute))
	code, m := do(t, "GET", u, mobileTok, nil)
	_, badge := do(t, "GET", ts.URL+"/api/badge", readTok, nil)
	list, _ := m["sessions"].([]any)
	if code != 200 || m["active"] != float64(2) || m["waiting"] != badge["todo"] || m["waiting"] != float64(1) || len(list) != 2 {
		t.Fatalf("%d %v (badge %v)", code, m, badge)
	}
	if first := list[0].(map[string]any); first["id"] != "echoue" || first["waiting_kind"] != "permission" || first["project"] != "x" {
		t.Fatalf("%v", first)
	}
}

func TestMobileAppExpiry(t *testing.T) {
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "e.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	s := &Server{Store: st, WriteToken: writeTok, ReadToken: readTok, MobileToken: mobileTok, Now: func() time.Time { return now }}
	h := s.Handler()
	read := func(token, expires string, want int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/mobile/summary", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		if expires != "" {
			r.Header.Set("X-Projview-App-Expires", expires)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%q : %d", expires, w.Code)
		}
	}
	known := func(want time.Time) {
		t.Helper()
		if at, _, err := st.AppExpiry(t.Context()); err != nil || !at.Equal(want) {
			t.Fatalf("échéance %s, attendu %s (%v)", at, want, err)
		}
	}
	read(readTok, "2027-01-02T12:05:00Z", 401)
	for _, bad := range []string{"", "demain", "2026-12-25T10:57:16Z", "2028-06-01T00:00:00Z"} {
		read(mobileTok, bad, 200)
	}
	known(time.Time{})
	first := time.Date(2027, 1, 2, 12, 5, 0, 0, time.UTC)
	read(mobileTok, "2027-01-02T12:05:00Z", 200)
	known(first)
	read(mobileTok, "2027-01-02T12:05:40Z", 200) // profil des widgets
	read(mobileTok, "", 200)
	known(first)
	read(mobileTok, "2027-01-08T09:00:00Z", 200)
	known(time.Date(2027, 1, 8, 9, 0, 0, 0, time.UTC))
}
