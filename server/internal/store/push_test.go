package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPushSubscriptions(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

	a, err := s.UpsertPushSubscription(ctx, NewPushSubscription{Endpoint: "https://web.push.apple.com/a",
		P256dh: "k1", Auth: "s1", Label: "iPhone"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Host != "web.push.apple.com" || a.Label != "iPhone" {
		t.Fatalf("appareil : %+v", a)
	}
	// Réglages par défaut : attentes seulement.
	if !a.Prefs.Kinds[PushPermission] || !a.Prefs.Kinds[PushWait] || !a.Prefs.Kinds[PushError] ||
		a.Prefs.Kinds[PushTurn] || a.Prefs.Kinds[PushContext] {
		t.Fatalf("défauts : %+v", a.Prefs.Kinds)
	}

	// Réglages changés, puis nouvel abonnement du même appareil : réglages gardés.
	p := a.Prefs
	p.Kinds[PushTurn] = true
	p.QuietFrom, p.QuietTo = "22:00", "07:30"
	if _, err := s.UpdatePushSubscription(ctx, a.ID, "iPhone de Kylian", p, now); err != nil {
		t.Fatal(err)
	}
	b, err := s.UpsertPushSubscription(ctx, NewPushSubscription{Endpoint: "https://web.push.apple.com/a",
		P256dh: "k2", Auth: "s2", Label: "iPhone"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != a.ID || b.P256dh != "k2" || !b.Prefs.Kinds[PushTurn] || b.Prefs.QuietFrom != "22:00" {
		t.Fatalf("mise à jour : %+v", b)
	}

	bad := p
	bad.QuietTo = ""
	if _, err := s.UpdatePushSubscription(ctx, a.ID, "x", bad, now); err == nil {
		t.Fatal("heures de silence incomplètes acceptées")
	}
	bad.QuietFrom, bad.QuietTo = "25:00", "07:00"
	if _, err := s.UpdatePushSubscription(ctx, a.ID, "x", bad, now); err == nil {
		t.Fatal("heure invalide acceptée")
	}
	if _, err := s.UpdatePushSubscription(ctx, 999, "x", p, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("appareil inconnu : %v", err)
	}

	// Une notification par épisode et par appareil.
	if ok, _ := s.ClaimPushDelivery(ctx, a.ID, "wait:s1:t1", now); !ok {
		t.Fatal("premier envoi refusé")
	}
	if ok, _ := s.ClaimPushDelivery(ctx, a.ID, "wait:s1:t1", now); ok {
		t.Fatal("doublon accepté")
	}
	if err := s.ReleasePushDelivery(ctx, a.ID, "wait:s1:t1"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.ClaimPushDelivery(ctx, a.ID, "wait:s1:t1", now); !ok {
		t.Fatal("envoi libéré refusé")
	}
	if n, _ := s.PurgePushDeliveries(ctx, now.Add(time.Hour)); n != 1 {
		t.Fatalf("purge : %d", n)
	}

	if err := s.PushResult(ctx, a.ID, "HTTP 500", now); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetPushSubscription(ctx, a.ID)
	if got.Failures != 1 || got.LastError != "HTTP 500" {
		t.Fatalf("échec : %+v", got)
	}
	_ = s.PushResult(ctx, a.ID, "", now)
	got, _ = s.GetPushSubscription(ctx, a.ID)
	if got.Failures != 0 || got.LastOKAt == "" {
		t.Fatalf("succès : %+v", got)
	}

	if err := s.DeletePushSubscription(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListPushSubscriptions(ctx); len(list) != 0 {
		t.Fatalf("liste après suppression : %+v", list)
	}
	if err := s.DeletePushSubscription(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("double suppression : %v", err)
	}
}

func TestPushQuiet(t *testing.T) {
	night := PushPrefs{QuietFrom: "22:00", QuietTo: "07:30"}
	day := PushPrefs{QuietFrom: "12:00", QuietTo: "14:00"}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 17, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		p    PushPrefs
		t    time.Time
		want bool
	}{
		{night, at(23, 0), true}, {night, at(3, 0), true}, {night, at(7, 30), false},
		{night, at(21, 59), false}, {day, at(12, 0), true}, {day, at(14, 0), false},
		{PushPrefs{}, at(3, 0), false},
	} {
		if got := c.p.Quiet(c.t); got != c.want {
			t.Errorf("%s–%s à %s : %v", c.p.QuietFrom, c.p.QuietTo, c.t.Format("15:04"), got)
		}
	}
}

func TestTodoCount(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	ts := func(d time.Duration) string { return now.Add(d).Format(TimeFormat) }
	for _, r := range []struct {
		id, state, last, limitedUntil, resumeAt string
		cancelled                               bool
	}{
		{"attend", "waiting", ts(-time.Minute), "", "", false},             // compte
		{"erreur", "error", ts(-10 * time.Minute), "", "", false},          // compte
		{"vieille", "waiting", ts(-2 * time.Hour), "", "", false},          // silencieuse
		{"pause", "limited", ts(-3 * time.Hour), ts(time.Hour), "", false}, // limite sans reprise : compte
		{"reprise", "limited", ts(-time.Minute), ts(time.Hour), ts(time.Hour), false},
		{"annulee", "limited", ts(-time.Minute), ts(time.Hour), ts(time.Hour), true}, // compte
		{"travaille", "working", ts(-time.Minute), "", "", false},
	} {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO sessions (id, state, started_at, last_event_at,
			limited_until, resume_at, autoresume_cancelled) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			r.id, r.state, r.last, r.last, r.limitedUntil, r.resumeAt, r.cancelled); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.TodoCount(ctx, now); n != 4 || err != nil {
		t.Fatalf("à traiter : %d %v", n, err)
	}
}

func TestClaimDigest(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	now := time.Now()
	if ok, err := s.ClaimDigest(ctx, "2026-12-16", now); !ok || err != nil {
		t.Fatalf("première réservation : %v %v", ok, err)
	}
	if ok, _ := s.ClaimDigest(ctx, "2026-12-16", now); ok {
		t.Fatal("deuxième réservation acceptée")
	}
	if err := s.ReleaseDigest(ctx, "2026-12-16"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.ClaimDigest(ctx, "2026-12-16", now); !ok {
		t.Fatal("réservation impossible après annulation")
	}
	if _, err := s.BuildDigest(ctx, "16/12/2026", now); !errors.Is(err, ErrBadDate) {
		t.Fatalf("date invalide : %v", err)
	}
	d, err := s.BuildDigest(ctx, "2026-12-16", now)
	if err != nil || !d.Empty() {
		t.Fatalf("base vide : %+v %v", d, err)
	}
}
