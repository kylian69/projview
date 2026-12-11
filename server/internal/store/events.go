package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// NewEvent est un événement prêt à être enregistré (contenu déjà masqué).
type NewEvent struct {
	SessionID  string
	Type       string
	TS         time.Time // horodatage côté machine
	ReceivedAt time.Time // horodatage côté serveur
	Machine    string
	OSUser     string
	Cwd        string
	Tool       string
	Summary    string
	Content    json.RawMessage
}

// Event est un événement lu en base.
type Event struct {
	ID         int64           `json:"id"`
	SessionID  string          `json:"session_id"`
	Type       string          `json:"type"`
	TS         string          `json:"ts"`
	ReceivedAt string          `json:"received_at"`
	Machine    string          `json:"machine"`
	Tool       string          `json:"tool,omitempty"`
	Summary    string          `json:"summary,omitempty"`
	Content    json.RawMessage `json:"content"`
}

// InsertEvent enregistre l'événement et crée la session si elle n'existe pas
// encore ; renvoie l'identifiant de l'événement.
func (s *Store) InsertEvent(ctx context.Context, e NewEvent) (int64, error) {
	ts := e.TS.UTC().Format(TimeFormat)
	recv := e.ReceivedAt.UTC().Format(TimeFormat)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (id, machine, os_user, cwd, started_at, last_event_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			last_event_at = MAX(sessions.last_event_at, excluded.last_event_at)`,
		e.SessionID, e.Machine, e.OSUser, e.Cwd, ts, ts); err != nil {
		return 0, fmt.Errorf("session : %w", err)
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO events (session_id, type, ts, received_at, machine, tool, summary, content)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		e.SessionID, e.Type, ts, recv, e.Machine, e.Tool, e.Summary, string(e.Content))
	if err != nil {
		return 0, fmt.Errorf("événement : %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// RecentEvents renvoie les derniers événements reçus, du plus récent au plus ancien.
func (s *Store) RecentEvents(ctx context.Context, limit int) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, type, ts, received_at, machine, tool, summary, content
		FROM events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Event{}
	for rows.Next() {
		var e Event
		var content string
		if err := rows.Scan(&e.ID, &e.SessionID, &e.Type, &e.TS, &e.ReceivedAt,
			&e.Machine, &e.Tool, &e.Summary, &content); err != nil {
			return nil, err
		}
		e.Content = json.RawMessage(content)
		out = append(out, e)
	}
	return out, rows.Err()
}
