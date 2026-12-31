// Package permission transmet une demande d'autorisation de Claude Code à
// l'interface de projview et rend la décision prise là-bas (phase 6, D36).
//
// « projview permission » est un hook PermissionRequest synchrone. La boîte
// de dialogue de Claude Code reste affichée pendant qu'il attend, et la
// première réponse l'emporte : si Kylian répond dans la boîte, Claude Code
// arrête le hook (essai du 14/12/2026). Sans décision dans le délai, au
// moindre doute ou au moindre échec, la commande n'écrit rien et sort avec le
// code 0 : la boîte de dialogue décide, comme sans projview.
package permission

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/internal/hookdata"
)

const (
	// Wait est l'attente maximale d'une décision (le hook est déclaré avec
	// HookTimeout, un peu au-delà).
	Wait = 10 * time.Minute
	// HookTimeout (secondes) est le délai déclaré dans settings.json.
	HookTimeout = 660
	// Poll est la durée d'une attente longue côté serveur.
	Poll = 25 * time.Second
	// Retry est la pause après un échec réseau pendant l'attente.
	Retry = 2 * time.Second
	// DenyMessage est remis à Claude quand la demande est refusée.
	DenyMessage = "Refusé depuis projview."
)

// Options regroupe les dépendances de la commande.
type Options struct {
	Hook   hook.Options // configuration, client HTTP, journal
	Stdout io.Writer
	Wait   time.Duration
	Poll   time.Duration
	Retry  time.Duration
	Now    func() time.Time
	Sleep  func(time.Duration)
}

// Decision est la sortie attendue par Claude Code.
type Decision struct {
	HookSpecificOutput struct {
		HookEventName string `json:"hookEventName"`
		Decision      struct {
			Behavior string `json:"behavior"`
			Message  string `json:"message,omitempty"`
		} `json:"decision"`
	} `json:"hookSpecificOutput"`
}

// Run lit l'événement PermissionRequest sur stdin, attend la décision et
// l'écrit sur stdout. Elle renvoie toujours 0 et ne panique jamais.
func Run(stdin io.Reader, o Options) (code int) {
	defer func() {
		if r := recover(); r != nil {
			o.Hook.Log.Printf("permission : panique rattrapée : %v", r)
		}
		code = 0
	}()
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Wait <= 0 {
		o.Wait = Wait
	}
	if o.Poll <= 0 {
		o.Poll = Poll
	}
	if o.Retry <= 0 {
		o.Retry = Retry
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Sleep == nil {
		o.Sleep = time.Sleep
	}
	getenv := o.Hook.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	cfg := o.Hook.Cfg
	if getenv("PROJVIEW_DISABLE") == "1" || !cfg.Permissions || cfg.URL == "" || cfg.Token == "" {
		return 0
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, hook.MaxInput))
	if err != nil {
		return 0
	}
	// Réduit et masqué avant envoi, comme les événements du hook.
	ev, content, err := hookdata.Prepare(raw)
	if err != nil || hookdata.Str(ev, "hook_event_name") != "PermissionRequest" ||
		hookdata.Str(ev, "session_id") == "" || cfg.Excluded(hookdata.Str(ev, "cwd")) {
		return 0
	}
	deadline := o.Now().Add(o.Wait)
	id, err := create(o, content)
	if err != nil {
		o.Hook.Log.Printf("permission : %v", err)
		return 0
	}
	if id == "" {
		return 0 // fonction coupée pour ce projet
	}
	for o.Now().Before(deadline) {
		began := o.Now()
		status, err := waitOnce(o, id, deadline.Sub(began))
		if !o.Now().Before(deadline) {
			return 0
		}
		switch {
		case err != nil:
			if errors.Is(err, errGone) {
				return 0
			}
			o.Sleep(min(o.Retry, deadline.Sub(o.Now())))
		case status == "allowed":
			write(o.Stdout, "allow", "")
			return 0
		case status == "denied":
			write(o.Stdout, "deny", DenyMessage)
			return 0
		case status != "pending":
			return 0 // expirée, ou réponse donnée dans la boîte de dialogue
		case o.Now().Sub(began) < time.Second:
			o.Sleep(min(o.Retry, deadline.Sub(o.Now()))) // serveur qui n'attend pas : pas de boucle serrée
		}
	}
	return 0
}

var errGone = errors.New("demande inconnue du serveur")

func client(o Options) *http.Client {
	if o.Hook.Client != nil {
		return o.Hook.Client
	}
	return o.Hook.Cfg.HTTPClient()
}

// create dépose la demande ; renvoie "" si la fonction est coupée.
func create(o Options, event []byte) (string, error) {
	body, err := json.Marshal(map[string]any{
		"machine": o.Hook.Cfg.Machine, "wait_s": int(o.Wait / time.Second), "event": json.RawMessage(event),
	})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), hook.Budget)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.Hook.Cfg.URL+"/api/permissions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+o.Hook.Cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client(o).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil {
		return "", fmt.Errorf("réponse illisible (%d)", resp.StatusCode)
	}
	switch {
	case resp.StatusCode == http.StatusOK && out.Status == "disabled":
		return "", nil
	case resp.StatusCode == http.StatusCreated && out.ID != "":
		return out.ID, nil
	}
	return "", fmt.Errorf("serveur : %d", resp.StatusCode)
}

// waitOnce attend la décision au plus o.Poll côté serveur.
func waitOnce(o Options, id string, remaining time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), min(remaining, o.Poll+5*time.Second))
	defer cancel()
	u := fmt.Sprintf("%s/api/permissions/%s/wait?timeout=%d", o.Hook.Cfg.URL, url.PathEscape(id), int(o.Poll/time.Second))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+o.Hook.Cfg.Token)
	resp, err := client(o).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return "", errGone
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("serveur : %d", resp.StatusCode)
	}
	var out struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out); err != nil {
		return "", err
	}
	return out.Status, nil
}

func write(w io.Writer, behavior, message string) {
	var d Decision
	d.HookSpecificOutput.HookEventName = "PermissionRequest"
	d.HookSpecificOutput.Decision.Behavior = behavior
	d.HookSpecificOutput.Decision.Message = message
	_ = json.NewEncoder(w).Encode(d)
}
