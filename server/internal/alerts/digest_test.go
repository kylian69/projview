package alerts

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/store"
)

func TestDigestPlan(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	at := 8*60 + 30
	cases := []struct {
		now  time.Time
		day  string
		due  bool
		wait time.Duration
	}{
		{time.Date(2026, 12, 17, 7, 0, 0, 0, paris), "", false, 90 * time.Minute},
		{time.Date(2026, 12, 17, 8, 30, 0, 0, paris), "2026-12-16", true, 24 * time.Hour},
		// Serveur redémarré dans la matinée : rattrapage.
		{time.Date(2026, 12, 17, 11, 0, 0, 0, paris), "2026-12-16", true, 21*time.Hour + 30*time.Minute},
		// L'après-midi : trop tard, prochain envoi le lendemain.
		{time.Date(2026, 12, 17, 13, 0, 0, 0, paris), "", false, 19*time.Hour + 30*time.Minute},
		// Le 1er janvier résume le 31 décembre.
		{time.Date(2027, 1, 1, 9, 0, 0, 0, paris), "2026-12-31", true, 23*time.Hour + 30*time.Minute},
		// Changement d'heure (29 mars 2026, nuit de 23 h) : l'envoi reste à 8 h 30.
		{time.Date(2026, 3, 28, 9, 0, 0, 0, paris), "2026-03-27", true, 22*time.Hour + 30*time.Minute},
	}
	for _, c := range cases {
		day, due, wait := DigestPlan(c.now, at)
		if day != c.day || due != c.due || wait != c.wait {
			t.Errorf("%s : %q %v %v, attendu %q %v %v", c.now, day, due, wait, c.day, c.due, c.wait)
		}
	}
	// Heure d'après-midi : rattrapage jusqu'à minuit.
	if _, due, _ := DigestPlan(time.Date(2026, 12, 17, 22, 0, 0, 0, paris), 18*60); !due {
		t.Error("18:00 non rattrapé à 22:00")
	}
}

func TestSendDigest(t *testing.T) {
	a, st, fd, _ := setup(t, 400)
	ctx := context.Background()
	now := time.Now().UTC()
	y := now.AddDate(0, 0, -1)
	day := y.Format(time.DateOnly)
	noon := time.Date(y.Year(), y.Month(), y.Day(), 12, 0, 0, 0, time.UTC)
	ingest(t, st, "UserPromptSubmit", noon, map[string]any{"prompt": "secret du prompt"})
	ingest(t, st, "Stop", noon.Add(time.Minute), nil)

	// Premier envoi refusé par Discord (400) : le jour reste à faire.
	a.SendDigest(ctx, day, now)
	if fd.count() != 1 {
		t.Fatalf("%d envois", fd.count())
	}
	a.SendDigest(ctx, day, now)
	a.SendDigest(ctx, day, now) // déjà parti
	if fd.count() != 2 {
		t.Fatalf("%d envois, attendu 2", fd.count())
	}
	msg := fd.bodies[1].Content
	for _, want := range []string{"Résumé du", "Sessions : 1 Claude Code", "prompts : 1", "/#/stats"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%q absent de :\n%s", want, msg)
		}
	}
	for _, bad := range []string{"secret du prompt", "rm -rf", "/home/dev", "@everyone"} {
		if strings.Contains(msg, bad) {
			t.Errorf("%q dans le résumé :\n%s", bad, msg)
		}
	}
	// Jour sans activité : rien.
	a.SendDigest(ctx, now.AddDate(0, 0, -5).Format(time.DateOnly), now)
	if fd.count() != 2 {
		t.Fatalf("résumé d'un jour vide envoyé")
	}
}

func TestDigestMessage(t *testing.T) {
	d := store.Digest{Day: "2026-12-16", AvgCost: 10, AvgPrompts: 20, Claude: 5, Codex: 2, Limits: 1, Open: 3,
		Totals:   store.StatsTotals{CostUSD: 12.5, Sessions: 5, Prompts: 30, WorkingSeconds: 3*3600 + 20*60},
		Projects: []store.ProjectStats{{Name: "projview", CostUSD: 9.1, Sessions: 3, Commits: 4}},
		Progress: []store.Project{{Name: "projview", Checked: 42, Total: 60}}}
	msg := DigestMessage(d, "https://pv.example/")
	for _, want := range []string{"mercredi 16 décembre", "12,50 $", "+25 %", "Sessions : 5 Claude Code, 2 Codex (sans coût)", "3 h 20",
		"Limites d'usage atteintes : 1", "Attentes encore ouvertes : 3", "`projview` : 9,10 $, 3 session(s), 4 commit(s)",
		"42/60 (70 %)", "https://pv.example/#/stats"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%q absent de :\n%s", want, msg)
		}
	}
}
