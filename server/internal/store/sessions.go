package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/sessions"
)

// Session est une session Claude Code telle qu'enregistrée.
type Session struct {
	ID                string  `json:"id"`
	Machine           string  `json:"machine"`
	OSUser            string  `json:"os_user"`
	Cwd               string  `json:"cwd"`
	Model             string  `json:"model"`
	PermissionMode    string  `json:"permission_mode"`
	ClaudeCodeVersion string  `json:"claude_code_version,omitempty"`
	TranscriptPath    string  `json:"-"`
	State             string  `json:"state"`
	StateAt           string  `json:"state_at"`
	WaitingReason     string  `json:"waiting_reason,omitempty"`
	WaitingDetail     string  `json:"waiting_detail,omitempty"`
	WaitingSince      string  `json:"waiting_since,omitempty"`
	ErrorDetail       string  `json:"error_detail,omitempty"`
	FailureStreak     int     `json:"failure_streak"`
	CurrentTask       string  `json:"current_task"`
	LastTool          string  `json:"last_tool"`
	LastSummary       string  `json:"last_summary"`
	LastPrompt        string  `json:"last_prompt"`
	EventCount        int     `json:"event_count"`
	StartedAt         string  `json:"started_at"`
	EndedAt           *string `json:"ended_at"`
	LastEventAt       string  `json:"last_event_at"`

	// Contexte et consommation (phase 2).
	ContextWindow  int64           `json:"context_window"`
	CompactWindow  int64           `json:"compact_window"`
	ContextTokens  int64           `json:"context_tokens"`
	ContextAt      string          `json:"context_at,omitempty"`
	TokensIn       int64           `json:"tokens_in"`
	TokensOut      int64           `json:"tokens_out"`
	CacheRead      int64           `json:"cache_read"`
	CacheWrite     int64           `json:"cache_write"`
	CostUSD        float64         `json:"cost_usd"`
	CostUnknown    int64           `json:"cost_unknown"`
	Messages       int64           `json:"messages"`
	ToolCalls      int64           `json:"tool_calls"`
	Status         json.RawMessage `json:"status,omitempty"`
	ContextAlerted bool            `json:"-"`

	// Projet (phase 3).
	ProjectID   *int64 `json:"project_id"`
	ProjectName string `json:"project_name,omitempty"`
	Agent       string `json:"agent"` // claude ou codex (colonne générée)
	Title       string `json:"title,omitempty"`
	Imported    bool   `json:"imported,omitempty"`

	// RemoteID est l'identifiant Remote Control (session_…) d'une session
	// Claude Code : l'interface en fait un lien vers claude.ai (phase 13).
	RemoteID string `json:"remote_id,omitempty"`

	// Épingle (phase 3 bis) : écrite seulement par SetPinned, jamais par l'ingestion.
	PinnedAt string `json:"pinned_at,omitempty"`

	// Limite d'usage et reprise automatique (phase 3 ter, D32).
	LimitedUntil string `json:"limited_until,omitempty"`
	ResumeAt     string `json:"resume_at,omitempty"`
	Resumes      int    `json:"resumes,omitempty"`
	// AutoresumeCancelled est écrit seulement par SetAutoresume (interface) et
	// remis à faux à chaque nouvelle limite.
	AutoresumeCancelled bool `json:"autoresume_cancelled,omitempty"`

	// Branche de la racine connue la plus longue qui contient cwd, et
	// Worktree vrai si cette racine est une copie secondaire du projet sur la
	// machine (une autre racine plus courte existe) : l'interface montre alors
	// la branche plutôt que le nom du dossier (phase 10, F5).
	Branch   string `json:"branch,omitempty"`
	Worktree bool   `json:"worktree,omitempty"`

	// Champs calculés à la lecture (api.view).
	ContextLimit     int64    `json:"context_limit,omitempty"`
	ContextPct       *float64 `json:"context_pct,omitempty"`
	ContextEstimated bool     `json:"context_estimated,omitempty"`
}

const sessionColumns = `id, machine, os_user, cwd, model, permission_mode, claude_code_version,
	transcript_path, state, state_at, waiting_reason, waiting_detail, waiting_since, error_detail,
	failure_streak, current_task, last_tool, last_summary, last_prompt, event_count,
	started_at, ended_at, last_event_at, context_window, compact_window, context_tokens, context_at,
	tokens_in, tokens_out, cache_read, cache_write, cost_usd, cost_unknown, messages, tool_calls,
	status_json, context_alerted, project_id,
	COALESCE((SELECT p.name FROM projects p WHERE p.id = sessions.project_id), ''), title, imported, pinned_at,
	limited_until, resume_at, resumes, autoresume_cancelled, agent, remote_id,
	COALESCE((SELECT r.branch || char(31) || EXISTS(SELECT 1 FROM project_roots o
			WHERE o.project_id = r.project_id AND o.machine = r.machine AND length(o.path) < length(r.path))
		FROM project_roots r WHERE r.machine = sessions.machine
			AND (sessions.cwd = r.path OR substr(sessions.cwd, 1, length(r.path) + 1) = r.path || '/')
		ORDER BY length(r.path) DESC LIMIT 1), '')`

type scanner interface{ Scan(dest ...any) error }

func scanSession(r scanner) (Session, error) {
	var s Session
	var ended sql.NullString
	var status, root string
	err := r.Scan(&s.ID, &s.Machine, &s.OSUser, &s.Cwd, &s.Model, &s.PermissionMode,
		&s.ClaudeCodeVersion, &s.TranscriptPath, &s.State, &s.StateAt, &s.WaitingReason,
		&s.WaitingDetail, &s.WaitingSince, &s.ErrorDetail, &s.FailureStreak, &s.CurrentTask,
		&s.LastTool, &s.LastSummary, &s.LastPrompt, &s.EventCount, &s.StartedAt, &ended, &s.LastEventAt,
		&s.ContextWindow, &s.CompactWindow, &s.ContextTokens, &s.ContextAt, &s.TokensIn, &s.TokensOut,
		&s.CacheRead, &s.CacheWrite, &s.CostUSD, &s.CostUnknown, &s.Messages, &s.ToolCalls,
		&status, &s.ContextAlerted, &s.ProjectID, &s.ProjectName, &s.Title, &s.Imported, &s.PinnedAt,
		&s.LimitedUntil, &s.ResumeAt, &s.Resumes, &s.AutoresumeCancelled, &s.Agent, &s.RemoteID, &root)
	if branch, flag, ok := strings.Cut(root, "\x1f"); ok {
		s.Branch, s.Worktree = branch, flag == "1"
	}
	if ended.Valid {
		s.EndedAt = &ended.String
	}
	if status != "" {
		s.Status = json.RawMessage(status)
	}
	return s, err
}

func getSession(ctx context.Context, q querier, id string) (Session, error) {
	s, err := scanSession(q.QueryRowContext(ctx, "SELECT "+sessionColumns+" FROM sessions WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

func updateSession(ctx context.Context, q querier, s *Session) error {
	_, err := q.ExecContext(ctx, `UPDATE sessions SET machine = ?, os_user = ?, cwd = ?, model = ?,
		permission_mode = ?, transcript_path = ?, state = ?, state_at = ?, waiting_reason = ?,
		waiting_detail = ?, waiting_since = ?, error_detail = ?, failure_streak = ?, current_task = ?,
		last_tool = ?, last_summary = ?, last_prompt = ?, event_count = ?, started_at = ?,
		ended_at = ?, last_event_at = ?, claude_code_version = ?, context_window = ?,
		compact_window = ?, context_tokens = ?, context_at = ?, tokens_in = ?, tokens_out = ?,
		cache_read = ?, cache_write = ?, cost_usd = ?, cost_unknown = ?, messages = ?, tool_calls = ?,
		status_json = ?, context_alerted = ?, project_id = ?, title = ?, imported = ?,
		limited_until = ?, resume_at = ?, resumes = ?, remote_id = ? WHERE id = ?`,
		s.Machine, s.OSUser, s.Cwd, s.Model, s.PermissionMode, s.TranscriptPath, s.State, s.StateAt,
		s.WaitingReason, s.WaitingDetail, s.WaitingSince, s.ErrorDetail, s.FailureStreak, s.CurrentTask,
		s.LastTool, s.LastSummary, s.LastPrompt, s.EventCount, s.StartedAt, s.EndedAt, s.LastEventAt,
		s.ClaudeCodeVersion, s.ContextWindow, s.CompactWindow, s.ContextTokens, s.ContextAt,
		s.TokensIn, s.TokensOut, s.CacheRead, s.CacheWrite, s.CostUSD, s.CostUnknown, s.Messages,
		s.ToolCalls, string(s.Status), s.ContextAlerted, s.ProjectID, s.Title, s.Imported,
		s.LimitedUntil, s.ResumeAt, s.Resumes, s.RemoteID, s.ID)
	return err
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func (s *Session) snapshot() sessions.Snapshot {
	return sessions.Snapshot{
		State:         sessions.State(s.State),
		StateAt:       parseTime(s.StateAt),
		WaitingReason: s.WaitingReason,
		WaitingDetail: s.WaitingDetail,
		WaitingSince:  parseTime(s.WaitingSince),
		FailureStreak: s.FailureStreak,
		ErrorDetail:   s.ErrorDetail,
		LimitedUntil:  parseTime(s.LimitedUntil),
		ResumeAt:      parseTime(s.ResumeAt),
		Resumes:       s.Resumes,
	}
}

func optTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return fmtTime(t)
}

func (s *Session) applySnapshot(n sessions.Snapshot) {
	s.State = string(n.State)
	s.StateAt = fmtTime(n.StateAt)
	s.WaitingReason, s.WaitingDetail = n.WaitingReason, n.WaitingDetail
	s.WaitingSince = ""
	if !n.WaitingSince.IsZero() {
		s.WaitingSince = fmtTime(n.WaitingSince)
	}
	s.FailureStreak, s.ErrorDetail = n.FailureStreak, n.ErrorDetail
	s.LimitedUntil, s.ResumeAt, s.Resumes = optTime(n.LimitedUntil), optTime(n.ResumeAt), n.Resumes
}

// GetSession lit une session.
func (s *Store) GetSession(ctx context.Context, id string) (Session, error) {
	return getSession(ctx, s.ro, id)
}

// ListSessions renvoie les sessions non fermées, les épinglées et celles fermées après
// closedSince, épinglées en tête, puis de la plus récemment active à la plus ancienne.
func (s *Store) ListSessions(ctx context.Context, closedSince time.Time, limit int) ([]Session, error) {
	rows, err := s.ro.QueryContext(ctx, "SELECT "+sessionColumns+` FROM sessions
		WHERE state != 'closed' OR ended_at >= ? OR pinned_at != ''
		ORDER BY pinned_at != '' DESC, last_event_at DESC LIMIT ?`, fmtTime(closedSince), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Session{}
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// SetPinned épingle (at non vide) ou désépingle (at vide) une session et la
// renvoie à jour.
func (s *Store) SetPinned(ctx context.Context, id string, at time.Time) (Session, error) {
	v := ""
	if !at.IsZero() {
		v = fmtTime(at)
	}
	res, err := s.db.ExecContext(ctx, "UPDATE sessions SET pinned_at = ? WHERE id = ?", v, id)
	if err != nil {
		return Session{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Session{}, ErrNotFound
	}
	return getSession(ctx, s.db, id)
}

// SetAutoresume annule (cancelled vrai) ou rétablit la reprise automatique
// d'une session et la renvoie à jour.
func (s *Store) SetAutoresume(ctx context.Context, id string, cancelled bool) (Session, error) {
	res, err := s.db.ExecContext(ctx, "UPDATE sessions SET autoresume_cancelled = ? WHERE id = ?", cancelled, id)
	if err != nil {
		return Session{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Session{}, ErrNotFound
	}
	return getSession(ctx, s.db, id)
}

// Task est une tâche de l'agent.
type Task struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	ActiveForm string `json:"active_form,omitempty"`
	State      string `json:"state"` // pending, in_progress, completed
	UpdatedAt  string `json:"updated_at"`
}

// Tasks renvoie les tâches d'une session (hors tâches supprimées), dans l'ordre de création.
func (s *Store) Tasks(ctx context.Context, sessionID string) ([]Task, error) {
	rows, err := s.ro.QueryContext(ctx, `SELECT external_id, title, active_form, state, updated_at
		FROM tasks WHERE session_id = ? AND state != 'deleted' ORDER BY id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Task{}
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.Title, &t.ActiveForm, &t.State, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// taskChange est une mise à jour de tâche extraite d'un événement ; state vide
// laisse l'état inchangé (ou « pending » à la création).
type taskChange struct {
	id, title, activeForm, state string
}

// taskChanges extrait les changements de tâches : hooks TaskCreated et
// TaskCompleted, et PostToolUse des outils TaskCreate, TaskUpdate, TodoWrite
// (formats observés dans tests/fixtures/hooks/taches).
func taskChanges(typ string, ev map[string]any) (changes []taskChange, todoCount int) {
	todoCount = -1
	switch typ {
	case "TaskCreated":
		changes = append(changes, taskChange{id: hookdata.Str(ev, "task_id"), title: hookdata.Str(ev, "task_subject")})
	case "TaskCompleted":
		changes = append(changes, taskChange{id: hookdata.Str(ev, "task_id"), title: hookdata.Str(ev, "task_subject"), state: "completed"})
	case "PostToolUse":
		in := hookdata.Obj(ev, "tool_input")
		switch hookdata.Str(ev, "tool_name") {
		case "TaskCreate":
			task := hookdata.Obj(hookdata.Obj(ev, "tool_response"), "task")
			changes = append(changes, taskChange{id: hookdata.Str(task, "id"),
				title: hookdata.Str(in, "subject"), activeForm: hookdata.Str(in, "activeForm")})
		case "TaskUpdate":
			changes = append(changes, taskChange{id: hookdata.Str(in, "taskId"), title: hookdata.Str(in, "subject"),
				activeForm: hookdata.Str(in, "activeForm"), state: taskState(hookdata.Str(in, "status"))})
		case "TodoWrite":
			todos, _ := in["todos"].([]any)
			todoCount = 0
			for i, t := range todos {
				m, _ := t.(map[string]any)
				if m == nil {
					continue
				}
				todoCount = i + 1
				changes = append(changes, taskChange{id: "todo-" + strconv.Itoa(i+1), title: hookdata.Str(m, "content"),
					activeForm: hookdata.Str(m, "activeForm"), state: taskState(hookdata.Str(m, "status"))})
			}
		}
	}
	return changes, todoCount
}

func taskState(s string) string {
	switch s {
	case "pending", "in_progress", "completed", "deleted":
		return s
	default:
		return ""
	}
}

func ingestTasks(ctx context.Context, q querier, sessionID, typ string, ev map[string]any, ts string) error {
	changes, todoCount := taskChanges(typ, ev)
	for _, c := range changes {
		if c.id == "" {
			continue
		}
		initial, given := c.state, 1
		if initial == "" {
			initial, given = "pending", 0
		}
		if _, err := q.ExecContext(ctx, `
			INSERT INTO tasks (session_id, external_id, title, active_form, state, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(session_id, external_id) DO UPDATE SET
				title = CASE WHEN excluded.title != '' THEN excluded.title ELSE tasks.title END,
				active_form = CASE WHEN excluded.active_form != '' THEN excluded.active_form ELSE tasks.active_form END,
				state = CASE WHEN ? = 1 AND excluded.updated_at >= tasks.updated_at THEN excluded.state ELSE tasks.state END,
				updated_at = MAX(tasks.updated_at, excluded.updated_at)`,
			sessionID, c.id, hookdata.Truncate(c.title, 300), hookdata.Truncate(c.activeForm, 300), initial, ts, given); err != nil {
			return err
		}
	}
	if todoCount >= 0 {
		// TodoWrite remplace toute la liste : les éléments au-delà disparaissent.
		rows, err := q.QueryContext(ctx, `SELECT external_id FROM tasks WHERE session_id = ? AND external_id LIKE 'todo-%'`, sessionID)
		if err != nil {
			return err
		}
		var stale []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			if n, err := strconv.Atoi(id[len("todo-"):]); err == nil && n > todoCount {
				stale = append(stale, id)
			}
		}
		_ = rows.Close()
		for _, id := range stale {
			if _, err := q.ExecContext(ctx, `UPDATE tasks SET state = 'deleted', updated_at = ?
				WHERE session_id = ? AND external_id = ?`, ts, sessionID, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// Alert est une alerte envoyée.
type Alert struct {
	SessionID    string
	Reason       string
	Detail       string
	WaitingSince string
	SentAt       time.Time
}

// InsertAlert enregistre une alerte envoyée pour un épisode d'attente.
func (s *Store) InsertAlert(ctx context.Context, a Alert) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO alerts (session_id, type, sent_at, reason, detail, waiting_since)
		VALUES (?, 'discord', ?, ?, ?, ?)`, a.SessionID, fmtTime(a.SentAt), a.Reason, a.Detail, a.WaitingSince)
	return err
}

// AlertSent indique si une alerte a déjà été envoyée pour cet épisode d'attente.
func (s *Store) AlertSent(ctx context.Context, sessionID, waitingSince string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM alerts WHERE session_id = ? AND waiting_since = ?`,
		sessionID, waitingSince).Scan(&n)
	return n > 0, err
}
