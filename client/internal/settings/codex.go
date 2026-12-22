package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/kylian69/projview/client/internal/permission"
)

var codexEvents = []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "PostToolUse", "PermissionRequest", "Stop", "Interrupt", "SessionEnd", "PreCompact", "PostCompact", "SubagentStart", "SubagentStop", "PostModelRequest"}
var codexPath = regexp.MustCompile("^[a-zA-Z0-9_./ +@:-]+$")
var ownedCodex = regexp.MustCompile("^\"[a-zA-Z0-9_./ +@:-]+\" codex-hook( --permissions)?$")

// MergeCodex ne touche qu'aux groupes dédiés de hooks.json (VM Linux).
func MergeCodex(original []byte, exe string, install, remote bool) ([]byte, error) {
	if install && !codexPath.MatchString(exe) {
		return nil, errors.New("chemin de binaire Codex non pris en charge")
	}
	if len(bytes.TrimSpace(original)) == 0 {
		if !install {
			return original, nil
		}
		original = []byte("{}")
	}
	root, err := parseObject(original)
	if err != nil {
		return nil, err
	}
	hooks := &object{}
	if raw, ok := root.get("hooks"); ok {
		hooks, err = parseObject(raw)
		if err != nil {
			return nil, err
		}
	}
	for _, event := range codexEvents {
		var groups []json.RawMessage
		if raw, ok := hooks.get(event); ok {
			if err := json.Unmarshal(raw, &groups); err != nil {
				return nil, err
			}
		}
		var kept []json.RawMessage
		for _, g := range groups {
			var group struct {
				Hooks []struct {
					Command string
					Type    string
				}
				Matcher string
			}
			if err := json.Unmarshal(g, &group); err != nil {
				return nil, err
			}
			ours := false
			for _, h := range group.Hooks {
				if h.Type == "command" && ownedCodex.MatchString(h.Command) {
					if len(group.Hooks) != 1 || group.Matcher != "" {
						return nil, fmt.Errorf("groupe Codex personnalisé dans %s, fusion manuelle requise", event)
					}
					ours = true
				}
			}
			if !ours {
				kept = append(kept, g)
			}
		}
		if install {
			cmd := fmt.Sprintf("%q codex-hook", exe)
			handler := map[string]any{"type": "command", "async": true, "timeout": HookTimeout}
			switch event {
			case "PermissionRequest":
				if remote {
					cmd += " --permissions"
					delete(handler, "async")
					handler["timeout"] = permission.HookTimeout
				}
			case "PostModelRequest":
				// Attend la levée d'une limite si PROJVIEW_CODEX_AUTORESUME=1.
				handler["timeout"] = ResumeTimeout
			case "Interrupt":
				handler["timeout"] = 3
			case "SessionEnd":
				delete(handler, "async")
				handler["timeout"] = 3
			}
			handler["command"] = cmd
			kept = append(kept, encode(map[string]any{"hooks": []any{handler}}))
		}
		if len(kept) > 0 {
			hooks.set(event, joinArray(kept))
		} else if len(groups) > 0 {
			hooks.remove(event)
		}
	}
	if len(hooks.members) == 0 {
		root.remove("hooks")
	} else {
		root.set("hooks", hooks.marshal())
	}
	result := normalized(root.marshal())
	if normalized(original) == result {
		return original, nil
	}
	return []byte(result), nil
}
