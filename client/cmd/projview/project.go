package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/history"
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/project"
	"github.com/kylian69/projview/client/internal/transcript"
	"github.com/kylian69/projview/internal/projectdata"
)

// runProject implémente « projview [--dry-run] [--no-history] [DOSSIER] » :
// enregistre le projet du dossier, envoie son instantané et importe ses
// sessions passées (D25 à D27).
func runProject(args []string) int {
	fs := flag.NewFlagSet("projview", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "afficher ce qui serait envoyé, sans rien envoyer")
	noHistory := fs.Bool("no-history", false, "ne pas importer les sessions passées")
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
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			fmt.Fprintf(os.Stderr, "dossier ou commande inconnu : %s\n\n%s\n", dir, usage)
			return 2
		}
	}
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		fmt.Fprintln(os.Stderr, "PROJVIEW_DISABLE=1 : rien n'est envoyé.")
		return 1
	}
	cfg := config.Load()
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	popt := project.Options{Machine: cfg.Machine, Commits: projectdata.MaxCommits}
	if root := project.Root(ctx, abs, popt); root != "" {
		abs = root
	}
	if cfg.Excluded(abs) {
		fmt.Fprintf(os.Stderr, "%s est dans ~/.config/projview/exclude : rien n'est envoyé.\n", abs)
		return 1
	}
	s, err := project.Detect(ctx, abs, popt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	s.Register = true
	s.Cwd = abs
	roots := []string{s.Root}
	if s.Git {
		// Les autres worktrees deviennent des racines du projet (D31).
		roots = project.Worktrees(ctx, s.Root, popt)
		for _, w := range roots[1:] {
			if !cfg.Excluded(w) && len(s.Worktrees) < projectdata.MaxWorktrees {
				s.Worktrees = append(s.Worktrees, w)
			}
		}
		roots = append([]string{s.Root}, s.Worktrees...)
	}

	var sessions []history.Session
	if !*noHistory {
		sessions, err = history.Find(history.Options{
			ProjectsDir: filepath.Join(claudeDir(), "projects"),
			Roots:       roots,
			Since:       time.Now().Add(-90 * 24 * time.Hour),
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "historique illisible :", err)
		}
	}

	if *dryRun {
		out, _ := json.MarshalIndent(s, "", "  ")
		fmt.Println(string(out))
		fmt.Printf("\nSessions passées qui seraient importées (%d) :\n", len(sessions))
		for _, h := range sessions {
			fmt.Printf("  %s  %s  %s\n", h.Start[:min(16, len(h.Start))], h.SessionID, h.Title)
		}
		fmt.Println("\n--dry-run : rien n'a été envoyé.")
		return 0
	}

	o := options(cfg)
	if cfg.URL == "" || cfg.Token == "" {
		fmt.Fprintln(os.Stderr, "erreur : PROJVIEW_URL ou PROJVIEW_TOKEN absent (~/.config/projview/env)")
		return 1
	}
	id, err := register(ctx, o, s)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	imported, msgs, err := importHistory(o, sessions)
	if err != nil {
		fmt.Fprintln(os.Stderr, "import de l'historique interrompu :", err)
	}

	fmt.Printf("Projet %s enregistré.\n", s.Name)
	fmt.Printf("  clé         %s\n", s.Key)
	fmt.Printf("  racine      %s%s\n", s.Root, branchSuffix(s.Branch))
	for _, w := range s.Worktrees {
		fmt.Printf("  worktree    %s\n", w)
	}
	if len(s.Stack) > 0 {
		fmt.Printf("  stack       %s\n", strings.Join(s.Stack, ", "))
	}
	fmt.Printf("  dépôt       %d commits, %d fichiers\n", s.CommitCount, s.FileCount)
	if s.Total > 0 {
		fmt.Printf("  avancement  %d / %d cases cochées\n", s.Checked, s.Total)
	}
	if s.TodoCount > 0 {
		fmt.Printf("  TODO        %d\n", s.TodoCount)
	}
	if !*noHistory {
		fmt.Printf("  historique  %s (%s)\n", plural(imported, "session passée importée", "sessions passées importées"),
			plural(msgs, "message", "messages"))
	}
	if s.Partial {
		fmt.Println("  (instantané partiel : dépôt très gros ou délai dépassé)")
	}
	fmt.Printf("\n%s/#/projet/%d\n", cfg.URL, id)
	if err != nil {
		return 1
	}
	return 0
}

func branchSuffix(b string) string {
	if b == "" {
		return ""
	}
	return " (" + b + ")"
}

func claudeDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// register envoie l'instantané par POST /api/projects et rend l'identifiant
// du projet.
func register(ctx context.Context, o hook.Options, s *projectdata.Snapshot) (int64, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return 0, err
	}
	env, err := o.Envelope(time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00"), data)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.Cfg.URL+"/api/projects", bytes.NewReader(env))
	if err != nil {
		return 0, errors.New("PROJVIEW_URL invalide")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.Cfg.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("serveur injoignable : %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("serveur : HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.ID == 0 {
		return 0, errors.New("réponse du serveur illisible")
	}
	return out.ID, nil
}

// importHistory envoie les sessions passées puis leur consommation, lue par
// le même lecteur (et le même état) que le hook : rien n'est compté deux fois.
func importHistory(o hook.Options, sessions []history.Session) (int, int, error) {
	if len(sessions) == 0 {
		return 0, 0, nil
	}
	sentAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
	send := func(batch [][]byte) error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return hook.Send(ctx, o, batch)
	}
	var batch [][]byte
	for _, h := range sessions {
		data, err := json.Marshal(h.History)
		if err != nil {
			continue
		}
		if env, err := o.Envelope(sentAt, data); err == nil {
			batch = append(batch, env)
		}
		if len(batch) == 200 {
			if err := send(batch); err != nil {
				return 0, 0, err
			}
			batch = nil
		}
	}
	if len(batch) > 0 {
		if err := send(batch); err != nil {
			return 0, 0, err
		}
	}
	rd := &transcript.Reader{
		Dir:           filepath.Join(cacheDir(), "transcripts"),
		CompactWindow: transcript.CompactWindow(os.Getenv, settingsPath()),
	}
	msgs := 0
	// La progression ne se réécrit sur place que dans un terminal.
	tty := false
	if fi, err := os.Stderr.Stat(); err == nil {
		tty = fi.Mode()&os.ModeCharDevice != 0
	}
	for i, h := range sessions {
		if tty {
			fmt.Fprintf(os.Stderr, "\rconsommation des sessions passées : %d / %d", i+1, len(sessions))
		}
		for range 1000 {
			res, err := rd.Read(h.SessionID, h.Path, h.Cwd)
			if errors.Is(err, transcript.ErrLocked) {
				break // un hook lit déjà cette session (elle est ouverte)
			}
			if err != nil {
				return len(sessions), msgs, err
			}
			var out [][]byte
			add := func(v any) {
				if data, err := json.Marshal(v); err == nil {
					if env, err := o.Envelope(sentAt, data); err == nil {
						out = append(out, env)
					}
				}
			}
			for _, u := range res.Usages {
				add(u)
				if !u.Sidechain {
					msgs++
				}
			}
			for _, c := range res.Compacts {
				add(c)
			}
			if len(out) > 0 {
				if err := send(out); err != nil {
					res.Close()
					return len(sessions), msgs, err
				}
			}
			if err := res.Commit(); err != nil {
				return len(sessions), msgs, err
			}
			if res.Progress == 0 || res.Remaining == 0 {
				break
			}
		}
	}
	if tty {
		fmt.Fprintln(os.Stderr)
	}
	return len(sessions), msgs, nil
}

// plural écrit « 1 message », « 2 messages ».
func plural(n int, one, many string) string {
	if n > 1 {
		return fmt.Sprintf("%d %s", n, many)
	}
	return fmt.Sprintf("%d %s", n, one)
}
