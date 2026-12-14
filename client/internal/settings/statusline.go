package settings

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// StatusCommand renvoie la commande de barre d'état pour l'exécutable donné ;
// wrap est la commande de la barre existante, enveloppée (D22).
func StatusCommand(exe, wrap string, opts ...Options) string {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	c := `"` + exe + `" statusline`
	if opt.Windows {
		c = `"` + strings.ReplaceAll(exe, `\`, "/") + `" statusline`
		if opt.PowerShell {
			c = "& " + c
		}
	}
	if wrap != "" {
		c += " --wrap-b64 " + base64.RawURLEncoding.EncodeToString([]byte(wrap))
	}
	return c
}

// IsStatusCommand reconnaît une commande de barre d'état installée par
// projview et renvoie la commande enveloppée éventuelle.
func IsStatusCommand(cmd string) (ours bool, wrap string) {
	c := strings.TrimSpace(cmd)
	i := strings.Index(c, `" statusline`)
	if i < 0 || !strings.Contains(c[:i], "projview") {
		return false, ""
	}
	rest := strings.TrimSpace(c[i+len(`" statusline`):])
	if rest == "" {
		return true, ""
	}
	arg, ok := strings.CutPrefix(rest, "--wrap-b64 ")
	if !ok {
		return false, ""
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(arg))
	if err != nil {
		return false, ""
	}
	return true, string(b)
}

// DecodeWrap décode l'argument de --wrap-b64.
func DecodeWrap(arg string) (string, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(arg))
	return string(b), err
}

func jsonString(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// mergeStatusLine installe ou retire la barre d'état projview dans root ;
// renvoie true si root a changé.
func mergeStatusLine(root *object, exe string, install bool, opt Options) (bool, error) {
	raw, present := root.get("statusLine")
	var sl *object
	var cmd, typ string
	if present {
		var err error
		if sl, err = parseObject(raw); err != nil {
			return false, fmt.Errorf("clé statusLine illisible : %w", err)
		}
		if v, ok := sl.get("command"); ok {
			_ = json.Unmarshal(v, &cmd)
		}
		if v, ok := sl.get("type"); ok {
			_ = json.Unmarshal(v, &typ)
		}
	}
	ours, wrap := IsStatusCommand(cmd)
	if install {
		switch {
		case !present:
			sl = &object{}
			sl.set("type", jsonString("command"))
		case ours:
			// mise à jour du chemin, barre enveloppée conservée
		case typ != "command" || strings.TrimSpace(cmd) == "":
			return false, fmt.Errorf("statusLine de type %q non pris en charge : utilisez --no-statusline", typ)
		default:
			wrap = cmd
		}
		sl.set("command", jsonString(StatusCommand(exe, wrap, opt)))
		root.set("statusLine", sl.marshal())
		return true, nil
	}
	if !ours {
		return false, nil
	}
	if wrap == "" {
		root.remove("statusLine")
	} else {
		sl.set("command", jsonString(wrap))
		root.set("statusLine", sl.marshal())
	}
	return true, nil
}
