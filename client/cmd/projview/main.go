// Commande projview : client installé sur les machines émettrices.
//
//	projview [--dry-run] [--no-history] [DOSSIER]
//	                                  enregistre le projet du dossier, envoie son instantané
//	                                  et importe ses sessions passées
//	projview analyse [--dry-run] [--model M] [--budget USD] [DOSSIER]
//	                                  interprétation du projet par claude -p, envoyée au serveur (D33)
//	projview hook                     appelé par Claude Code (lit l'événement sur stdin)
//	projview resume-wait              hook StopFailure (rate_limit, asyncRewake) : attend la levée
//	projview permission               hook PermissionRequest synchrone : décision prise dans l'interface (D36)
//	                                  de la limite puis réveille la session (D32)
//	projview statusline [--wrap-b64 COMMANDE]
//	                                  barre d'état de Claude Code (lit son entrée sur stdin)
//	projview install [--dry-run] [--yes] [--exe CHEMIN] [--no-statusline] [--no-resume] [--permissions|--no-permissions]
//	                                  ajoute les hooks et la barre d'état dans ~/.claude/settings.json
//	projview uninstall [--dry-run] [--yes]
//	                                  retire les hooks et la barre d'état projview
//	projview status                   configuration, serveur, file d'attente (et l'envoie)
//	projview version
//
// « projview hook » et « projview statusline » sortent toujours avec le code 0 (CLAUDE.md, règles
// impératives). « projview resume-wait » aussi, sauf le code 2 qui réveille la session (D32).
// « projview permission » attend une décision 10 min au plus, sort toujours avec
// le code 0 et n'écrit rien au moindre doute : la boîte de dialogue décide (D36).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kylian69/projview/client/internal/codex"
	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/permission"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/client/internal/resume"
	"github.com/kylian69/projview/client/internal/settings"
	"github.com/kylian69/projview/client/internal/statusline"
	"github.com/kylian69/projview/client/internal/transcript"
)

// version est fixée à la compilation : -ldflags "-X main.version=…".
var version = "dev"

const usage = `usage :
  projview [--dry-run] [--no-history] [DOSSIER]
  projview analyse [--dry-run] [--model M] [--budget USD] [DOSSIER]
  projview codex [arguments]       (terminal Codex indépendant, Linux)
  projview install|uninstall --codex [--dry-run] [--permissions] (Linux)
  projview hook                    (appelé par Claude Code)
  projview resume-wait             (appelé par Claude Code après une limite d'usage)
  projview permission              (appelé par Claude Code pour une demande d'autorisation, D36)
  projview statusline              (barre d'état, appelée par Claude Code)
  projview install [--dry-run] [--yes] [--exe CHEMIN] [--no-statusline] [--no-resume] [--permissions|--no-permissions]
  projview uninstall [--dry-run] [--yes]
  projview status
  projview version`

func main() {
	if len(os.Args) < 2 {
		os.Exit(runProject(nil))
	}
	switch os.Args[1] {
	case "codex":
		if err := launchCodex(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "codex :", err)
			os.Exit(1)
		}
	case "codex-hook":
		runCodexHook(os.Args[2:])
		return
	case "hook":
		runHook()
		os.Exit(0)
	case "analyse":
		os.Exit(runAnalyse(os.Args[2:]))
	case "permission":
		os.Exit(runPermission())
	case "resume-wait":
		os.Exit(runResumeWait())
	case "statusline":
		runStatusline(os.Args[2:])
		os.Exit(0)
	case "install":
		os.Exit(runSettings(os.Args[2:], true))
	case "uninstall":
		os.Exit(runSettings(os.Args[2:], false))
	case "status":
		os.Exit(runStatus())
	case "version", "--version", "-v":
		fmt.Printf("projview %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
	case "help", "--help", "-h":
		fmt.Println(usage)
	default:
		os.Exit(runProject(os.Args[1:]))
	}
}

func cacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".cache")
	}
	return filepath.Join(d, "projview")
}

func options(cfg config.Config) hook.Options {
	return hook.Options{
		Cfg:   cfg,
		Queue: queue.New(filepath.Join(cacheDir(), "queue")),
		Log:   &hook.Logger{Path: filepath.Join(cacheDir(), "hook.log")},
	}
}

func runCodexHook(args []string) {
	defer func() { _ = recover() }()
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		return
	}
	o := options(config.Load())
	o.Snapshots = &hook.Snapshots{Dir: filepath.Join(cacheDir(), "snapshots")}
	o.Transcripts = &transcript.Reader{Dir: filepath.Join(cacheDir(), "codex"), Codex: true, MaxRecords: 150}
	o.ResumeDir = filepath.Join(cacheDir(), "resume")
	codex.Run(os.Stdin, os.Stdout, o, len(args) == 1 && args[0] == "--permissions")
}

func runHook() {
	// Filet de sécurité : rien ne doit faire échouer la session Claude Code.
	defer func() { _ = recover() }()
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		return
	}
	o := options(config.Load())
	o.Transcripts = &transcript.Reader{
		Dir:           filepath.Join(cacheDir(), "transcripts"),
		CompactWindow: transcript.CompactWindow(os.Getenv, settingsPath()),
	}
	o.SettleQuiet, o.SettleMax = 300*time.Millisecond, 1200*time.Millisecond
	o.Snapshots = &hook.Snapshots{Dir: filepath.Join(cacheDir(), "snapshots")}
	o.ResumeDir = filepath.Join(cacheDir(), "resume")
	o.SessionsDir = filepath.Join(claudeDir(), "sessions")
	o.Analyse = spawnAnalyse
	hook.Run(os.Stdin, o)
}

func runResumeWait() (code int) {
	// Filet de sécurité : seul le code 2 voulu par resume.Run réveille la session.
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		return 0
	}
	return resume.Run(os.Stdin, resume.Options{
		Hook: options(config.Load()),
		Dir:  filepath.Join(cacheDir(), "resume"),
	})
}

func runPermission() (code int) {
	// Filet de sécurité : jamais d'échec ni de décision par erreur.
	defer func() {
		_ = recover()
		code = 0
	}()
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		return 0
	}
	return permission.Run(os.Stdin, permission.Options{Hook: options(config.Load())})
}

func runStatusline(args []string) {
	// Filet de sécurité : la barre d'état ne doit jamais échouer.
	defer func() { _ = recover() }()
	o := statusline.Options{Dir: filepath.Join(cacheDir(), "statusline")}
	if len(args) == 2 && args[0] == "--wrap-b64" {
		if w, err := settings.DecodeWrap(args[1]); err == nil {
			o.Wrap = w
		}
	}
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		// Pas d'envoi, mais la barre s'affiche.
		statusline.Run(os.Stdin, os.Stdout, o)
		return
	}
	o.Hook = options(config.Load())
	statusline.Run(os.Stdin, os.Stdout, o)
}

func settingsPath() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "settings.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "settings.json")
}

func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if strings.Contains(exe, "go-build") {
		return "", errors.New("binaire temporaire (go run) : installez d'abord projview (make install-client) ou passez --exe")
	}
	return exe, nil
}

func runSettings(args []string, install bool) int {
	name := "uninstall"
	if install {
		name = "install"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "afficher le différentiel sans rien écrire")
	yes := fs.Bool("yes", false, "écrire sans demander (après relecture du différentiel)")
	exeFlag := fs.String("exe", "", "chemin du binaire projview à utiliser dans les hooks")
	isCodex := fs.Bool("codex", false, "hooks de Codex CLI sous Linux")
	path := fs.String("settings", "", "fichier settings.json de Claude Code ou hooks.json de Codex")
	noStatus, noResume, perms, noPerms := false, false, false, false
	if install {
		fs.BoolVar(&noStatus, "no-statusline", false, "ne pas installer la barre d'état projview")
		fs.BoolVar(&noResume, "no-resume", false, "ne pas installer la reprise automatique après une limite d'usage")
		fs.BoolVar(&perms, "permissions", false, "installer la réponse aux autorisations depuis l'interface (D36)")
		fs.BoolVar(&noPerms, "no-permissions", false, "retirer la réponse aux autorisations depuis l'interface")
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *isCodex {
		if runtime.GOOS != "linux" || noResume || noStatus || (perms && noPerms) {
			fmt.Fprintln(os.Stderr, "options incompatibles avec --codex")
			return 2
		}
		if *path == "" {
			dir := os.Getenv("CODEX_HOME")
			if dir == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return 1
				}
				dir = filepath.Join(home, ".codex")
			}
			*path = filepath.Join(dir, "hooks.json")
		}
	} else if *path == "" {
		*path = settingsPath()
	}
	exe := *exeFlag
	if exe == "" && install {
		var err error
		if exe, err = executable(); err != nil {
			fmt.Fprintln(os.Stderr, "erreur :", err)
			return 1
		}
	}
	if install && !filepath.IsAbs(exe) {
		fmt.Fprintln(os.Stderr, "erreur : --exe doit être un chemin absolu")
		return 1
	}

	original, err := os.ReadFile(*path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	var updated []byte
	if *isCodex {
		updated, err = settings.MergeCodex(original, exe, install, perms)
	} else {
		updated, err = settings.Merge(original, exe, install, shellOptions(settings.Options{StatusLine: !noStatus, NoResume: noResume,
			// Déjà installée : gardée par une simple réinstallation.
			Permissions: !noPerms && (perms || settings.HasPermissionHook(original))}))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	if install {
		warnConfig(config.Load())
	}
	if string(updated) == string(original) {
		fmt.Printf("%s est déjà à jour : rien à écrire.\n", *path)
		return 0
	}
	fmt.Print(settings.Diff(*path+" (actuel)", *path+" (nouveau)", string(original), string(updated)))
	if *dryRun {
		fmt.Println("\n--dry-run : rien n'a été écrit.")
		return 0
	}
	if !*yes {
		if !isTerminal(os.Stdin) {
			fmt.Fprintln(os.Stderr, "\nconfirmation requise : relancez avec --yes après relecture du différentiel.")
			return 1
		}
		fmt.Printf("\nÉcrire ces changements dans %s ? [o/N] ", *path)
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "o", "oui", "y", "yes":
		default:
			fmt.Println("Abandon : rien n'a été écrit.")
			return 1
		}
	}
	backup, err := settings.Write(*path, original, updated, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, "erreur :", err)
		return 1
	}
	if backup != "" {
		fmt.Println("Sauvegarde :", backup)
	}
	fmt.Println("Écrit :", *path)
	return 0
}

// shellOptions règle la forme des commandes selon le système : sous Windows,
// hooks en forme exécutable et barre d'état pour Git Bash ou PowerShell.
func shellOptions(o settings.Options) settings.Options {
	if runtime.GOOS == "windows" {
		o.Windows = true
		o.PowerShell = settings.GitBash() == ""
	}
	return o
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func warnConfig(c config.Config) {
	if c.URL == "" || c.Token == "" {
		fmt.Fprintf(os.Stderr, "attention : PROJVIEW_URL ou PROJVIEW_TOKEN absent (%s) ; les événements resteront en file.\n", c.EnvFile)
	}
	if err := c.CheckAccess(); err != nil {
		fmt.Fprintf(os.Stderr, "attention : %v (%s).\n", err, c.EnvFile)
	}
	// Sous Windows, Go lit toujours 0666 : les droits se règlent par ACL.
	if runtime.GOOS != "windows" && c.EnvFileMode != 0 && c.EnvFileMode&0o077 != 0 {
		fmt.Fprintf(os.Stderr, "attention : %s est lisible par d'autres (droits %o), passez-le en 600.\n", c.EnvFile, c.EnvFileMode)
	}
}

func runStatus() int {
	cfg := config.Load()
	o := options(cfg)
	fmt.Println("projview", version)
	fmt.Println("Configuration :", cfg.EnvFile)
	fmt.Println("  serveur      :", orDash(cfg.URL))
	if cfg.Token != "" {
		fmt.Printf("  jeton        : présent (%d caractères)\n", len(cfg.Token))
	} else {
		fmt.Println("  jeton        : absent")
	}
	if cfg.Access() {
		fmt.Println("  accès        : tunnel, jeton Cloudflare Access")
	}
	fmt.Println("  machine      :", cfg.Machine)
	fmt.Println("  dossiers exclus :", len(cfg.Excludes))
	warnConfig(cfg)
	fmt.Println("File d'attente :", o.Queue.Dir, "—", o.Queue.Len(), "événement(s)")
	fmt.Println("Journal        :", o.Log.Path)
	if cfg.URL == "" {
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if cfg.Access() {
		// Access n'ouvre que l'envoi : un lot vide vérifie les deux jetons sans
		// rien enregistrer.
		if err := hook.Send(ctx, o, nil); err != nil {
			fmt.Println("Serveur : échec :", err)
			return 1
		}
		fmt.Println("Serveur : joignable par le tunnel, jetons acceptés")
	} else if !health(ctx, cfg) {
		return 1
	}
	if o.Queue.Len() > 0 {
		fctx, fcancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer fcancel()
		n, err := hook.Flush(fctx, o)
		if err != nil {
			fmt.Println("Envoi de la file : échec :", err)
			return 1
		}
		fmt.Printf("Envoi de la file : %d lot(s), reste %d événement(s)\n", n, o.Queue.Len())
	}
	return 0
}

// health affiche l'état du serveur et dit s'il répond normalement.
func health(ctx context.Context, cfg config.Config) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL+"/api/health", nil)
	if err != nil {
		fmt.Println("Serveur : URL invalide")
		return false
	}
	resp, err := cfg.HTTPClient().Do(req)
	if err != nil {
		fmt.Println("Serveur : injoignable")
		return false
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	fmt.Printf("Serveur : HTTP %d %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
	return resp.StatusCode == http.StatusOK
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
