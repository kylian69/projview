package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// uiSeenEvery limite la mise à jour de last_seen_at à une écriture par heure
// et par navigateur.
const uiSeenEvery = time.Hour

// CreateUISession enregistre une connexion de l'interface (D40).
func (s *Store) CreateUISession(ctx context.Context, id string, now time.Time) error {
	at := now.UTC().Format(TimeFormat)
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO ui_sessions (id, created_at, last_seen_at) VALUES (?, ?, ?)", id, at, at)
	return err
}

// UISessionValid indique si la connexion existe encore, et note la visite.
func (s *Store) UISessionValid(ctx context.Context, id string, now time.Time) (bool, error) {
	var seen string
	err := s.db.QueryRowContext(ctx, "SELECT last_seen_at FROM ui_sessions WHERE id = ?", id).Scan(&seen)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if t, perr := time.Parse(TimeFormat, seen); perr != nil || now.Sub(t) >= uiSeenEvery {
		if _, err := s.db.ExecContext(ctx, "UPDATE ui_sessions SET last_seen_at = ? WHERE id = ?",
			now.UTC().Format(TimeFormat), id); err != nil {
			return false, err
		}
	}
	return true, nil
}

// DeleteUISession révoque une connexion (déconnexion).
func (s *Store) DeleteUISession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM ui_sessions WHERE id = ?", id)
	return err
}

// PurgeUISessions supprime les connexions sans visite depuis before.
func (s *Store) PurgeUISessions(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM ui_sessions WHERE last_seen_at < ?", before.UTC().Format(TimeFormat))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
