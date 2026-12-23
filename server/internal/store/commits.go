package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/projectdata"
)

// Commits et fichiers d'une session (phase 10, F2 et F4).
//
// Un commit est rattaché à une session quand il a été fait pendant celle-ci,
// sur la même machine et dans le même dépôt de travail : la racine
// d'instantané la plus longue qui contient le dossier de la session doit être
// celle de l'instantané qui a apporté le commit (un worktree n'est pas le
// dépôt principal). Si plusieurs sessions conviennent, la plus récemment
// démarrée avant le commit l'emporte.

// Fenêtre autour d'une session dans laquelle un commit lui revient.
const (
	commitBefore = time.Minute     // horloges légèrement décalées
	commitAfter  = 2 * time.Minute // commit juste après le dernier événement
)

type commitCandidate struct {
	id          string
	start, last time.Time
	cwd         string
}

// pickSession choisit la session d'un commit parmi les candidates.
func pickSession(cands []commitCandidate, ts time.Time) string {
	best := ""
	var bestStart time.Time
	for _, c := range cands {
		if ts.Before(c.start.Add(-commitBefore)) || ts.After(c.last.Add(commitAfter)) {
			continue
		}
		if best == "" || c.start.After(bestStart) {
			best, bestStart = c.id, c.start
		}
	}
	return best
}

// longestRoot renvoie la racine la plus longue de la machine qui contient cwd.
func longestRoot(ctx context.Context, q querier, machine, cwd string) (string, error) {
	var p string
	err := q.QueryRowContext(ctx, `SELECT r.path FROM project_roots r WHERE r.machine = ? AND `+underRoot+`
		ORDER BY length(r.path) DESC LIMIT 1`, machine, cwd, cwd).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return p, err
}

// attachCommits note la machine et la racine des commits d'un instantané, et
// rattache à une session ceux qui n'en ont pas encore.
func attachCommits(ctx context.Context, q querier, pid int64, machine, root string, commits []projectdata.Commit) error {
	if len(commits) == 0 {
		return nil
	}
	oldest := time.Time{}
	for _, c := range commits {
		if t := parseTime(normTS(c.TS)); !t.IsZero() && (oldest.IsZero() || t.Before(oldest)) {
			oldest = t
		}
	}
	rows, err := q.QueryContext(ctx, `
		SELECT id, cwd, started_at, last_event_at FROM sessions
		WHERE machine = ? AND (cwd = ? OR substr(cwd, 1, length(?) + 1) IN (? || '/', ? || '\'))
			AND last_event_at >= ?`,
		machine, root, root, root, root, fmtTime(oldest.Add(-commitAfter)))
	if err != nil {
		return err
	}
	var cands []commitCandidate
	for rows.Next() {
		var c commitCandidate
		var start, last string
		if err := rows.Scan(&c.id, &c.cwd, &start, &last); err != nil {
			_ = rows.Close()
			return err
		}
		c.start, c.last = parseTime(start), parseTime(last)
		cands = append(cands, c)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// Seules les sessions dont la racine la plus longue est celle de
	// l'instantané (pas un worktree placé sous le dépôt principal).
	kept := cands[:0]
	for _, c := range cands {
		r, err := longestRoot(ctx, q, machine, c.cwd)
		if err != nil {
			return err
		}
		if r == root {
			kept = append(kept, c)
		}
	}
	for _, c := range commits {
		sid := pickSession(kept, parseTime(normTS(c.TS)))
		var sv any
		if sid != "" {
			sv = sid
		}
		if _, err := q.ExecContext(ctx, `UPDATE commits SET
				session_id = COALESCE(session_id, ?),
				machine = CASE WHEN machine = '' THEN ? ELSE machine END,
				root_path = CASE WHEN root_path = '' THEN ? ELSE root_path END
			WHERE project_id = ? AND hash = ?`, sv, machine, root, pid, c.Hash); err != nil {
			return err
		}
	}
	return nil
}

// backfillCommits rattache les commits déjà connus (migration 15) : sans
// machine ni racine connues, seulement quand une seule session du projet
// convient.
func backfillCommits(ctx context.Context, tx *sql.Tx, _ *time.Location) error {
	rows, err := tx.QueryContext(ctx, `SELECT c.id, c.ts, s.id, s.started_at, s.last_event_at
		FROM commits c JOIN sessions s ON s.project_id = c.project_id
		WHERE c.session_id IS NULL ORDER BY c.id`)
	if err != nil {
		return err
	}
	match := map[int64][]string{}
	for rows.Next() {
		var cid int64
		var ts, sid, start, last string
		if err := rows.Scan(&cid, &ts, &sid, &start, &last); err != nil {
			_ = rows.Close()
			return err
		}
		t := parseTime(ts)
		if pickSession([]commitCandidate{{id: sid, start: parseTime(start), last: parseTime(last)}}, t) != "" {
			match[cid] = append(match[cid], sid)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for cid, sids := range match {
		if len(sids) != 1 {
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE commits SET session_id = ? WHERE id = ?", sids[0], cid); err != nil {
			return err
		}
	}
	return nil
}

// SessionCommitsMax borne la liste des commits d'une session.
const SessionCommitsMax = 500

// SessionCommits renvoie les commits rattachés à une session, du plus récent
// au plus ancien.
func (s *Store) SessionCommits(ctx context.Context, id string) ([]CommitView, error) {
	rows, err := s.ro.QueryContext(ctx, `SELECT hash, ts, subject, files FROM commits
		WHERE session_id = ? ORDER BY ts DESC, id DESC LIMIT ?`, id, SessionCommitsMax)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []CommitView{}
	for rows.Next() {
		var c CommitView
		if err := rows.Scan(&c.Hash, &c.TS, &c.Subject, &c.Files); err != nil {
			return nil, err
		}
		c.SessionID = id
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var web string
	err = s.ro.QueryRowContext(ctx, `SELECT p.web_url FROM sessions x JOIN projects p ON p.id = x.project_id
		WHERE x.id = ?`, id).Scan(&web)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if u, perr := url.Parse(web); perr == nil && u.Scheme == "https" && u.Host == "github.com" {
		for i := range out {
			out[i].URL = strings.TrimRight(web, "/") + "/commit/" + url.PathEscape(out[i].Hash)
		}
	}
	return out, nil
}

// SessionFile est un fichier modifié par une session.
type SessionFile struct {
	Path   string `json:"path"`
	Count  int    `json:"count"`
	LastAt string `json:"last_at"`
	URL    string `json:"url,omitempty"`
}

// SessionFilesMax borne la liste des fichiers d'une session.
const SessionFilesMax = 500

// SessionFiles renvoie les fichiers modifiés par une session (outils
// d'édition de Claude Code, D39), les plus modifiés d'abord, avec un lien
// vers le dépôt quand c'est possible (GitHub).
func (s *Store) SessionFiles(ctx context.Context, id string) ([]SessionFile, error) {
	sess, err := s.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.ro.QueryContext(ctx, `SELECT text, n, ts FROM history_items
		WHERE session_id = ? AND kind = ? ORDER BY n DESC, ts DESC LIMIT ?`, id, HistFile, SessionFilesMax)
	if err != nil {
		return nil, err
	}
	out := []SessionFile{}
	for rows.Next() {
		var f SessionFile
		if err := rows.Scan(&f.Path, &f.Count, &f.LastAt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, f)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	base, err := s.blobBase(ctx, sess)
	if err != nil || base == "" {
		return out, err
	}
	for i := range out {
		p := out[i].Path
		if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "..") || strings.Contains(p, `\`) {
			continue // hors du dossier de la session, ou chemin Windows
		}
		out[i].URL = base + escapePath(p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out, nil
}

// blobBase renvoie « https://github.com/o/r/blob/<branche>/<dossier>/ » pour
// le dossier de la session, ou "" si le dépôt n'est pas sur GitHub.
func (s *Store) blobBase(ctx context.Context, sess Session) (string, error) {
	if sess.ProjectID == nil {
		return "", nil
	}
	var web string
	if err := s.ro.QueryRowContext(ctx, "SELECT web_url FROM projects WHERE id = ?", *sess.ProjectID).Scan(&web); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	u, err := url.Parse(web)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" {
		return "", nil
	}
	var root, branch string
	err = s.ro.QueryRowContext(ctx, `SELECT r.path, r.branch FROM project_roots r WHERE r.machine = ? AND `+underRoot+`
		ORDER BY length(r.path) DESC LIMIT 1`, sess.Machine, sess.Cwd, sess.Cwd).Scan(&root, &branch)
	if errors.Is(err, sql.ErrNoRows) || branch == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	sub := strings.TrimPrefix(strings.TrimPrefix(sess.Cwd, root), "/")
	base := strings.TrimRight(web, "/") + "/blob/" + escapePath(branch) + "/"
	if sub != "" {
		base += escapePath(path.Clean(sub)) + "/"
	}
	return base, nil
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}
