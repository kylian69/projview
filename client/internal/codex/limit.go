package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/resume"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/limits"
)

// Codex n'émet pas de Stop quand une limite d'usage arrête un tour. Seul
// PostModelRequest la signale, avec le message affiché à l'écran (essai du
// 22/12/2026, Codex 0.178.0). Il part aussi après chaque réponse réussie : ce
// cas sort sans réseau.

// QueueTimeout borne l'appel de « codex queue ».
const QueueTimeout = time.Minute

// Queue relance un fil par « codex queue » ; remplacée dans les tests.
var Queue = func(thread, message string) error {
	path, err := exec.LookPath("codex")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), QueueTimeout)
	defer cancel()
	// Arguments séparés, sans shell ; thread est validé par validID.
	return exec.CommandContext(ctx, path, "queue", "--thread", thread, "--message", message, "--resume").Run() //nolint:gosec // G204 : exec du seul binaire codex
}

// sleep attend la levée ; remplacée dans les tests.
var sleep = time.Sleep

// modelRequest traite PostModelRequest. id est l'identifiant Codex, sans préfixe.
func modelRequest(src map[string]any, id, cwd string, o hook.Options) {
	sid := "codex-" + id
	switch hookdata.Str(src, "status") {
	case "completed":
		// Le fil a repris : une relance en attente n'a plus lieu d'être.
		if o.ResumeDir != "" {
			_ = os.Remove(waitFile(o.ResumeDir, sid))
		}
		return
	case "failed":
	default:
		return
	}
	msg := hookdata.Str(src, "error")
	// L'agent principal rencontre la même limite que ses sous-agents.
	if !strings.Contains(strings.ToLower(msg), "hit your usage limit") || src["agent_id"] != nil {
		return
	}
	now := time.Now()
	if o.Now != nil {
		now = o.Now()
	}
	text := "Limite d'usage de Codex atteinte"
	if at, ok := limits.CodexResetAt(msg, now); ok {
		// Fuseau explicite : le serveur n'a pas forcément celui de la machine.
		text += " · resets " + at.UTC().Format("Jan 2, 3:04pm") + " (UTC)"
	}
	ev, err := json.Marshal(map[string]any{"hook_event_name": "StopFailure", "session_id": sid, "cwd": cwd,
		"error": "rate_limit", "last_assistant_message": text})
	if err != nil {
		return
	}
	hook.Run(bytes.NewReader(ev), o)
	if !o.Cfg.CodexAutoResume || o.ResumeDir == "" {
		return
	}
	// Une seule relance par fil : la dernière limite reçue remplace les autres.
	wait, token := waitFile(o.ResumeDir, sid), strconv.Itoa(os.Getpid())+"-"+strconv.FormatInt(now.UnixNano(), 10)
	if os.MkdirAll(o.ResumeDir, 0o700) != nil || os.WriteFile(wait, []byte(token), 0o600) != nil {
		return
	}
	stale := func() bool {
		b, err := os.ReadFile(wait)
		return err != nil || string(b) != token
	}
	ro := o
	ro.Cfg.AutoResume = true
	var message bytes.Buffer
	if resume.Run(bytes.NewReader(ev), resume.Options{Hook: ro, Dir: o.ResumeDir, Stderr: &message, Stale: stale, Now: o.Now, Sleep: sleep}) != resume.ExitWake {
		return
	}
	_ = os.Remove(wait)
	if err := Queue(id, strings.TrimSpace(message.String())); err != nil {
		o.Log.Printf("codex queue : %v", err)
	}
}

func waitFile(dir, sid string) string { return filepath.Join(dir, sid+".wait") }
