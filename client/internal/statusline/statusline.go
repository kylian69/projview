// Package statusline implémente « projview statusline », la commande de barre
// d'état de Claude Code (D22) : elle affiche la barre enveloppée (ou une ligne
// courte) et envoie au plus toutes les 5 s un instantané au serveur, sans file
// d'attente. Comme le hook, elle ne bloque ni ne fait échouer la session.
package statusline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/settings"
	"github.com/kylian69/projview/internal/usagedata"
)

const (
	// MaxInput est la taille maximale lue sur stdin.
	MaxInput = 1 << 20
	// SendEvery est l'intervalle minimal entre deux envois pour une session.
	SendEvery = 5 * time.Second
	// SendBudget est le délai accordé à l'envoi.
	SendBudget = 800 * time.Millisecond
	// WrapBudget est le délai accordé à la barre enveloppée.
	WrapBudget = time.Second
	// MaxOutput borne la sortie recopiée de la barre enveloppée.
	MaxOutput = 64 << 10
)

// Options regroupe les dépendances.
type Options struct {
	Hook hook.Options
	// Dir contient l'horodatage du dernier envoi de chaque session.
	Dir string
	// Wrap est la commande de la barre enveloppée (vide : ligne projview).
	Wrap string
}

// Input est la partie de l'entrée de la barre d'état utilisée par projview.
type Input struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Version   string `json:"version"`
	Model     struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	Cost struct {
		TotalCostUSD *float64 `json:"total_cost_usd"`
		LinesAdded   int64    `json:"total_lines_added"`
		LinesRemoved int64    `json:"total_lines_removed"`
	} `json:"cost"`
	ContextWindow struct {
		TotalInputTokens  int64    `json:"total_input_tokens"`
		ContextWindowSize int64    `json:"context_window_size"`
		UsedPercentage    *float64 `json:"used_percentage"`
	} `json:"context_window"`
	RateLimits struct {
		FiveHour *usagedata.RateLimit `json:"five_hour"`
		SevenDay *usagedata.RateLimit `json:"seven_day"`
	} `json:"rate_limits"`
}

// Run lit l'entrée sur stdin et écrit la barre sur out. Elle ne panique
// jamais : le code de sortie de « projview statusline » est toujours 0.
func Run(stdin io.Reader, out io.Writer, o Options) {
	defer func() {
		if r := recover(); r != nil && o.Hook.Log != nil {
			o.Hook.Log.Printf("statusline : panique rattrapée : %v", r)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
	if err != nil || len(raw) > MaxInput {
		return
	}
	var in Input
	_ = json.Unmarshal(raw, &in)

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		o.send(in)
	}()
	text := ""
	if o.Wrap != "" {
		text = runWrapped(o.Wrap, raw)
	}
	if text == "" {
		text = Line(in) + "\n"
	}
	_, _ = io.WriteString(out, text)
	select {
	case <-done:
	case <-time.After(SendBudget + 100*time.Millisecond):
	}
}

// Line compose la ligne affichée sans barre enveloppée.
func Line(in Input) string {
	parts := []string{"projview"}
	if p := in.ContextWindow.UsedPercentage; p != nil {
		parts = append(parts, fmt.Sprintf("ctx %d %%", int(math.Round(*p))))
	}
	if c := in.Cost.TotalCostUSD; c != nil && *c > 0 {
		parts = append(parts, strings.Replace(fmt.Sprintf("%.2f $", *c), ".", ",", 1))
	}
	if m := cleanDisplay(in.Model.DisplayName); m != "" {
		parts = append(parts, m)
	}
	return strings.Join(parts, " · ")
}

var displayRe = regexp.MustCompile(`[^\p{L}\p{N} ._()\[\]-]`)

func cleanDisplay(s string) string {
	s = displayRe.ReplaceAllString(s, "")
	if len(s) > 40 {
		s = s[:40]
	}
	return strings.TrimSpace(s)
}

func runWrapped(command string, input []byte) string {
	ctx, cancel := context.WithTimeout(context.Background(), WrapBudget)
	defer cancel()
	// La commande est celle de la barre d'état que l'utilisateur avait déjà
	// configurée dans settings.json ; Claude Code la lançait de la même façon.
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Même shell que Claude Code : Git Bash s'il est installé, sinon PowerShell.
		if bash := settings.GitBash(); bash != "" {
			cmd = exec.CommandContext(ctx, bash, "-c", command) //nolint:gosec // commande de l'utilisateur, voir ci-dessus
		} else {
			cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", command) //nolint:gosec // idem
		}
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command) //nolint:gosec // commande de l'utilisateur, voir ci-dessus
	}
	cmd.Stdin = bytes.NewReader(input)
	var buf limitedBuffer
	cmd.Stdout = &buf
	cmd.WaitDelay = 100 * time.Millisecond
	if err := cmd.Run(); err != nil {
		return ""
	}
	return buf.String()
}

type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := MaxOutput - b.Len(); room > 0 {
		if len(p) > room {
			b.Buffer.Write(p[:room])
		} else {
			b.Buffer.Write(p)
		}
	}
	return len(p), nil
}

var sessionRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// send envoie un instantané si le dernier envoi date de plus de SendEvery.
func (o Options) send(in Input) {
	h := o.Hook
	if h.Getenv == nil {
		h.Getenv = os.Getenv
	}
	if h.Getenv("PROJVIEW_DISABLE") == "1" || h.Cfg.URL == "" || h.Cfg.Token == "" {
		return
	}
	if !sessionRe.MatchString(in.SessionID) || in.SessionID == "." || in.SessionID == ".." {
		return
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd = in.Workspace.CurrentDir
	}
	if cwd == "" || h.Cfg.Excluded(cwd) {
		return
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	t := now()
	if !o.due(in.SessionID, t) {
		return
	}
	st := usagedata.Status{
		Event: usagedata.EventStatus, SessionID: in.SessionID, Cwd: cwd,
		TS:    t.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
		Model: usagedata.Clean(in.Model.ID), Version: usagedata.Clean(in.Version),
		CostUSD: in.Cost.TotalCostUSD, UsedPct: in.ContextWindow.UsedPercentage,
		ContextTokens: in.ContextWindow.TotalInputTokens, ContextWindow: in.ContextWindow.ContextWindowSize,
		LinesAdded: in.Cost.LinesAdded, LinesRemoved: in.Cost.LinesRemoved,
		FiveHour: in.RateLimits.FiveHour, SevenDay: in.RateLimits.SevenDay,
	}
	data, err := json.Marshal(st)
	if err != nil {
		return
	}
	env, err := h.Envelope(st.TS, data)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), SendBudget)
	defer cancel()
	if err := hook.Send(ctx, h, [][]byte{env}); err != nil && h.Log != nil {
		h.Log.Printf("statusline : instantané non envoyé : %v", err)
	}
}

// due renvoie true (et note l'envoi) si la session n'a rien envoyé depuis
// SendEvery.
func (o Options) due(session string, now time.Time) bool {
	if o.Dir == "" {
		return true
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return false
	}
	p := filepath.Join(o.Dir, session+".last")
	if info, err := os.Stat(p); err == nil {
		if d := now.Sub(info.ModTime()); d >= 0 && d < SendEvery {
			return false
		}
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Chtimes(p, now, now)
	return true
}
