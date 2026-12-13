package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kylian69/projview/client/internal/analyse"
	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/history"
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/project"
	"github.com/kylian69/projview/internal/analysisdata"
)

// analyseState est l'état local de la dernière analyse d'une racine : il sert
// à garder des jalons stables d'une analyse à l'autre et à espacer les
// analyses automatiques (D33).
type analyseState struct {
	analyse.Previous
	Head string `json:"head,omitempty"`
}

func analyseStatePath(root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(cacheDir(), "analyse", hex.EncodeToString(sum[:8])+".json")
}

func loadAnalyseState(root string) (analyseState, bool) {
	var st analyseState
	data, err := os.ReadFile(analyseStatePath(root))
	if err != nil || json.Unmarshal(data, &st) != nil {
		return st, false
	}
	return st, true
}

func saveAnalyseState(root string, st analyseState) {
	p := analyseStatePath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	if data, err := json.Marshal(st); err == nil {
		_ = os.WriteFile(p, data, 0o600)
	}
}

// spawnAnalyse lance « projview analyse --auto DOSSIER » détaché, sans
// l'attendre (hook SessionEnd, D33). Sa sortie va dans analyse.log.
func spawnAnalyse(cwd string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cacheDir(), 0o700); err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(cacheDir(), "analyse.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = logf.Close() }()
	cmd := exec.CommandContext(context.Background(), exe, "analyse", "--auto", cwd) //nolint:gosec // le binaire projview lui-même
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.Dir = cwd
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// autoDue dit si l'analyse automatique d'une racine est à faire : pas
// d'analyse depuis 24 h et un nouveau commit depuis la dernière.
func autoDue(st analyseState, has bool, head string, now time.Time) (bool, string) {
	if !has {
		return true, ""
	}
	if at, err := time.Parse(time.RFC3339, st.At); err == nil && now.Sub(at) < 24*time.Hour {
		return false, "analyse de moins de 24 h"
	}
	if head == "" || head == st.Head {
		return false, "aucun nouveau commit"
	}
	return true, ""
}

// lockAnalyse empêche deux analyses simultanées d'une même racine ; un verrou
// de plus de 30 min est considéré comme abandonné.
func lockAnalyse(root string) (func(), bool) {
	p := analyseStatePath(root) + ".lock"
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > 30*time.Minute {
		_ = os.Remove(p)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, false
	}
	_ = f.Close()
	return func() { _ = os.Remove(p) }, true
}

// runAnalyse implémente « projview analyse [--dry-run] [--model M]
// [--budget USD] [DOSSIER] » : interprétation du projet par claude -p,
// envoyée au serveur (D33).
func runAnalyse(args []string) int {
	fs := flag.NewFlagSet("analyse", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "afficher le prompt et la commande, sans appeler Claude ni rien envoyer")
	model := fs.String("model", "", "modèle (par défaut : PROJVIEW_ANALYSE_MODEL, sinon celui de Claude Code)")
	budget := fs.Float64("budget", 0, "plafond estimé en dollars (par défaut : PROJVIEW_ANALYSE_BUDGET, sinon 2)")
	auto := fs.Bool("auto", false, "analyse automatique (lancée par le hook à SessionEnd)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		fmt.Fprintln(os.Stderr, "PROJVIEW_DISABLE=1 : pas d'analyse.")
		return 1
	}
	cfg := config.Load()
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	popt := project.Options{Machine: cfg.Machine, Commits: 30}
	if root := project.Root(ctx, abs, popt); root != "" {
		abs = root
	}
	if cfg.Excluded(abs) {
		fmt.Fprintf(os.Stderr, "%s est dans ~/.config/projview/exclude : pas d'analyse.\n", abs)
		return 1
	}
	s, err := project.Detect(ctx, abs, popt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	roots := []string{s.Root}
	if s.Git {
		roots = project.Worktrees(ctx, s.Root, popt)
	}
	found, _ := history.Find(history.Options{
		ProjectsDir: filepath.Join(claudeDir(), "projects"),
		Roots:       roots,
		Since:       time.Now().Add(-90 * 24 * time.Hour),
		Max:         20,
	})
	sessions := make([]analyse.Session, 0, len(found))
	for _, h := range found {
		sessions = append(sessions, analyse.Session{Start: h.Start, Title: h.Title})
	}
	prev, hasPrev := loadAnalyseState(s.Root)
	if *auto {
		head := ""
		if s.Head != nil {
			head = s.Head.Hash
		}
		if ok, why := autoDue(prev, hasPrev, head, time.Now()); !ok {
			logAuto(s.Root, "rien à faire : "+why)
			return 0
		}
		unlock, ok := lockAnalyse(s.Root)
		if !ok {
			logAuto(s.Root, "rien à faire : analyse déjà en cours")
			return 0
		}
		defer unlock()
	}
	var prevp *analyse.Previous
	if hasPrev {
		prevp = &prev.Previous
	}
	prompt := analyse.Prompt(s, sessions, prevp)

	opt := analyse.Options{Dir: s.Root, Model: cfg.AnalyseModel, Budget: cfg.AnalyseBudget}
	if *model != "" {
		opt.Model = *model
	}
	if *budget > 0 {
		opt.Budget = *budget
	}
	if *dryRun {
		fmt.Println(prompt)
		fmt.Println("\n--- commande (dans " + s.Root + ", avec PROJVIEW_DISABLE=1, prompt sur l'entrée standard) ---")
		for _, a := range opt.Args() {
			if strings.HasPrefix(a, "{") {
				a = "<schéma de la sortie>"
			}
			fmt.Print(a, " ")
		}
		fmt.Println("\n\n--dry-run : Claude n'a pas été appelé, rien n'a été envoyé.")
		return 0
	}

	o := options(cfg)
	if cfg.URL == "" || cfg.Token == "" {
		fmt.Fprintln(os.Stderr, "erreur : PROJVIEW_URL ou PROJVIEW_TOKEN absent (~/.config/projview/env)")
		return 1
	}
	pid, registered, err := lookupProject(ctx, o, s.Key)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	if pid == 0 || !registered {
		if *auto {
			logAuto(s.Root, "rien à faire : projet non enregistré")
			return 0
		}
		fmt.Fprintf(os.Stderr, "Le projet %s n'est pas enregistré : lance d'abord « projview » dans %s.\n", s.Name, s.Root)
		return 1
	}

	if !*auto {
		b := opt.Budget
		if b <= 0 {
			b = analyse.DefaultBudget
		}
		fmt.Fprintf(os.Stderr, "Analyse de %s par Claude (budget estimé %.2f $ au plus, quelques minutes)…\n", s.Name, b)
	}
	if *auto {
		logAuto(s.Root, "analyse lancée")
	}
	out, err := analyse.Run(context.Background(), prompt, opt)
	if errors.Is(err, analyse.ErrNoClaude) {
		fmt.Fprintln(os.Stderr, "erreur : commande claude introuvable dans le PATH.")
		return 1
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	trigger := analysisdata.Manual
	if *auto {
		trigger = analysisdata.Auto
	}
	a := analysisdata.Analysis{
		Event: analysisdata.EventAnalysis, Key: s.Key, Root: s.Root,
		CreatedAt: time.Now().UTC().Format(time.RFC3339), Trigger: trigger,
		Model: out.Model, CostUSD: out.CostUSD, DurationMS: out.DurationMS, NumTurns: out.NumTurns,
		Result: out.Result,
	}
	sctx, scancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer scancel()
	if err := sendAnalysis(sctx, o, a); err != nil {
		fmt.Fprintln(os.Stderr, "erreur à l'envoi :", err)
		return 1
	}
	st := analyseState{Previous: analyse.Previous{At: a.CreatedAt, Phase: a.Result.Phase}}
	for _, m := range a.Result.Milestones {
		st.Milestones = append(st.Milestones, m.Title)
	}
	if s.Head != nil {
		st.Head = s.Head.Hash
	}
	saveAnalyseState(s.Root, st)

	if *auto {
		logAuto(s.Root, fmt.Sprintf("analyse envoyée : %s, %.0f %%, %.2f $", a.Result.Phase, a.Result.ProgressPct, a.CostUSD))
		return 0
	}
	printAnalysis(a)
	fmt.Printf("\n%s/#/projet/%d\n", cfg.URL, pid)
	return 0
}

func logAuto(root, msg string) {
	fmt.Fprintf(os.Stderr, "%s %s : %s\n", time.Now().Format(time.RFC3339), root, msg)
}

var statusMark = map[string]string{analysisdata.Done: "[x]", analysisdata.InProgress: "[~]", analysisdata.Todo: "[ ]"}

func printAnalysis(a analysisdata.Analysis) {
	r := a.Result
	fmt.Printf("\nPhase       %s\nAvancement  %.0f %% (estimé)\n\n%s\n", r.Phase, r.ProgressPct, r.Summary)
	if len(r.Milestones) > 0 {
		fmt.Println("\nJalons")
		for _, m := range r.Milestones {
			fmt.Printf("  %s %s\n", statusMark[m.Status], m.Title)
		}
	}
	for _, l := range []struct {
		title string
		items []string
	}{{"Risques", r.Risks}, {"Prochaines étapes", r.NextSteps}} {
		if len(l.items) > 0 {
			fmt.Println("\n" + l.title)
			for _, it := range l.items {
				fmt.Println("  - " + it)
			}
		}
	}
	fmt.Printf("\n%s, %d tours, %.0f s, coût estimé %.2f $\n", orDash(a.Model), a.NumTurns, float64(a.DurationMS)/1000, a.CostUSD)
}

// lookupProject demande au serveur l'identifiant d'un projet par sa clé
// (GET /api/projects/lookup, jeton d'écriture) ; 0 s'il est inconnu.
func lookupProject(ctx context.Context, o hook.Options, key string) (int64, bool, error) {
	body, code, err := call(ctx, o, http.MethodGet, "/api/projects/lookup?key="+url.QueryEscape(key), nil)
	if err != nil {
		return 0, false, err
	}
	if code == http.StatusNotFound {
		return 0, false, nil
	}
	if code != http.StatusOK {
		return 0, false, fmt.Errorf("serveur : HTTP %d %s", code, strings.TrimSpace(string(body)))
	}
	var out struct {
		ID         int64 `json:"id"`
		Registered bool  `json:"registered"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return 0, false, errors.New("réponse du serveur illisible")
	}
	return out.ID, out.Registered, nil
}

// sendAnalysis envoie l'analyse par POST /api/analyses.
func sendAnalysis(ctx context.Context, o hook.Options, a analysisdata.Analysis) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	env, err := o.Envelope(time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00"), data)
	if err != nil {
		return err
	}
	body, code, err := call(ctx, o, http.MethodPost, "/api/analyses", env)
	if err != nil {
		return err
	}
	if code != http.StatusCreated && code != http.StatusOK {
		return fmt.Errorf("serveur : HTTP %d %s", code, strings.TrimSpace(string(body)))
	}
	return nil
}

func call(ctx context.Context, o hook.Options, method, path string, body []byte) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, o.Cfg.URL+path, rd)
	if err != nil {
		return nil, 0, errors.New("PROJVIEW_URL invalide")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+o.Cfg.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("serveur injoignable : %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return out, resp.StatusCode, nil
}
