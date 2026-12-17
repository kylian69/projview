package store

import (
	"context"
	"sort"
	"time"
)

// Digest rassemble les chiffres du résumé quotidien (phase 10, F3) : la
// journée Day comparée à la moyenne des sept jours précédents.
type Digest struct {
	Day         string
	Totals      StatsTotals
	AvgCost     float64 // moyenne quotidienne des sept jours d'avant
	AvgSessions float64
	AvgPrompts  float64
	Claude      int64          // sessions Claude Code actives dans la journée
	Codex       int64          // sessions Codex actives dans la journée (sans coût)
	Limits      int64          // limites d'usage atteintes
	Open        int            // attentes encore ouvertes au moment du calcul
	Projects    []ProjectStats // projets de la journée, les plus chers d'abord
	Progress    []Project      // avancement des projets actifs de la journée
}

// Empty dit si la journée n'a eu aucune activité : pas de résumé.
func (d Digest) Empty() bool {
	return d.Claude == 0 && d.Codex == 0 && d.Totals.Messages == 0
}

// BuildDigest calcule le résumé du jour day (AAAA-MM-JJ).
func (s *Store) BuildDigest(ctx context.Context, day string, now time.Time) (Digest, error) {
	d := Digest{Day: day}
	start, err := time.ParseInLocation(time.DateOnly, day, s.loc)
	if err != nil {
		return d, ErrBadDate
	}
	st, err := s.Stats(ctx, StatsFilter{From: day, To: day}, now)
	if err != nil {
		return d, err
	}
	d.Totals = st.Totals
	d.Limits = st.Highlights.Limits
	for _, p := range st.Projects {
		if p.Sessions > 0 || p.CostUSD > 0 {
			d.Projects = append(d.Projects, p)
		}
	}
	week, err := s.Stats(ctx, StatsFilter{
		From: start.AddDate(0, 0, -7).Format(time.DateOnly),
		To:   start.AddDate(0, 0, -1).Format(time.DateOnly),
	}, now)
	if err != nil {
		return d, err
	}
	d.AvgCost = week.Totals.CostUSD / 7
	d.AvgSessions = float64(week.Totals.Sessions) / 7
	d.AvgPrompts = float64(week.Totals.Prompts) / 7

	end := start.AddDate(0, 0, 1)
	if err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(id NOT LIKE 'codex-%'), 0), COALESCE(SUM(id LIKE 'codex-%'), 0) FROM sessions
		WHERE last_event_at >= ? AND started_at < ?`,
		fmtTime(start), fmtTime(end)).Scan(&d.Claude, &d.Codex); err != nil {
		return d, err
	}
	if d.Open, err = s.TodoCount(ctx, now); err != nil {
		return d, err
	}
	projects, err := s.ListProjects(ctx, now)
	if err != nil {
		return d, err
	}
	for _, p := range projects {
		if p.Total == 0 || p.LastActivityAt < fmtTime(start) {
			continue
		}
		d.Progress = append(d.Progress, p)
	}
	sort.SliceStable(d.Progress, func(i, j int) bool { return d.Progress[i].Name < d.Progress[j].Name })
	return d, nil
}

// ClaimDigest réserve l'envoi du résumé de day ; faux s'il est déjà parti.
func (s *Store) ClaimDigest(ctx context.Context, day string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO digests (day, sent_at) VALUES (?, ?)", day, fmtTime(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ReleaseDigest annule la réservation après un envoi échoué.
func (s *Store) ReleaseDigest(ctx context.Context, day string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM digests WHERE day = ?", day)
	return err
}
