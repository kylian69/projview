package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/kylian69/projview/internal/redact"
)

// redactColumns sont les colonnes de texte libre repassées par backfillRedact.
// Le booléen indique un document JSON.
var redactColumns = []struct {
	table, column string
	json          bool
}{
	{"events", "summary", false},
	{"events", "content", true},
	{"sessions", "title", false},
	{"sessions", "current_task", false},
	{"sessions", "last_summary", false},
	{"sessions", "last_prompt", false},
	{"tasks", "title", false},
	{"tasks", "active_form", false},
	{"permission_requests", "summary", false},
	{"permission_requests", "tool_input", true},
	{"commits", "subject", false},
	{"snapshots", "todos", true},
	// Colonnes ajoutées le 23/12/2026 (migration 20).
	{"sessions", "waiting_detail", false},
	{"sessions", "error_detail", false},
	{"sessions", "status_json", true},
	{"alerts", "detail", false},
	{"projects", "description", false},
	{"snapshots", "detail", true},
	{"analyses", "phase", false},
	{"analyses", "summary", false},
	{"analyses", "result", true},
}

// redactJSON masque un document JSON en gardant les nombres tels quels. Un
// document invalide (entrée tronquée) est traité comme du texte.
func redactJSON(s string) string {
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil || dec.More() {
		return redact.String(s)
	}
	before, err := json.Marshal(v)
	if err != nil {
		return s
	}
	after, err := json.Marshal(redact.Value(v))
	if err != nil || bytes.Equal(before, after) {
		return s // rien à masquer : le document n'est pas réécrit
	}
	return string(after)
}

// backfill12 : reprise de la migration 12 (revue du 16/12/2026).
func backfill12(ctx context.Context, tx *sql.Tx, loc *time.Location) error {
	if err := backfillRedact(ctx, tx, loc); err != nil {
		return err
	}
	return fixSynthetic(ctx, tx)
}

// backfill20 : reprise de la migration 20 (masquage complété le 23/12/2026).
// secure_delete écrase l'ancien texte dans le fichier au lieu de seulement
// libérer sa place, et l'index de recherche est reconstruit : il garderait
// sinon les anciens mots jusqu'à sa prochaine fusion.
func backfill20(ctx context.Context, tx *sql.Tx, loc *time.Location) error {
	var before, on int
	if err := tx.QueryRowContext(ctx, "PRAGMA secure_delete").Scan(&before); err != nil {
		return fmt.Errorf("secure_delete : %w", err)
	}
	if err := tx.QueryRowContext(ctx, "PRAGMA secure_delete = ON").Scan(&on); err != nil {
		return fmt.Errorf("secure_delete : %w", err)
	}
	if on != 1 {
		return errors.New("secure_delete refusé par SQLite")
	}
	if err := backfillRedact(ctx, tx, loc); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO history_fts(history_fts) VALUES ('rebuild')"); err != nil {
		return fmt.Errorf("index de recherche : %w", err)
	}
	return tx.QueryRowContext(ctx, fmt.Sprintf("PRAGMA secure_delete = %d", before)).Scan(&on)
}

// fixSynthetic corrige les messages fabriqués par Claude Code (modèle
// « synthetic » une fois nettoyé par le client) : ils ne coûtent rien et ne
// donnent pas le modèle de la session. Avant la revue, le serveur cherchait
// « <synthetic> », que le client ne transmet jamais.
func fixSynthetic(ctx context.Context, tx *sql.Tx) error {
	const synth = `('synthetic', '<synthetic>')`
	stmts := []string{
		`UPDATE usage SET cost_usd = 0 WHERE cost_usd IS NULL AND model IN ` + synth,
		`UPDATE sessions SET cost_unknown = (SELECT COALESCE(SUM(cost_usd IS NULL), 0) FROM usage
			WHERE usage.session_id = sessions.id AND message_id IS NOT NULL)
		 WHERE id IN (SELECT DISTINCT session_id FROM usage WHERE model IN ` + synth + `)`,
		`UPDATE sessions SET model = COALESCE((SELECT model FROM usage WHERE usage.session_id = sessions.id
			AND sidechain = 0 AND model NOT IN ('', 'synthetic', '<synthetic>') ORDER BY ts DESC LIMIT 1), '')
		 WHERE model IN ` + synth,
	}
	for _, q := range stmts {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("messages fabriqués : %w", err)
		}
	}
	return nil
}

// backfillRedact repasse le masquage actuel sur le texte déjà enregistré
// (revue du 16/12/2026). Une ligne n'est réécrite que si son texte change.
func backfillRedact(ctx context.Context, tx *sql.Tx, _ *time.Location) error {
	for _, c := range redactColumns {
		fn := redact.String
		if c.json {
			fn = redactJSON
		}
		if err := redactColumn(ctx, tx, c.table, c.column, fn); err != nil {
			return fmt.Errorf("%s.%s : %w", c.table, c.column, err)
		}
	}
	return redactHistory(ctx, tx)
}

func redactColumn(ctx context.Context, tx *sql.Tx, table, column string, fn func(string) string) error {
	type change struct {
		id   any
		text string
	}
	// Noms de table et de colonne issus de redactColumns, jamais d'une entrée.
	rows, err := tx.QueryContext(ctx, "SELECT rowid, "+column+" FROM "+table) //nolint:gosec // liste fixe
	if err != nil {
		return err
	}
	var changes []change
	for rows.Next() {
		var id any
		var text sql.NullString
		if err := rows.Scan(&id, &text); err != nil {
			_ = rows.Close()
			return err
		}
		if !text.Valid || text.String == "" {
			continue
		}
		if out := fn(text.String); out != text.String {
			changes = append(changes, change{id, out})
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, ch := range changes {
		if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET "+column+" = ? WHERE rowid = ?", ch.text, ch.id); err != nil { //nolint:gosec // liste fixe
			return err
		}
	}
	return nil
}

// redactHistory remasque history_items. Deux textes qui deviennent identiques
// pour la même session et le même type sont fusionnés (contrainte UNIQUE) :
// occurrences additionnées, date la plus récente. L'index FTS suit par ses
// déclencheurs.
func redactHistory(ctx context.Context, tx *sql.Tx) error {
	type item struct {
		id                      int64
		session, kind, text, ts string
		n                       int
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, session_id, kind, text, ts, n FROM history_items")
	if err != nil {
		return err
	}
	var changed []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.session, &it.kind, &it.text, &it.ts, &it.n); err != nil {
			_ = rows.Close()
			return err
		}
		if out := redact.String(it.text); out != it.text {
			it.text = out
			changed = append(changed, it)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range changed {
		var otherID int64
		err := tx.QueryRowContext(ctx,
			"SELECT id FROM history_items WHERE session_id = ? AND kind = ? AND text = ? AND id <> ?",
			it.session, it.kind, it.text, it.id).Scan(&otherID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := tx.ExecContext(ctx, "UPDATE history_items SET text = ? WHERE id = ?", it.text, it.id); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if _, err := tx.ExecContext(ctx,
				"UPDATE history_items SET n = n + ?, ts = MAX(ts, ?) WHERE id = ?", it.n, it.ts, otherID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM history_items WHERE id = ?", it.id); err != nil {
				return err
			}
		}
	}
	return nil
}
