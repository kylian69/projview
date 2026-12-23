package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/kylian69/projview/internal/analysisdata"
)

// Analysis est une analyse enregistrée (D33).
type Analysis struct {
	ID         int64               `json:"id"`
	ProjectID  int64               `json:"project_id"`
	CreatedAt  string              `json:"created_at"`
	Machine    string              `json:"machine"`
	Model      string              `json:"model,omitempty"`
	Trigger    string              `json:"trigger"`
	CostUSD    float64             `json:"cost_usd"`
	DurationMS int64               `json:"duration_ms"`
	NumTurns   int                 `json:"num_turns"`
	Result     analysisdata.Result `json:"result"`
}

// LookupProject renvoie l'identifiant d'un projet par sa clé et s'il est
// enregistré (ErrNotFound s'il est inconnu).
func (s *Store) LookupProject(ctx context.Context, key string) (int64, bool, error) {
	var id int64
	var reg bool
	err := s.db.QueryRowContext(ctx, "SELECT id, registered FROM projects WHERE key = ?", key).Scan(&id, &reg)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, ErrNotFound
	}
	return id, reg, err
}

// InsertAnalysis enregistre une analyse déjà validée (analysisdata.Clean) pour
// le projet de clé a.Key ; ErrNotFound si ce projet est inconnu.
func (s *Store) InsertAnalysis(ctx context.Context, machine string, a analysisdata.Analysis) (Analysis, error) {
	pid, _, err := s.LookupProject(ctx, a.Key)
	if err != nil {
		return Analysis{}, err
	}
	created, err := time.Parse(time.RFC3339, a.CreatedAt)
	if err != nil {
		return Analysis{}, err
	}
	res, err := json.Marshal(a.Result)
	if err != nil {
		return Analysis{}, err
	}
	out := Analysis{
		ProjectID: pid, CreatedAt: fmtTime(created), Machine: machine, Model: a.Model, Trigger: a.Trigger,
		CostUSD: a.CostUSD, DurationMS: a.DurationMS, NumTurns: a.NumTurns, Result: a.Result,
	}
	r, err := s.db.ExecContext(ctx, `INSERT INTO analyses
		(project_id, created_at, phase, progress_pct, summary, result, machine, model, trigger, cost_usd, duration_ms, num_turns)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pid, out.CreatedAt, a.Result.Phase, a.Result.ProgressPct, a.Result.Summary, string(res),
		machine, a.Model, a.Trigger, a.CostUSD, a.DurationMS, a.NumTurns)
	if err != nil {
		return Analysis{}, err
	}
	out.ID, err = r.LastInsertId()
	return out, err
}

// ProjectAnalyses renvoie les analyses d'un projet, des plus récentes aux plus
// anciennes (limit au plus).
func (s *Store) ProjectAnalyses(ctx context.Context, id int64, limit int) ([]Analysis, error) {
	rows, err := s.ro.QueryContext(ctx, `SELECT id, project_id, created_at, machine, model, trigger,
		cost_usd, duration_ms, num_turns, result FROM analyses
		WHERE project_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`, id, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Analysis{}
	for rows.Next() {
		var a Analysis
		var res string
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.CreatedAt, &a.Machine, &a.Model, &a.Trigger,
			&a.CostUSD, &a.DurationMS, &a.NumTurns, &res); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(res), &a.Result); err != nil {
			continue // ligne abîmée : ignorée plutôt que de bloquer la page
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
