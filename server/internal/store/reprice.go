package store

import (
	"context"

	"github.com/kylian69/projview/server/internal/usage"
)

// Reprice calcule le coût des messages enregistrés sans tarif dont le modèle
// en a un maintenant (nouveau tarif intégré ou PROJVIEW_PRICING_FILE), puis
// les totaux des sessions concernées. Appelé au démarrage ; sans effet la
// fois suivante. Renvoie le nombre de messages recalculés.
func (s *Store) Reprice(ctx context.Context, cost func(model string, t usage.Tokens) (float64, bool)) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT id, session_id, model, input_tokens, output_tokens,
		cache_read_tokens, cache_write_tokens, cache_write_1h_tokens FROM usage WHERE cost_usd IS NULL`)
	if err != nil {
		return 0, err
	}
	prices := map[int64]float64{}
	sessions := map[string]bool{}
	for rows.Next() {
		var id int64
		var sid, model string
		var t usage.Tokens
		if err := rows.Scan(&id, &sid, &model, &t.Input, &t.Output, &t.CacheRead, &t.CacheWrite, &t.CacheWrite1h); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if c, ok := cost(model, t); ok {
			prices[id], sessions[sid] = c, true
		}
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for id, c := range prices {
		if _, err := tx.ExecContext(ctx, "UPDATE usage SET cost_usd = ? WHERE id = ?", c, id); err != nil {
			return 0, err
		}
	}
	for sid := range sessions {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET (cost_usd, cost_unknown) = (
			SELECT COALESCE(SUM(cost_usd), 0), COALESCE(SUM(cost_usd IS NULL), 0)
			FROM usage WHERE session_id = sessions.id AND message_id IS NOT NULL) WHERE id = ?`, sid); err != nil {
			return 0, err
		}
	}
	return len(prices), tx.Commit()
}
