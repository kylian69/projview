package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/sessions"
)

// ErrNotFound signale une ligne absente.
var ErrNotFound = errors.New("introuvable")

// NewEvent est un événement prêt à être enregistré (contenu déjà réduit et masqué).
type NewEvent struct {
	UID        string // identifiant créé par le client, vide pour un envoi manuel
	SessionID  string
	Type       string
	TS         time.Time // horodatage côté machine
	ReceivedAt time.Time // horodatage côté serveur
	Machine    string
	OSUser     string
	Cwd        string
	RemoteID   string // identifiant Remote Control, vide si absent
	Tool       string
	Summary    string
	Content    json.RawMessage
	// Parsed est le contenu décodé : il alimente la machine d'états et les tâches.
	Parsed map[string]any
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

// IngestResult décrit l'effet d'un événement enregistré.
type IngestResult struct {
	Duplicate bool // uid déjà reçu : rien n'a été enregistré
	Event     Event
	Session   Session
	Change    sessions.Change
}

// InsertEvent enregistre un événement et renvoie son identifiant (0 si doublon).
func (s *Store) InsertEvent(ctx context.Context, e NewEvent) (int64, error) {
	r, err := s.Ingest(ctx, e)
	return r.Event.ID, err
}

// Ingest enregistre l'événement, crée ou met à jour la session (machine
// d'états, dernier outil, tâches de l'agent), le tout dans une transaction.
func (s *Store) Ingest(ctx context.Context, e NewEvent) (IngestResult, error) {
	var res IngestResult
	ts := fmtTime(e.TS)
	recv := fmtTime(e.ReceivedAt)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()

	if e.UID != "" {
		var one int
		err := tx.QueryRowContext(ctx, "SELECT 1 FROM events WHERE uid = ?", e.UID).Scan(&one)
		if err == nil {
			res.Duplicate = true
			return res, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return res, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (id, machine, os_user, cwd, started_at, last_event_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO NOTHING`,
		e.SessionID, e.Machine, e.OSUser, e.Cwd, ts, ts); err != nil {
		return res, fmt.Errorf("session : %w", err)
	}
	sess, err := getSession(ctx, tx, e.SessionID)
	if err != nil {
		return res, err
	}

	var uid any
	if e.UID != "" {
		uid = e.UID
	}
	r, err := tx.ExecContext(ctx, `
		INSERT INTO events (uid, session_id, type, ts, received_at, machine, tool, summary, content)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uid, e.SessionID, e.Type, ts, recv, e.Machine, e.Tool, e.Summary, string(e.Content))
	if err != nil {
		return res, fmt.Errorf("événement : %w", err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		return res, err
	}

	ev := e.Parsed
	if ev == nil {
		ev = map[string]any{}
	}
	newest := ts >= sess.LastEventAt // événement le plus récent reçu pour la session
	prevState, prevReason, prevLast := sess.State, sess.WaitingReason, sess.LastEventAt
	if ts < sess.StartedAt {
		sess.StartedAt = ts
	}
	if newest {
		sess.LastEventAt = ts
		setIf(&sess.Cwd, e.Cwd)
		setIf(&sess.Machine, e.Machine)
		setIf(&sess.OSUser, e.OSUser)
		setIf(&sess.RemoteID, e.RemoteID)
		setIf(&sess.Model, hookdata.Str(ev, "model"))
		setIf(&sess.PermissionMode, hookdata.Str(ev, "permission_mode"))
		setIf(&sess.TranscriptPath, hookdata.Str(ev, "transcript_path"))
		if cw := hookdata.Obj(ev, "context_window"); cw != nil {
			if n := toInt(cw["context_window_size"]); n > 0 && n <= 100_000_000 {
				sess.ContextWindow = n
			}
		}
		if e.Tool != "" {
			sess.LastTool = e.Tool
		}
		if e.Summary != "" {
			sess.LastSummary = e.Summary
		}
		if e.Type == "UserPromptSubmit" {
			sess.LastPrompt = hookdata.Truncate(e.Summary, 200)
		}
	}
	sess.EventCount++

	in := sessions.FromEvent(ev, parseTime(ts))
	if in.PermissionHeld, err = permissionHeld(ctx, tx, e.SessionID, e.Type, ev, e.ReceivedAt); err != nil {
		return res, err
	}
	snap, change := sessions.Apply(sess.snapshot(), in)
	if change.Applied {
		sess.applySnapshot(snap)
		switch snap.State {
		case sessions.Closed:
			sess.EndedAt = &ts
		default:
			sess.EndedAt = nil
		}
	}
	if change.Applied && snap.State != sessions.State(prevState) {
		if err := recordStateChange(ctx, tx, e.SessionID, prevState, prevReason, prevLast, ts); err != nil {
			return res, err
		}
	}
	if err := addCounters(ctx, tx, e.SessionID, dayOf(e.TS, s.loc), eventCounters(e.Type, ev)); err != nil {
		return res, err
	}
	if change.EnteredLimit && sess.AutoresumeCancelled {
		// Nouvelle limite : la reprise automatique redevient la règle.
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET autoresume_cancelled = 0 WHERE id = ?", e.SessionID); err != nil {
			return res, err
		}
		sess.AutoresumeCancelled = false
	}
	if change.LeftWait {
		if _, err := tx.ExecContext(ctx,
			"UPDATE alerts SET acked_at = ? WHERE session_id = ? AND acked_at IS NULL AND reason != 'context'", ts, e.SessionID); err != nil {
			return res, err
		}
	}

	if err := ingestTasks(ctx, tx, e.SessionID, e.Type, ev, ts); err != nil {
		return res, fmt.Errorf("tâches : %w", err)
	}
	cwd := e.Cwd
	if cwd == "" {
		cwd = sess.Cwd
	}
	if err := addHistory(ctx, tx, e.SessionID, ts, historyItems(e.Type, ev, cwd)); err != nil {
		return res, err
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT COALESCE(NULLIF(active_form, ''), title) FROM tasks
		WHERE session_id = ? AND state = 'in_progress' ORDER BY updated_at DESC, id DESC LIMIT 1), '')`,
		e.SessionID).Scan(&sess.CurrentTask); err != nil {
		return res, err
	}
	if err := attachSession(ctx, tx, &sess); err != nil {
		return res, err
	}
	if err := updateSession(ctx, tx, &sess); err != nil {
		return res, err
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	res.Session = sess
	res.Change = change
	res.Event = Event{ID: id, SessionID: e.SessionID, Type: e.Type, TS: ts, ReceivedAt: recv,
		Machine: e.Machine, Tool: e.Tool, Summary: e.Summary, Content: e.Content}
	return res, nil
}

func setIf(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}

func fmtTime(t time.Time) string { return t.UTC().Format(TimeFormat) }

// RecentEvents renvoie les derniers événements reçus, du plus récent au plus ancien.
func (s *Store) RecentEvents(ctx context.Context, limit int) ([]Event, error) {
	return queryEvents(ctx, s.db, `
		SELECT id, session_id, type, ts, received_at, machine, tool, summary, content
		FROM events ORDER BY id DESC LIMIT ?`, limit)
}

// SessionEvents renvoie les événements d'une session, du plus récent au plus
// ancien, avant l'identifiant before (0 : depuis le dernier).
func (s *Store) SessionEvents(ctx context.Context, sessionID string, before int64, limit int) ([]Event, error) {
	if before <= 0 {
		before = 1 << 62
	}
	return queryEvents(ctx, s.db, `
		SELECT id, session_id, type, ts, received_at, machine, tool, summary, content
		FROM events WHERE session_id = ? AND id < ?
		ORDER BY id DESC LIMIT ?`, sessionID, before, limit)
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func queryEvents(ctx context.Context, q querier, query string, args ...any) ([]Event, error) {
	rows, err := q.QueryContext(ctx, query, args...)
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
