package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kylian69/projview/internal/projectdata"
)

// Clause SQL : le dossier (paramètre) est la racine r.path ou se trouve
// dessous (séparateur / ou \).
const underRoot = `(r.path = ? OR substr(?, 1, length(r.path) + 1) IN (r.path || '/', r.path || '\'))`

// attachSession rattache une session sans projet à la racine connue la plus
// longue qui contient son dossier, sur la même machine (D25).
func attachSession(ctx context.Context, q querier, sess *Session) error {
	if sess.ProjectID != nil || sess.Cwd == "" || sess.Machine == "" {
		return nil
	}
	id, name, err := bestRoot(ctx, q, sess.Machine, sess.Cwd)
	if err != nil || id == 0 {
		return err
	}
	sess.ProjectID, sess.ProjectName = &id, name
	return nil
}

func bestRoot(ctx context.Context, q querier, machine, cwd string) (int64, string, error) {
	var id int64
	var name string
	err := q.QueryRowContext(ctx, `
		SELECT r.project_id, p.name FROM project_roots r JOIN projects p ON p.id = r.project_id
		WHERE r.machine = ? AND `+underRoot+`
		ORDER BY length(r.path) DESC LIMIT 1`, machine, cwd, cwd).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return id, name, err
}

// reattach recalcule le projet des sessions de la machine situées sous path
// (nouvelle racine, ou racine passée d'un projet à un autre).
func reattach(ctx context.Context, q querier, machine, path string) error {
	rows, err := q.QueryContext(ctx, `
		SELECT id, cwd, project_id FROM sessions
		WHERE machine = ? AND (cwd = ? OR substr(cwd, 1, length(?) + 1) IN (? || '/', ? || '\'))`,
		machine, path, path, path, path)
	if err != nil {
		return err
	}
	type row struct {
		id, cwd string
		pid     sql.NullInt64
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.cwd, &r.pid); err != nil {
			_ = rows.Close()
			return err
		}
		list = append(list, r)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range list {
		best, _, err := bestRoot(ctx, q, machine, r.cwd)
		if err != nil {
			return err
		}
		if best == 0 || (r.pid.Valid && r.pid.Int64 == best) {
			continue
		}
		if _, err := q.ExecContext(ctx, "UPDATE sessions SET project_id = ? WHERE id = ?", best, r.id); err != nil {
			return err
		}
	}
	return nil
}

// NewSnapshot est un instantané à enregistrer.
type NewSnapshot struct {
	Machine    string
	OSUser     string
	Snap       projectdata.Snapshot
	ReceivedAt time.Time
}

// MergeWindow : un instantané identique au précédent de la même racine, pris
// moins d'une heure après, le remplace au lieu de s'ajouter (D26).
const MergeWindow = time.Hour

// IngestSnapshot enregistre un instantané : projet (créé ou mis à jour),
// racine, commits, instantané, puis rattachement des sessions de la racine.
// Il renvoie l'identifiant du projet.
func (s *Store) IngestSnapshot(ctx context.Context, n NewSnapshot) (int64, error) {
	sn := n.Snap
	now := fmtTime(n.ReceivedAt)
	taken := normTS(sn.TS)
	if taken > now {
		taken = now // horloge de la machine en avance
	}
	stack, _ := json.Marshal(nonNil(sn.Stack))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var pid int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO projects (key, name, registered, stack, description, web_url, has_claude_md, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET name = excluded.name,
			registered = MAX(registered, excluded.registered), stack = excluded.stack,
			description = CASE WHEN excluded.description != '' THEN excluded.description ELSE description END,
			web_url = CASE WHEN excluded.web_url != '' THEN excluded.web_url ELSE web_url END,
			has_claude_md = excluded.has_claude_md, updated_at = excluded.updated_at
		RETURNING id`,
		sn.Key, sn.Name, sn.Register, string(stack), sn.Description, sn.WebURL, sn.HasClaudeMD, now).Scan(&pid); err != nil {
		return 0, fmt.Errorf("projet : %w", err)
	}

	// La racine peut changer de projet (remote ajouté, dépôt déplacé).
	var old sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT project_id FROM project_roots WHERE machine = ? AND path = ?",
		n.Machine, sn.Root).Scan(&old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_roots (project_id, machine, path, branch, git, last_snapshot_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(machine, path) DO UPDATE SET project_id = excluded.project_id,
			branch = excluded.branch, git = excluded.git,
			last_snapshot_at = MAX(last_snapshot_at, excluded.last_snapshot_at)`,
		pid, n.Machine, sn.Root, sn.Branch, sn.Git, taken); err != nil {
		return 0, fmt.Errorf("racine : %w", err)
	}

	for _, c := range sn.Commits {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO commits (project_id, hash, ts, subject, files) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(project_id, hash) DO NOTHING`,
			pid, c.Hash, normTS(c.TS), c.Subject, c.Files); err != nil {
			return 0, fmt.Errorf("commit : %w", err)
		}
	}

	if err := insertSnapshot(ctx, tx, pid, n.Machine, taken, sn); err != nil {
		return 0, err
	}
	if err := reattach(ctx, tx, n.Machine, sn.Root); err != nil {
		return 0, fmt.Errorf("rattachement : %w", err)
	}
	if old.Valid && old.Int64 != pid {
		if err := dropIfEmpty(ctx, tx, old.Int64); err != nil {
			return 0, err
		}
	}
	// Autres worktrees du dépôt (D31) : racines sans instantané propre.
	for _, w := range sn.Worktrees {
		if err := addWorktreeRoot(ctx, tx, pid, n.Machine, w); err != nil {
			return 0, fmt.Errorf("worktree : %w", err)
		}
	}
	// En dernier : toutes les racines (worktrees compris) sont connues, la
	// racine la plus longue de chaque session est donc juste.
	if err := attachCommits(ctx, tx, pid, n.Machine, sn.Root, sn.Commits); err != nil {
		return 0, fmt.Errorf("commits des sessions : %w", err)
	}
	return pid, tx.Commit()
}

// addWorktreeRoot déclare un worktree comme racine du projet. Une racine déjà
// connue garde sa branche et la date de son dernier instantané ; si elle
// appartenait à un autre projet, elle change de projet.
func addWorktreeRoot(ctx context.Context, tx *sql.Tx, pid int64, machine, path string) error {
	var old sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT project_id FROM project_roots WHERE machine = ? AND path = ?",
		machine, path).Scan(&old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_roots (project_id, machine, path, branch, git, last_snapshot_at)
		VALUES (?, ?, ?, '', 1, '')
		ON CONFLICT(machine, path) DO UPDATE SET project_id = excluded.project_id`,
		pid, machine, path); err != nil {
		return err
	}
	if err := reattach(ctx, tx, machine, path); err != nil {
		return err
	}
	if old.Valid && old.Int64 != pid {
		return dropIfEmpty(ctx, tx, old.Int64)
	}
	return nil
}

// dropIfEmpty supprime un projet qui n'a plus ni racine ni session.
func dropIfEmpty(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?
		AND NOT EXISTS (SELECT 1 FROM project_roots WHERE project_id = ?)
		AND NOT EXISTS (SELECT 1 FROM sessions WHERE project_id = ?)`, id, id, id)
	return err
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func insertSnapshot(ctx context.Context, tx *sql.Tx, pid int64, machine, taken string, sn projectdata.Snapshot) error {
	head := ""
	if sn.Head != nil {
		head = sn.Head.Hash
	}
	d := sn
	d.Commits = nil
	d.SessionID, d.Cwd, d.Register, d.Worktrees = "", "", false, nil
	detail, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var lastID int64
	var lastAt, lastHead string
	var lastChecked, lastTotal, lastTodo, lastFiles int
	err = tx.QueryRowContext(ctx, `
		SELECT id, taken_at, last_commit, checked, checkbox_total, todo_count, file_count FROM snapshots
		WHERE project_id = ? AND machine = ? AND root_path = ? ORDER BY taken_at DESC, id DESC LIMIT 1`,
		pid, machine, sn.Root).Scan(&lastID, &lastAt, &lastHead, &lastChecked, &lastTotal, &lastTodo, &lastFiles)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && taken < lastAt {
		return nil // instantané plus ancien que le dernier connu (rejeu de la file)
	}
	same := err == nil && lastHead == head && lastChecked == sn.Checked && lastTotal == sn.Total &&
		lastTodo == sn.TodoCount && lastFiles == sn.FileCount && parseTime(taken).Sub(parseTime(lastAt)) < MergeWindow
	if same {
		_, err := tx.ExecContext(ctx, `UPDATE snapshots SET taken_at = ?, branch = ?, commit_count = ?, detail = ?
			WHERE id = ?`, taken, sn.Branch, sn.CommitCount, string(detail), lastID)
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO snapshots (project_id, taken_at, machine, root_path, branch, last_commit, commit_count,
			checked, checkbox_total, todo_count, file_count, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pid, taken, machine, sn.Root, sn.Branch, head, sn.CommitCount, sn.Checked, sn.Total, sn.TodoCount,
		sn.FileCount, string(detail)); err != nil {
		return fmt.Errorf("instantané : %w", err)
	}
	// Le détail ne reste que dans le dernier instantané de la racine.
	_, err = tx.ExecContext(ctx, `UPDATE snapshots SET detail = '' WHERE project_id = ? AND machine = ?
		AND root_path = ? AND taken_at < ? AND detail != ''`, pid, machine, sn.Root, taken)
	return err
}

// NewHistory est une session passée importée.
type NewHistory struct {
	Machine string
	OSUser  string
	H       projectdata.History
}

// IngestHistory crée une session passée, fermée. Une session déjà connue
// n'est pas écrasée : seuls ses champs vides sont complétés (D27).
func (s *Store) IngestHistory(ctx context.Context, n NewHistory) (Session, error) {
	h := n.H
	start, end := normTS(h.Start), normTS(h.End)
	if end < start {
		end = start
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (id, machine, os_user, cwd, model, claude_code_version, state, state_at,
			started_at, ended_at, last_event_at, title, imported)
		VALUES (?, ?, ?, ?, ?, ?, 'closed', ?, ?, ?, ?, ?, 1)
		ON CONFLICT(id) DO NOTHING`,
		h.SessionID, n.Machine, n.OSUser, h.Cwd, h.Model, h.Version, end, start, end, end, h.Title); err != nil {
		return Session{}, fmt.Errorf("session : %w", err)
	}
	sess, err := getSession(ctx, tx, h.SessionID)
	if err != nil {
		return sess, err
	}
	setIf(&sess.Title, h.Title)
	setIf(&sess.Cwd, h.Cwd)
	setIf(&sess.Model, h.Model)
	setIf(&sess.ClaudeCodeVersion, h.Version)
	if sess.Machine == "" {
		sess.Machine = n.Machine
	}
	if start < sess.StartedAt {
		sess.StartedAt = start
	}
	if err := attachSession(ctx, tx, &sess); err != nil {
		return sess, err
	}
	if err := updateSession(ctx, tx, &sess); err != nil {
		return sess, err
	}
	if err := setHistoryTitle(ctx, tx, sess.ID, sess.StartedAt, sess.Title); err != nil {
		return sess, err
	}
	return sess, tx.Commit()
}

// Root est une racine d'un projet sur une machine.
type Root struct {
	Machine        string          `json:"machine"`
	Path           string          `json:"path"`
	Branch         string          `json:"branch"`
	Git            bool            `json:"git"`
	LastSnapshotAt string          `json:"last_snapshot_at"`
	Snapshot       json.RawMessage `json:"snapshot,omitempty"` // dernier instantané détaillé
}

// Project résume un projet.
type Project struct {
	ID          int64           `json:"id"`
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Registered  bool            `json:"registered"`
	Description string          `json:"description"`
	WebURL      string          `json:"web_url,omitempty"`
	Stack       json.RawMessage `json:"stack"`
	HasClaudeMD bool            `json:"has_claude_md"`
	// RemotePermissions : réponse aux autorisations depuis l'interface (D36).
	RemotePermissions bool        `json:"remote_permissions"`
	CreatedAt         string      `json:"created_at"`
	LastActivityAt    string      `json:"last_activity_at"`
	Branch            string      `json:"branch,omitempty"` // racine la plus récente
	Machines          []string    `json:"machines"`
	CommitCount       int         `json:"commit_count"`
	LastCommit        *CommitView `json:"last_commit,omitempty"`
	FileCount         int         `json:"file_count"`
	Checked           int         `json:"checked"`
	Total             int         `json:"total"`
	TodoCount         int         `json:"todo_count"`
	Sessions          int         `json:"sessions"`
	ActiveSessions    int         `json:"active_sessions"`
	CostUSD           float64     `json:"cost_usd"`
	Roots             []Root      `json:"roots,omitempty"`
}

// CommitView est un commit tel qu'affiché.
type CommitView struct {
	Hash    string `json:"hash"`
	TS      string `json:"ts"`
	Subject string `json:"subject"`
	Files   int    `json:"files,omitempty"`
	// SessionID est la session pendant laquelle le commit a été fait (F4).
	SessionID string `json:"session_id,omitempty"`
	// URL du commit sur GitHub, quand le dépôt y est (page Session).
	URL string `json:"url,omitempty"`
}

// ActiveWithin : une session non fermée sans événement depuis plus longtemps
// n'est plus comptée comme active (elle est « silencieuse »).
const ActiveWithin = 30 * time.Minute

const projectColumns = `p.id, p.key, p.name, p.registered, p.description, p.web_url, p.stack, p.has_claude_md,
	p.remote_permissions, p.created_at,
	MAX(p.created_at,
		COALESCE((SELECT MAX(last_event_at) FROM sessions WHERE project_id = p.id), ''),
		COALESCE((SELECT MAX(ts) FROM commits WHERE project_id = p.id), ''),
		COALESCE((SELECT MAX(taken_at) FROM snapshots WHERE project_id = p.id), '')),
	(SELECT COUNT(*) FROM sessions WHERE project_id = p.id),
	(SELECT COUNT(*) FROM sessions WHERE project_id = p.id AND state != 'closed' AND last_event_at >= ?),
	COALESCE((SELECT SUM(cost_usd) FROM sessions WHERE project_id = p.id), 0)`

func scanProject(r scanner) (Project, error) {
	var p Project
	var stack string
	err := r.Scan(&p.ID, &p.Key, &p.Name, &p.Registered, &p.Description, &p.WebURL, &stack, &p.HasClaudeMD,
		&p.RemotePermissions, &p.CreatedAt, &p.LastActivityAt, &p.Sessions, &p.ActiveSessions, &p.CostUSD)
	if stack == "" {
		stack = "[]"
	}
	p.Stack = json.RawMessage(stack)
	return p, err
}

// fillLatest complète le projet avec ses racines et son dernier instantané.
// Sans detail, seul l'instantané de la racine la plus récente est lu : les
// autres (jusqu'à 256 Kio chacun) ne serviraient à rien.
func (s *Store) fillLatest(ctx context.Context, p *Project, detail bool) error {
	rows, err := s.ro.QueryContext(ctx, `
		SELECT r.machine, r.path, r.branch, r.git, r.last_snapshot_at,
			CASE WHEN ? OR ROW_NUMBER() OVER (ORDER BY r.last_snapshot_at DESC, r.rowid) = 1 THEN
			COALESCE((SELECT detail FROM snapshots sn WHERE sn.project_id = r.project_id
				AND sn.machine = r.machine AND sn.root_path = r.path ORDER BY taken_at DESC, id DESC LIMIT 1), '')
			ELSE '' END
		FROM project_roots r WHERE r.project_id = ? ORDER BY r.last_snapshot_at DESC, r.rowid`, detail, p.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	machines := map[string]bool{}
	p.Machines = []string{}
	p.Roots = []Root{}
	for rows.Next() {
		var r Root
		var d string
		if err := rows.Scan(&r.Machine, &r.Path, &r.Branch, &r.Git, &r.LastSnapshotAt, &d); err != nil {
			return err
		}
		if !machines[r.Machine] {
			machines[r.Machine] = true
			p.Machines = append(p.Machines, r.Machine)
		}
		if len(p.Roots) == 0 && d != "" {
			// Racine la plus récente : ses compteurs résument le projet.
			var sn projectdata.Snapshot
			if json.Unmarshal([]byte(d), &sn) == nil {
				p.Branch, p.CommitCount, p.FileCount = sn.Branch, sn.CommitCount, sn.FileCount
				p.Checked, p.Total, p.TodoCount = sn.Checked, sn.Total, sn.TodoCount
			}
		}
		if detail && d != "" {
			r.Snapshot = json.RawMessage(d)
		}
		p.Roots = append(p.Roots, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var c CommitView
	err = s.ro.QueryRowContext(ctx, `SELECT hash, ts, subject, files FROM commits WHERE project_id = ?
		ORDER BY ts DESC, id DESC LIMIT 1`, p.ID).Scan(&c.Hash, &c.TS, &c.Subject, &c.Files)
	if err == nil {
		p.LastCommit = &c
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !detail {
		p.Roots = nil
	}
	return nil
}

// ListProjects renvoie tous les projets, les plus récemment actifs d'abord.
func (s *Store) ListProjects(ctx context.Context, now time.Time) ([]Project, error) {
	rows, err := s.ro.QueryContext(ctx, "SELECT "+projectColumns+" FROM projects p ORDER BY 11 DESC LIMIT 500",
		fmtTime(now.Add(-ActiveWithin)))
	if err != nil {
		return nil, err
	}
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.fillLatest(ctx, &out[i], false); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []Project{}
	}
	return out, nil
}

// GetProject renvoie un projet avec ses racines et leur dernier instantané.
func (s *Store) GetProject(ctx context.Context, id int64, now time.Time) (Project, error) {
	p, err := scanProject(s.ro.QueryRowContext(ctx, "SELECT "+projectColumns+" FROM projects p WHERE p.id = ?",
		fmtTime(now.Add(-ActiveWithin)), id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	return p, s.fillLatest(ctx, &p, true)
}

// TimelineSession est une session sur la frise.
type TimelineSession struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Start   string  `json:"start"`
	End     string  `json:"end"`
	State   string  `json:"state"`
	Machine string  `json:"machine"`
	Model   string  `json:"model,omitempty"`
	CostUSD float64 `json:"cost_usd"`
}

// ProgressPoint est l'avancement des cases à une date, pour une racine.
type ProgressPoint struct {
	TS      string `json:"ts"`
	Machine string `json:"machine"`
	Root    string `json:"root"`
	Checked int    `json:"checked"`
	Total   int    `json:"total"`
}

// Timeline regroupe ce que montre la frise d'un projet.
type Timeline struct {
	Commits  []CommitView      `json:"commits"`
	Sessions []TimelineSession `json:"sessions"`
	Progress []ProgressPoint   `json:"progress"`
}

// Limites de la frise.
const (
	TimelineCommits  = 2000
	TimelineSessions = 500
)

// ProjectTimeline renvoie les commits, les sessions et l'avancement d'un projet.
func (s *Store) ProjectTimeline(ctx context.Context, id int64) (Timeline, error) {
	t := Timeline{Commits: []CommitView{}, Sessions: []TimelineSession{}, Progress: []ProgressPoint{}}
	var one int
	if err := s.ro.QueryRowContext(ctx, "SELECT 1 FROM projects WHERE id = ?", id).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return t, ErrNotFound
		}
		return t, err
	}
	rows, err := s.ro.QueryContext(ctx, `SELECT hash, ts, subject, files, COALESCE(session_id, '') FROM (
		SELECT hash, ts, subject, files, session_id, id FROM commits WHERE project_id = ? ORDER BY ts DESC, id DESC LIMIT ?)
		ORDER BY ts, id`, id, TimelineCommits)
	if err != nil {
		return t, err
	}
	for rows.Next() {
		var c CommitView
		if err := rows.Scan(&c.Hash, &c.TS, &c.Subject, &c.Files, &c.SessionID); err != nil {
			_ = rows.Close()
			return t, err
		}
		t.Commits = append(t.Commits, c)
	}
	_ = rows.Close()
	rows, err = s.ro.QueryContext(ctx, `SELECT id, COALESCE(NULLIF(title, ''), last_prompt), started_at,
		COALESCE(ended_at, last_event_at), state, machine, model, cost_usd FROM (
		SELECT * FROM sessions WHERE project_id = ? ORDER BY started_at DESC LIMIT ?) ORDER BY started_at`,
		id, TimelineSessions)
	if err != nil {
		return t, err
	}
	for rows.Next() {
		var x TimelineSession
		if err := rows.Scan(&x.ID, &x.Title, &x.Start, &x.End, &x.State, &x.Machine, &x.Model, &x.CostUSD); err != nil {
			_ = rows.Close()
			return t, err
		}
		t.Sessions = append(t.Sessions, x)
	}
	_ = rows.Close()
	rows, err = s.ro.QueryContext(ctx, `SELECT taken_at, machine, root_path, checked, checkbox_total
		FROM snapshots WHERE project_id = ? ORDER BY taken_at LIMIT 5000`, id)
	if err != nil {
		return t, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var p ProgressPoint
		if err := rows.Scan(&p.TS, &p.Machine, &p.Root, &p.Checked, &p.Total); err != nil {
			return t, err
		}
		t.Progress = append(t.Progress, p)
	}
	return t, rows.Err()
}

// ProjectSessions renvoie les sessions d'un projet, les plus récentes
// d'abord ; before (date de début) sert à paginer.
func (s *Store) ProjectSessions(ctx context.Context, id int64, before string, limit int) ([]Session, error) {
	if before == "" {
		before = "9999"
	}
	rows, err := s.ro.QueryContext(ctx, "SELECT "+sessionColumns+` FROM sessions
		WHERE project_id = ? AND started_at < ? ORDER BY started_at DESC LIMIT ?`, id, before, limit)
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
