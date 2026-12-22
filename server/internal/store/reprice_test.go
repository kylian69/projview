package store

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/usage"
)

func TestReprice(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	ingestMap(t, s, "codex-r", t0, ev("UserPromptSubmit", "prompt", "x"))
	addUsage(t, s, "codex-r", t0, "gpt-6.3-astra", nil, 0)
	addUsage(t, s, "codex-r", t0.Add(time.Second), "codex-auto-review", nil, 0)
	addUsage(t, s, "codex-r", t0.Add(2*time.Second), "claude-opus-5-5", 1.0, 0)

	cost := usage.New(usage.Defaults()).Cost
	for i, want := range []int{1, 0} {
		if n, err := s.Reprice(ctx, cost); err != nil || n != want {
			t.Fatalf("passage %d : %d (%v)", i+1, n, err)
		}
		sess, err := s.GetSession(ctx, "codex-r")
		// 10 entrée, 20 sortie, 70 lus et 20 écrits dans le cache ; le coût connu ne bouge pas.
		total := 1 + (10*8+20*40+70*0.40+20*10)/1e6
		if err != nil || math.Abs(sess.CostUSD-total) > 1e-9 || sess.CostUnknown != 1 {
			t.Errorf("session : %v, %d sans tarif (%v)", sess.CostUSD, sess.CostUnknown, err)
		}
	}
}
