package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/pin"
)

func permBody(t *testing.T, sid, command string, wait int) []byte {
	t.Helper()
	ev := fmt.Sprintf(`{"session_id":%q,"hook_event_name":"PermissionRequest","cwd":"/home/dev/p/sous","tool_name":"Bash","tool_input":{"command":%q}}`, sid, command)
	b, _ := json.Marshal(map[string]any{"machine": "vm", "wait_s": wait, "event": json.RawMessage(ev)})
	return b
}

// uiDo fait une écriture de l'interface (jeton de lecture, en-tête X-Projview).
func uiDo(t *testing.T, method, url string, body []byte, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+readTok)
	req.Header.Set(HeaderUIWrite, "1")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestPermissionsAPI(t *testing.T) {
	ts := newTestServer(t)
	code, m := do(t, "POST", ts.URL+"/api/projects", writeTok, snapshotEnv(t, true, "x"))
	if code != 200 {
		t.Fatalf("enregistrement : %d %v", code, m)
	}
	pid := int64(m["id"].(float64))
	secret := "ghp_" + strings.Repeat("d", 36)
	post := func(sid string) (int, map[string]any) {
		return do(t, "POST", ts.URL+"/api/permissions", writeTok, permBody(t, sid, "rm -rf build && echo "+secret, 600))
	}
	wait := func(id string) string {
		_, m := do(t, "GET", ts.URL+"/api/permissions/"+id+"/wait?timeout=0", writeTok, nil)
		s, _ := m["status"].(string)
		return s
	}

	// Droits et validation.
	if code, _ := do(t, "POST", ts.URL+"/api/permissions", readTok, permBody(t, "s1", "ls", 600)); code != 401 {
		t.Fatalf("jeton de lecture : %d", code)
	}
	for _, b := range [][]byte{permBody(t, "s1", "ls", 5), permBody(t, "s1", "ls", 3600),
		[]byte(`{"machine":"vm","wait_s":60,"event":{"session_id":"s1","hook_event_name":"Stop"}}`),
		[]byte(`{"machine":"vm","wait_s":60,"inconnu":1,"event":{}}`)} {
		if code, m := do(t, "POST", ts.URL+"/api/permissions", writeTok, b); code != 400 {
			t.Fatalf("corps invalide accepté : %d %v (%s)", code, m, b)
		}
	}

	// Fonction coupée par défaut : réponse immédiate, rien d'enregistré.
	if code, m := post("s1"); code != 200 || m["status"] != "disabled" {
		t.Fatalf("projet non activé : %d %v", code, m)
	}
	pr := fmt.Sprintf("%s/api/projects/%d/remote-permissions", ts.URL, pid)
	if code, _ := do(t, "PUT", pr, readTok, nil); code != 403 {
		t.Fatalf("activation sans X-Projview : %d", code)
	}
	if code, m := uiDo(t, "PUT", pr, nil, nil); code != 200 || m["remote_permissions"] != true {
		t.Fatalf("activation : %d %v", code, m)
	}
	if _, m := do(t, "GET", fmt.Sprintf("%s/api/projects/%d", ts.URL, pid), readTok, nil); m["project"].(map[string]any)["remote_permissions"] != true {
		t.Fatalf("projet : %v", m["project"])
	}

	// Demande, liste masquée, réponse depuis le tunnel, réponse en double refusée.
	code, m = post("s1")
	if code != 201 || m["status"] != "pending" {
		t.Fatalf("demande : %d %v", code, m)
	}
	id := m["id"].(string)
	_, m = do(t, "GET", ts.URL+"/api/permissions", readTok, nil)
	list := m["permissions"].([]any)
	if len(list) != 1 {
		t.Fatalf("liste : %v", m)
	}
	p := list[0].(map[string]any)
	if p["project_id"] != float64(pid) || p["tool"] != "Bash" || strings.Contains(fmt.Sprint(p), secret) || !strings.Contains(p["summary"].(string), "rm -rf build") {
		t.Fatalf("demande listée : %v", p)
	}
	if wait(id) != "pending" {
		t.Fatal("attente : pas pending")
	}
	if code, _ := do(t, "GET", ts.URL+"/api/permissions/"+id+"/wait?timeout=0", readTok, nil); code != 401 {
		t.Fatalf("attente avec le jeton de lecture : %d", code)
	}
	if code, _ := uiDo(t, "PUT", ts.URL+"/api/permissions/"+id, []byte(`{"decision":"peut-être"}`), nil); code != 400 {
		t.Fatalf("décision invalide : %d", code)
	}
	if code, _ := uiDo(t, "PUT", ts.URL+"/api/permissions/"+id, []byte(`{"decision":"allow"}`), map[string]string{"Origin": "https://ailleurs.example"}); code != 403 {
		t.Fatalf("origine étrangère : %d", code)
	}
	code, m = uiDo(t, "PUT", ts.URL+"/api/permissions/"+id, []byte(`{"decision":"allow","pin":"`+testPIN+`"}`), map[string]string{"X-Forwarded-Proto": "https"})
	if code != 200 || m["permission"].(map[string]any)["answered_via"] != "tunnel" {
		t.Fatalf("autorisation : %d %v", code, m)
	}
	if code, _ := uiDo(t, "PUT", ts.URL+"/api/permissions/"+id, []byte(`{"decision":"deny"}`), nil); code != 409 {
		t.Fatalf("seconde réponse : %d", code)
	}
	if s := wait(id); s != "allowed" {
		t.Fatalf("attente après réponse : %s", s)
	}

	// Une nouvelle demande clôt la précédente encore ouverte ; la réponse dans
	// la boîte de dialogue (PostToolUse) clôt la demande.
	_, m = post("s2")
	first := m["id"].(string)
	_, m = post("s2")
	second := m["id"].(string)
	if wait(first) != "expired" || wait(second) != "pending" {
		t.Fatal("une seule demande ouverte par session")
	}
	postAt(t, ts.URL, "s2", "PostToolUse", time.Date(2026, 12, 11, 10, 0, 1, 0, time.UTC))
	if s := wait(second); s != "answered_elsewhere" {
		t.Fatalf("après PostToolUse : %s", s)
	}
	if code, _ := uiDo(t, "PUT", ts.URL+"/api/permissions/"+second, []byte(`{"decision":"allow","pin":"`+testPIN+`"}`), nil); code != 409 {
		t.Fatalf("réponse à une demande close : %d", code)
	}

	// Désactivation : les demandes en attente expirent.
	_, m = post("s3")
	third := m["id"].(string)
	if code, _ := uiDo(t, "DELETE", pr, nil, nil); code != 200 {
		t.Fatalf("désactivation : %d", code)
	}
	if s := wait(third); s != "expired" {
		t.Fatalf("après désactivation : %s", s)
	}
	if code, m := post("s3"); code != 200 || m["status"] != "disabled" {
		t.Fatalf("après désactivation : %d %v", code, m)
	}
	if code, _ := do(t, "GET", ts.URL+"/api/permissions/inconnue/wait?timeout=0", writeTok, nil); code != 404 {
		t.Fatalf("demande inconnue : %d", code)
	}
}

// TestPermissionPIN : autoriser exige le PIN, refuser non ; blocage après
// pin.MaxFailures erreurs ; sans PIN configuré, autoriser est impossible (D40).
func TestPermissionPIN(t *testing.T) {
	setup := func(ts string) func(sid string) string {
		code, m := do(t, "POST", ts+"/api/projects", writeTok, snapshotEnv(t, true, "x"))
		if code != 200 {
			t.Fatalf("enregistrement : %d %v", code, m)
		}
		pr := fmt.Sprintf("%s/api/projects/%d/remote-permissions", ts, int64(m["id"].(float64)))
		if code, _ := uiDo(t, "PUT", pr, nil, nil); code != 200 {
			t.Fatalf("activation : %d", code)
		}
		return func(sid string) string {
			code, m := do(t, "POST", ts+"/api/permissions", writeTok, permBody(t, sid, "ls", 600))
			if code != 201 {
				t.Fatalf("demande : %d %v", code, m)
			}
			return m["id"].(string)
		}
	}
	answer := func(ts, id, body string) (int, map[string]any) {
		return uiDo(t, "PUT", ts+"/api/permissions/"+id, []byte(body), nil)
	}

	ts := newTestServer(t)
	if _, m := do(t, "GET", ts.URL+"/api/me", readTok, nil); m["permission_pin"] != true {
		t.Fatalf("/api/me : %v", m)
	}
	ask := setup(ts.URL)
	id := ask("s1")
	if code, m := answer(ts.URL, id, `{"decision":"allow"}`); code != 403 || m["code"] != "pin_invalid" || m["remaining"] != float64(4) {
		t.Fatalf("sans PIN : %d %v", code, m)
	}
	if code, m := answer(ts.URL, id, `{"decision":"allow","pin":"000000"}`); code != 403 || m["remaining"] != float64(3) {
		t.Fatalf("mauvais PIN : %d %v", code, m)
	}
	if code, m := answer(ts.URL, id, `{"decision":"allow","pin":"`+testPIN+`"}`); code != 200 {
		t.Fatalf("bon PIN : %d %v", code, m)
	}
	// Refuser ne demande pas de PIN.
	if code, m := answer(ts.URL, ask("s2"), `{"decision":"deny"}`); code != 200 {
		t.Fatalf("refus sans PIN : %d %v", code, m)
	}
	// Blocage : la cinquième erreur bloque, même le bon PIN est alors refusé.
	id = ask("s3")
	for i := 1; i < pin.MaxFailures; i++ {
		if code, _ := answer(ts.URL, id, `{"decision":"allow","pin":"111111"}`); code != 403 {
			t.Fatalf("erreur %d : %d", i, code)
		}
	}
	if code, m := answer(ts.URL, id, `{"decision":"allow","pin":"111111"}`); code != 429 || m["code"] != "pin_locked" || m["locked_until"] == nil {
		t.Fatalf("blocage : %d %v", code, m)
	}
	if code, _ := answer(ts.URL, id, `{"decision":"allow","pin":"`+testPIN+`"}`); code != 429 {
		t.Fatalf("bon PIN pendant le blocage : %d", code)
	}
	if code, _ := answer(ts.URL, id, `{"decision":"deny"}`); code != 200 {
		t.Fatalf("refus pendant le blocage : %d", code)
	}

	// Sans PIN configuré : autoriser est impossible, refuser reste possible.
	ts2 := newTestServerWith(t, func(s *Server) { s.PIN = nil })
	if _, m := do(t, "GET", ts2.URL+"/api/me", readTok, nil); m["permission_pin"] != false {
		t.Fatalf("/api/me sans PIN : %v", m)
	}
	ask2 := setup(ts2.URL)
	id = ask2("s1")
	if code, m := answer(ts2.URL, id, `{"decision":"allow","pin":"`+testPIN+`"}`); code != 403 || m["code"] != "pin_unconfigured" {
		t.Fatalf("sans PIN configuré : %d %v", code, m)
	}
	if code, _ := answer(ts2.URL, id, `{"decision":"deny"}`); code != 200 {
		t.Fatalf("refus sans PIN configuré : %d", code)
	}
}
