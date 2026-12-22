package codex

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/redact"
)

// En-têtes de fichier du format apply_patch. Les lignes de contenu commencent
// par « + », « - », « @ » ou une espace : elles ne peuvent pas les imiter.
var patchHeaders = []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "}

// patchFiles renvoie les fichiers touchés par un patch (100 au plus), sans
// ceux d'un dossier exclu ; complete est faux si l'un d'eux a été écarté.
func patchFiles(cfg config.Config, cwd, patch string) (files []string, complete bool) {
	complete = true
	for line := range strings.Lines(patch) {
		line = strings.TrimRight(line, "\r\n")
		for _, h := range patchHeaders {
			p, ok := strings.CutPrefix(line, h)
			if p = strings.TrimSpace(p); !ok || p == "" || slices.Contains(files, p) {
				continue
			}
			abs := p
			switch {
			case filepath.IsAbs(abs):
			case os.IsPathSeparator(p[0]):
				// Windows : « /x » part de la racine du lecteur, pas du dossier.
				abs = filepath.VolumeName(cwd) + p
			default:
				abs = filepath.Join(cwd, p)
			}
			if len(files) >= hookdata.MaxItems || excluded(cfg, abs) {
				complete = false
				continue
			}
			files = append(files, p)
		}
	}
	return files, complete
}

// excluded suit aussi les liens symboliques du dossier du fichier.
func excluded(cfg config.Config, path string) bool {
	if cfg.Excluded(path) {
		return true
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	return err == nil && cfg.Excluded(filepath.Join(dir, filepath.Base(path)))
}

// patchInput est ce que projview reçoit d'un patch : les fichiers et une
// empreinte, qui relie la demande d'autorisation à sa fin. Jamais le contenu.
func patchInput(files []string, patch string) map[string]any {
	sum := sha256.Sum256([]byte(patch))
	list := make([]any, len(files))
	for i, f := range files {
		list[i] = f
	}
	return map[string]any{"files": list, "patch_sha256": hex.EncodeToString(sum[:])}
}

// reviewablePatch ajoute le patch entier à l'entrée d'une demande, découpé en
// morceaux que le serveur garde tels quels. ok est faux si Kylian ne verrait
// pas exactement ce que Codex va appliquer : la décision reste alors à Codex.
func reviewablePatch(patch string, input, sent map[string]any) (map[string]any, bool) {
	if !reviewableText(patch) || !reviewableText(patchBody(patch)) || !utf8.ValidString(patch) {
		return nil, false
	}
	for k := range input {
		if k != "command" && k != "description" {
			return nil, false
		}
	}
	var chunks []any
	var cur strings.Builder
	for line := range strings.Lines(patch) {
		if len(line) > hookdata.MaxString {
			return nil, false
		}
		if cur.Len()+len(line) > hookdata.MaxString {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		cur.WriteString(line)
	}
	chunks = append(chunks, cur.String())
	out := map[string]any{"patch": chunks}
	for k, v := range sent {
		out[k] = v
	}
	// Même réduction et même masquage que le serveur : rien ne doit changer.
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > hookdata.MaxToolInput {
		return nil, false
	}
	ev, _, err := hookdata.Prepare([]byte(`{"tool_input":` + string(raw) + `}`))
	if err != nil {
		return nil, false
	}
	after, err := json.Marshal(ev["tool_input"])
	return out, err == nil && string(after) == string(raw)
}

// patchBody retire le préfixe de diff de chaque ligne : collé à un nom ou à
// une option, il peut cacher un secret au masquage.
func patchBody(patch string) string {
	var b strings.Builder
	for line := range strings.Lines(patch) {
		if strings.ContainsRune("+- ", rune(line[0])) {
			line = line[1:]
		}
		b.WriteString(line)
	}
	return b.String()
}

func reviewableText(s string) bool {
	return strings.TrimSpace(s) != "" && redact.String(s) == s && !strings.Contains(s, redact.Mask) &&
		!strings.ContainsFunc(s, hiddenRune)
}
