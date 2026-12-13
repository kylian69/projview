// Package analysisdata décrit l'analyse d'un projet produite par
// « projview analyse » (claude -p, D33) : le schéma demandé à Claude, la
// forme envoyée au serveur et leur validation, partagés par le client et le
// serveur.
package analysisdata

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/kylian69/projview/internal/projectdata"
)

// EventAnalysis est le type de l'événement envoyé par POST /api/analyses.
const EventAnalysis = "projview:analysis"

// Bornes des textes et des listes.
const (
	MaxPhase      = 120
	MaxSummary    = 1500
	MaxMilestones = 30
	MaxTitle      = 160
	MaxEvidence   = 300
	MaxItems      = 10
	MaxItem       = 300
	MaxModel      = 80
)

// États d'un jalon.
const (
	Done       = "done"
	InProgress = "in_progress"
	Todo       = "todo"
)

// Déclencheurs d'une analyse.
const (
	Manual = "manual"
	Auto   = "auto"
)

// Milestone est un jalon du projet.
type Milestone struct {
	Title    string `json:"title"`
	Status   string `json:"status"`
	Evidence string `json:"evidence"`
}

// Result est la sortie structurée demandée à Claude.
type Result struct {
	Phase       string      `json:"phase"`
	Summary     string      `json:"summary"`
	ProgressPct float64     `json:"progress_pct"`
	Milestones  []Milestone `json:"milestones"`
	Risks       []string    `json:"risks"`
	NextSteps   []string    `json:"next_steps"`
}

// Analysis est l'événement envoyé au serveur, dans l'enveloppe habituelle.
type Analysis struct {
	Event      string  `json:"hook_event_name"`
	Key        string  `json:"key"`
	Root       string  `json:"root"`
	CreatedAt  string  `json:"created_at"`
	Trigger    string  `json:"trigger"`
	Model      string  `json:"model,omitempty"`
	CostUSD    float64 `json:"cost_usd"`
	DurationMS int64   `json:"duration_ms"`
	NumTurns   int     `json:"num_turns"`
	Result     Result  `json:"result"`
}

// Schema est le JSON Schema passé à claude -p (--json-schema). Les bornes sont
// un peu en dessous de celles de Clean, qui tronque de toute façon.
const Schema = `{"type":"object","additionalProperties":false,
"required":["phase","summary","progress_pct","milestones","risks","next_steps"],
"properties":{
"phase":{"type":"string","maxLength":100},
"summary":{"type":"string","maxLength":1200},
"progress_pct":{"type":"number","minimum":0,"maximum":100},
"milestones":{"type":"array","maxItems":30,"items":{"type":"object","additionalProperties":false,
"required":["title","status","evidence"],"properties":{
"title":{"type":"string","maxLength":150},
"status":{"type":"string","enum":["done","in_progress","todo"]},
"evidence":{"type":"string","maxLength":280}}}},
"risks":{"type":"array","maxItems":10,"items":{"type":"string","maxLength":280}},
"next_steps":{"type":"array","maxItems":10,"items":{"type":"string","maxLength":280}}}}`

// Clean borne et masque le résultat (textes ramenés à une ligne, secrets
// masqués, listes tronquées). Il renvoie une erreur si le résultat est
// inutilisable : phase ou résumé vide, avancement hors de 0..100, état de
// jalon inconnu.
func (r *Result) Clean() error {
	r.Phase = projectdata.Text(r.Phase, MaxPhase)
	r.Summary = projectdata.Text(r.Summary, MaxSummary)
	if r.Phase == "" || r.Summary == "" {
		return errors.New("phase ou résumé vide")
	}
	if math.IsNaN(r.ProgressPct) || r.ProgressPct < 0 || r.ProgressPct > 100 {
		return fmt.Errorf("avancement hors bornes : %v", r.ProgressPct)
	}
	r.ProgressPct = math.Round(r.ProgressPct*10) / 10
	ms := make([]Milestone, 0, min(len(r.Milestones), MaxMilestones))
	for _, m := range r.Milestones {
		if len(ms) == MaxMilestones {
			break
		}
		switch m.Status {
		case Done, InProgress, Todo:
		default:
			return fmt.Errorf("état de jalon inconnu : %q", m.Status)
		}
		m.Title = projectdata.Text(m.Title, MaxTitle)
		m.Evidence = projectdata.Text(m.Evidence, MaxEvidence)
		if m.Title != "" {
			ms = append(ms, m)
		}
	}
	r.Milestones = ms
	r.Risks = cleanList(r.Risks)
	r.NextSteps = cleanList(r.NextSteps)
	return nil
}

func cleanList(in []string) []string {
	out := make([]string, 0, min(len(in), MaxItems))
	for _, s := range in {
		if len(out) == MaxItems {
			break
		}
		if s = projectdata.Text(s, MaxItem); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Clean vérifie et borne l'analyse entière.
func (a *Analysis) Clean() error {
	if a.Event != EventAnalysis {
		return errors.New("type d'événement inattendu")
	}
	if a.Key == "" || len(a.Key) > projectdata.MaxPath || len(a.Root) > projectdata.MaxPath {
		return errors.New("clé ou racine du projet invalide")
	}
	if _, err := time.Parse(time.RFC3339, a.CreatedAt); err != nil {
		return errors.New("date invalide")
	}
	if a.Trigger != Manual && a.Trigger != Auto {
		return errors.New("déclencheur inconnu")
	}
	if math.IsNaN(a.CostUSD) || a.CostUSD < 0 || a.CostUSD > 1000 || a.DurationMS < 0 || a.NumTurns < 0 || a.NumTurns > 1000 {
		return errors.New("valeur hors bornes")
	}
	a.Model = projectdata.Text(a.Model, MaxModel)
	return a.Result.Clean()
}
