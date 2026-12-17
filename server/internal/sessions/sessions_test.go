package sessions

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
)

var t0 = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

// replay rejoue un dossier de captures réelles, une seconde par événement,
// et renvoie l'état après chaque événement.
func replay(t *testing.T, dir string) ([]State, []Change, Snapshot) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", dir)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	var s Snapshot
	var states []State
	var changes []Change
	for i, n := range names {
		b, err := os.ReadFile(filepath.Join(root, n))
		if err != nil {
			t.Fatal(err)
		}
		m, _, err := hookdata.Prepare(b)
		if err != nil {
			t.Fatal(err)
		}
		var c Change
		s, c = Apply(s, FromEvent(m, t0.Add(time.Duration(i)*time.Second)))
		states = append(states, s.State)
		changes = append(changes, c)
	}
	return states, changes, s
}

func TestReplayPermission(t *testing.T) {
	states, changes, _ := replay(t, "permission")
	want := []State{Idle, Working, Working, Working, Idle, Idle, // 06 : SubagentStop après Stop
		Working, Working, Waiting, Waiting, Working, Idle, Idle, Closed}
	if len(states) != len(want) {
		t.Fatalf("%d événements", len(states))
	}
	for i := range want {
		if states[i] != want[i] {
			t.Errorf("événement %02d : %s, attendu %s", i+1, states[i], want[i])
		}
	}
	if !changes[8].EnteredWait || changes[9].EnteredWait || !changes[10].LeftWait {
		t.Errorf("épisode d'attente mal délimité : %+v", changes[8:11])
	}
}

func TestPermissionDetailKept(t *testing.T) {
	s, _ := Apply(Snapshot{State: Working, StateAt: t0}, Input{Type: "PermissionRequest", TS: t0.Add(time.Second), Tool: "Bash", Summary: "rm x"})
	s, c := Apply(s, Input{Type: "Notification", TS: t0.Add(5 * time.Second), NotificationType: "permission_prompt", Summary: "Claude needs your permission"})
	if s.WaitingDetail != "Bash : rm x" || s.WaitingReason != ReasonPermission || c.Applied {
		t.Fatalf("%+v %+v", s, c)
	}
	if !s.WaitingSince.Equal(t0.Add(time.Second)) {
		t.Fatalf("début d'attente : %v", s.WaitingSince)
	}
}

func TestReplayTasksWithFailure(t *testing.T) {
	states, _, s := replay(t, "taches")
	if states[25] != Working {
		t.Errorf("un seul échec ne met pas en erreur : %s", states[25])
	}
	if s.State != Closed {
		t.Errorf("état final %s", s.State)
	}
}

func TestFailureStreak(t *testing.T) {
	s := Snapshot{State: Working, StateAt: t0}
	for i := 1; i <= FailureLimit; i++ {
		s, _ = Apply(s, Input{Type: "PostToolUseFailure", TS: t0.Add(time.Duration(i) * time.Second), Summary: "Exit code 1"})
	}
	if s.State != Error || s.ErrorDetail != "Exit code 1" {
		t.Fatalf("%+v", s)
	}
	s, _ = Apply(s, Input{Type: "PostToolUse", TS: t0.Add(time.Minute)})
	if s.State != Working || s.FailureStreak != 0 || s.ErrorDetail != "" {
		t.Fatalf("%+v", s)
	}
	// Une interruption par l'utilisateur ne compte pas comme un échec.
	s, _ = Apply(s, Input{Type: "PostToolUseFailure", TS: t0.Add(2 * time.Minute), IsInterrupt: true})
	if s.FailureStreak != 0 {
		t.Fatal("interruption comptée")
	}
}

func TestLateEventIgnored(t *testing.T) {
	s := Snapshot{State: Idle, StateAt: t0}
	s2, c := Apply(s, Input{Type: "PreToolUse", TS: t0.Add(-time.Second)})
	if c.Applied || s2.State != Idle {
		t.Fatalf("événement en retard appliqué : %+v", s2)
	}
	// Même horodatage : appliqué (ordre d'arrivée).
	if _, c := Apply(s, Input{Type: "PreToolUse", TS: t0}); !c.Applied {
		t.Fatal("même horodatage ignoré")
	}
}

func TestClosedIsSticky(t *testing.T) {
	s := Snapshot{State: Closed, StateAt: t0}
	for _, typ := range []string{"Stop", "PreToolUse", "SubagentStop", "Notification"} {
		if s2, _ := Apply(s, Input{Type: typ, TS: t0.Add(time.Second), NotificationType: "idle_prompt"}); s2.State != Closed {
			t.Errorf("%s rouvre la session", typ)
		}
	}
	if s2, _ := Apply(s, Input{Type: "SessionStart", TS: t0.Add(time.Second), Source: "resume"}); s2.State != Idle {
		t.Error("SessionStart ne rouvre pas")
	}
}

func TestIdlePromptAndCompact(t *testing.T) {
	s := Snapshot{State: Idle, StateAt: t0}
	s, c := Apply(s, Input{Type: "Notification", TS: t0.Add(time.Minute), NotificationType: "idle_prompt", Summary: "Claude is waiting for your input"})
	if s.State != Waiting || s.WaitingReason != ReasonIdle || !c.EnteredWait {
		t.Fatalf("%+v", s)
	}
	if _, c := Apply(s, Input{Type: "Notification", TS: t0.Add(2 * time.Minute), NotificationType: "auth_success"}); c.Applied {
		t.Fatal("notification sans rapport appliquée")
	}
	w := Snapshot{State: Working, StateAt: t0}
	if s2, _ := Apply(w, Input{Type: "SessionStart", TS: t0.Add(time.Second), Source: "compact"}); s2.State != Working {
		t.Fatal("la compaction automatique interrompt le travail")
	}
}

func TestEffective(t *testing.T) {
	if Effective(Working, t0, t0.Add(31*time.Minute)) != Silent {
		t.Error("silencieuse attendue")
	}
	if Effective(Closed, t0, t0.Add(time.Hour)) != Closed || Effective(Idle, t0, t0.Add(time.Minute)) != Idle {
		t.Error("état effectif faux")
	}
}

func TestRateLimitPauseAndResume(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "hooks", "stop_failure_rate_limit.json"))
	if err != nil {
		t.Fatal(err)
	}
	ev, _, err := hookdata.Prepare(b)
	if err != nil {
		t.Fatal(err)
	}
	stop := time.Date(2026, 12, 11, 22, 16, 41, 0, time.UTC)
	s := Snapshot{State: Working, StateAt: stop.Add(-time.Minute)}
	s, ch := Apply(s, FromEvent(ev, stop))
	until := time.Date(2026, 12, 12, 1, 40, 0, 0, time.UTC)
	if s.State != Limited || !s.LimitedUntil.Equal(until) || !ch.EnteredLimit || s.ErrorDetail != "" {
		t.Fatalf("pause : %+v %+v", s, ch)
	}
	resume := func(phase string, at time.Time, extra map[string]any) Change {
		m := map[string]any{"hook_event_name": EventResume, "session_id": "x", "phase": phase}
		for k, v := range extra {
			m[k] = v
		}
		var c Change
		s, c = Apply(s, FromEvent(m, at))
		return c
	}
	planned := until.Add(time.Minute)
	if c := resume("planned", stop.Add(time.Second), map[string]any{"resets_at": "2026-12-12T01:40:00Z",
		"resume_at": planned.Format(time.RFC3339)}); !c.Planned || !s.ResumeAt.Equal(planned) || s.State != Limited {
		t.Fatalf("prévue : %+v %+v", s, c)
	}
	// Pas silencieuse pendant l'attente, même sans événement depuis des heures.
	if got := Effective(s.State, stop, stop.Add(3*time.Hour), s.LimitedUntil, s.ResumeAt); got != Limited {
		t.Fatalf("pendant la pause : %s", got)
	}
	if got := Effective(s.State, stop, planned.Add(2*time.Hour), s.LimitedUntil, s.ResumeAt); got != Silent {
		t.Fatalf("longtemps après la reprise prévue : %s", got)
	}
	if c := resume("fired", planned, nil); !c.Resumed || s.State != Working || s.Resumes != 1 ||
		!s.LimitedUntil.IsZero() || !s.ResumeAt.IsZero() {
		t.Fatalf("reprise : %+v %+v", s, c)
	}
	// Une reprise arrivée après coup (session déjà repartie) ne change rien.
	if c := resume("fired", planned.Add(time.Minute), nil); c.Applied || s.Resumes != 1 {
		t.Fatalf("reprise en double : %+v", s)
	}
	// Autre erreur d'API : état d'erreur, comme avant.
	ev["error"] = "server_error"
	s, _ = Apply(s, FromEvent(ev, planned.Add(2*time.Minute)))
	if s.State != Error || !s.LimitedUntil.IsZero() {
		t.Fatalf("server_error : %+v", s)
	}
	// Limite sans heure lisible, puis reprise annulée.
	ev["error"] = "rate_limit"
	ev["last_assistant_message"] = "API Error: Rate limit reached"
	s, _ = Apply(s, FromEvent(ev, planned.Add(3*time.Minute)))
	if s.State != Limited || !s.LimitedUntil.IsZero() {
		t.Fatalf("sans heure : %+v", s)
	}
	resume("planned", planned.Add(4*time.Minute), map[string]any{"resets_at": "2026-12-12T02:15:00Z",
		"resume_at": "2026-12-12T02:16:00Z"})
	if s.LimitedUntil.IsZero() || s.ResumeAt.IsZero() {
		t.Fatalf("heure du client reprise : %+v", s)
	}
	resume("skipped", planned.Add(5*time.Minute), map[string]any{"reason": "cancelled"})
	if s.State != Limited || !s.ResumeAt.IsZero() {
		t.Fatalf("annulée : %+v", s)
	}
}

func TestCodexDemarrageDiffere(t *testing.T) {
	for _, typ := range []string{"UserPromptSubmit", "PermissionRequest"} {
		snap, _ := Apply(Snapshot{}, Input{Type: typ, TS: t0})
		ev := FromEvent(map[string]any{"session_id": "codex-abc", "hook_event_name": "SessionStart"}, t0.Add(time.Second))
		if next, ch := Apply(snap, ev); ch.Applied || next != snap {
			t.Errorf("%s écrasé par SessionStart", typ)
		}
	}
}

// Codex livre le PreToolUse de la commande demandée avec la demande, et
// exécute d'autres commandes pendant qu'elle attend dans projview (D41).
func TestCodexAttenteAutorisation(t *testing.T) {
	mkdir := map[string]any{"command": "mkdir -p /tmp/x"}
	ev := func(codex bool, typ string, input map[string]any, held bool) Input {
		sid := "s1"
		if codex {
			sid = "codex-s1"
		}
		in := FromEvent(map[string]any{"session_id": sid, "hook_event_name": typ, "tool_name": "Bash", "tool_input": input}, t0)
		in.PermissionHeld = held
		return in
	}
	for _, codex := range []bool{true, false} {
		waiting, _ := Apply(Snapshot{State: Working}, ev(codex, "PermissionRequest", mkdir, false))
		if waiting.State != Waiting {
			t.Fatalf("demande : %+v", waiting)
		}
		next, ch := Apply(waiting, ev(codex, "PreToolUse", mkdir, false))
		if codex && (ch.Applied || next.State != Waiting) {
			t.Errorf("Codex : PreToolUse de la commande demandée sort de l'attente : %+v", next)
		}
		if !codex && next.State != Working {
			t.Errorf("Claude : PreToolUse ignoré : %+v", next)
		}
	}
	waiting, _ := Apply(Snapshot{State: Working}, ev(true, "PermissionRequest", mkdir, false))
	other := map[string]any{"command": "test -d /tmp/x"}
	for _, typ := range []string{"PreToolUse", "PostToolUse", "PostToolUseFailure"} {
		if next, _ := Apply(waiting, ev(true, typ, other, true)); next.State != Waiting {
			t.Errorf("autre commande pendant l'attente (%s) : %+v", typ, next)
		}
		if next, _ := Apply(waiting, ev(true, typ, other, false)); next.State != Working {
			t.Errorf("autre commande sans demande dans projview (%s) : %+v", typ, next)
		}
	}
	if next, _ := Apply(waiting, ev(true, "PostToolUse", mkdir, false)); next.State != Working {
		t.Errorf("fin de la commande demandée : %+v", next)
	}
	if next, _ := Apply(waiting, ev(false, "PostToolUse", other, true)); next.State != Working {
		t.Errorf("Claude : %+v", next)
	}
}

// Notifications push (phase 10) : fin de tour et passage en erreur.
func TestEndedTurnAndEnteredError(t *testing.T) {
	s := Snapshot{State: Working, StateAt: t0}
	s, c := Apply(s, Input{Type: "Stop", TS: t0.Add(time.Second)})
	if !c.EndedTurn || c.EnteredError || s.State != Idle {
		t.Fatalf("Stop : %+v %+v", c, s)
	}
	// Stop en retard : rien.
	if _, c := Apply(s, Input{Type: "Stop", TS: t0}); c.EndedTurn {
		t.Fatal("Stop en retard compté")
	}
	s, c = Apply(s, Input{Type: "StopFailure", TS: t0.Add(2 * time.Second), Error: "server_error", Summary: "API"})
	if !c.EnteredError || c.EndedTurn || s.State != Error {
		t.Fatalf("StopFailure : %+v %+v", c, s)
	}
	// Déjà en erreur : pas de nouvel épisode.
	if _, c := Apply(s, Input{Type: "StopFailure", TS: t0.Add(3 * time.Second), Error: "server_error"}); c.EnteredError {
		t.Fatal("erreur comptée deux fois")
	}
	// Limite d'usage : pas une erreur.
	w := Snapshot{State: Working, StateAt: t0}
	if _, c := Apply(w, Input{Type: "StopFailure", TS: t0.Add(time.Second), Error: "rate_limit",
		Message: "resets 1:40am (UTC)"}); c.EnteredError || !c.EnteredLimit {
		t.Fatalf("limite : %+v", c)
	}
}
