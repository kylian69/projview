package store

import (
	"context"
	"testing"
	"time"
)

func TestAgentFilter(t *testing.T) {
	s, _ := openTest(t)
	ctx := context.Background()
	t0 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	ingestMap(t, s, "c1", t0, ev("UserPromptSubmit", "prompt", "bonjour claude"))
	ingestMap(t, s, "codex-x1", t0.Add(time.Minute), ev("UserPromptSubmit", "prompt", "bonjour codex"))
	addUsage(t, s, "c1", t0, "claude-opus-5-5", 1.0, 0)
	addUsage(t, s, "codex-x1", t0, "gpt-6.3-astra", 2.0, 0)

	for id, want := range map[string]string{"c1": AgentClaude, "codex-x1": AgentCodex} {
		sess, err := s.GetSession(ctx, id)
		if err != nil || sess.Agent != want {
			t.Errorf("%s : agent %q (%v)", id, sess.Agent, err)
		}
	}
	for agent, cost := range map[string]float64{"": 3, AgentClaude: 1, AgentCodex: 2} {
		st, err := s.Stats(ctx, StatsFilter{From: "2026-12-20", To: "2026-12-20", Agent: agent}, t0)
		if err != nil || st.Totals.CostUSD != cost {
			t.Errorf("statistiques %q : %v (%v)", agent, st.Totals.CostUSD, err)
		}
		if agent == "" && (len(st.Agents) != 2 || st.Agents[1].CostUSD != 2 || st.Agents[1].Sessions != 1) {
			t.Errorf("répartition : %+v", st.Agents)
		}
	}
	for _, q := range []string{"", "bonjour"} {
		p, err := s.History(ctx, HistoryFilter{Query: q, Agent: AgentCodex})
		if err != nil || len(p.Sessions) != 1 || p.Sessions[0].ID != "codex-x1" || p.Sessions[0].Agent != AgentCodex {
			t.Errorf("historique %q : %+v (%v)", q, p.Sessions, err)
		}
	}
}
