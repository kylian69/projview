package alerts

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAppExpiryMessage(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 1, 2, 12, 5, 0, 0, time.UTC).In(paris)
	if got := AppExpiryMessage(at, 1); got != "📱 L'app iPhone expire le 2 janvier à 13 h 05. Allume le MacBook et déverrouille l'iPhone à côté." {
		t.Error(got)
	}
	if got := AppExpiryMessage(at.AddDate(0, 0, -1), 3); !strings.Contains(got, "a expiré le 1er janvier à 13 h 05") {
		t.Error(got)
	}
}

func TestRemindAppExpiry(t *testing.T) {
	// Le troisième envoi est refusé par Discord (400, sans nouvel essai).
	a, st, fd, _ := setup(t, 204, 204, 400, 204)
	ctx := context.Background()
	at := time.Date(2027, 1, 2, 12, 5, 0, 0, time.UTC)
	check := func(now time.Time, want int, what string) {
		t.Helper()
		a.RemindAppExpiry(ctx, now, time.UTC)
		if fd.count() != want {
			t.Fatalf("%s : %d envois, attendu %d", what, fd.count(), want)
		}
	}
	set := func(v time.Time, want bool) {
		t.Helper()
		if changed, err := st.SetAppExpiry(ctx, v); err != nil || changed != want {
			t.Fatalf("SetAppExpiry(%s) = %v, %v", v, changed, err)
		}
	}
	check(at, 0, "aucune date connue")
	set(at, true)
	check(at.Add(-49*time.Hour), 0, "trop tôt")
	check(at.Add(-48*time.Hour), 1, "48 h")
	check(at.Add(-47*time.Hour), 1, "déjà envoyé")
	// Le profil des widgets, signé quelques secondes plus tard : même échéance.
	set(at.Add(40*time.Second), false)
	check(at.Add(-46*time.Hour), 1, "date presque identique")
	check(at.Add(-24*time.Hour), 2, "24 h")
	check(at, 3, "expiration, refusée par Discord")
	check(at.Add(time.Minute), 4, "expiration, reprise")
	check(at.Add(time.Hour), 4, "expiration, déjà envoyée")
	// Renouvellement : rien avant 48 h, puis un seul rappel si 48 h a été manqué.
	next := at.AddDate(0, 0, 7)
	set(next, true)
	check(at.Add(2*time.Hour), 4, "renouvelée")
	check(next.Add(-3*time.Hour), 5, "seul le rappel le plus récent")
	check(next.Add(-2*time.Hour), 5, "pas de rattrapage du premier")
	check(next.Add(25*time.Hour), 5, "expirée depuis plus d'un jour")
	// Une date plus proche est acceptée.
	set(at, true)
}
