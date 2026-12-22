package store

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"

	"github.com/kylian69/projview/internal/usagedata"
)

// Statistiques (phase 7, D38) : agrégats calculés à la demande sur usage,
// state_spans, daily_counts, commits, compactions et permission_requests.
// Jours et heures dans le fuseau du serveur (Store.Location).

// StatsFilter restreint les statistiques. From et To sont des jours du
// fuseau du serveur (To compris) ; From vide : depuis la première donnée.
type StatsFilter struct {
	From      string
	To        string
	ProjectID int64 // 0 : tous ; -1 : sessions hors projet
	Machine   string
	Agent     string // vide : tous ; claude ou codex
}

// Agents sont les agents suivis, dans l'ordre d'affichage.
var Agents = []string{AgentClaude, AgentCodex}

// Agents d'une session (colonne sessions.agent).
const (
	AgentClaude = "claude"
	AgentCodex  = "codex"
)

// StatsTotals sont les chiffres des tuiles.
type StatsTotals struct {
	CostUSD        float64 `json:"cost_usd"`
	CostUnknown    int64   `json:"cost_unknown"` // messages d'un modèle sans tarif
	Messages       int64   `json:"messages"`
	Sessions       int64   `json:"sessions"`
	Prompts        int64   `json:"prompts"`
	WorkingSeconds float64 `json:"working_seconds"`
	WaitingSeconds float64 `json:"waiting_seconds"` // autorisations, questions, formulaires
	Waits          int64   `json:"waits"`
	ResponseMedian float64 `json:"response_median_seconds"`
	TokensIn       int64   `json:"tokens_in"`
	TokensOut      int64   `json:"tokens_out"`
	CacheRead      int64   `json:"cache_read"`
	CacheWrite     int64   `json:"cache_write"`
	CacheRate      float64 `json:"cache_rate"` // part des tokens d'entrée lus dans le cache
}

// ProjectStats est une ligne du tableau par projet. Slot est la couleur
// du projet (1 à 4, 0 : « autres »), la même quel que soit le filtre.
type ProjectStats struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Slot           int       `json:"slot"`
	CostUSD        float64   `json:"cost_usd"`
	Sessions       int64     `json:"sessions"`
	Prompts        int64     `json:"prompts"`
	WorkingSeconds float64   `json:"working_seconds"`
	Commits        int64     `json:"commits"`
	CostByBucket   []float64 `json:"cost_by_bucket"`
}

// WaitStats résume les attentes d'un motif.
type WaitStats struct {
	Reason        string    `json:"reason"`
	Seconds       float64   `json:"seconds"`
	Count         int64     `json:"count"`
	MedianSeconds float64   `json:"median_seconds"`
	ByBucket      []float64 `json:"by_bucket"`
}

// ModelStats est la part d'un modèle.
type ModelStats struct {
	Model    string  `json:"model"`
	CostUSD  float64 `json:"cost_usd"`
	Messages int64   `json:"messages"`
}

// AgentStats est la part d'un agent.
type AgentStats struct {
	Agent    string  `json:"agent"`
	CostUSD  float64 `json:"cost_usd"`
	Sessions int64   `json:"sessions"`
	Messages int64   `json:"messages"`
	Tokens   int64   `json:"tokens"`
}

// ToolStats compte les appels d'un outil.
type ToolStats struct {
	Tool     string `json:"tool"`
	Calls    int64  `json:"calls"`
	Failures int64  `json:"failures"`
}

// NameCount est un libellé et son nombre.
type NameCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// Highlights sont les faits marquants de la période.
type Highlights struct {
	Compactions         int64       `json:"compactions"`
	Limits              int64       `json:"limits"`
	Resumes             int64       `json:"resumes"`
	Permissions         int64       `json:"permissions"`
	PermissionsProjview int64       `json:"permissions_projview"`
	Errors              int64       `json:"errors"`
	Interrupts          int64       `json:"interrupts"`
	Versions            []NameCount `json:"versions"`
}

// Stats est la réponse de GET /api/stats.
type Stats struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Bucket   string `json:"bucket"` // day ou week
	TimeZone string `json:"tz"`
	// CountsSince est le premier jour couvert par les compteurs et les états
	// (avant : sessions importées, coût seulement).
	CountsSince  string         `json:"counts_since"`
	Buckets      []string       `json:"buckets"`
	Totals       StatsTotals    `json:"totals"`
	Previous     *StatsTotals   `json:"previous,omitempty"`
	Projects     []ProjectStats `json:"projects"`
	Heatmap      [7][24]int64   `json:"heatmap"` // lundi d'abord, messages par heure
	Waits        []WaitStats    `json:"waits"`
	Models       []ModelStats   `json:"models"`
	Agents       []AgentStats   `json:"agents"`
	SubagentCost float64        `json:"subagent_cost_usd"`
	Tools        []ToolStats    `json:"tools"`
	Highlights   Highlights     `json:"highlights"`
	Machines     []string       `json:"machines"` // toutes les machines connues, pour le filtre
}

// WaitReasons sont les motifs d'attente comptés comme « Claude t'attend ».
// L'attente d'une nouvelle consigne (idle) n'en fait pas partie : c'est ton temps libre.
var WaitReasons = []string{"permission", "input", "elicitation"}

// WeekBucketsAfter est la durée au-delà de laquelle on regroupe par semaine.
const WeekBucketsAfter = 92

type statsRange struct {
	from, to  time.Time // to exclu
	fromDay   string
	toDay     string // exclu
	bucket    string
	buckets   []string
	bucketIdx map[string]int
	projectID int64
	machine   string
	agent     string
	loc       *time.Location
}

// sessionFilter restreint les sessions s au projet, à la machine et à l'agent
// du filtre (paramètres : filterArgs).
const sessionFilter = `(? = 0 OR (? > 0 AND s.project_id = ?) OR (? < 0 AND s.project_id IS NULL))
	AND (? = '' OR s.machine = ?) AND (? = '' OR s.agent = ?)`

// filterArgs ajoute à first les paramètres de sessionFilter.
func filterArgs(first []any, project int64, machine, agent string) []any {
	return append(first, project, project, project, project, machine, machine, agent, agent)
}

func (r *statsRange) bucketOf(t time.Time) int {
	d := t.In(r.loc)
	key := d.Format(time.DateOnly)
	if r.bucket == "week" {
		key = weekStart(d).Format(time.DateOnly)
	}
	if i, ok := r.bucketIdx[key]; ok {
		return i
	}
	return -1
}

func weekStart(d time.Time) time.Time {
	wd := (int(d.Weekday()) + 6) % 7 // lundi = 0
	y, m, day := d.Date()
	return time.Date(y, m, day-wd, 0, 0, 0, 0, d.Location())
}

func (s *Store) newRange(from, to time.Time, f StatsFilter) *statsRange {
	r := &statsRange{from: from, to: to, loc: s.loc, projectID: f.ProjectID, machine: f.Machine, agent: f.Agent,
		fromDay: from.Format(time.DateOnly), toDay: to.Format(time.DateOnly), bucketIdx: map[string]int{}}
	days := int(to.Sub(from).Hours()/24 + 0.5)
	r.bucket = "day"
	start := from
	if days > WeekBucketsAfter {
		r.bucket = "week"
		start = weekStart(from)
	}
	for d := start; d.Before(to); {
		key := d.Format(time.DateOnly)
		r.bucketIdx[key] = len(r.buckets)
		r.buckets = append(r.buckets, key)
		if r.bucket == "week" {
			d = time.Date(d.Year(), d.Month(), d.Day()+7, 0, 0, 0, 0, s.loc)
		} else {
			d = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, s.loc)
		}
	}
	return r
}

func (r *statsRange) args(first ...any) []any {
	return filterArgs(first, r.projectID, r.machine, r.agent)
}

// Stats calcule les statistiques de la période et du filtre.
func (s *Store) Stats(ctx context.Context, f StatsFilter, now time.Time) (Stats, error) {
	out := Stats{TimeZone: s.loc.String()}
	today := now.In(s.loc)
	to := time.Date(today.Year(), today.Month(), today.Day()+1, 0, 0, 0, 0, s.loc)
	if f.To != "" {
		t, err := time.ParseInLocation(time.DateOnly, f.To, s.loc)
		if err != nil {
			return out, ErrBadDate
		}
		to = t.AddDate(0, 0, 1)
	}
	var from time.Time
	explicit := f.From != ""
	if explicit {
		t, err := time.ParseInLocation(time.DateOnly, f.From, s.loc)
		if err != nil {
			return out, ErrBadDate
		}
		from = t
	} else {
		first, err := s.firstDataDay(ctx)
		if err != nil {
			return out, err
		}
		from = first
		if from.IsZero() || !from.Before(to) {
			from = to.AddDate(0, 0, -1)
		}
	}
	if !from.Before(to) || to.Sub(from) > 3660*24*time.Hour {
		return out, ErrBadDate
	}
	r := s.newRange(from, to, f)
	out.From, out.To, out.Bucket, out.Buckets = r.fromDay, to.AddDate(0, 0, -1).Format(time.DateOnly), r.bucket, r.buckets
	if err := s.fillStats(ctx, r, &out); err != nil {
		return out, err
	}
	if explicit {
		length := to.Sub(from)
		pfrom := time.Date(from.Year(), from.Month(), from.Day()-int(length.Hours()/24+0.5), 0, 0, 0, 0, s.loc)
		var prev Stats
		if err := s.fillStats(ctx, s.newRange(pfrom, from, f), &prev); err != nil {
			return out, err
		}
		out.Previous = &prev.Totals
	}
	if err := s.db.QueryRowContext(ctx,
		"SELECT COALESCE(MIN(day), '') FROM daily_counts").Scan(&out.CountsSince); err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT machine FROM sessions WHERE machine != '' ORDER BY machine")
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	out.Machines = []string{}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return out, err
		}
		out.Machines = append(out.Machines, m)
	}
	return out, rows.Err()
}

// ErrBadDate signale une période invalide.
var ErrBadDate = errors.New("période invalide (dates AAAA-MM-JJ, début avant la fin)")

func (s *Store) firstDataDay(ctx context.Context) (time.Time, error) {
	var ts sql.NullString
	if err := s.db.QueryRowContext(ctx, "SELECT MIN(ts) FROM usage").Scan(&ts); err != nil {
		return time.Time{}, err
	}
	if !ts.Valid {
		return time.Time{}, nil
	}
	d := parseTime(ts.String).In(s.loc)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, s.loc), nil
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sort.Float64s(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

func (s *Store) fillStats(ctx context.Context, r *statsRange, out *Stats) error {
	out.Agents = []AgentStats{}
	projects, err := s.statsProjects(ctx)
	if err != nil {
		return err
	}
	byID := map[int64]*ProjectStats{}
	project := func(id int64) *ProjectStats {
		if p, ok := byID[id]; ok {
			return p
		}
		p := projects[id]
		if p == nil {
			p = &ProjectStats{ID: id, Name: "Hors projet"}
		}
		cp := *p
		cp.CostByBucket = make([]float64, len(r.buckets))
		byID[id] = &cp
		return &cp
	}
	t := &out.Totals

	// Consommation : coût, tokens, modèles, sous-agents, heures de travail.
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.ts, u.session_id, s.agent, COALESCE(s.project_id, 0), u.model, u.sidechain, u.cost_usd,
			u.input_tokens, u.output_tokens, u.cache_read_tokens, u.cache_write_tokens
		FROM usage u JOIN sessions s ON s.id = u.session_id
		WHERE u.ts >= ? AND u.ts < ? AND `+sessionFilter,
		r.args(fmtTime(r.from), fmtTime(r.to))...)
	if err != nil {
		return err
	}
	sessionsSeen := map[string]bool{}
	projectSessions := map[int64]map[string]bool{}
	models := map[string]*ModelStats{}
	agents := map[string]*AgentStats{}
	for _, a := range Agents {
		agents[a] = &AgentStats{Agent: a}
	}
	for rows.Next() {
		var ts, sid, agent, model string
		var pid, side, in, outTok, cr, cw int64
		var cost sql.NullFloat64
		if err := rows.Scan(&ts, &sid, &agent, &pid, &model, &side, &cost, &in, &outTok, &cr, &cw); err != nil {
			_ = rows.Close()
			return err
		}
		p := project(pid)
		at := parseTime(ts)
		t.Messages++
		ag := agents[agent]
		ag.Messages++
		ag.Tokens += in + outTok + cr + cw
		t.TokensIn, t.TokensOut, t.CacheRead, t.CacheWrite = t.TokensIn+in, t.TokensOut+outTok, t.CacheRead+cr, t.CacheWrite+cw
		if !sessionsSeen[sid] {
			sessionsSeen[sid] = true
			t.Sessions++
			ag.Sessions++
			if projectSessions[pid] == nil {
				projectSessions[pid] = map[string]bool{}
			}
			projectSessions[pid][sid] = true
			p.Sessions++
		}
		if model == "" {
			model = "inconnu"
		}
		// Messages fabriqués par Claude Code (erreur d'API) : ni modèle ni coût.
		m := &ModelStats{}
		if !usagedata.SyntheticModel(model) {
			if m = models[model]; m == nil {
				m = &ModelStats{Model: model}
				models[model] = m
			}
		}
		m.Messages++
		if cost.Valid {
			t.CostUSD += cost.Float64
			p.CostUSD += cost.Float64
			m.CostUSD += cost.Float64
			ag.CostUSD += cost.Float64
			if side != 0 {
				out.SubagentCost += cost.Float64
			}
			if i := r.bucketOf(at); i >= 0 {
				p.CostByBucket[i] += cost.Float64
			}
		} else if !usagedata.SyntheticModel(model) {
			t.CostUnknown++
		}
		l := at.In(r.loc)
		out.Heatmap[(int(l.Weekday())+6)%7][l.Hour()]++
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if in := t.TokensIn + t.CacheRead + t.CacheWrite; in > 0 {
		t.CacheRate = float64(t.CacheRead) / float64(in)
	}
	for _, a := range Agents {
		if agents[a].Messages > 0 {
			out.Agents = append(out.Agents, *agents[a])
		}
	}
	for _, m := range models {
		out.Models = append(out.Models, *m)
	}
	sort.Slice(out.Models, func(i, j int) bool { return out.Models[i].CostUSD > out.Models[j].CostUSD })

	// États : travail de Claude, attentes par motif.
	rows, err = s.db.QueryContext(ctx, `
		SELECT sp.start, sp.state, sp.reason, sp.seconds, COALESCE(s.project_id, 0)
		FROM state_spans sp JOIN sessions s ON s.id = sp.session_id
		WHERE sp.start >= ? AND sp.start < ? AND `+sessionFilter,
		r.args(fmtTime(r.from), fmtTime(r.to))...)
	if err != nil {
		return err
	}
	waits := map[string]*WaitStats{}
	waitDur := map[string][]float64{}
	var all []float64
	for _, reason := range WaitReasons {
		waits[reason] = &WaitStats{Reason: reason, ByBucket: make([]float64, len(r.buckets))}
	}
	for rows.Next() {
		var start, state, reason string
		var secs float64
		var pid int64
		if err := rows.Scan(&start, &state, &reason, &secs, &pid); err != nil {
			_ = rows.Close()
			return err
		}
		switch state {
		case "working":
			t.WorkingSeconds += secs
			project(pid).WorkingSeconds += secs
		case "waiting":
			w := waits[reason]
			if w == nil {
				continue
			}
			w.Seconds += secs
			w.Count++
			if i := r.bucketOf(parseTime(start)); i >= 0 {
				w.ByBucket[i] += secs
			}
			waitDur[reason] = append(waitDur[reason], secs)
			all = append(all, secs)
			t.WaitingSeconds += secs
			t.Waits++
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	t.ResponseMedian = median(all)
	for _, reason := range WaitReasons {
		w := waits[reason]
		w.MedianSeconds = median(waitDur[reason])
		out.Waits = append(out.Waits, *w)
	}

	// Compteurs journaliers : prompts, outils, autorisations, limites…
	rows, err = s.db.QueryContext(ctx, `
		SELECT d.kind, d.key, SUM(d.n), COALESCE(s.project_id, 0)
		FROM daily_counts d JOIN sessions s ON s.id = d.session_id
		WHERE d.day >= ? AND d.day < ? AND `+sessionFilter+`
		GROUP BY d.kind, d.key, s.project_id`,
		r.args(r.fromDay, r.toDay)...)
	if err != nil {
		return err
	}
	tools := map[string]*ToolStats{}
	tool := func(name string) *ToolStats {
		if x := tools[name]; x != nil {
			return x
		}
		x := &ToolStats{Tool: name}
		tools[name] = x
		return x
	}
	h := &out.Highlights
	for rows.Next() {
		var kind, key string
		var n, pid int64
		if err := rows.Scan(&kind, &key, &n, &pid); err != nil {
			_ = rows.Close()
			return err
		}
		switch kind {
		case "prompt":
			t.Prompts += n
			project(pid).Prompts += n
		case "tool":
			tool(key).Calls += n
		case "tool_fail":
			tool(key).Failures += n
		case "interrupt":
			h.Interrupts += n
		case "permission":
			h.Permissions += n
		case "limit":
			h.Limits += n
		case "resume":
			h.Resumes += n
		case "error":
			h.Errors += n
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range tools {
		out.Tools = append(out.Tools, *x)
	}
	sort.Slice(out.Tools, func(i, j int) bool {
		if out.Tools[i].Calls != out.Tools[j].Calls {
			return out.Tools[i].Calls > out.Tools[j].Calls
		}
		return out.Tools[i].Tool < out.Tools[j].Tool
	})
	if len(out.Tools) > 15 {
		out.Tools = out.Tools[:15]
	}

	// Commits du projet (la machine ne s'applique pas : un dépôt est commun).
	q := "SELECT project_id, COUNT(*) FROM commits WHERE ts >= ? AND ts < ?"
	args := []any{fmtTime(r.from), fmtTime(r.to)}
	if r.projectID > 0 {
		q += " AND project_id = ?"
		args = append(args, r.projectID)
	}
	if r.projectID >= 0 {
		rows, err = s.db.QueryContext(ctx, q+" GROUP BY project_id", args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var pid, n int64
			if err := rows.Scan(&pid, &n); err != nil {
				_ = rows.Close()
				return err
			}
			if _, known := projects[pid]; known {
				project(pid).Commits += n
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}

	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM compactions c JOIN sessions s ON s.id = c.session_id
		WHERE c.ts >= ? AND c.ts < ? AND `+sessionFilter,
		r.args(fmtTime(r.from), fmtTime(r.to))...).Scan(&h.Compactions); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM permission_requests pr JOIN sessions s ON s.id = pr.session_id
		WHERE pr.status IN ('allowed', 'denied') AND pr.created_at >= ? AND pr.created_at < ? AND `+sessionFilter,
		r.args(fmtTime(r.from), fmtTime(r.to))...).Scan(&h.PermissionsProjview); err != nil {
		return err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT s.claude_code_version, COUNT(*) FROM sessions s
		WHERE s.claude_code_version != '' AND s.last_event_at >= ? AND s.started_at < ? AND `+sessionFilter+`
		GROUP BY s.claude_code_version ORDER BY s.claude_code_version`,
		r.args(fmtTime(r.from), fmtTime(r.to))...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v NameCount
		if err := rows.Scan(&v.Name, &v.Count); err != nil {
			_ = rows.Close()
			return err
		}
		h.Versions = append(h.Versions, v)
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, p := range byID {
		out.Projects = append(out.Projects, *p)
	}
	sort.Slice(out.Projects, func(i, j int) bool {
		if out.Projects[i].CostUSD != out.Projects[j].CostUSD {
			return out.Projects[i].CostUSD > out.Projects[j].CostUSD
		}
		return out.Projects[i].ID < out.Projects[j].ID
	})
	nonNilStats(out)
	return nil
}

func nonNilStats(out *Stats) {
	out.Projects = nonNil(out.Projects)
	out.Waits = nonNil(out.Waits)
	out.Models = nonNil(out.Models)
	out.Tools = nonNil(out.Tools)
	out.Highlights.Versions = nonNil(out.Highlights.Versions)
	out.Buckets = nonNil(out.Buckets)
}

// statsProjects renvoie les projets et leur couleur : les quatre projets les
// plus coûteux depuis le début reçoivent les couleurs 1 à 4 dans l'ordre de
// leur identifiant, les autres la couleur « autres ». Le filtre ne change
// donc pas la couleur d'un projet.
func (s *Store) statsProjects(ctx context.Context) (map[int64]*ProjectStats, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.name, COALESCE((SELECT SUM(cost_usd) FROM sessions WHERE project_id = p.id), 0) AS c
		FROM projects p ORDER BY c DESC, p.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]*ProjectStats{}
	var top []int64
	for rows.Next() {
		var p ProjectStats
		var cost float64
		if err := rows.Scan(&p.ID, &p.Name, &cost); err != nil {
			return nil, err
		}
		out[p.ID] = &p
		if len(top) < 4 && cost > 0 {
			top = append(top, p.ID)
		}
	}
	sort.Slice(top, func(i, j int) bool { return top[i] < top[j] })
	for i, id := range top {
		out[id].Slot = i + 1
	}
	return out, rows.Err()
}
