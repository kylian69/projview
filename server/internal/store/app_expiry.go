package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// sameExpiry : l'app et ses widgets ont chacun leur profil, signés à quelques
// secondes d'écart. En dessous de cette durée, c'est la même échéance.
const sameExpiry = time.Hour

// AppExpiry renvoie l'échéance connue de l'app iPhone et l'étape du dernier
// rappel parti ; date nulle si l'app n'en a jamais transmis.
func (s *Store) AppExpiry(ctx context.Context) (at time.Time, reminded int, err error) {
	var raw string
	err = s.ro.QueryRowContext(ctx, "SELECT expires_at, reminded FROM app_expiry WHERE id = 1").Scan(&raw, &reminded)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, 0, nil
	}
	if err != nil {
		return time.Time{}, 0, err
	}
	at, err = time.Parse(time.RFC3339Nano, raw)
	return at, reminded, err
}

// SetAppExpiry garde l'échéance transmise par l'app ; une nouvelle échéance
// remet les rappels à zéro. Rien n'est écrit si elle est déjà connue : l'app
// l'envoie à chaque lecture. Renvoie vrai si l'échéance a changé.
func (s *Store) SetAppExpiry(ctx context.Context, at time.Time) (bool, error) {
	known, _, err := s.AppExpiry(ctx)
	if err != nil {
		return false, err
	}
	if !known.IsZero() && at.Sub(known).Abs() < sameExpiry {
		return false, nil
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO app_expiry (id, expires_at, reminded) VALUES (1, ?, 0)
		ON CONFLICT (id) DO UPDATE SET expires_at = excluded.expires_at, reminded = 0`, fmtTime(at))
	return err == nil, err
}

// ClaimAppReminder réserve le rappel step de l'échéance at ; faux s'il est
// déjà parti ou si l'échéance a changé entre-temps.
func (s *Store) ClaimAppReminder(ctx context.Context, at time.Time, step int) (bool, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE app_expiry SET reminded = ? WHERE id = 1 AND expires_at = ? AND reminded < ?",
		step, fmtTime(at), step)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ReleaseAppReminder annule la réservation après un envoi échoué.
func (s *Store) ReleaseAppReminder(ctx context.Context, at time.Time, step, previous int) error {
	_, err := s.db.ExecContext(ctx, "UPDATE app_expiry SET reminded = ? WHERE id = 1 AND expires_at = ? AND reminded = ?",
		previous, fmtTime(at), step)
	return err
}
