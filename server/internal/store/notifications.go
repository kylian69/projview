package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Motifs de notification propres à Discord ; les autres sont les types push.
const (
	NotePIN        = "pin"        // autorisations bloquées après des PIN faux
	NoteTranscript = "transcript" // transcription illisible ou muette
)

// MaxNotifications borne la liste renvoyée à l'interface.
const MaxNotifications = 500

// Notification est la dernière alerte reçue pour une conversation.
type Notification struct {
	SessionID   string `json:"session_id"`
	Kind        string `json:"kind"`
	Key         string `json:"key"`
	CreatedAt   string `json:"created_at"`
	ReadAt      string `json:"read_at,omitempty"`
	Agent       string `json:"agent"`
	Title       string `json:"title,omitempty"`
	Cwd         string `json:"cwd"`
	Machine     string `json:"machine"`
	ProjectID   int64  `json:"project_id,omitempty"`
	ProjectName string `json:"project_name,omitempty"`
}

const notificationSelect = `SELECT n.session_id, n.kind, n.dedup_key, n.created_at, n.read_at,
	s.agent, s.title, s.cwd, s.machine, COALESCE(s.project_id, 0), COALESCE(p.name, '')
	FROM notifications n JOIN sessions s ON s.id = n.session_id LEFT JOIN projects p ON p.id = s.project_id `

func scanNotification(r scanner) (Notification, error) {
	var n Notification
	err := r.Scan(&n.SessionID, &n.Kind, &n.Key, &n.CreatedAt, &n.ReadAt, &n.Agent, &n.Title, &n.Cwd, &n.Machine,
		&n.ProjectID, &n.ProjectName)
	return n, err
}

// RecordNotification enregistre une alerte partie sur au moins un canal. Elle
// remplace la précédente de la session et redevient non lue ; le même épisode
// ne change rien (fresh est alors faux), même s'il a été lu entre-temps.
func (s *Store) RecordNotification(ctx context.Context, sessionID, kind, key string, now time.Time) (n Notification, fresh bool, err error) {
	r, err := s.db.ExecContext(ctx, `INSERT INTO notifications (session_id, kind, dedup_key, created_at)
		SELECT id, ?, ?, ? FROM sessions WHERE id = ?
		ON CONFLICT(session_id) DO UPDATE SET kind = excluded.kind, dedup_key = excluded.dedup_key,
			created_at = excluded.created_at, read_at = ''
		WHERE dedup_key != excluded.dedup_key`, kind, key, fmtTime(now), sessionID)
	if err != nil {
		return n, false, err
	}
	if c, err := r.RowsAffected(); err != nil || c == 0 {
		return n, false, err
	}
	n, err = s.GetNotification(ctx, sessionID)
	return n, err == nil, err
}

// GetNotification renvoie la dernière notification d'une session.
func (s *Store) GetNotification(ctx context.Context, sessionID string) (Notification, error) {
	n, err := scanNotification(s.db.QueryRowContext(ctx, notificationSelect+"WHERE n.session_id = ?", sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

// ListNotifications renvoie les notifications, non lues d'abord, puis de la
// plus récente à la plus ancienne.
func (s *Store) ListNotifications(ctx context.Context) ([]Notification, error) {
	rows, err := s.db.QueryContext(ctx, notificationSelect+
		"ORDER BY n.read_at != '', n.created_at DESC, n.session_id LIMIT ?", MaxNotifications)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []Notification{}
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, n)
	}
	return list, rows.Err()
}

// ReadNotification marque comme lue la notification key d'une session. Si une
// plus récente l'a remplacée, elle reste non lue. Renvoie l'état actuel.
func (s *Store) ReadNotification(ctx context.Context, sessionID, key string, now time.Time) (Notification, error) {
	if _, err := s.db.ExecContext(ctx,
		"UPDATE notifications SET read_at = ? WHERE session_id = ? AND dedup_key = ? AND read_at = ''",
		fmtTime(now), sessionID, key); err != nil {
		return Notification{}, err
	}
	return s.GetNotification(ctx, sessionID)
}

// ReadNotificationsUntil marque comme lues les notifications créées jusqu'à
// until compris : une alerte arrivée après reste non lue.
func (s *Store) ReadNotificationsUntil(ctx context.Context, until, now time.Time) (int64, error) {
	r, err := s.db.ExecContext(ctx, "UPDATE notifications SET read_at = ? WHERE created_at <= ? AND read_at = ''",
		fmtTime(now), fmtTime(until))
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}
