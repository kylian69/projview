package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func historyRows(t *testing.T, s *Store) string {
	t.Helper()
	rows, err := s.db.Query("SELECT session_id, kind, text, n FROM history_items ORDER BY session_id, kind, text")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var b strings.Builder
	for rows.Next() {
		var sid, kind, text string
		var n int
		if err := rows.Scan(&sid, &kind, &text, &n); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s %s %q %d\n", sid, kind, text, n)
	}
	return b.String()
}

func historySample(t *testing.T, s *Store) {
	at := func(sec int) time.Time { return base.Add(time.Duration(sec) * time.Second) }
	ingestMap(t, s, "h1", at(0), ev("UserPromptSubmit", "prompt", "Déployer le serveur sur la VM"))
	ingestMap(t, s, "h1", at(1), ev("PreToolUse", "tool_name", "Bash", "tool_input", map[string]any{"command": "docker compose up -d projview"}))
	ingestMap(t, s, "h1", at(2), ev("PreToolUse", "tool_name", "Bash", "tool_input", map[string]any{"command": "docker compose up -d projview"}))
	ingestMap(t, s, "h1", at(3), ev("PreToolUse", "tool_name", "Edit", "tool_input", map[string]any{"file_path": "/p/web/src/lib/stats.js"}))
	ingestMap(t, s, "h1", at(4), ev("PreToolUse", "tool_name", "Read", "tool_input", map[string]any{"file_path": "/p/README.md"}))
	ingestMap(t, s, "h1", at(5), ev("PreToolUse", "tool_name", "Write", "tool_input", map[string]any{"file_path": "/ailleurs/notes.md"}))
	ingestMap(t, s, "h1", at(6), ev("TaskCreated", "task_id", "1", "task_subject", "Écrire la migration"))
	ingestMap(t, s, "h2", at(100), ev("UserPromptSubmit", "prompt", "corriger le bug de pagination"))
}

func TestHistoryIngestAndBackfill(t *testing.T) {
	s, _ := openTest(t)
	historySample(t, s)
	want := `h1 command "docker compose up -d projview" 2
h1 file "/ailleurs/notes.md" 1
h1 file "web/src/lib/stats.js" 1
h1 prompt "Déployer le serveur sur la VM" 1
h1 task "Écrire la migration" 1
h2 prompt "corriger le bug de pagination" 1
`
	if got := historyRows(t, s); got != want {
		t.Fatalf("historique :\n%s\nattendu :\n%s", got, want)
	}
	// La reprise donne les mêmes lignes (la tâche vient aussi de la table tasks).
	ctx := context.Background()
	if _, err := s.db.Exec("DELETE FROM history_items"); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := backfillHistory(ctx, tx, s.loc); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := historyRows(t, s); got != want {
		t.Errorf("reprise :\n%s\nattendu :\n%s", got, want)
	}
	// L'index suit les suppressions.
	if _, err := s.db.Exec("DELETE FROM sessions WHERE id = 'h2'"); err != nil {
		t.Fatal(err)
	}
	if pg, err := s.History(ctx, HistoryFilter{Query: "pagination"}); err != nil || len(pg.Sessions) != 0 {
		t.Errorf("après suppression : %+v, %v", pg, err)
	}
}

func TestHistoryPatchFiles(t *testing.T) {
	s, _ := openTest(t)
	in := map[string]any{"files": []any{"/p/a.go", "b.go"}, "patch_sha256": "aa"}
	ingestMap(t, s, "codex-h", base, ev("PreToolUse", "tool_name", "apply_patch", "tool_input", in))
	ingestMap(t, s, "codex-h", base.Add(time.Second), ev("PostToolUse", "tool_name", "apply_patch", "tool_input", in))
	want := "codex-h file \"a.go\" 1\ncodex-h file \"b.go\" 1\n"
	if got := historyRows(t, s); got != want {
		t.Fatalf("obtenu :\n%s", got)
	}
}

func TestFTSQuery(t *testing.T) {
	for q, want := range map[string]string{
		"deployer":            `"deployer"*`,
		"stats.js":            `"stats"* "js"*`,
		`"oops" -- (OR) NEAR`: `"oops"* "OR"* "NEAR"*`,
		"  ":                  "",
		"*:^":                 "",
	} {
		if got := ftsQuery(q); got != want {
			t.Errorf("%q → %q, attendu %q", q, got, want)
		}
	}
}

func TestHistorySearch(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	historySample(t, s)
	if _, err := s.db.Exec("INSERT INTO projects (id, key, name) VALUES (1, 'k', 'alpha')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE sessions SET project_id = 1 WHERE id = 'h1'"); err != nil {
		t.Fatal(err)
	}
	find := func(f HistoryFilter) []HistorySession {
		t.Helper()
		pg, err := s.History(ctx, f)
		if err != nil {
			t.Fatalf("%+v : %v", f, err)
		}
		return pg.Sessions
	}
	// Accents, fichier, commande, préfixe.
	for _, q := range []string{"deployer", "DÉPLOYER", "stats.js", "docker compose", "migr", "notes"} {
		r := find(HistoryFilter{Query: q})
		if len(r) != 1 || r[0].ID != "h1" || len(r[0].Matches) == 0 {
			t.Errorf("%q : %+v", q, r)
		}
	}
	r := find(HistoryFilter{Query: "deployer"})
	if m := r[0].Matches[0]; m.Kind != "prompt" || m.Snippet != MarkStart+"Déployer"+MarkEnd+" le serveur sur la VM" {
		t.Errorf("extrait : %+v", m)
	}
	if r[0].ProjectName != "alpha" || r[0].Prompts != 1 {
		t.Errorf("session : %+v", r[0])
	}
	// Syntaxe FTS neutralisée : aucune erreur.
	for _, q := range []string{`"`, `a OR`, `NEAR(x`, `-`, `*`, `col:val`} {
		if _, err := s.History(ctx, HistoryFilter{Query: q}); err != nil {
			t.Errorf("%q : %v", q, err)
		}
	}
	// Filtres.
	if r := find(HistoryFilter{Query: "docker", Kinds: []string{"prompt"}}); len(r) != 0 {
		t.Errorf("filtre type : %+v", r)
	}
	if r := find(HistoryFilter{Query: "pagination", ProjectID: 1}); len(r) != 0 {
		t.Errorf("filtre projet : %+v", r)
	}
	if r := find(HistoryFilter{Query: "pagination", ProjectID: -1}); len(r) != 1 {
		t.Errorf("hors projet : %+v", r)
	}
	if r := find(HistoryFilter{Query: "deployer", From: "2026-12-12"}); len(r) != 0 {
		t.Errorf("filtre date : %+v", r)
	}
	if _, err := s.History(ctx, HistoryFilter{From: "demain"}); !errors.Is(err, ErrBadDate) {
		t.Errorf("date invalide : %v", err)
	}
	// Journal et pagination par curseur.
	pg, err := s.History(ctx, HistoryFilter{Limit: 1})
	if err != nil || len(pg.Sessions) != 1 || pg.Sessions[0].ID != "h2" || pg.Next == "" {
		t.Fatalf("journal : %+v, %v", pg, err)
	}
	pg, err = s.History(ctx, HistoryFilter{Limit: 1, Before: pg.Next})
	if err != nil || len(pg.Sessions) != 1 || pg.Sessions[0].ID != "h1" || pg.Next != "" {
		t.Fatalf("journal, page 2 : %+v, %v", pg, err)
	}
	pg, err = s.History(ctx, HistoryFilter{Query: "d", Limit: 1})
	if err != nil || len(pg.Sessions) != 1 || pg.Next == "" {
		t.Fatalf("recherche paginée : %+v, %v", pg, err)
	}
	first := pg.Sessions[0].ID
	pg, err = s.History(ctx, HistoryFilter{Query: "d", Limit: 1, Before: pg.Next})
	if err != nil || len(pg.Sessions) != 1 || pg.Sessions[0].ID == first {
		t.Fatalf("recherche, page 2 : %+v, %v", pg, err)
	}
}

func TestHistorySurvivesEventPurgeAndHasItsOwn(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	historySample(t, s)
	if _, err := s.PurgeEvents(ctx, base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if r, err := s.History(ctx, HistoryFilter{Query: "deployer"}); err != nil || len(r.Sessions) != 1 {
		t.Fatalf("après la purge des événements : %+v, %v", r, err)
	}
	n, err := s.PurgeHistory(ctx, base.Add(50*time.Second))
	if err != nil || n != 5 {
		t.Fatalf("purge de l'historique : %d, %v", n, err)
	}
	if r, _ := s.History(ctx, HistoryFilter{Query: "deployer"}); len(r.Sessions) != 0 {
		t.Errorf("toujours trouvé : %+v", r)
	}
}

func TestImportedTitleIndexed(t *testing.T) {
	s, _ := openTest(t)
	if _, err := s.db.Exec(`INSERT INTO sessions (id, started_at, last_event_at, title, imported) VALUES ('i', ?, ?, '', 1)`,
		fmtTime(base), fmtTime(base)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := setHistoryTitle(ctx, s.db, "i", fmtTime(base), "Playbook notifications Discord"); err != nil {
		t.Fatal(err)
	}
	if err := setHistoryTitle(ctx, s.db, "i", fmtTime(base), "Playbook Discord, version 2"); err != nil {
		t.Fatal(err)
	}
	if got := historyRows(t, s); got != "i title \"Playbook Discord, version 2\" 1\n" {
		t.Errorf("titres : %q", got)
	}
}
