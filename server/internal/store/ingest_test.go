package store

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

var base = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

func ingestFixture(t *testing.T, s *Store, rel string, ts time.Time, uid string) IngestResult {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", rel))
	if err != nil {
		t.Fatal(err)
	}
	m, out, err := hookdata.Prepare(b)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Ingest(context.Background(), NewEvent{
		UID: uid, SessionID: hookdata.Str(m, "session_id"), Type: hookdata.Str(m, "hook_event_name"),
		TS: ts, ReceivedAt: ts, Machine: "vm", OSUser: "dev", Cwd: hookdata.Str(m, "cwd"),
		Tool: hookdata.Str(m, "tool_name"), Summary: hookdata.Summarize(m), Content: out, Parsed: m,
	})
	if err != nil {
		t.Fatalf("%s : %v", rel, err)
	}
	return r
}

func fixtureNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", dir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, dir+"/"+e.Name())
	}
	sort.Strings(names)
	return names
}

func TestIngestTaches(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	var last IngestResult
	for i, n := range fixtureNames(t, "taches") {
		last = ingestFixture(t, s, n, base.Add(time.Duration(i)*time.Second), "")
		// Après 11-PreToolUse/12-PostToolUse (TaskUpdate 1 → in_progress).
		if i == 11 && last.Session.CurrentTask != "Listage du dossier" {
			t.Errorf("tâche en cours : %q", last.Session.CurrentTask)
		}
	}
	sess := last.Session
	if sess.State != "closed" || sess.EndedAt == nil || sess.EventCount != 28 {
		t.Errorf("session finale : %+v", sess)
	}
	if sess.Model != "claude-haiku-5-5" || sess.PermissionMode != "default" || sess.Cwd != "/home/dev/exemple" {
		t.Errorf("métadonnées : %+v", sess)
	}
	if sess.LastPrompt == "" || sess.CurrentTask != "" {
		t.Errorf("prompt %q, tâche %q", sess.LastPrompt, sess.CurrentTask)
	}
	tasks, err := s.Tasks(ctx, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 || tasks[0].Title != "Lister le dossier" || tasks[0].ActiveForm != "Listage du dossier" ||
		tasks[0].State != "completed" || tasks[1].State != "completed" {
		t.Errorf("tâches : %+v", tasks)
	}
	evs, err := s.SessionEvents(ctx, sess.ID, 0, 5)
	if err != nil || len(evs) != 5 || evs[0].Type != "SessionEnd" {
		t.Fatalf("fil : %v %+v", err, evs)
	}
	older, err := s.SessionEvents(ctx, sess.ID, evs[4].ID, 100)
	if err != nil || len(older) != 23 {
		t.Fatalf("page suivante : %d %v", len(older), err)
	}
}

func TestIngestPermissionEtAlerte(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	names := fixtureNames(t, "permission")
	var r IngestResult
	for i, n := range names[:9] { // jusqu'à 09-PermissionRequest
		r = ingestFixture(t, s, n, base.Add(time.Duration(i)*time.Second), "")
	}
	if r.Session.State != "waiting" || !r.Change.EnteredWait || r.Session.WaitingReason != "permission" ||
		r.Session.WaitingDetail == "" || r.Session.WaitingSince == "" {
		t.Fatalf("attente : %+v %+v", r.Session, r.Change)
	}
	if err := s.InsertAlert(ctx, Alert{SessionID: r.Session.ID, Reason: "permission", WaitingSince: r.Session.WaitingSince, SentAt: base}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.AlertSent(ctx, r.Session.ID, r.Session.WaitingSince); !ok || err != nil {
		t.Fatalf("alerte non trouvée : %v", err)
	}
	r = ingestFixture(t, s, names[9], base.Add(9*time.Second), "")   // Notification
	r = ingestFixture(t, s, names[10], base.Add(10*time.Second), "") // PostToolUse
	if r.Session.State != "working" || !r.Change.LeftWait {
		t.Fatalf("sortie d'attente : %+v", r.Session)
	}
	var acked int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM alerts WHERE acked_at IS NOT NULL").Scan(&acked); err != nil || acked != 1 {
		t.Fatalf("alerte non acquittée : %d %v", acked, err)
	}
}

func TestIngestDoublonEtRetard(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	r := ingestFixture(t, s, "permission/12-Stop.json", base.Add(time.Minute), "uid-1")
	if r.Duplicate || r.Session.State != "idle" {
		t.Fatalf("%+v", r)
	}
	if r = ingestFixture(t, s, "permission/12-Stop.json", base.Add(time.Minute), "uid-1"); !r.Duplicate {
		t.Fatal("doublon enregistré")
	}
	// Événement plus ancien arrivé en retard : enregistré, sans effet sur l'état.
	r = ingestFixture(t, s, "permission/08-PreToolUse.json", base, "uid-2")
	if r.Duplicate || r.Session.State != "idle" || r.Session.LastEventAt != fmtTime(base.Add(time.Minute)) {
		t.Fatalf("retard : %+v", r.Session)
	}
	if r.Session.StartedAt != fmtTime(base) || r.Session.EventCount != 2 {
		t.Fatalf("début ou compteur : %+v", r.Session)
	}
	list, err := s.ListSessions(ctx, base, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("liste : %v %v", list, err)
	}
}

func TestTodoWrite(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	todo := func(ts time.Time, items ...map[string]any) {
		list := make([]any, len(items))
		for i := range items {
			list[i] = items[i]
		}
		m := map[string]any{"session_id": "s", "hook_event_name": "PostToolUse", "tool_name": "TodoWrite",
			"tool_input": map[string]any{"todos": list}}
		if _, err := s.Ingest(ctx, NewEvent{SessionID: "s", Type: "PostToolUse", TS: ts, ReceivedAt: ts,
			Content: []byte("{}"), Parsed: m}); err != nil {
			t.Fatal(err)
		}
	}
	todo(base, map[string]any{"content": "A", "status": "in_progress", "activeForm": "Fait A"},
		map[string]any{"content": "B", "status": "pending"})
	sess, _ := s.GetSession(ctx, "s")
	if sess.CurrentTask != "Fait A" {
		t.Fatalf("tâche en cours %q", sess.CurrentTask)
	}
	todo(base.Add(time.Second), map[string]any{"content": "A", "status": "completed"})
	tasks, _ := s.Tasks(ctx, "s")
	if len(tasks) != 1 || tasks[0].State != "completed" {
		t.Fatalf("%+v", tasks)
	}
}
