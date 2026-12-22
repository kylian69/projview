package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/kylian69/projview/internal/hookdata"
)

// Historique et recherche (phase 8, D39) : history_items et son index
// FTS5 history_fts, remplis à l'ingestion et par la reprise de la migration 11.

// Types d'éléments de l'historique.
const (
	HistPrompt  = "prompt"
	HistCommand = "command"
	HistFile    = "file"
	HistTitle   = "title"
	HistTask    = "task"
)

// HistoryKinds sont les types connus, dans l'ordre d'affichage.
var HistoryKinds = []string{HistPrompt, HistCommand, HistFile, HistTitle, HistTask}

var kindRank = map[string]int{HistPrompt: 0, HistTitle: 1, HistFile: 2, HistTask: 3, HistCommand: 4}

// Longueurs gardées dans l'historique.
const (
	maxHistPrompt  = 2000
	maxHistCommand = 500
	maxHistText    = 300
)

type histItem struct{ Kind, Text string }

// editTools modifient un fichier (les lectures ne sont pas gardées : elles
// noieraient les résultats).
var editTools = map[string]string{"Edit": "file_path", "MultiEdit": "file_path", "Write": "file_path", "NotebookEdit": "notebook_path"}

// relPath rend un chemin relatif au dossier de la session quand il s'y trouve.
func relPath(p, cwd string) string {
	p = path.Clean(p)
	if cwd != "" {
		c := strings.TrimRight(path.Clean(cwd), "/") + "/"
		if strings.HasPrefix(p, c) {
			return strings.TrimPrefix(p, c)
		}
	}
	return p
}

// historyItems renvoie ce qu'un événement ajoute à l'historique.
func historyItems(typ string, ev map[string]any, cwd string) []histItem {
	clean := func(s string, max int) string { return hookdata.Truncate(strings.TrimSpace(s), max) }
	var out []histItem
	add := func(kind, text string) {
		if text != "" && text != hookdata.Cut {
			out = append(out, histItem{kind, text})
		}
	}
	switch typ {
	case "UserPromptSubmit":
		add(HistPrompt, clean(hookdata.Str(ev, "prompt"), maxHistPrompt))
	case "PreToolUse":
		tool := hookdata.Str(ev, "tool_name")
		in := hookdata.Obj(ev, "tool_input")
		if tool == "Bash" {
			add(HistCommand, clean(hookdata.Str(in, "command"), maxHistCommand))
		}
		if key, ok := editTools[tool]; ok {
			if p := hookdata.Str(in, key); p != "" {
				add(HistFile, clean(relPath(p, cwd), maxHistText))
			}
		}
	}
	if typ == "PreToolUse" && hookdata.Str(ev, "tool_name") == "apply_patch" {
		// Codex : liste des fichiers du patch, préparée par le client.
		files, _ := hookdata.Obj(ev, "tool_input")["files"].([]any)
		for _, f := range files {
			if p, _ := f.(string); p != "" {
				add(HistFile, clean(relPath(p, cwd), maxHistText))
			}
		}
	}
	changes, _ := taskChanges(typ, ev)
	for _, c := range changes {
		add(HistTask, clean(c.title, maxHistText))
	}
	return out
}

func addHistory(ctx context.Context, q querier, sessionID, ts string, items []histItem) error {
	for _, it := range items {
		if _, err := q.ExecContext(ctx, `
			INSERT INTO history_items (session_id, ts, kind, text) VALUES (?, ?, ?, ?)
			ON CONFLICT(session_id, kind, text) DO UPDATE SET n = n + 1, ts = MAX(ts, excluded.ts)`,
			sessionID, ts, it.Kind, it.Text); err != nil {
			return fmt.Errorf("historique : %w", err)
		}
	}
	return nil
}

// setHistoryTitle indexe le titre d'une session (sessions importées).
func setHistoryTitle(ctx context.Context, q querier, sessionID, ts, title string) error {
	title = hookdata.Truncate(strings.TrimSpace(title), maxHistText)
	if title == "" {
		return nil
	}
	if _, err := q.ExecContext(ctx, "DELETE FROM history_items WHERE session_id = ? AND kind = 'title' AND text != ?",
		sessionID, title); err != nil {
		return err
	}
	return addHistory(ctx, q, sessionID, ts, []histItem{{HistTitle, title}})
}

// backfillHistory rejoue les événements encore en base, les tâches et les
// titres des sessions pour remplir l'historique.
func backfillHistory(ctx context.Context, tx *sql.Tx, _ *time.Location) error {
	type row struct{ session, ts, typ, cwd, content string }
	rows, err := tx.QueryContext(ctx, `
		SELECT e.session_id, e.ts, e.type, s.cwd, e.content FROM events e JOIN sessions s ON s.id = e.session_id
		WHERE e.type = 'UserPromptSubmit'
		   OR (e.type = 'PreToolUse' AND e.tool IN ('Bash', 'Edit', 'MultiEdit', 'Write', 'NotebookEdit'))
		   OR (e.type = 'PostToolUse' AND e.tool IN ('TaskCreate', 'TaskUpdate', 'TodoWrite'))
		   OR e.type IN ('TaskCreated', 'TaskCompleted')
		ORDER BY e.ts, e.id`)
	if err != nil {
		return err
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.session, &r.ts, &r.typ, &r.cwd, &r.content); err != nil {
			_ = rows.Close()
			return err
		}
		all = append(all, r)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range all {
		dec := json.NewDecoder(bytes.NewReader([]byte(r.content)))
		dec.UseNumber()
		var ev map[string]any
		if dec.Decode(&ev) != nil {
			continue
		}
		cwd := hookdata.Str(ev, "cwd")
		if cwd == "" {
			cwd = r.cwd
		}
		if err := addHistory(ctx, tx, r.session, r.ts, historyItems(r.typ, ev, cwd)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO history_items (session_id, ts, kind, text)
		SELECT session_id, updated_at, 'task', substr(trim(title), 1, 300) FROM tasks WHERE trim(title) != ''`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO history_items (session_id, ts, kind, text)
		SELECT id, started_at, 'title', substr(trim(title), 1, 300) FROM sessions WHERE trim(title) != ''`)
	return err
}

// PurgeHistory supprime les éléments de l'historique plus anciens que before.
func (s *Store) PurgeHistory(ctx context.Context, before time.Time) (int64, error) {
	r, err := s.db.ExecContext(ctx, "DELETE FROM history_items WHERE ts < ?", fmtTime(before))
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// HistoryFilter restreint l'historique. From et To sont des jours du
// fuseau du serveur (To compris), vides : sans borne. Before est le curseur
// rendu par la page précédente.
type HistoryFilter struct {
	Query     string
	Kinds     []string
	ProjectID int64 // 0 : tous ; -1 : hors projet
	Machine   string
	From, To  string
	Before    string
	Limit     int
	Agent     string // vide : tous ; claude ou codex
}

// HistoryMatch est un extrait trouvé. Les passages trouvés sont entre les
// marqueurs MarkStart et MarkEnd (jamais de HTML).
type HistoryMatch struct {
	Kind    string `json:"kind"`
	TS      string `json:"ts"`
	Snippet string `json:"snippet"`
	Count   int64  `json:"count"`
}

// Marqueurs des passages trouvés dans les extraits.
const (
	MarkStart = "\x02"
	MarkEnd   = "\x03"
)

// HistorySession est une session du journal ou des résultats.
type HistorySession struct {
	ID             string         `json:"id"`
	Agent          string         `json:"agent"`
	Title          string         `json:"title"`
	ProjectID      *int64         `json:"project_id"`
	ProjectName    string         `json:"project_name"`
	Machine        string         `json:"machine"`
	StartedAt      string         `json:"started_at"`
	LastEventAt    string         `json:"last_event_at"`
	CostUSD        float64        `json:"cost_usd"`
	Prompts        int64          `json:"prompts"`
	WorkingSeconds float64        `json:"working_seconds"`
	Imported       bool           `json:"imported"`
	At             string         `json:"at"` // date de tri : dernier passage trouvé, ou dernier événement
	Matches        []HistoryMatch `json:"matches,omitempty"`
	MatchCount     int64          `json:"match_count,omitempty"`
}

// HistoryPage est la réponse de GET /api/history.
type HistoryPage struct {
	Sessions []HistorySession `json:"sessions"`
	Next     string           `json:"next,omitempty"` // curseur de la page suivante
}

// ftsQuery neutralise la syntaxe FTS5 : chaque mot devient un préfixe entre
// guillemets, tous les mots sont exigés. Vide si la recherche n'a aucun mot.
func ftsQuery(q string) string {
	words := strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	var b strings.Builder
	for i, w := range words {
		if i >= 12 {
			break
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(`"` + w + `"*`)
	}
	return b.String()
}

// cursor : « date|identifiant » de la dernière session de la page.
func splitCursor(c string) (string, string) {
	at, id, _ := strings.Cut(c, "|")
	return at, id
}

func (s *Store) historyBounds(f HistoryFilter) (string, string, error) {
	var from, to string
	if f.From != "" {
		t, err := time.ParseInLocation(time.DateOnly, f.From, s.loc)
		if err != nil {
			return "", "", ErrBadDate
		}
		from = fmtTime(t)
	}
	if f.To != "" {
		t, err := time.ParseInLocation(time.DateOnly, f.To, s.loc)
		if err != nil {
			return "", "", ErrBadDate
		}
		to = fmtTime(t.AddDate(0, 0, 1))
	}
	if from != "" && to != "" && from >= to {
		return "", "", ErrBadDate
	}
	if to == "" {
		to = "9999"
	}
	return from, to, nil
}

const historySessionColumns = `s.id, s.agent, COALESCE(NULLIF(s.title, ''), s.last_prompt), s.project_id,
	COALESCE((SELECT p.name FROM projects p WHERE p.id = s.project_id), ''), s.machine, s.started_at,
	s.last_event_at, s.cost_usd, s.imported,
	COALESCE((SELECT SUM(n) FROM daily_counts d WHERE d.session_id = s.id AND d.kind = 'prompt'), 0),
	COALESCE((SELECT SUM(seconds) FROM state_spans sp WHERE sp.session_id = s.id AND sp.state = 'working'), 0)`

func scanHistorySession(r scanner) (HistorySession, error) {
	var h HistorySession
	var pid sql.NullInt64
	err := r.Scan(&h.ID, &h.Agent, &h.Title, &pid, &h.ProjectName, &h.Machine, &h.StartedAt, &h.LastEventAt,
		&h.CostUSD, &h.Imported, &h.Prompts, &h.WorkingSeconds)
	if pid.Valid {
		h.ProjectID = &pid.Int64
	}
	return h, err
}

// History renvoie le journal (sans recherche) ou les sessions trouvées.
func (s *Store) History(ctx context.Context, f HistoryFilter) (HistoryPage, error) {
	page := HistoryPage{Sessions: []HistorySession{}}
	if f.Limit <= 0 || f.Limit > 50 {
		f.Limit = 20
	}
	from, to, err := s.historyBounds(f)
	if err != nil {
		return page, err
	}
	match := ftsQuery(f.Query)
	if strings.TrimSpace(f.Query) != "" && match == "" {
		return page, nil // que de la ponctuation : rien à chercher
	}
	if match == "" {
		return s.journal(ctx, f, from, to)
	}
	return s.search(ctx, f, match, from, to)
}

func (s *Store) journal(ctx context.Context, f HistoryFilter, from, to string) (HistoryPage, error) {
	page := HistoryPage{Sessions: []HistorySession{}}
	beforeAt, beforeID := splitCursor(f.Before)
	if beforeAt == "" {
		beforeAt = "9999"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+historySessionColumns+` FROM sessions s
		WHERE s.last_event_at >= ? AND s.started_at < ?
		  AND (s.last_event_at < ? OR (s.last_event_at = ? AND s.id < ?))
		  AND `+sessionFilter+`
		ORDER BY s.last_event_at DESC, s.id DESC LIMIT ?`,
		append(filterArgs([]any{from, to, beforeAt, beforeAt, beforeID}, f.ProjectID, f.Machine, f.Agent), f.Limit+1)...)
	if err != nil {
		return page, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		h, err := scanHistorySession(rows)
		if err != nil {
			return page, err
		}
		h.At = h.LastEventAt
		page.Sessions = append(page.Sessions, h)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Sessions) > f.Limit {
		page.Sessions = page.Sessions[:f.Limit]
		last := page.Sessions[f.Limit-1]
		page.Next = last.At + "|" + last.ID
	}
	return page, nil
}

// maxSearchRows borne les passages lus pour une recherche.
const maxSearchRows = 5000

func (s *Store) search(ctx context.Context, f HistoryFilter, match, from, to string) (HistoryPage, error) {
	page := HistoryPage{Sessions: []HistorySession{}}
	kinds := map[string]bool{}
	for _, k := range f.Kinds {
		kinds[k] = true
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT h.session_id, h.ts, h.kind, h.n,
			snippet(history_fts, 0, char(2), char(3), '…', 24)
		FROM history_fts JOIN history_items h ON h.id = history_fts.rowid
		JOIN sessions s ON s.id = h.session_id
		WHERE history_fts MATCH ? AND h.ts >= ? AND h.ts < ? AND `+sessionFilter+`
		ORDER BY h.ts DESC LIMIT ?`,
		append(filterArgs([]any{match, from, to}, f.ProjectID, f.Machine, f.Agent), maxSearchRows)...)
	if err != nil {
		if strings.Contains(err.Error(), "fts5") {
			return page, nil // recherche que FTS5 refuse malgré la neutralisation
		}
		return page, err
	}
	type group struct {
		at      string
		matches []HistoryMatch
		count   int64
	}
	groups := map[string]*group{}
	var order []string
	for rows.Next() {
		var sid string
		var m HistoryMatch
		if err := rows.Scan(&sid, &m.TS, &m.Kind, &m.Count, &m.Snippet); err != nil {
			_ = rows.Close()
			return page, err
		}
		if len(kinds) > 0 && !kinds[m.Kind] {
			continue
		}
		g := groups[sid]
		if g == nil {
			g = &group{at: m.TS}
			groups[sid] = g
			order = append(order, sid)
		}
		g.count++
		if len(g.matches) < 50 {
			g.matches = append(g.matches, m)
		}
	}
	// Trois extraits par session : prompts, puis fichiers, titres et tâches,
	// enfin commandes (souvent longues), les plus récents d'abord.
	for _, g := range groups {
		sort.SliceStable(g.matches, func(i, j int) bool {
			return kindRank[g.matches[i].Kind] < kindRank[g.matches[j].Kind]
		})
		if len(g.matches) > 3 {
			g.matches = g.matches[:3]
		}
	}
	if err := rows.Close(); err != nil {
		return page, err
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := groups[order[i]], groups[order[j]]
		if a.at != b.at {
			return a.at > b.at
		}
		return order[i] > order[j]
	})
	beforeAt, beforeID := splitCursor(f.Before)
	var picked []string
	for _, sid := range order {
		g := groups[sid]
		if beforeAt != "" && (g.at > beforeAt || (g.at == beforeAt && sid >= beforeID)) {
			continue
		}
		picked = append(picked, sid)
		if len(picked) > f.Limit {
			break
		}
	}
	more := len(picked) > f.Limit
	if more {
		picked = picked[:f.Limit]
	}
	for _, sid := range picked {
		h, err := scanHistorySession(s.db.QueryRowContext(ctx,
			`SELECT `+historySessionColumns+` FROM sessions s WHERE s.id = ?`, sid))
		if err != nil {
			return page, err
		}
		g := groups[sid]
		h.At, h.Matches, h.MatchCount = g.at, g.matches, g.count
		page.Sessions = append(page.Sessions, h)
	}
	if more {
		last := page.Sessions[len(page.Sessions)-1]
		page.Next = last.At + "|" + last.ID
	}
	return page, nil
}
