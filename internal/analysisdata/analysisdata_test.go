package analysisdata

import (
	"encoding/json"
	"strings"
	"testing"
)

func valid() Analysis {
	return Analysis{
		Event: EventAnalysis, Key: "github.com/x/y", Root: "/home/dev/y",
		CreatedAt: "2026-12-13T10:00:00Z", Trigger: Manual, Model: "claude-opus-5-5",
		CostUSD: 0.2, DurationMS: 19000, NumTurns: 4,
		Result: Result{
			Phase: "Phase 2", Summary: "Le projet avance.\nDeux lignes.", ProgressPct: 42.345,
			Milestones: []Milestone{{Title: "Socle", Status: Done, Evidence: "CI verte"}, {Title: " ", Status: Todo}},
			Risks:      []string{"jeton ghp_" + strings.Repeat("a", 36) + " dans le README", ""},
			NextSteps:  []string{"tester"},
		},
	}
}

func TestClean(t *testing.T) {
	a := valid()
	if err := a.Clean(); err != nil {
		t.Fatal(err)
	}
	r := a.Result
	if r.Summary != "Le projet avance. Deux lignes." || r.ProgressPct != 42.3 {
		t.Fatalf("résumé %q, avancement %v", r.Summary, r.ProgressPct)
	}
	if len(r.Milestones) != 1 || len(r.Risks) != 1 || strings.Contains(r.Risks[0], "ghp_aaaa") {
		t.Fatalf("jalons %v, risques %v", r.Milestones, r.Risks)
	}
}

func TestCleanRefuse(t *testing.T) {
	cases := map[string]func(*Analysis){
		"phase vide":   func(a *Analysis) { a.Result.Phase = " " },
		"avancement":   func(a *Analysis) { a.Result.ProgressPct = 120 },
		"état inconnu": func(a *Analysis) { a.Result.Milestones[0].Status = "fini" },
		"déclencheur":  func(a *Analysis) { a.Trigger = "cron" },
		"date":         func(a *Analysis) { a.CreatedAt = "hier" },
		"clé":          func(a *Analysis) { a.Key = "" },
		"coût":         func(a *Analysis) { a.CostUSD = -1 },
		"événement":    func(a *Analysis) { a.Event = "projview:snapshot" },
	}
	for name, f := range cases {
		a := valid()
		f(&a)
		if err := a.Clean(); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
}

func TestBornes(t *testing.T) {
	a := valid()
	for i := 0; i < 50; i++ {
		a.Result.Milestones = append(a.Result.Milestones, Milestone{Title: strings.Repeat("é", 400), Status: InProgress})
		a.Result.NextSteps = append(a.Result.NextSteps, "étape")
	}
	if err := a.Clean(); err != nil {
		t.Fatal(err)
	}
	if len(a.Result.Milestones) != MaxMilestones || len(a.Result.NextSteps) != MaxItems || len([]rune(a.Result.Milestones[1].Title)) > MaxTitle {
		t.Fatalf("%d jalons, %d étapes", len(a.Result.Milestones), len(a.Result.NextSteps))
	}
}

func TestSchemaJSON(t *testing.T) {
	var v map[string]any
	if err := json.Unmarshal([]byte(Schema), &v); err != nil {
		t.Fatal(err)
	}
}
