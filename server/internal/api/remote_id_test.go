package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

func TestRemoteID(t *testing.T) {
	var s *Server
	ts := newTestServerWith(t, func(srv *Server) { s = srv })
	base := time.Now().UTC().Add(-time.Hour)
	send := func(uid, remote string, min int) string {
		t.Helper()
		ev, _ := json.Marshal(map[string]string{"session_id": "s1", "hook_event_name": "PostToolUse", "cwd": "/home/dev/p"})
		postBatch(t, ts.URL, hookdata.Envelope{UID: uid, Machine: "vm", User: "dev", RemoteID: remote,
			SentAt: base.Add(time.Duration(min) * time.Minute).Format(time.RFC3339), Event: ev})
		sess, err := s.Store.GetSession(context.Background(), "s1")
		if err != nil {
			t.Fatal(err)
		}
		return sess.RemoteID
	}
	const a, b = "session_01ExempleAbCdEfGhIjKlMn", "session_02ExempleAbCdEfGhIjKlMn"
	for i, c := range []struct {
		remote string
		min    int
		want   string
	}{
		{"", 1, ""},
		{"https://exemple.test/x", 2, ""}, // refusé, l'événement reste enregistré
		{a, 3, a},
		{"", 4, a},               // une absence n'efface rien
		{"session_a/../x", 5, a}, // ni une valeur mal formée
		{b, 6, b},                // nouvelle connexion Remote Control
		{a, 3, b},                // renvoi tardif d'un ancien événement
	} {
		if got := send("r-"+string(rune('a'+i)), c.remote, c.min); got != c.want {
			t.Errorf("envoi %d (%q) : %q, attendu %q", i, c.remote, got, c.want)
		}
	}
	sess, _ := s.Store.GetSession(context.Background(), "s1")
	if sess.EventCount != 7 {
		t.Errorf("%d événements enregistrés, attendu 7", sess.EventCount)
	}
}
