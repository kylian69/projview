package store

import (
	"context"
	"time"

	"github.com/kylian69/projview/internal/usagedata"
)

// TranscriptHealth est le cumul des lignes illisibles d'une version de
// Claude Code (D37).
type TranscriptHealth struct {
	Version    string `json:"version"`
	FirstSeen  string `json:"first_seen"`
	LastSeen   string `json:"last_seen"`
	Read       int64  `json:"read"`
	Unreadable int64  `json:"unreadable"`
	AlertedAt  string `json:"alerted_at,omitempty"`
}

// RecordTranscriptHealth cumule un signalement du client. first est vrai la
// première fois que la version est signalée : l'appelant envoie alors l'alerte.
func (s *Store) RecordTranscriptHealth(ctx context.Context, h usagedata.Health, now time.Time) (TranscriptHealth, bool, error) {
	var out TranscriptHealth
	version := h.Version
	if version == "" {
		version = "inconnue"
	}
	at := fmtTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO transcript_health (version, first_seen, last_seen, read, unreadable)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(version) DO UPDATE SET last_seen = excluded.last_seen,
			read = read + excluded.read, unreadable = unreadable + excluded.unreadable`,
		version, at, at, h.Read, h.Unreadable); err != nil {
		return out, false, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE transcript_health SET alerted_at = ? WHERE version = ? AND alerted_at = ''`,
		at, version)
	if err != nil {
		return out, false, err
	}
	n, _ := res.RowsAffected()
	if err := tx.QueryRowContext(ctx, `SELECT version, first_seen, last_seen, read, unreadable, alerted_at
		FROM transcript_health WHERE version = ?`, version).Scan(&out.Version, &out.FirstSeen, &out.LastSeen,
		&out.Read, &out.Unreadable, &out.AlertedAt); err != nil {
		return out, false, err
	}
	return out, n == 1, tx.Commit()
}

// SilentTranscript dit si la lecture de la transcription d'une session semble
// cassée : au moins minStops fins de tour depuis la dernière consommation
// reçue, la première d'entre elles plus ancienne que quiet, et pas encore
// signalée (D37).
func (s *Store) SilentTranscript(ctx context.Context, sessionID string, now time.Time, minStops int, quiet time.Duration) (int, bool, error) {
	var stops int
	var first string
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(MIN(ts), '') FROM events
		WHERE session_id = ? AND type = 'Stop'
			AND ts > COALESCE((SELECT MAX(ts) FROM usage WHERE session_id = ?), '')`,
		sessionID, sessionID).Scan(&stops, &first)
	if err != nil || stops < minStops || first > fmtTime(now.Add(-quiet)) {
		return stops, false, err
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM alerts WHERE session_id = ? AND reason = 'transcript'`,
		sessionID).Scan(&n); err != nil {
		return stops, false, err
	}
	return stops, n == 0, nil
}
