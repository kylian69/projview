package alerts

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/store"
)

// Résumé quotidien sur Discord (phase 10, F3).

var (
	frDays   = [...]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
	frMonths = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet",
		"août", "septembre", "octobre", "novembre", "décembre"}
)

// DigestPlan dit, à l'instant now (dans le fuseau voulu), s'il faut envoyer le
// résumé de la veille et combien de temps attendre avant de se reposer la
// question. at est l'heure d'envoi en minutes après minuit. Un serveur arrêté
// à l'heure prévue rattrape l'envoi à son démarrage, jusqu'à midi (jusqu'à
// minuit si l'heure prévue est l'après-midi).
func DigestPlan(now time.Time, at int) (day string, due bool, wait time.Duration) {
	y, m, d := now.Date()
	loc := now.Location()
	sched := time.Date(y, m, d, at/60, at%60, 0, 0, loc)
	next := time.Date(y, m, d+1, at/60, at%60, 0, 0, loc)
	deadline := time.Date(y, m, d, 12, 0, 0, 0, loc)
	if at >= 12*60 {
		deadline = time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	}
	switch {
	case now.Before(sched):
		return "", false, sched.Sub(now)
	case now.Before(deadline):
		return time.Date(y, m, d-1, 0, 0, 0, 0, loc).Format(time.DateOnly), true, next.Sub(now)
	default:
		return "", false, next.Sub(now)
	}
}

// RunDigest envoie chaque jour à l'heure at (minutes après minuit, fuseau
// loc) le résumé de la veille, jusqu'à l'arrêt de ctx. La table digests
// garantit un seul envoi par jour, même après un redémarrage.
func (a *Alerter) RunDigest(ctx context.Context, at int, loc *time.Location) {
	if !a.discord() || at < 0 {
		return
	}
	a.init()
	for {
		now := time.Now().In(loc)
		day, due, wait := DigestPlan(now, at)
		if due {
			a.SendDigest(ctx, day, now)
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// SendDigest calcule et envoie le résumé de day, une seule fois. Rien n'est
// envoyé pour un jour sans activité (le jour est tout de même marqué fait).
func (a *Alerter) SendDigest(ctx context.Context, day string, now time.Time) {
	a.init()
	ok, err := a.Store.ClaimDigest(ctx, day, now)
	if err != nil {
		a.Log.Error("résumé quotidien", "jour", day, "err", err)
		return
	}
	if !ok {
		return
	}
	d, err := a.Store.BuildDigest(ctx, day, now)
	if err != nil {
		a.Log.Error("résumé quotidien", "jour", day, "err", err)
		_ = a.Store.ReleaseDigest(ctx, day)
		return
	}
	if d.Empty() {
		a.Log.Info("résumé quotidien", "jour", day, "envoi", "aucune activité")
		return
	}
	if err := a.send(ctx, DigestMessage(d, a.PublicURL)); err != nil {
		a.Log.Error("résumé quotidien", "jour", day, "err", err)
		_ = a.Store.ReleaseDigest(context.WithoutCancel(ctx), day)
		return
	}
	a.Log.Info("résumé quotidien", "jour", day, "envoi", "ok")
}

// DigestMessage compose le résumé quotidien. Il ne contient que des
// chiffres et des noms de projets : ni prompt, ni commande, ni chemin.
func DigestMessage(d store.Digest, publicURL string) string {
	var b strings.Builder
	title := d.Day
	if t, err := time.Parse(time.DateOnly, d.Day); err == nil {
		title = fmt.Sprintf("%s %d %s", frDays[t.Weekday()], t.Day(), frMonths[t.Month()-1])
	}
	fmt.Fprintf(&b, "📊 **Résumé du %s**\n", title)
	fmt.Fprintf(&b, "Coût : %s%s\n", dollars(d.Totals.CostUSD), versus(d.Totals.CostUSD, d.AvgCost, dollars))
	sessions := fmt.Sprintf("%d Claude Code", d.Claude)
	if d.Codex > 0 {
		sessions += fmt.Sprintf(", %d Codex (sans coût)", d.Codex)
	}
	fmt.Fprintf(&b, "Sessions : %s · prompts : %d%s\n", sessions, d.Totals.Prompts,
		versus(float64(d.Totals.Prompts), d.AvgPrompts, func(v float64) string { return fmt.Sprintf("%.0f", v) }))
	if d.Totals.WorkingSeconds > 0 {
		fmt.Fprintf(&b, "Temps de travail : %s\n", duration(d.Totals.WorkingSeconds))
	}
	if d.Limits > 0 {
		fmt.Fprintf(&b, "Limites d'usage atteintes : %d\n", d.Limits)
	}
	if d.Open > 0 {
		fmt.Fprintf(&b, "⏳ Attentes encore ouvertes : %d\n", d.Open)
	}
	if len(d.Projects) > 0 {
		b.WriteString("\n**Projets**\n")
		for i, p := range d.Projects {
			if i == 5 {
				fmt.Fprintf(&b, "… et %d autre(s)\n", len(d.Projects)-5)
				break
			}
			name := p.Name
			if name == "" {
				name = "hors projet"
			}
			fmt.Fprintf(&b, "• %s : %s, %d session(s)", code(name), dollars(p.CostUSD), p.Sessions)
			if p.Commits > 0 {
				fmt.Fprintf(&b, ", %d commit(s)", p.Commits)
			}
			b.WriteString("\n")
		}
	}
	if len(d.Progress) > 0 {
		b.WriteString("\n**Avancement**\n")
		for i, p := range d.Progress {
			if i == 8 {
				fmt.Fprintf(&b, "… et %d autre(s)\n", len(d.Progress)-8)
				break
			}
			fmt.Fprintf(&b, "• %s : %d/%d (%d %%)\n", code(p.Name), p.Checked, p.Total, p.Checked*100/p.Total)
		}
	}
	if publicURL != "" {
		fmt.Fprintf(&b, "\n%s/#/stats", strings.TrimRight(publicURL, "/"))
	}
	return hookdata.Truncate(strings.TrimRight(b.String(), "\n"), 1900)
}

// versus compare une valeur à la moyenne des sept jours précédents.
func versus(v, avg float64, format func(float64) string) string {
	if avg <= 0 {
		return ""
	}
	pct := math.Round((v - avg) / avg * 100)
	sign := "+"
	if pct < 0 {
		sign = "−"
		pct = -pct
	}
	return fmt.Sprintf(" (moyenne sur 7 jours : %s, %s%.0f %%)", format(avg), sign, pct)
}

func dollars(v float64) string {
	return strings.Replace(fmt.Sprintf("%.2f $", v), ".", ",", 1)
}

func duration(sec float64) string {
	m := int(math.Round(sec / 60))
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %02d", m/60, m%60)
}
