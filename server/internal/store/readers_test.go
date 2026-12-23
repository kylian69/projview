package store

import (
	"context"
	"testing"
	"time"
)

// Une lecture lente ne doit pas retenir les envois : le 23/12/2026, une lecture
// des projets de 4,7 s sur un disque saturé bloquait toute la base.
func TestLectureOuverteNeBloquePasLesEnvois(t *testing.T) {
	s, _ := openTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ev := func(uid string) NewEvent {
		return NewEvent{UID: uid, SessionID: "s", Type: "Stop", TS: time.Now(), ReceivedAt: time.Now(), Machine: "vm27"}
	}
	for _, uid := range []string{"a", "b"} {
		if _, err := s.InsertEvent(ctx, ev(uid)); err != nil {
			t.Fatal(err)
		}
	}
	// La connexion des lectures de l'interface, gardée au milieu d'un résultat.
	rows, err := s.ro.QueryContext(ctx, "SELECT id FROM events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		t.Fatal("aucun événement lu")
	}

	sendCtx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	if _, err := s.InsertEvent(sendCtx, ev("c")); err != nil {
		t.Fatalf("envoi pendant une lecture : %v", err)
	}
	if err := s.Ping(sendCtx); err != nil {
		t.Fatalf("contrôle de santé pendant une lecture : %v", err)
	}
	// Une autre lecture voit l'envoi aussitôt.
	evs, err := s.SessionEvents(ctx, "s", 0, 10)
	if err != nil || len(evs) != 3 {
		t.Fatalf("%d événements lus après l'envoi, %v ; attendu 3", len(evs), err)
	}

	// La lecture ouverte retient la fin du journal, rien d'autre ; une fois
	// close, la recopie suivante est complète.
	pages, copied, err := s.Checkpoint(ctx)
	if err != nil || copied >= pages {
		t.Fatalf("Checkpoint pendant une lecture = %d blocs, %d recopiés, %v", pages, copied, err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if pages, copied, err = s.Checkpoint(ctx); err != nil || copied != pages {
		t.Fatalf("Checkpoint après la lecture = %d blocs, %d recopiés, %v", pages, copied, err)
	}
}

func TestConnexionDeLectureRefuseLesEcritures(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	if _, err := s.ro.ExecContext(ctx, "INSERT INTO digests (day, sent_at) VALUES ('2026-12-23', '')"); err == nil {
		t.Fatal("écriture acceptée par une connexion de lecture")
	}
	var temp int
	if err := s.ro.QueryRowContext(ctx, "PRAGMA temp_store").Scan(&temp); err != nil || temp != 2 {
		t.Errorf("temp_store = %d, %v ; attendu 2 (mémoire)", temp, err)
	}
	if n := s.ro.Stats().MaxOpenConnections; n != maxReaders {
		t.Errorf("%d connexions de lecture au plus, attendu %d", n, maxReaders)
	}
}

// Les lectures de l'interface n'attendent pas la connexion d'écriture.
func TestLecturesPendantUneEcriture(t *testing.T) {
	s, _ := openTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	now := time.Now()
	if _, err := s.InsertEvent(ctx, NewEvent{SessionID: "s", Type: "Stop", TS: now, ReceivedAt: now, Machine: "vm27"}); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "INSERT INTO digests (day, sent_at) VALUES ('2026-12-23', '')"); err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]func() error{
		"projets":       func() error { _, err := s.ListProjects(ctx, now); return err },
		"sessions":      func() error { _, err := s.ListSessions(ctx, now, 10); return err },
		"session":       func() error { _, err := s.GetSession(ctx, "s"); return err },
		"événements":    func() error { _, err := s.SessionEvents(ctx, "s", 0, 10); return err },
		"consommation":  func() error { _, err := s.SessionUsage(ctx, "s", 10); return err },
		"fichiers":      func() error { _, err := s.SessionFiles(ctx, "s"); return err },
		"commits":       func() error { _, err := s.SessionCommits(ctx, "s"); return err },
		"statistiques":  func() error { _, err := s.Stats(ctx, StatsFilter{}, now); return err },
		"historique":    func() error { _, err := s.History(ctx, HistoryFilter{Limit: 10}); return err },
		"notifications": func() error { _, err := s.ListNotifications(ctx); return err },
		"autorisations": func() error { _, err := s.PendingPermissions(ctx, now); return err },
		"badge":         func() error { _, err := s.TodoCount(ctx, now); return err },
		"connexion":     func() error { _, err := s.UISessionValid(ctx, "x", now); return err },
	} {
		if err := read(); err != nil {
			t.Fatalf("%s pendant une écriture : %v", name, err)
		}
	}
}
