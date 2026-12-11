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
