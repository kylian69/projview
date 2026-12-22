package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

// MaxToolInput borne l'entrée d'outil gardée pour l'affichage.
const MaxToolInput = hookdata.MaxToolInput

// PermissionInput rend l'entrée d'outil d'un événement telle qu'elle est
// gardée avec une demande d'autorisation : la même forme sert à reconnaître
// les événements Codex qui concernent cette commande.
func PermissionInput(ev map[string]any) string {
	input, _ := json.Marshal(ev["tool_input"])
	if len(input) > MaxToolInput {
		input = append(input[:MaxToolInput:MaxToolInput], []byte("…")...)
	}
	return string(input)
}

// permissionKey reconnaît la demande que concerne un événement Codex : la
// commande telle quelle, ou l'empreinte d'un patch (la demande contient en
// plus son contenu). À comparer à permissionKeySQL.
func permissionKey(ev map[string]any) string {
	if sum := hookdata.Str(hookdata.Obj(ev, "tool_input"), "patch_sha256"); sum != "" {
		return sum
	}
	return PermissionInput(ev)
}

const permissionKeySQL = `(CASE WHEN json_valid(tool_input)
	THEN COALESCE(json_extract(tool_input, '$.patch_sha256'), tool_input) ELSE tool_input END)`

// dropPatch efface le contenu d'un patch dès que sa demande est close : il ne
// sert qu'à décider. Les fichiers et l'empreinte restent.
const dropPatch = `tool_input = CASE WHEN json_valid(tool_input) AND json_type(tool_input, '$.patch') IS NOT NULL
	THEN json_remove(tool_input, '$.patch') ELSE tool_input END`

// PurgePatches efface le patch des demandes abandonnées, expirées avant before.
func (s *Store) PurgePatches(ctx context.Context, before time.Time) (int64, error) {
	r, err := s.db.ExecContext(ctx, "UPDATE permission_requests SET "+dropPatch+
		" WHERE expires_at < ? AND json_valid(tool_input) AND json_type(tool_input, '$.patch') IS NOT NULL", fmtTime(before))
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// IsCodexSession dit si l'identifiant est celui d'une session Codex (D41).
func IsCodexSession(id string) bool { return strings.HasPrefix(id, "codex-") }

// États d'une demande d'autorisation (D36).
const (
	PermPending           = "pending"
	PermAllowed           = "allowed"
	PermDenied            = "denied"
	PermExpired           = "expired"
	PermAnsweredElsewhere = "answered_elsewhere"
	PermDisabled          = "disabled" // réponse seulement : fonction coupée pour le projet
)

// ErrConflict signale une demande qui n'attend plus de réponse.
var ErrConflict = errors.New("demande close")

// Permission est une demande d'autorisation transmise par « projview permission ».
type Permission struct {
	ID          string `json:"id"`
	SessionID   string `json:"session_id"`
	ProjectID   int64  `json:"project_id"`
	Machine     string `json:"machine"`
	Cwd         string `json:"cwd"`
	Tool        string `json:"tool"`
	Summary     string `json:"summary"`
	ToolInput   string `json:"tool_input"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
	ExpiresAt   string `json:"expires_at"`
	AnsweredAt  string `json:"answered_at,omitempty"`
	AnsweredVia string `json:"answered_via,omitempty"`
}

// NewPermission est une demande à enregistrer (contenu déjà réduit et masqué).
type NewPermission struct {
	SessionID, Machine, Cwd, Tool, Summary, ToolInput string
	Now                                               time.Time
	Wait                                              time.Duration
}

const permColumns = `id, session_id, project_id, machine, cwd, tool, summary, tool_input, status,
	created_at, expires_at, answered_at, answered_via`

func scanPermission(r scanner) (Permission, error) {
	var p Permission
	err := r.Scan(&p.ID, &p.SessionID, &p.ProjectID, &p.Machine, &p.Cwd, &p.Tool, &p.Summary, &p.ToolInput,
		&p.Status, &p.CreatedAt, &p.ExpiresAt, &p.AnsweredAt, &p.AnsweredVia)
	return p, err
}

// CreatePermission enregistre une demande si la fonction est activée pour le
// projet de la session (ou du dossier) ; sinon renvoie une demande d'état
// PermDisabled, sans rien écrire. Une demande encore ouverte pour la même
// session est close (expirée) : il n'y en a qu'une à la fois.
func (s *Store) CreatePermission(ctx context.Context, n NewPermission) (Permission, []Permission, error) {
	p := Permission{SessionID: n.SessionID, Machine: n.Machine, Cwd: n.Cwd, Tool: n.Tool, Summary: n.Summary,
		ToolInput: n.ToolInput, Status: PermDisabled}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return p, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var pid sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT project_id FROM sessions WHERE id = ?", n.SessionID).Scan(&pid)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, nil, err
	}
	if !pid.Valid && n.Machine != "" && n.Cwd != "" {
		id, _, err := bestRoot(ctx, tx, n.Machine, n.Cwd)
		if err != nil {
			return p, nil, err
		}
		pid = sql.NullInt64{Int64: id, Valid: id != 0}
	}
	if !pid.Valid {
		return p, nil, nil
	}
	var enabled bool
	if err := tx.QueryRowContext(ctx, "SELECT remote_permissions FROM projects WHERE id = ?", pid.Int64).
		Scan(&enabled); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, nil, err
	}
	if !enabled {
		return p, nil, nil
	}
	closed, err := closeWhere(ctx, tx, "session_id = ? AND status = ?", PermExpired, n.Now, "", n.SessionID, PermPending)
	if err != nil {
		return p, nil, err
	}
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return p, nil, err
	}
	p.ID = hex.EncodeToString(b[:])
	p.ProjectID = pid.Int64
	p.Status = PermPending
	p.CreatedAt = fmtTime(n.Now)
	p.ExpiresAt = fmtTime(n.Now.Add(n.Wait))
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO permission_requests (id, session_id, project_id, machine, cwd, tool, summary, tool_input,
			status, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.SessionID, p.ProjectID, p.Machine, p.Cwd, p.Tool, p.Summary, p.ToolInput, p.Status,
		p.CreatedAt, p.ExpiresAt); err != nil {
		return p, nil, err
	}
	return p, closed, tx.Commit()
}

// closeWhere passe à l'état status les demandes choisies et les renvoie.
func closeWhere(ctx context.Context, q querier, where, status string, now time.Time, via string, args ...any) ([]Permission, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+permColumns+" FROM permission_requests WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	var list []Permission
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		list = append(list, p)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Status, list[i].AnsweredAt, list[i].AnsweredVia = status, fmtTime(now), via
		if _, err := q.ExecContext(ctx,
			"UPDATE permission_requests SET status = ?, answered_at = ?, answered_via = ?, "+dropPatch+" WHERE id = ? AND status = ?",
			status, list[i].AnsweredAt, via, list[i].ID, PermPending); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// GetPermission renvoie une demande ; une demande en attente dont le délai
// est passé est close (expirée) au passage.
func (s *Store) GetPermission(ctx context.Context, id string, now time.Time) (Permission, error) {
	p, err := scanPermission(s.db.QueryRowContext(ctx, "SELECT "+permColumns+" FROM permission_requests WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	if p.Status == PermPending && p.ExpiresAt <= fmtTime(now) {
		if _, err := closeWhere(ctx, s.db, "id = ? AND status = ?", PermExpired, now, "", id, PermPending); err != nil {
			return p, err
		}
		p.Status, p.AnsweredAt = PermExpired, fmtTime(now)
	}
	return p, nil
}

// AnswerPermission enregistre la décision (PermAllowed ou PermDenied) prise
// depuis l'interface ; ErrConflict si la demande n'attend plus de réponse.
func (s *Store) AnswerPermission(ctx context.Context, id, status, via string, now time.Time) (Permission, error) {
	p, err := s.GetPermission(ctx, id, now)
	if err != nil {
		return p, err
	}
	if p.Status != PermPending {
		return p, ErrConflict
	}
	r, err := s.db.ExecContext(ctx,
		"UPDATE permission_requests SET status = ?, answered_at = ?, answered_via = ?, "+dropPatch+" WHERE id = ? AND status = ?",
		status, fmtTime(now), via, id, PermPending)
	if err != nil {
		return p, err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return p, ErrConflict
	}
	p.Status, p.AnsweredAt, p.AnsweredVia = status, fmtTime(now), via
	return p, nil
}

// ClosePermissions clôt les demandes en attente d'une session : la réponse a
// été donnée ailleurs (boîte de dialogue de Claude Code), ou le tour est fini.
func (s *Store) ClosePermissions(ctx context.Context, sessionID string, now time.Time) ([]Permission, error) {
	return closeWhere(ctx, s.db, "session_id = ? AND status = ?", PermAnsweredElsewhere, now, "", sessionID, PermPending)
}

// ClosePermissionsFor clôt les demandes en attente d'une session Codex pour
// une commande donnée : Codex exécute d'autres commandes pendant l'attente,
// seule l'exécution de celle-ci montre que la réponse a été donnée ailleurs.
func (s *Store) ClosePermissionsFor(ctx context.Context, sessionID string, ev map[string]any, now time.Time) ([]Permission, error) {
	return closeWhere(ctx, s.db, "session_id = ? AND status = ? AND "+permissionKeySQL+" = ?",
		PermAnsweredElsewhere, now, "", sessionID, PermPending, permissionKey(ev))
}

// permissionHeld dit si un événement d'outil Codex concerne une autre commande
// que celle d'une demande qui attend une réponse dans projview : Codex continue
// d'exécuter des commandes pendant l'attente, la session reste en attente.
func permissionHeld(ctx context.Context, q querier, sessionID, typ string, ev map[string]any, now time.Time) (bool, error) {
	if !IsCodexSession(sessionID) {
		return false, nil
	}
	switch typ {
	case "PreToolUse", "PostToolUse", "PostToolUseFailure":
	default:
		return false, nil
	}
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM permission_requests
		WHERE session_id = ? AND status = ? AND expires_at > ? AND `+permissionKeySQL+` != ?`,
		sessionID, PermPending, fmtTime(now), permissionKey(ev)).Scan(&n)
	return n > 0, err
}

// PendingPermissions renvoie les demandes en attente non expirées.
func (s *Store) PendingPermissions(ctx context.Context, now time.Time) ([]Permission, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+permColumns+
		" FROM permission_requests WHERE status = ? AND expires_at > ? ORDER BY created_at LIMIT 100",
		PermPending, fmtTime(now))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Permission{}
	for rows.Next() {
		p, err := scanPermission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetRemotePermissions active ou coupe la fonction pour un projet ; à la
// coupure, les demandes en attente du projet expirent.
func (s *Store) SetRemotePermissions(ctx context.Context, projectID int64, on bool, now time.Time) ([]Permission, error) {
	r, err := s.db.ExecContext(ctx, "UPDATE projects SET remote_permissions = ? WHERE id = ?", on, projectID)
	if err != nil {
		return nil, err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return nil, ErrNotFound
	}
	if on {
		return nil, nil
	}
	return closeWhere(ctx, s.db, "project_id = ? AND status = ?", PermExpired, now, "", projectID, PermPending)
}

// HasPendingPermission dit si la session a une demande d'autorisation en
// attente de réponse dans projview.
func (s *Store) HasPendingPermission(ctx context.Context, sessionID string, now time.Time) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM permission_requests WHERE session_id = ? AND status = ? AND expires_at > ?",
		sessionID, PermPending, fmtTime(now)).Scan(&n)
	return n > 0, err
}
