package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/kylian69/projview/internal/usagedata"
)

// toInt lit un entier JSON (json.Number ou float64).
func toInt(v any) int64 {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			f, ferr := strconv.ParseFloat(string(n), 64)
			if ferr != nil {
				return 0
			}
			return int64(f)
		}
		return i
	case float64:
		return int64(n)
	}
	return 0
}

// NewUsage est un événement de consommation à enregistrer (un seul des trois
// champs Usage, Compact, Status est renseigné).
type NewUsage struct {
	Machine string
	OSUser  string
	Usage   *usagedata.Usage
	Compact *usagedata.Compact
	Status  *usagedata.Status
	// Cost est le coût du message (Usage) ; CostKnown est faux si le modèle
	// n'a pas de tarif.
	Cost      float64
	CostKnown bool
	// ReceivedAt sert d'horodatage d'un instantané de barre d'état.
	ReceivedAt time.Time
}

// StatusView est l'instantané de barre d'état conservé dans la session.
type StatusView struct {
	At            string               `json:"at"`
	CostUSD       *float64             `json:"cost_usd,omitempty"`
	UsedPct       *float64             `json:"used_percentage,omitempty"`
	ContextTokens int64                `json:"context_tokens,omitempty"`
	LinesAdded    int64                `json:"lines_added,omitempty"`
	LinesRemoved  int64                `json:"lines_removed,omitempty"`
	FiveHour      *usagedata.RateLimit `json:"five_hour,omitempty"`
	SevenDay      *usagedata.RateLimit `json:"seven_day,omitempty"`
}

func normTS(ts string) string {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return ts
	}
	return fmtTime(t)
}

// IngestUsage enregistre un événement de consommation et met à jour les
// totaux et le contexte de la session, dans une transaction.
func (s *Store) IngestUsage(ctx context.Context, n NewUsage) (Session, error) {
	var sid, cwd, ts string
	switch {
	case n.Usage != nil:
		sid, cwd, ts = n.Usage.SessionID, n.Usage.Cwd, normTS(n.Usage.TS)
	case n.Compact != nil:
		sid, cwd, ts = n.Compact.SessionID, n.Compact.Cwd, normTS(n.Compact.TS)
	case n.Status != nil:
		sid, cwd, ts = n.Status.SessionID, n.Status.Cwd, normTS(n.Status.TS)
	default:
		return Session{}, errors.New("événement de consommation vide")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sessions (id, machine, os_user, cwd, started_at, last_event_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`,
		sid, n.Machine, n.OSUser, cwd, ts, ts); err != nil {
		return Session{}, fmt.Errorf("session : %w", err)
	}
	sess, err := getSession(ctx, tx, sid)
	if err != nil {
		return sess, err
	}
	// Plus récent que le contexte connu (ou égal : relecture d'un message).
	fresher := ts >= sess.ContextAt

	switch {
	case n.Usage != nil:
		u := n.Usage
		var cost any
		if n.CostKnown {
			cost = n.Cost
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO usage (session_id, message_id, ts, model, sidechain, agent_id, input_tokens,
				output_tokens, cache_read_tokens, cache_write_tokens, cache_write_1h_tokens,
				context_tokens, tool_calls, cost_usd)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(session_id, message_id) DO UPDATE SET
				tool_calls = excluded.tool_calls, output_tokens = excluded.output_tokens,
				cost_usd = excluded.cost_usd`,
			sid, u.MessageID, ts, u.Model, u.Sidechain, u.AgentID, u.Input, u.Output, u.CacheRead,
			u.CacheWrite, u.CacheWrite1h, u.Context(), u.ToolCalls, cost); err != nil {
			return sess, fmt.Errorf("usage : %w", err)
		}
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(input_tokens), 0), COALESCE(SUM(output_tokens), 0),
				COALESCE(SUM(cache_read_tokens), 0), COALESCE(SUM(cache_write_tokens), 0),
				COALESCE(SUM(cost_usd), 0), COALESCE(SUM(cost_usd IS NULL), 0), COALESCE(SUM(tool_calls), 0)
			FROM usage WHERE session_id = ? AND message_id IS NOT NULL`, sid).Scan(
			&sess.Messages, &sess.TokensIn, &sess.TokensOut, &sess.CacheRead, &sess.CacheWrite,
			&sess.CostUSD, &sess.CostUnknown, &sess.ToolCalls); err != nil {
			return sess, err
		}
		if u.CompactWindow > 0 && (fresher || sess.CompactWindow == 0) {
			sess.CompactWindow = u.CompactWindow
		}
		if !u.Sidechain && fresher {
			sess.ContextTokens, sess.ContextAt = u.Context(), ts
			setIf(&sess.ClaudeCodeVersion, u.Version)
			if u.Model != "" && !usagedata.SyntheticModel(u.Model) {
				sess.Model = u.Model
			}
		}
		if sess.ClaudeCodeVersion == "" {
			sess.ClaudeCodeVersion = u.Version
		}
	case n.Compact != nil:
		c := n.Compact
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO compactions (session_id, uuid, ts, trigger, pre_tokens, post_tokens)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(session_id, uuid) DO NOTHING`,
			sid, c.UUID, ts, c.Trigger, c.Pre, c.Post); err != nil {
			return sess, fmt.Errorf("compaction : %w", err)
		}
		if fresher {
			sess.ContextTokens, sess.ContextAt = c.Post, ts
		}
	case n.Status != nil:
		st := n.Status
		at := fmtTime(n.ReceivedAt)
		var prev StatusView
		_ = json.Unmarshal(sess.Status, &prev)
		if prev.At != "" && at < prev.At {
			break // instantané plus ancien que celui conservé
		}
		view := StatusView{At: at, CostUSD: st.CostUSD, UsedPct: st.UsedPct, ContextTokens: st.ContextTokens,
			LinesAdded: st.LinesAdded, LinesRemoved: st.LinesRemoved, FiveHour: st.FiveHour, SevenDay: st.SevenDay}
		b, err := json.Marshal(view)
		if err != nil {
			return sess, err
		}
		sess.Status = b
		if st.ContextWindow > 0 {
			sess.ContextWindow = st.ContextWindow
		}
		setIf(&sess.ClaudeCodeVersion, st.Version)
	}
	if err := attachSession(ctx, tx, &sess); err != nil {
		return sess, err
	}
	if err := updateSession(ctx, tx, &sess); err != nil {
		return sess, err
	}
	return sess, tx.Commit()
}

// SetContextAlerted enregistre l'état de l'alerte de contexte.
func (s *Store) SetContextAlerted(ctx context.Context, id string, alerted bool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET context_alerted = ? WHERE id = ?", alerted, id)
	return err
}

// UsagePoint est un point de la courbe de consommation.
type UsagePoint struct {
	TS        string  `json:"ts"`
	Context   int64   `json:"context"`
	Output    int64   `json:"output"`
	Cost      float64 `json:"cost"`       // coût du message
	CumCost   float64 `json:"cum_cost"`   // coût cumulé de la session
	CumOutput int64   `json:"cum_output"` // tokens de sortie cumulés
	Sidechain bool    `json:"sidechain,omitempty"`
	Model     string  `json:"model,omitempty"`
	ToolCalls int64   `json:"tool_calls,omitempty"`
}

// Compaction est une compaction de la conversation.
type Compaction struct {
	TS      string `json:"ts"`
	Trigger string `json:"trigger"`
	Pre     int64  `json:"pre_tokens"`
	Post    int64  `json:"post_tokens"`
}

// UsageSeries est la courbe d'une session.
type UsageSeries struct {
	Points      []UsagePoint `json:"points"`
	Compactions []Compaction `json:"compactions"`
	Total       int          `json:"total"`   // nombre de messages avant sous-échantillonnage
	Sampled     bool         `json:"sampled"` // des points ont été sautés
}

// SessionUsage renvoie la courbe de consommation d'une session, ramenée à
// maxPoints points au plus (les cumuls restent exacts).
func (s *Store) SessionUsage(ctx context.Context, id string, maxPoints int) (UsageSeries, error) {
	out := UsageSeries{Points: []UsagePoint{}, Compactions: []Compaction{}}
	if _, err := getSession(ctx, s.db, id); err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT ts, context_tokens, output_tokens, COALESCE(cost_usd, 0), sidechain, model, tool_calls
		FROM usage WHERE session_id = ? AND message_id IS NOT NULL ORDER BY ts, id`, id)
	if err != nil {
		return out, err
	}
	var all []UsagePoint
	var cumCost float64
	var cumOut int64
	for rows.Next() {
		var p UsagePoint
		if err := rows.Scan(&p.TS, &p.Context, &p.Output, &p.Cost, &p.Sidechain, &p.Model, &p.ToolCalls); err != nil {
			_ = rows.Close()
			return out, err
		}
		cumCost += p.Cost
		cumOut += p.Output
		p.CumCost, p.CumOutput = cumCost, cumOut
		all = append(all, p)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.Total = len(all)
	out.Points = downsample(all, maxPoints)
	out.Sampled = len(out.Points) < len(all)

	crow, err := s.db.QueryContext(ctx,
		"SELECT ts, trigger, pre_tokens, post_tokens FROM compactions WHERE session_id = ? ORDER BY ts", id)
	if err != nil {
		return out, err
	}
	defer func() { _ = crow.Close() }()
	for crow.Next() {
		var c Compaction
		if err := crow.Scan(&c.TS, &c.Trigger, &c.Pre, &c.Post); err != nil {
			return out, err
		}
		out.Compactions = append(out.Compactions, c)
	}
	return out, crow.Err()
}

// downsample garde au plus max points répartis régulièrement, toujours le
// premier et le dernier.
func downsample(all []UsagePoint, maxPoints int) []UsagePoint {
	if maxPoints <= 1 || len(all) <= maxPoints {
		if all == nil {
			return []UsagePoint{}
		}
		return all
	}
	out := make([]UsagePoint, 0, maxPoints)
	step := float64(len(all)-1) / float64(maxPoints-1)
	for i := 0; i < maxPoints; i++ {
		out = append(out, all[int(float64(i)*step+0.5)])
	}
	return out
}

// PurgeEvents supprime les événements reçus avant la date donnée et renvoie
// leur nombre ; sessions, consommation, tâches et alertes sont gardées.
func (s *Store) PurgeEvents(ctx context.Context, before time.Time) (int64, error) {
	r, err := s.db.ExecContext(ctx, "DELETE FROM events WHERE received_at < ?", fmtTime(before))
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}
