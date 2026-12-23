package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/sessions"
)

// Résumés durables des événements pour les statistiques (phase 7, D38) :
// une ligne de state_spans par état terminé, des compteurs par jour dans
// daily_counts. Les événements eux-mêmes sont purgés à 30 jours.

// MaxWait borne une attente, une erreur ou une pause : au-delà, la session
// est considérée comme abandonnée et la durée n'est pas comptée.
const MaxWait = 12 * time.Hour

// MaxLimit borne une pause pour limite (une limite hebdomadaire dure des jours).
const MaxLimit = 8 * 24 * time.Hour

// span est un état terminé d'une session.
type span struct {
	State   string
	Reason  string
	Start   time.Time
	Seconds float64
}

// closeSpan calcule la durée d'un état qui prend fin à end. last est le
// dernier événement reçu pendant cet état : un travail sans nouvelle depuis
// plus de sessions.SilentAfter s'arrête là (session plantée ou abandonnée).
// ok est faux pour un état qui n'est pas compté (inactif, fermé, inconnu)
// ou d'une durée hors bornes.
func closeSpan(state, reason string, start, last, end time.Time) (span, bool) {
	if start.IsZero() || !end.After(start) {
		return span{}, false
	}
	switch sessions.State(state) {
	case sessions.Working:
		if last.Before(start) {
			last = start
		}
		if end.Sub(last) > sessions.SilentAfter {
			end = last
		}
	case sessions.Waiting, sessions.Error:
		if end.Sub(start) > MaxWait {
			return span{}, false
		}
	case sessions.Limited:
		if end.Sub(start) > MaxLimit {
			return span{}, false
		}
	default:
		return span{}, false
	}
	if sessions.State(state) != sessions.Waiting {
		reason = ""
	}
	d := end.Sub(start).Seconds()
	if d <= 0 {
		return span{}, false
	}
	return span{State: state, Reason: reason, Start: start, Seconds: d}, true
}

// counter est un compteur journalier incrémenté par un événement.
type counter struct{ Kind, Key string }

// eventCounters renvoie les compteurs qu'un événement incrémente.
func eventCounters(typ string, ev map[string]any) []counter {
	tool := hookdata.Truncate(hookdata.Str(ev, "tool_name"), 128)
	if tool == "" {
		tool = "?"
	}
	switch typ {
	case "UserPromptSubmit":
		return []counter{{"prompt", ""}}
	case "PostToolUse":
		return []counter{{"tool", tool}}
	case "PostToolUseFailure":
		if b, _ := ev["is_interrupt"].(bool); b {
			return []counter{{"tool", tool}, {"interrupt", tool}}
		}
		return []counter{{"tool", tool}, {"tool_fail", tool}}
	case "PermissionRequest":
		return []counter{{"permission", tool}}
	case "StopFailure":
		e := hookdata.Truncate(hookdata.Str(ev, "error"), 64)
		if e == "rate_limit" {
			return []counter{{"limit", ""}}
		}
		return []counter{{"error", e}}
	case sessions.EventResume:
		if hookdata.Str(ev, "phase") == "fired" {
			return []counter{{"resume", ""}}
		}
	}
	return nil
}

func dayOf(t time.Time, loc *time.Location) string { return t.In(loc).Format(time.DateOnly) }

func addCounters(ctx context.Context, q querier, sessionID, day string, cs []counter) error {
	for _, c := range cs {
		if _, err := q.ExecContext(ctx, `
			INSERT INTO daily_counts (day, session_id, kind, key, n) VALUES (?, ?, ?, ?, 1)
			ON CONFLICT(day, session_id, kind, key) DO UPDATE SET n = n + 1`,
			day, sessionID, c.Kind, c.Key); err != nil {
			return fmt.Errorf("compteurs : %w", err)
		}
	}
	return nil
}

func insertSpan(ctx context.Context, q querier, sessionID string, sp span) error {
	_, err := q.ExecContext(ctx,
		"INSERT INTO state_spans (session_id, state, reason, start, seconds) VALUES (?, ?, ?, ?, ?)",
		sessionID, sp.State, sp.Reason, fmtTime(sp.Start), sp.Seconds)
	return err
}

// recordStateChange termine l'état précédent (prevState, commencé à
// span_start) et fait commencer le nouvel état à ts.
func recordStateChange(ctx context.Context, q querier, sessionID, prevState, prevReason, prevLast, ts string) error {
	var start string
	if err := q.QueryRowContext(ctx, "SELECT span_start FROM sessions WHERE id = ?", sessionID).Scan(&start); err != nil {
		return err
	}
	if sp, ok := closeSpan(prevState, prevReason, parseTime(start), parseTime(prevLast), parseTime(ts)); ok {
		if err := insertSpan(ctx, q, sessionID, sp); err != nil {
			return fmt.Errorf("état : %w", err)
		}
	}
	_, err := q.ExecContext(ctx, "UPDATE sessions SET span_start = ? WHERE id = ?", ts, sessionID)
	return err
}

// backfills sont les reprises en Go qui suivent une migration, dans sa transaction.
var backfills = map[int]func(context.Context, *sql.Tx, *time.Location) error{
	10: backfillStats,
	11: backfillHistory,
	12: backfill12,
	15: backfillCommits,
	20: backfill20,
}

// backfillStats rejoue les événements déjà reçus (depuis la dernière purge)
// pour remplir state_spans et daily_counts.
func backfillStats(ctx context.Context, tx *sql.Tx, loc *time.Location) error {
	type row struct {
		session, ts string
		ev          map[string]any
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT session_id, ts, type,
			COALESCE(json_extract(content, '$.tool_name'), ''),
			COALESCE(json_extract(content, '$.notification_type'), ''),
			COALESCE(json_extract(content, '$.source'), ''),
			COALESCE(json_extract(content, '$.is_interrupt'), 0),
			COALESCE(json_extract(content, '$.error'), ''),
			COALESCE(json_extract(content, '$.last_assistant_message'), ''),
			COALESCE(json_extract(content, '$.error_details'), ''),
			COALESCE(json_extract(content, '$.phase'), ''),
			COALESCE(json_extract(content, '$.resets_at'), ''),
			COALESCE(json_extract(content, '$.resume_at'), '')
		FROM events WHERE json_valid(content) ORDER BY session_id, ts, id`)
	if err != nil {
		return err
	}
	var all []row
	for rows.Next() {
		var r row
		var typ, tool, notif, source, errType, last, details, phase, resets, resume string
		var interrupt int
		if err := rows.Scan(&r.session, &r.ts, &typ, &tool, &notif, &source, &interrupt,
			&errType, &last, &details, &phase, &resets, &resume); err != nil {
			_ = rows.Close()
			return err
		}
		r.ev = map[string]any{"hook_event_name": typ}
		for k, v := range map[string]string{"tool_name": tool, "notification_type": notif,
			"source": source, "error": errType, "last_assistant_message": last,
			"error_details": details, "phase": phase, "resets_at": resets, "resume_at": resume} {
			if v != "" {
				r.ev[k] = v
			}
		}
		r.ev["is_interrupt"] = interrupt != 0
		all = append(all, r)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}

	var snap sessions.Snapshot
	var spanStart, last time.Time
	flush := func(id string) error {
		if id == "" || spanStart.IsZero() {
			return nil
		}
		_, err := tx.ExecContext(ctx, "UPDATE sessions SET span_start = ? WHERE id = ? AND state = ?",
			fmtTime(spanStart), id, string(snap.State))
		return err
	}
	cur := ""
	for _, r := range all {
		if r.session != cur {
			if err := flush(cur); err != nil {
				return err
			}
			cur, snap, spanStart, last = r.session, sessions.Snapshot{}, time.Time{}, time.Time{}
		}
		t := parseTime(r.ts)
		typ := hookdata.Str(r.ev, "hook_event_name")
		next, ch := sessions.Apply(snap, sessions.FromEvent(r.ev, t))
		if ch.Applied {
			if next.State != snap.State {
				if sp, ok := closeSpan(string(snap.State), snap.WaitingReason, spanStart, last, t); ok {
					if err := insertSpan(ctx, tx, cur, sp); err != nil {
						return err
					}
				}
				spanStart = t
			}
			snap = next
		}
		if t.After(last) {
			last = t
		}
		if err := addCounters(ctx, tx, cur, dayOf(t, loc), eventCounters(typ, r.ev)); err != nil {
			return err
		}
	}
	if err := flush(cur); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE sessions SET span_start = state_at WHERE span_start = ''")
	return err
}
