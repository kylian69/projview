// Package analyse lance l'interprétation d'un projet par « claude -p » (D33) :
// construction du prompt à partir de l'instantané local, appel de Claude Code
// en mode non interactif avec une sortie structurée, lecture du résultat.
package analyse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/analysisdata"
	"github.com/kylian69/projview/internal/projectdata"
	"github.com/kylian69/projview/internal/redact"
)

// Valeurs par défaut.
const (
	DefaultBudget   = 2.0
	DefaultMaxTurns = 20
	DefaultTimeout  = 10 * time.Minute
	maxCommits      = 30
	maxSessions     = 20
	maxSections     = 80
	maxFiles        = 25
)

// Session est une session passée, résumée pour le prompt.
type Session struct {
	Start string
	Title string
}

// Previous rappelle la dernière analyse locale, pour garder des intitulés de
// jalons stables d'une analyse à l'autre.
type Previous struct {
	At         string   `json:"at"`
	Phase      string   `json:"phase"`
	Milestones []string `json:"milestones"`
}

// Prompt construit la demande envoyée à Claude. Tout ce qui vient du dépôt
// passe par le masquage des secrets.
func Prompt(s *projectdata.Snapshot, sessions []Session, prev *Previous) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("Tu analyses l'état d'avancement d'un projet logiciel, dans le dossier courant (%s).\n", s.Root)
	w("Tu as les outils Read, Glob et Grep, en lecture seule : lis d'abord les fichiers listés plus bas (README, CLAUDE.md, plans), puis ce qui t'est utile. Ne modifie rien.\n\n")
	w("Réponds en français, uniquement par la sortie structurée :\n")
	w("- phase : où en est le projet, en quelques mots (par exemple « Phase 3 — Projets, terminée »).\n")
	w("- summary : 3 à 5 phrases : ce qu'est le projet, ce qui est fait, ce qui reste.\n")
	w("- progress_pct : avancement global estimé vers l'objectif du projet, de 0 à 100. Ce n'est pas le pourcentage de cases cochées : tiens compte du poids réel des étapes.\n")
	w("- milestones : 5 à 15 jalons, dans l'ordre du projet, chacun avec son état (done, in_progress, todo) et une preuve courte (fichier, commit, case cochée).\n")
	w("- risks : les risques ou blocages concrets (5 au plus).\n")
	w("- next_steps : les prochaines étapes concrètes, dans l'ordre (5 au plus).\n")
	w("Ne devine pas : appuie-toi sur le dépôt. Si le dépôt ne décrit pas de plan, déduis les jalons de l'historique des commits.\n\n")

	w("## Projet\n\n- nom : %s\n- clé : %s\n", s.Name, s.Key)
	if s.Branch != "" {
		w("- branche : %s\n", s.Branch)
	}
	if len(s.Stack) > 0 {
		w("- stack : %s\n", strings.Join(s.Stack, ", "))
	}
	if s.Description != "" {
		w("- description (README) : %s\n", s.Description)
	}
	w("- dépôt : %d commits, %d fichiers\n", s.CommitCount, s.FileCount)
	if s.Total > 0 {
		w("- cases à cocher : %d cochées sur %d\n", s.Checked, s.Total)
	}

	if files := KeyFiles(s); len(files) > 0 {
		w("\n## Fichiers à lire\n\n")
		for _, f := range files {
			w("- %s\n", f)
		}
	}

	if len(s.Sections) > 0 {
		w("\n## Cases à cocher par section (cochées / total)\n\n")
		for i, sec := range s.Sections {
			if i == maxSections {
				w("- … (%d sections de plus)\n", len(s.Sections)-i)
				break
			}
			w("- %s › %s : %d/%d\n", sec.File, orDash(sec.Title), sec.Done, sec.Total)
		}
	}

	if len(s.Commits) > 0 {
		w("\n## Derniers commits\n\n")
		for i, c := range s.Commits {
			if i == maxCommits {
				break
			}
			w("- %s %s\n", day(c.TS), c.Subject)
		}
	}

	if len(s.Todos) > 0 {
		w("\n## TODO dans le code (%d)\n\n", s.TodoCount)
		for _, t := range s.Todos {
			w("- %s:%d %s\n", t.Path, t.Line, t.Text)
		}
	}

	if len(sessions) > 0 {
		w("\n## Dernières sessions Claude Code sur ce projet\n\n")
		for i, h := range sessions {
			if i == maxSessions {
				break
			}
			w("- %s %s\n", day(h.Start), orDash(h.Title))
		}
	}

	if prev != nil && len(prev.Milestones) > 0 {
		w("\n## Analyse précédente (%s)\n\nPhase : %s\nJalons : reprends ces intitulés quand ils restent valables, pour que les analyses se comparent.\n", day(prev.At), prev.Phase)
		for _, m := range prev.Milestones {
			w("- %s\n", m)
		}
	}
	return redact.String(b.String())
}

// KeyFiles liste les fichiers que Claude doit lire : README, CLAUDE.md et
// fichiers Markdown qui portent des cases à cocher, sans doublon.
func KeyFiles(s *projectdata.Snapshot) []string {
	seen := map[string]bool{}
	var out []string
	// Clé en minuscules : sous macOS et Windows, README.md et readme.md sont
	// le même fichier.
	add := func(f string) {
		if k := strings.ToLower(f); f != "" && !seen[k] && len(out) < maxFiles {
			seen[k] = true
			out = append(out, f)
		}
	}
	for _, f := range []string{"README.md", "README", "readme.md", "CLAUDE.md", "PLAN.md", "ROADMAP.md", "TODO.md", "docs/PLAN.md", "docs/ROADMAP.md", "CHANGELOG.md"} {
		if _, err := os.Stat(filepath.Join(s.Root, filepath.FromSlash(f))); err == nil {
			add(f)
		}
	}
	for _, sec := range s.Sections {
		add(sec.File)
	}
	return out
}

func day(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// Options règle l'appel de claude -p.
type Options struct {
	Claude   string        // chemin de claude ; « claude » par défaut
	Dir      string        // racine du projet
	Model    string        // vide : modèle par défaut de Claude Code
	Budget   float64       // plafond estimé en dollars
	MaxTurns int           // tours au plus
	Timeout  time.Duration // durée au plus
}

// Outcome est le résultat d'une analyse.
type Outcome struct {
	Result     analysisdata.Result
	Model      string
	CostUSD    float64
	DurationMS int64
	NumTurns   int
}

// Args renvoie les arguments de claude, dans l'ordre (le prompt passe sur
// l'entrée standard).
func (o *Options) Args() []string {
	o.defaults()
	args := []string{
		"-p",
		"--safe-mode", // ni CLAUDE.md, ni skills, ni MCP, ni hooks (D33)
		"--output-format", "json",
		"--json-schema", analysisdata.Schema,
		"--tools", "Read,Glob,Grep",
		"--max-turns", strconv.Itoa(o.MaxTurns),
		"--max-budget-usd", strconv.FormatFloat(o.Budget, 'f', 2, 64),
		"--no-session-persistence",
	}
	if o.Model != "" {
		args = append(args, "--model", o.Model)
	}
	return args
}

func (o *Options) defaults() {
	if o.Claude == "" {
		o.Claude = "claude"
	}
	if o.Budget <= 0 {
		o.Budget = DefaultBudget
	}
	if o.MaxTurns <= 0 {
		o.MaxTurns = DefaultMaxTurns
	}
	if o.Timeout <= 0 {
		o.Timeout = DefaultTimeout
	}
}

// ErrNoClaude signale que la commande claude est introuvable.
var ErrNoClaude = errors.New("commande claude introuvable")

// Run lance claude -p dans la racine du projet et lit sa sortie. La session
// lancée porte PROJVIEW_DISABLE=1 : elle ne remonte jamais dans projview.
func Run(ctx context.Context, prompt string, o Options) (Outcome, error) {
	args := o.Args()
	path, err := exec.LookPath(o.Claude)
	if err != nil {
		return Outcome{}, ErrNoClaude
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // claude trouvé dans le PATH, arguments fixés ici
	cmd.Dir = o.Dir
	cmd.WaitDelay = time.Second // ne pas attendre un processus enfant resté ouvert après l'arrêt
	cmd.Env = append(os.Environ(), "PROJVIEW_DISABLE=1")
	cmd.Stdin = strings.NewReader(prompt)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return Outcome{}, fmt.Errorf("délai de %s dépassé", o.Timeout)
	}
	out, perr := Parse(stdout.Bytes())
	if perr != nil {
		if err != nil {
			msg := strings.TrimSpace(redact.String(stderr.String()))
			if len(msg) > 300 {
				msg = msg[:300] + "…"
			}
			return Outcome{}, fmt.Errorf("claude : %w %s", err, msg)
		}
		return Outcome{}, perr
	}
	return out, nil
}

// Parse lit la sortie JSON de claude -p --output-format json.
func Parse(data []byte) (Outcome, error) {
	var r struct {
		Subtype    string                `json:"subtype"`
		IsError    bool                  `json:"is_error"`
		NumTurns   int                   `json:"num_turns"`
		DurationMS int64                 `json:"duration_ms"`
		Cost       float64               `json:"total_cost_usd"`
		Structured json.RawMessage       `json:"structured_output"`
		Errors     []string              `json:"errors"`
		ModelUsage map[string]modelUsage `json:"modelUsage"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(data), &r); err != nil {
		return Outcome{}, errors.New("sortie de claude illisible")
	}
	out := Outcome{CostUSD: r.Cost, DurationMS: r.DurationMS, NumTurns: r.NumTurns, Model: mainModel(r.ModelUsage)}
	if r.IsError || r.Subtype != "success" || len(r.Structured) == 0 || string(r.Structured) == "null" {
		why := r.Subtype
		if len(r.Errors) > 0 {
			why += " : " + strings.Join(r.Errors, " ; ")
		}
		if why == "" || why == "success" {
			why = "pas de sortie structurée"
		}
		return out, fmt.Errorf("analyse sans résultat (%s), coût estimé %.2f $", redact.String(why), r.Cost)
	}
	if err := json.Unmarshal(r.Structured, &out.Result); err != nil {
		return out, errors.New("sortie structurée illisible")
	}
	if err := out.Result.Clean(); err != nil {
		return out, fmt.Errorf("sortie structurée invalide : %w", err)
	}
	return out, nil
}

type modelUsage struct {
	OutputTokens int `json:"outputTokens"`
}

// mainModel rend le modèle qui a produit le plus de tokens de sortie.
func mainModel(m map[string]modelUsage) string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	best, n := "", -1
	for _, k := range names {
		if v := m[k].OutputTokens; v > n {
			best, n = k, v
		}
	}
	return best
}
