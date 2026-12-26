package alerts

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// Rappel Discord avant l'expiration de l'app iPhone (D54) : le MacBook, qui la
// renouvelle, n'est pas allumé chaque semaine.

const (
	appCheckEvery = 5 * time.Minute
	// Passé ce délai après l'expiration, un serveur redémarré ne rappelle plus rien.
	appReminderGrace = 24 * time.Hour
)

// AppReminderStep dit quel rappel est dû : 1 sous 48 h, 2 sous 24 h, 3 à
// l'expiration, 0 aucun. Un serveur arrêté n'envoie donc que le plus récent.
func AppReminderStep(now, expires time.Time) int {
	switch left := expires.Sub(now); {
	case expires.IsZero() || left > 48*time.Hour || left < -appReminderGrace:
		return 0
	case left > 24*time.Hour:
		return 1
	case left > 0:
		return 2
	default:
		return 3
	}
}

// RunAppExpiry envoie les rappels jusqu'à l'arrêt de ctx.
func (a *Alerter) RunAppExpiry(ctx context.Context, loc *time.Location) {
	if !a.discord() {
		return
	}
	a.init()
	t := time.NewTicker(appCheckEvery)
	defer t.Stop()
	for {
		a.RemindAppExpiry(ctx, time.Now(), loc)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RemindAppExpiry envoie le rappel dû à l'instant now, une seule fois par
// étape et par échéance. Un envoi échoué est repris au passage suivant.
func (a *Alerter) RemindAppExpiry(ctx context.Context, now time.Time, loc *time.Location) {
	a.init()
	at, reminded, err := a.Store.AppExpiry(ctx)
	if err != nil {
		a.Log.Error("expiration de l'app : lecture", "err", err)
		return
	}
	step := AppReminderStep(now, at)
	if step <= reminded {
		return
	}
	ok, err := a.Store.ClaimAppReminder(ctx, at, step)
	if err != nil {
		a.Log.Error("expiration de l'app : enregistrement", "err", err)
		return
	}
	if !ok {
		return
	}
	if err := a.send(ctx, AppExpiryMessage(at.In(loc), step)); err != nil {
		a.Log.Error("expiration de l'app : rappel non envoyé", "etape", step, "err", err)
		if err := a.Store.ReleaseAppReminder(context.WithoutCancel(ctx), at, step, reminded); err != nil {
			a.Log.Error("expiration de l'app : enregistrement", "err", err)
		}
		return
	}
	a.Log.Info("expiration de l'app : rappel envoyé", "etape", step)
}

// AppExpiryMessage compose le rappel ; at est dans le fuseau à afficher.
func AppExpiryMessage(at time.Time, step int) string {
	day := strconv.Itoa(at.Day())
	if at.Day() == 1 {
		day = "1er"
	}
	when := fmt.Sprintf("le %s %s à %d h %02d", day, frMonths[at.Month()-1], at.Hour(), at.Minute())
	if step >= 3 {
		return "📱 L'app iPhone a expiré " + when + ". Allume le MacBook et déverrouille l'iPhone à côté pour la réinstaller."
	}
	return "📱 L'app iPhone expire " + when + ". Allume le MacBook et déverrouille l'iPhone à côté."
}
