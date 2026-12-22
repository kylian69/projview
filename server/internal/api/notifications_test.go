package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/live"
	"github.com/kylian69/projview/server/internal/store"
)

func TestNotificationsAPI(t *testing.T) {
	var st *store.Store
	hub := live.NewHub()
	ts := newTestServerWith(t, func(s *Server) { st, s.Hub = s.Store, hub })
	at := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	for _, sid := range []string{"a", "b"} {
		body := fmt.Sprintf(`{"machine":"vm","event":{"session_id":%q,"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"},"cwd":"/p"}}`, sid)
		if code, m := do(t, "POST", ts.URL+"/api/events", writeTok, []byte(body)); code >= 300 {
			t.Fatal(code, m)
		}
		if _, fresh, err := st.RecordNotification(context.Background(), sid, store.PushPermission, "k-"+sid, at); err != nil || !fresh {
			t.Fatal(fresh, err)
		}
		at = at.Add(time.Minute)
	}
	unread := func() int {
		_, m := do(t, "GET", ts.URL+"/api/notifications", readTok, nil)
		n := 0
		for _, x := range m["notifications"].([]any) {
			if x.(map[string]any)["read_at"] == nil {
				n++
			}
		}
		return n
	}
	badge := func() string {
		_, m := do(t, "GET", ts.URL+"/api/badge", readTok, nil)
		return fmt.Sprint(m)
	}
	if n := unread(); n != 2 {
		t.Fatal(n)
	}
	before := badge()
	url := ts.URL + "/api/notifications/a/read"
	// Sans l'en-tête de l'interface, ou sans clé : refusé.
	if code, _ := do(t, "PUT", url, readTok, []byte(`{"key":"k-a"}`)); code != 403 {
		t.Fatal(code)
	}
	if code, _ := uiDo(t, "PUT", url, []byte(`{}`), nil); code != 400 {
		t.Fatal(code)
	}
	if code, _ := uiDo(t, "PUT", ts.URL+"/api/notifications/x/read", []byte(`{"key":"k"}`), nil); code != 404 {
		t.Fatal(code)
	}
	ch, stop := hub.Subscribe()
	defer stop()
	if code, m := uiDo(t, "PUT", url, []byte(`{"key":"k-a"}`), nil); code != 200 {
		t.Fatal(code, m)
	}
	if msg := <-ch; msg.Type != "notification" || !strings.Contains(string(msg.Data), `"read_at"`) {
		t.Fatalf("%s %s", msg.Type, msg.Data)
	}
	if n := unread(); n != 1 {
		t.Fatal(n)
	}
	all := ts.URL + "/api/notifications/read"
	if code, _ := uiDo(t, "PUT", all, []byte(`{}`), nil); code != 400 {
		t.Fatal(code)
	}
	if code, m := uiDo(t, "PUT", all, []byte(`{"until":"2026-12-11T09:01:00.000Z"}`), nil); code != 200 || m["read"] != float64(1) {
		t.Fatal(code, m)
	}
	if msg := <-ch; msg.Type != "notifications-read" {
		t.Fatal(msg.Type)
	}
	// Lire ne répond à rien : les sessions restent à traiter.
	if n := unread(); n != 0 || badge() != before {
		t.Fatal(n, badge(), before)
	}
}
