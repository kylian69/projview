// Package settings installe et retire les hooks projview dans
// ~/.claude/settings.json sans jamais écraser la configuration existante :
// l'ordre des clés et toutes les valeurs non concernées sont conservés, seules
// les entrées de projview sont ajoutées, mises à jour ou retirées.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Events est la liste des événements Claude Code envoyés à projview.
var Events = []string{
	"SessionStart", "SessionEnd", "UserPromptSubmit",
	"PreToolUse", "PostToolUse", "PostToolUseFailure",
	"PermissionRequest", "PermissionDenied", "Notification",
	"Stop", "StopFailure",
	"SubagentStart", "SubagentStop",
	"TaskCreated", "TaskCompleted",
	"PreCompact", "PostCompact",
}

// HookTimeout est le délai déclaré (secondes) ; il ne s'applique pas aux hooks
// asynchrones, mais borne l'appel si Claude Code ignorait async.
const HookTimeout = 10

// Command renvoie la commande de hook pour l'exécutable donné.
func Command(exe string) string {
	return `"` + exe + `" hook`
}

// ResumeCommand renvoie la commande du hook de reprise automatique (D32).
func ResumeCommand(exe string) string {
	return `"` + exe + `" resume-wait`
}

// ResumeTimeout (secondes) borne l'attente de la levée d'une limite : 25 h,
// au-delà des 24 h que resume-wait accepte d'attendre. Claude Code applique ce
// délai aux hooks asyncRewake (essai du 12/12/2026 : 90 000 s accepté).
const ResumeTimeout = 90000

// IsProjviewCommand reconnaît une commande de hook installée par projview.
func IsProjviewCommand(cmd string) bool {
	c := strings.TrimSpace(cmd)
	return strings.Contains(c, "projview") && (strings.HasSuffix(c, " hook") || strings.HasSuffix(c, " resume-wait") ||
		strings.HasSuffix(c, " permission"))
}

// isOurEntry reconnaît un hook projview, en forme shell (command seule) ou en
// forme exécutable (command + args, installée sous Windows).
func isOurEntry(cmd string, args []string) bool {
	if len(args) == 0 {
		return IsProjviewCommand(cmd)
	}
	return len(args) == 1 && (args[0] == "hook" || args[0] == "resume-wait" || args[0] == "permission") &&
		strings.Contains(strings.ToLower(cmd), "projview")
}

// hookCommand renvoie command et args d'un hook projview. Sous Windows, la
// forme exécutable ne passe par aucun shell : ni Git Bash (qui retire les \
// hors guillemets), ni PowerShell (qui refuse "chemin" argument).
func hookCommand(exe, sub string, opt Options) (string, []string) {
	if opt.Windows {
		return strings.ReplaceAll(exe, `\`, "/"), []string{sub}
	}
	return `"` + exe + `" ` + sub, nil
}

// --- objet JSON ordonné ---------------------------------------------------

type member struct {
	key string
	raw json.RawMessage
}

// object est un objet JSON dont l'ordre des clés est conservé.
type object struct{ members []member }

func parseObject(raw []byte) (*object, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("objet JSON attendu")
	}
	o := &object{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		o.members = append(o.members, member{key, v})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("contenu inattendu après l'objet JSON")
	}
	return o, nil
}

func (o *object) get(key string) (json.RawMessage, bool) {
	for _, m := range o.members {
		if m.key == key {
			return m.raw, true
		}
	}
	return nil, false
}

func (o *object) set(key string, raw json.RawMessage) {
	for i, m := range o.members {
		if m.key == key {
			o.members[i].raw = raw
			return
		}
	}
	o.members = append(o.members, member{key, raw})
}

func (o *object) remove(key string) {
	for i, m := range o.members {
		if m.key == key {
			o.members = append(o.members[:i], o.members[i+1:]...)
			return
		}
	}
}

func (o *object) marshal() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range o.members {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(m.key)
		b.Write(k)
		b.WriteByte(':')
		b.Write(m.raw)
	}
	b.WriteByte('}')
	return b.Bytes()
}

// --- fusion ---------------------------------------------------------------

type hookEntry struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Async   bool     `json:"async"`
	Timeout int      `json:"timeout"`
}

type group struct {
	Hooks []hookEntry `json:"hooks"`
}

type resumeEntry struct {
	Type        string   `json:"type"`
	Command     string   `json:"command"`
	Args        []string `json:"args,omitempty"`
	AsyncRewake bool     `json:"asyncRewake"`
	Timeout     int      `json:"timeout"`
}

// permissionEntry est le hook synchrone de réponse aux autorisations (D36) :
// ni async ni asyncRewake, puisqu'il rend une décision.
type permissionEntry struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Timeout int      `json:"timeout"`
}

type permissionGroup struct {
	Hooks []permissionEntry `json:"hooks"`
}

// PermissionTimeout (secondes) est le délai déclaré du hook de réponse aux
// autorisations : un peu au-delà des 10 min d'attente de projview permission.
const PermissionTimeout = 660

type resumeGroup struct {
	Matcher string        `json:"matcher"`
	Hooks   []resumeEntry `json:"hooks"`
}

func encode(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return bytes.TrimSpace(b.Bytes())
}

func ourGroup(exe string, opt Options) json.RawMessage {
	cmd, args := hookCommand(exe, "hook", opt)
	return encode(group{Hooks: []hookEntry{{Type: "command", Command: cmd, Args: args, Async: true, Timeout: HookTimeout}}})
}

// ourGroups renvoie les groupes projview d'un événement : le hook d'envoi et,
// pour StopFailure, le hook de reprise après une limite d'usage (D32).
func ourGroups(ev, exe string, opt Options) []json.RawMessage {
	out := []json.RawMessage{ourGroup(exe, opt)}
	if ev == "StopFailure" && !opt.NoResume {
		cmd, args := hookCommand(exe, "resume-wait", opt)
		out = append(out, encode(resumeGroup{Matcher: "rate_limit", Hooks: []resumeEntry{{
			Type: "command", Command: cmd, Args: args, AsyncRewake: true, Timeout: ResumeTimeout}}}))
	}
	if ev == "PermissionRequest" && opt.Permissions {
		cmd, args := hookCommand(exe, "permission", opt)
		out = append(out, encode(permissionGroup{Hooks: []permissionEntry{{
			Type: "command", Command: cmd, Args: args, Timeout: PermissionTimeout}}}))
	}
	return out
}

// isOurGroup indique si le groupe ne contient que des hooks projview.
func isOurGroup(raw json.RawMessage) (ours bool, hasOurs bool) {
	var g struct {
		Hooks []struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"hooks"`
	}
	if json.Unmarshal(raw, &g) != nil || len(g.Hooks) == 0 {
		return false, false
	}
	ours = true
	for _, h := range g.Hooks {
		if isOurEntry(h.Command, h.Args) {
			hasOurs = true
		} else {
			ours = false
		}
	}
	return ours, hasOurs
}

// removeOurs retire les hooks projview d'un groupe ; renvoie le groupe modifié
// et false s'il ne contient plus aucun hook.
func removeOurs(raw json.RawMessage) (json.RawMessage, bool, error) {
	g, err := parseObject(raw)
	if err != nil {
		return nil, false, err
	}
	hooksRaw, ok := g.get("hooks")
	if !ok {
		return raw, true, nil
	}
	var hooks []json.RawMessage
	if err := json.Unmarshal(hooksRaw, &hooks); err != nil {
		return nil, false, err
	}
	kept := hooks[:0]
	for _, h := range hooks {
		var e struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		}
		if json.Unmarshal(h, &e) == nil && isOurEntry(e.Command, e.Args) {
			continue
		}
		kept = append(kept, h)
	}
	if len(kept) == 0 {
		return nil, false, nil
	}
	g.set("hooks", joinArray(kept))
	return g.marshal(), true, nil
}

func joinArray(items []json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, it := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(it)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// Options règle la fusion.
type Options struct {
	// StatusLine installe aussi la barre d'état projview (la désinstallation
	// la retire toujours).
	StatusLine bool
	// NoResume n'installe pas le hook de reprise automatique (D32).
	NoResume bool
	// Permissions installe le hook synchrone de réponse aux autorisations
	// depuis l'interface (D36) ; sans elle, un hook déjà installé est retiré.
	Permissions bool
	// Windows écrit les hooks en forme exécutable (command + args) et des
	// chemins à barres obliques, que Git Bash ne déforme pas.
	Windows bool
	// PowerShell : sous Windows sans Git Bash, Claude Code lance la barre
	// d'état avec PowerShell, qui demande l'opérateur d'appel &.
	PowerShell bool
}

// Merge renvoie le contenu de settings.json avec les hooks projview installés
// (install=true) ou retirés (install=false). original peut être vide (fichier absent).
func Merge(original []byte, exe string, install bool, opts ...Options) ([]byte, error) {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	if len(bytes.TrimSpace(original)) == 0 {
		original = []byte("{}")
	}
	root, err := parseObject(original)
	if err != nil {
		return nil, fmt.Errorf("settings.json illisible (aucune modification) : %w", err)
	}
	hooks := &object{}
	if raw, ok := root.get("hooks"); ok {
		if hooks, err = parseObject(raw); err != nil {
			return nil, fmt.Errorf("clé hooks illisible : %w", err)
		}
	}
	changedHooks := false
	if install {
		for _, ev := range Events {
			var groups []json.RawMessage
			if raw, ok := hooks.get(ev); ok {
				if err := json.Unmarshal(raw, &groups); err != nil {
					return nil, fmt.Errorf("hooks.%s illisible : %w", ev, err)
				}
			}
			placed := false
			var out []json.RawMessage
			for _, g := range groups {
				ours, hasOurs := isOurGroup(g)
				switch {
				case ours && !placed:
					out = append(out, ourGroups(ev, exe, opt)...) // mise à jour du chemin
					placed = true
				case ours:
					// doublon : retiré
				case hasOurs:
					// groupe mixte : on retire notre hook, le reste est gardé
					g2, keep, err := removeOurs(g)
					if err != nil {
						return nil, err
					}
					if keep {
						out = append(out, g2)
					}
				default:
					out = append(out, g)
				}
			}
			if !placed {
				out = append(out, ourGroups(ev, exe, opt)...)
			}
			hooks.set(ev, joinArray(out))
			changedHooks = true
		}
	} else {
		for _, m := range append([]member(nil), hooks.members...) {
			var groups []json.RawMessage
			if json.Unmarshal(m.raw, &groups) != nil {
				continue // valeur inattendue : laissée telle quelle
			}
			var out []json.RawMessage
			touched := false
			for _, g := range groups {
				if _, hasOurs := isOurGroup(g); !hasOurs {
					out = append(out, g)
					continue
				}
				touched = true
				g2, keep, err := removeOurs(g)
				if err != nil {
					return nil, err
				}
				if keep {
					out = append(out, g2)
				}
			}
			if !touched {
				continue
			}
			changedHooks = true
			if len(out) == 0 {
				hooks.remove(m.key)
			} else {
				hooks.set(m.key, joinArray(out))
			}
		}
	}
	if changedHooks {
		if len(hooks.members) == 0 {
			root.remove("hooks")
		} else {
			root.set("hooks", hooks.marshal())
		}
	}
	// La désinstallation retire toujours la barre projview si elle est là.
	if opt.StatusLine || !install {
		if _, err := mergeStatusLine(root, exe, install, opt); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	if err := json.Indent(&out, root.marshal(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	// Rien ne change : renvoyer l'original tel quel (formatage compris).
	if normalized(original) == out.String() {
		return original, nil
	}
	// Fichier aux fins de ligne Windows : on les garde.
	if bytes.Contains(original, []byte("\r\n")) {
		return bytes.ReplaceAll(out.Bytes(), []byte("\n"), []byte("\r\n")), nil
	}
	return out.Bytes(), nil
}

func normalized(b []byte) string {
	var out bytes.Buffer
	if json.Indent(&out, bytes.TrimSpace(b), "", "  ") != nil {
		return ""
	}
	out.WriteByte('\n')
	return out.String()
}

// Write sauvegarde le fichier existant (settings.json.bak-AAAAMMJJ-HHMMSS,
// droits 600) puis écrit le nouveau contenu de façon atomique ; renvoie le
// chemin de la sauvegarde (vide si le fichier n'existait pas).
func Write(path string, original, updated []byte, now time.Time) (string, error) {
	mode := os.FileMode(0o600)
	backup := ""
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
		b, err := writeBackup(path+".bak-"+now.Format("20060102-150405"), original)
		if err != nil {
			return "", fmt.Errorf("sauvegarde impossible (aucune modification) : %w", err)
		}
		backup = b
	} else if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.json")
	if err != nil {
		return backup, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(updated); err != nil {
		_ = tmp.Close()
		return backup, err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return backup, err
	}
	if err := tmp.Close(); err != nil {
		return backup, err
	}
	return backup, os.Rename(tmp.Name(), path)
}

// writeBackup crée la sauvegarde sans jamais en écraser une autre : si le nom
// existe déjà (deux écritures dans la même seconde), un suffixe -2, -3… est ajouté.
func writeBackup(base string, data []byte) (string, error) {
	for i := 1; i <= 100; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			return "", err
		}
		return name, f.Close()
	}
	return "", errors.New("trop de sauvegardes portant le même horodatage")
}

// HasPermissionHook indique si settings.json contient déjà le hook de
// réponse aux autorisations de projview.
func HasPermissionHook(original []byte) bool {
	var m struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if json.Unmarshal(original, &m) != nil {
		return false
	}
	for _, g := range m.Hooks["PermissionRequest"] {
		for _, h := range g.Hooks {
			if isOurEntry(h.Command, h.Args) && (strings.HasSuffix(strings.TrimSpace(h.Command), " permission") ||
				(len(h.Args) == 1 && h.Args[0] == "permission")) {
				return true
			}
		}
	}
	return false
}
