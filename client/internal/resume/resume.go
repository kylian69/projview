// Package resume réveille une session Claude Code arrêtée par une limite
// d'usage, une fois la limite levée (D32).
//
// « projview resume-wait » est appelée par un hook StopFailure (matcher
// rate_limit) marqué asyncRewake : elle tourne en arrière-plan, attend l'heure
// de levée lue dans le message d'erreur, vérifie auprès du serveur que la
// reprise n'a pas été annulée, puis se termine avec le code 2. Claude Code
// réveille alors la session et lui transmet le message écrit sur stderr.
// Dans tous les autres cas, le code de sortie est 0.
package resume

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/limits"
)

// Event est le type de l'événement synthétique envoyé au serveur.
const Event = "projview:resume"

// Phases de l'événement.
const (
	PhasePlanned = "planned" // reprise prévue à resets_at
	PhaseFired   = "fired"   // session réveillée
	PhaseSkipped = "skipped" // pas de reprise (reason)
)

const (
	// MaxAttempts est le nombre de reprises de suite au-delà duquel on
	// n'insiste plus (comme la reprise intégrée de Claude Code).
	MaxAttempts = 3
	// MaxWait : une limite levée à plus de 24 h n'est pas attendue.
	MaxWait = 24 * time.Hour
	// Margin est attendue après l'heure annoncée.
	Margin = time.Minute
	// Retry est l'attente quand l'heure de levée est illisible.
	Retry = 30 * time.Minute
	// Tick : l'heure est revérifiée chaque minute (mise en veille de la machine).
	Tick = time.Minute
	// ExitWake est le code de sortie qui réveille la session (asyncRewake).
	ExitWake = 2
)

// Message est remis à Claude au réveil.
const Message = "La limite d'usage est levée (reprise automatique projview, essai %d sur %d) : " +
	"reprends la tâche là où tu t'es arrêté, sans refaire ce qui est déjà fait."

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Options regroupe les dépendances de la commande.
type Options struct {
	Hook   hook.Options // configuration, file d'attente, journal, client HTTP
	Dir    string       // compteurs de reprises (~/.cache/projview/resume)
	Stderr io.Writer
	Now    func() time.Time
	Sleep  func(time.Duration)
	// Stale, si elle est fournie, dit que cette attente n'a plus lieu d'être
	// (le fil a repris, ou une limite plus récente a pris le relais). nil :
	// Run réserve elle-même l'attente de la session (Claim).
	Stale func() bool
}

// Run traite l'événement StopFailure lu sur stdin et renvoie le code de
// sortie : ExitWake pour réveiller la session, 0 sinon. Elle ne panique jamais.
func Run(stdin io.Reader, o Options) (code int) {
	defer func() {
		if r := recover(); r != nil {
			o.Hook.Log.Printf("resume-wait : panique rattrapée : %v", r)
			code = 0
		}
	}()
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Sleep == nil {
		o.Sleep = time.Sleep
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	getenv := o.Hook.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv("PROJVIEW_DISABLE") == "1" {
		return 0
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, hook.MaxInput))
	if err != nil {
		return 0
	}
	var ev map[string]any
	if json.Unmarshal(raw, &ev) != nil {
		return 0
	}
	sid, cwd := hookdata.Str(ev, "session_id"), hookdata.Str(ev, "cwd")
	if hookdata.Str(ev, "hook_event_name") != "StopFailure" || hookdata.Str(ev, "error") != "rate_limit" ||
		!idRe.MatchString(sid) || o.Hook.Cfg.Excluded(cwd) {
		return 0
	}
	start := o.Now()
	send := func(phase string, extra map[string]any) {
		e := map[string]any{"hook_event_name": Event, "session_id": sid, "cwd": cwd, "phase": phase}
		for k, v := range extra {
			e[k] = v
		}
		data, _ := json.Marshal(e)
		env, err := o.Hook.Envelope(o.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00"), data)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), hook.Budget)
		defer cancel()
		if err := hook.Deliver(ctx, o.Hook, env); err != nil {
			o.Hook.Log.Printf("resume-wait : envoi différé : %v", err)
		}
	}
	if !o.Hook.Cfg.AutoResume {
		send(PhaseSkipped, map[string]any{"reason": "disabled"})
		return 0
	}
	attempt := readCount(o.Dir, sid) + 1
	if attempt > MaxAttempts {
		send(PhaseSkipped, map[string]any{"reason": "max_attempts"})
		return 0
	}
	if o.Stale == nil {
		stale, err := Claim(o.Dir, sid, start)
		if err != nil {
			o.Hook.Log.Printf("resume-wait : attente unique : %v", err)
		} else {
			o.Stale = stale
		}
	}
	msg := hookdata.Str(ev, "last_assistant_message") + " " + hookdata.Str(ev, "error_details")
	reset, ok := limits.ResetAt(msg, start)
	if !ok {
		reset = start.Add(Retry)
	}
	if reset.Sub(start) > MaxWait {
		_ = os.Remove(WaitFile(o.Dir, sid))
		send(PhaseSkipped, map[string]any{"reason": "too_far", "resets_at": stamp(reset)})
		return 0
	}
	target := reset.Add(Margin)
	send(PhasePlanned, map[string]any{"resets_at": stamp(reset), "resume_at": stamp(target),
		"attempt": attempt, "guessed": !ok})

	for {
		now := o.Now()
		if o.Stale != nil && o.Stale() {
			return 0
		}
		if !now.Before(target) {
			break
		}
		o.Sleep(min(target.Sub(now), Tick))
	}

	if cancelled(o.Hook, sid) {
		_ = os.Remove(WaitFile(o.Dir, sid))
		send(PhaseSkipped, map[string]any{"reason": "cancelled"})
		return 0
	}
	if err := writeCount(o.Dir, sid, attempt); err != nil {
		o.Hook.Log.Printf("resume-wait : compteur : %v", err)
	}
	_ = os.Remove(WaitFile(o.Dir, sid))
	send(PhaseFired, map[string]any{"attempt": attempt})
	_, _ = fmt.Fprintf(o.Stderr, Message+"\n", attempt, MaxAttempts)
	return ExitWake
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// cancelled demande au serveur si Kylian a annulé la reprise. Sans réponse
// (serveur injoignable, erreur), la reprise a lieu : c'est le réglage par défaut.
func cancelled(o hook.Options, sid string) bool {
	if o.Cfg.URL == "" || o.Cfg.Token == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), hook.Budget)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		o.Cfg.URL+"/api/sessions/"+url.PathEscape(sid)+"/autoresume", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+o.Cfg.Token)
	client := o.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		Cancelled bool `json:"cancelled"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) != nil {
		return false
	}
	return body.Cancelled
}

// WaitFile est le fichier qui désigne la seule attente en cours d'une session.
// « projview hook » l'efface quand la conversation a repris.
func WaitFile(dir, sid string) string { return filepath.Join(dir, sid+".wait") }

// Claim réserve l'attente de la session, à la place de toute attente plus
// ancienne : chaque message bloqué par la limite lance la sienne, une seule
// doit réveiller la session. La fonction rendue dit si l'attente est périmée.
func Claim(dir, sid string, now time.Time) (stale func() bool, err error) {
	wait := WaitFile(dir, sid)
	token := strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(now.UnixNano(), 10)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(wait, []byte(token), 0o600); err != nil {
		return nil, err
	}
	return func() bool {
		b, err := os.ReadFile(wait)
		return err != nil || string(b) != token
	}, nil
}

// Les compteurs de reprises de suite sont des fichiers <session_id> contenant
// un nombre ; « projview hook » les efface à la fin d'un tour réussi (Stop,
// voir hook.Options.ResumeDir).

func readCount(dir, sid string) int {
	b, err := os.ReadFile(filepath.Join(dir, sid))
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return max(n, 0)
}

func writeCount(dir, sid string, n int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, sid), []byte(strconv.Itoa(n)+"\n"), 0o600)
}
