package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

// postAt envoie un événement de hook horodaté.
func postAt(t *testing.T, url, id, typ string, at time.Time) {
	t.Helper()
	env := hookdata.Envelope{UID: fmt.Sprintf("%s-%s-%d", id, typ, at.Unix()), Machine: "vm", User: "dev",
		SentAt: at.Format(time.RFC3339Nano),
		Event:  []byte(fmt.Sprintf(`{"session_id":%q,"hook_event_name":%q,"cwd":"/home/dev/x"}`, id, typ))}
	body, _ := json.Marshal(env)
	if code, m := do(t, "POST", url+"/api/events", writeTok, body); code != 200 && code != 201 {
		t.Fatalf("%s : %d %v", typ, code, m)
	}
}

func pinReq(t *testing.T, c *http.Client, method, url string, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func listed(t *testing.T, url string) map[string]map[string]any {
	t.Helper()
	_, m := do(t, "GET", url+"/api/sessions", readTok, nil)
	out := map[string]map[string]any{}
	for _, s := range m["sessions"].([]any) {
		sm := s.(map[string]any)
		out[sm["id"].(string)] = sm
	}
	return out
}

func TestPin(t *testing.T) {
	ts := newTestServer(t)
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	// Session fermée il y a 3 jours : hors de la liste tant qu'elle n'est pas épinglée.
	postAt(t, ts.URL, "vieille", "SessionStart", now.Add(-72*time.Hour))
	postAt(t, ts.URL, "vieille", "SessionEnd", now.Add(-71*time.Hour))
	if _, ok := listed(t, ts.URL)["vieille"]; ok {
		t.Fatal("session fermée depuis 3 jours listée")
	}

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	pinURL := ts.URL + "/api/sessions/vieille/pin"
	ok := map[string]string{HeaderUIWrite: "1"}
	if code, _ := pinReq(t, c, "PUT", pinURL, ok); code != 401 {
		t.Fatalf("sans connexion : %d", code)
	}
	resp, err := c.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"token":"`+readTok+`"}`))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("connexion : %v", err)
	}
	_ = resp.Body.Close()
	if code, _ := pinReq(t, c, "PUT", pinURL, nil); code != 403 {
		t.Fatalf("sans en-tête : %d", code)
	}
	if code, _ := pinReq(t, c, "PUT", pinURL, map[string]string{HeaderUIWrite: "1", "Origin": "http://autre:3000"}); code != 403 {
		t.Fatalf("origine étrangère : %d", code)
	}
	if code, _ := pinReq(t, c, "PUT", ts.URL+"/api/sessions/inconnue/pin", ok); code != 404 {
		t.Fatalf("session inconnue : %d", code)
	}

	// Épingle reçue en direct par un autre écran.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sreq, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/stream", nil)
	sreq.Header.Set("Authorization", "Bearer "+readTok)
	sresp, err := http.DefaultClient.Do(sreq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sresp.Body.Close() }()
	sc := bufio.NewScanner(sresp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() && sc.Text() != "event: hello" {
	}

	origin := map[string]string{HeaderUIWrite: "1", "Origin": ts.URL}
	code, m := pinReq(t, c, "PUT", pinURL, origin)
	if code != 200 || m["session"].(map[string]any)["pinned_at"] != "2026-12-11T10:00:00.000Z" {
		t.Fatalf("épingle : %d %v", code, m)
	}
	got := ""
	for sc.Scan() {
		if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok && strings.Contains(data, `"vieille"`) {
			got = data
			break
		}
	}
	if !strings.Contains(got, `"pinned_at"`) {
		t.Fatalf("flux : %q", got)
	}
	if s, ok := listed(t, ts.URL)["vieille"]; !ok || s["pinned_at"] == nil {
		t.Fatal("session épinglée absente de la liste")
	}
	// Un nouvel événement ne retire pas l'épingle.
	postAt(t, ts.URL, "vieille", "SessionStart", now)
	if s := listed(t, ts.URL)["vieille"]; s["pinned_at"] == nil {
		t.Fatal("épingle effacée par l'ingestion")
	}
	// Jeton de lecture en Bearer : accepté aussi.
	bearer := map[string]string{HeaderUIWrite: "1", "Authorization": "Bearer " + readTok}
	if code, m := pinReq(t, http.DefaultClient, "DELETE", pinURL, bearer); code != 200 || m["session"].(map[string]any)["pinned_at"] != nil {
		t.Fatalf("désépingle : %d %v", code, m)
	}
	// Le jeton d'écriture des machines ne suffit pas.
	wr := map[string]string{HeaderUIWrite: "1", "Authorization": "Bearer " + writeTok}
	if code, _ := pinReq(t, http.DefaultClient, "PUT", pinURL, wr); code != 401 {
		t.Fatalf("jeton d'écriture : %d", code)
	}
}

func TestMeContextAlert(t *testing.T) {
	ts := newTestServer(t)
	code, m := do(t, "GET", ts.URL+"/api/me", readTok, nil)
	if code != 200 || m["context_alert"] != float64(0) {
		t.Fatalf("%d %v", code, m)
	}
}
