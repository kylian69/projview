package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNotifications(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	ingestMap(t, s, "a", base, ev("SessionStart"))
	ingestMap(t, s, "codex-b", base, ev("SessionStart"))
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	put := func(sid, key string, sec int, want bool) {
		t.Helper()
		n, fresh, err := s.RecordNotification(ctx, sid, PushWait, key, at(sec))
		if err != nil || fresh != want || fresh && (n.SessionID != sid || n.Key != key || n.ReadAt != "") {
			t.Fatalf("%s %s : %+v %v %v", sid, key, n, fresh, err)
		}
	}
	unread := func() string {
		t.Helper()
		list, err := s.ListNotifications(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, n := range list {
			if n.ReadAt == "" {
				out += n.SessionID + "/" + n.Key + " "
			}
		}
		return out
	}
	put("a", "1", 1, true)
	put("a", "1", 2, false) // autre canal, même épisode
	put("codex-b", "1", 3, true)
	put("inconnue", "1", 3, false)
	put("a", "2", 4, true) // remplace et repasse en tête
	if got := unread(); got != "a/2 codex-b/1 " {
		t.Fatal(got)
	}
	// L'appareil avait vu l'épisode 1 : l'épisode 2 reste non lu.
	if n, err := s.ReadNotification(ctx, "a", "1", at(5)); err != nil || n.ReadAt != "" || n.Key != "2" {
		t.Fatalf("%+v %v", n, err)
	}
	if n, err := s.ReadNotification(ctx, "a", "2", at(5)); err != nil || n.ReadAt == "" {
		t.Fatalf("%+v %v", n, err)
	}
	put("a", "2", 6, false) // envoi tardif du même épisode : reste lu
	if got := unread(); got != "codex-b/1 " {
		t.Fatal(got)
	}
	if _, err := s.ReadNotification(ctx, "inconnue", "1", at(5)); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// « Tout marquer comme lu » : une alerte arrivée entre-temps reste non lue.
	put("a", "3", 10, true)
	if n, err := s.ReadNotificationsUntil(ctx, at(9), at(11)); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got := unread(); got != "a/3 " {
		t.Fatal(got)
	}
	list, _ := s.ListNotifications(ctx)
	if len(list) != 2 || list[1].Agent != AgentCodex {
		t.Fatalf("%+v", list)
	}
	if _, err := s.db.Exec("DELETE FROM sessions WHERE id = 'a'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetNotification(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Fatal("notification gardée sans sa session")
	}
}
