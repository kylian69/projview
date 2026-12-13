package main

import (
	"testing"
	"time"

	"github.com/kylian69/projview/client/internal/analyse"
)

func TestAutoDue(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	st := analyseState{Previous: analyse.Previous{At: "2026-12-12T08:00:00Z"}, Head: "aaa"}
	cases := []struct {
		name string
		st   analyseState
		has  bool
		head string
		want bool
	}{
		{"jamais analysé", analyseState{}, false, "aaa", true},
		{"nouveau commit après 24 h", st, true, "bbb", true},
		{"aucun nouveau commit", st, true, "aaa", false},
		{"moins de 24 h", analyseState{Previous: analyse.Previous{At: "2026-12-13T01:00:00Z"}, Head: "aaa"}, true, "bbb", false},
		{"hors Git", st, true, "", false},
	}
	for _, c := range cases {
		if got, why := autoDue(c.st, c.has, c.head, now); got != c.want {
			t.Errorf("%s : %v (%s)", c.name, got, why)
		}
	}
}

func TestLockAnalyse(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	unlock, ok := lockAnalyse("/home/dev/p")
	if !ok {
		t.Fatal("premier verrou refusé")
	}
	if _, ok := lockAnalyse("/home/dev/p"); ok {
		t.Fatal("second verrou accepté")
	}
	unlock()
	if u, ok := lockAnalyse("/home/dev/p"); !ok {
		t.Fatal("verrou non rendu")
	} else {
		u()
	}
}
