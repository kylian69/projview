// Package codex adapte les hooks Codex CLI au protocole de projview.
// Aucune transcription, réponse d'outil ou donnée MCP brute n'est copiée.
package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/kylian69/projview/client/internal/hook"
	"github.com/kylian69/projview/client/internal/permission"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/redact"
)

var validID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,122}$")

// TerminalEnv est posée par `projview codex` pour son seul processus Codex.
const TerminalEnv = "PROJVIEW_CODEX_TERMINAL"

// Run envoie d'abord l'événement pour que la session existe avant la demande.
// La permission ne transite jamais par la file de rejeu.
func Run(in io.Reader, out io.Writer, o hook.Options, remote bool) {
	defer func() { _ = recover() }()
	if os.Getenv("PROJVIEW_DISABLE") == "1" {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(in, hook.MaxInput+1))
	if err != nil || len(raw) > hook.MaxInput {
		return
	}
	var src map[string]any
	if json.Unmarshal(raw, &src) != nil {
		return
	}
	id, cwd := hookdata.Str(src, "session_id"), hookdata.Str(src, "cwd")
	if !validID.MatchString(id) || !filepath.IsAbs(cwd) || o.Cfg.Excluded(cwd) {
		return
	}
	if root, err := filepath.EvalSymlinks(cwd); err == nil && o.Cfg.Excluded(root) {
		return
	}
	name := hookdata.Str(src, "hook_event_name")
	if name == "PostModelRequest" {
		o.Transcripts, o.Snapshots = nil, nil
		modelRequest(src, id, cwd, o)
		return
	}
	dst := map[string]any{"hook_event_name": name, "cwd": cwd, "session_id": "codex-" + id}
	for _, k := range []string{"model", "permission_mode", "turn_id"} {
		if v := hookdata.Str(src, k); v != "" {
			dst[k] = v
		}
	}
	getenv := o.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	terminal := getenv(TerminalEnv) == "1"
	ask := false
	var askInput map[string]any // entrée montrée dans la demande, si elle diffère de l'événement
	switch name {
	case "SessionStart":
		dst["source"] = hookdata.Str(src, "source")
	case "UserPromptSubmit":
		dst["prompt"] = hookdata.Str(src, "prompt")
	case "PreToolUse", "PostToolUse", "PermissionRequest":
		tool := hookdata.Str(src, "tool_name")
		if tool == "" {
			return
		}
		dst["tool_name"] = tool
		input, _ := src["tool_input"].(map[string]any)
		if tool == "Bash" {
			cmd := hookdata.Str(input, "command")
			dst["tool_input"] = map[string]string{"command": cmd}
			ask = reviewable(cmd, input)
		}
		if tool == "apply_patch" {
			patch := hookdata.Str(input, "command")
			files, complete := patchFiles(o.Cfg, cwd, patch)
			sent := patchInput(files, patch)
			dst["tool_input"] = sent
			if name == "PermissionRequest" && complete && len(files) > 0 {
				askInput, ask = reviewablePatch(patch, input, sent)
			}
		}
		ask = ask && remote && name == "PermissionRequest" && len(cwd) <= 1024 && redact.String(cwd) == cwd
	case "Interrupt":
		dst["hook_event_name"] = "Stop"
	case "SessionEnd":
		o.Snapshots = nil
		dst["reason"] = hookdata.Str(src, "reason")
	case "Stop", "PreCompact", "PostCompact", "SubagentStart", "SubagentStop":
	default:
		return
	}
	data, err := json.Marshal(dst)
	if err != nil {
		return
	}
	var path string
	if o.Transcripts != nil || name == "PermissionRequest" {
		path = rollout(hookdata.Str(src, "transcript_path"), id)
		if path != "" && o.Cfg.Excluded(path) {
			path = ""
		}
	}
	if name == "PermissionRequest" {
		review := readTurn(path, id, src)
		if review.automatic() {
			// Même sans partage, cet événement déclencherait une fausse
			// attente et une alerte Discord. Codex décide seul.
			return
		}
		if !terminal {
			ask = ask && o.Cfg.CodexShared && o.Cfg.Permissions && review.shared()
		}
	}
	if o.Transcripts != nil {
		o.LocalTranscript = path
		if path == "" {
			o.Transcripts = nil
		}
		o.SettleQuiet, o.SettleMax = 100*time.Millisecond, 400*time.Millisecond
	}
	hook.Run(bytes.NewReader(data), o)
	if ask {
		if askInput != nil {
			dst["tool_input"] = askInput
			if data, err = json.Marshal(dst); err != nil {
				return
			}
		}
		permission.Run(bytes.NewReader(data), permission.Options{Hook: o, Stdout: out})
	}
}

// Seule une commande intégralement affichable peut être validée à distance.
// Une nouvelle forme de demande reste locale jusqu'à vérification du contrat.
func reviewable(cmd string, input map[string]any) bool {
	if strings.TrimSpace(cmd) == "" || len(cmd) > hookdata.MaxString || redact.String(cmd) != cmd || strings.Contains(cmd, redact.Mask) {
		return false
	}
	for k := range input {
		if k != "command" && k != "description" {
			return false
		}
	}
	return !strings.ContainsFunc(cmd, hiddenRune)
}

// hiddenRune repère les caractères qui rendraient l'affichage trompeur.
func hiddenRune(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t' || unicode.Is(unicode.Cf, r)
}

// N'accepter que la trace régulière de cette session sous CODEX_HOME/sessions.
func rollout(path, id string) string {
	if !filepath.IsAbs(path) || !strings.HasPrefix(filepath.Base(path), "rollout-") || !strings.HasSuffix(path, "-"+id+".jsonl") {
		return ""
	}
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(user, ".codex")
	}
	root := filepath.Join(home, "sessions")
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != filepath.Clean(path) {
		return ""
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return resolved
}
