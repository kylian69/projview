// Package redact masque les secrets dans le texte et dans le JSON.
//
// Il est utilisé par le client avant l'envoi et par le serveur à l'ingestion.
// Le masquage remplace la valeur secrète par Mask et garde le contexte
// (nom de variable, en-tête) pour que l'événement reste lisible.
package redact

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Mask remplace toute valeur secrète.
const Mask = "[MASQUÉ]"

type rule struct {
	re *regexp.Regexp
	// repl est passé à ReplaceAllString : ${pre} garde le contexte.
	repl string
}

// Noms de clés qui désignent un secret : token, secret, password, passwd,
// api_key, apikey, access_key, private_key, client_secret, credential(s), et
// pass ou pwd en fin de nom après un séparateur (DB_PASS, MYSQL_PWD).
// PWD seul (dossier courant), OLDPWD, bypass, compass et author ne sont
// volontairement pas couverts.
const secretName = `(?:[A-Za-z0-9_.-]*(?:token|secret|passw(?:or)?d|api[_-]?key|access[_-]?key|private[_-]?key|credentials?)[A-Za-z0-9_.-]*|[A-Za-z0-9.-]*[A-Za-z0-9][_.-](?:pass|pwd))` //nolint:gosec // motif de détection, pas un secret

var rules = []rule{
	// Blocs de clé privée PEM (RSA, EC, OPENSSH, PGP…), sur plusieurs lignes.
	{regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`), Mask},
	// En-tête Authorization (Bearer, Basic, jeton brut).
	{regexp.MustCompile(`(?i)(?P<pre>\bauthorization\s*[:=]\s*"?(?:bearer|basic|token)?\s*)[^\s"',;]+`), "${pre}" + Mask},
	// Bearer isolé (par ex. « -H 'Bearer xyz' »).
	{regexp.MustCompile(`(?i)(?P<pre>\bbearer\s+)[A-Za-z0-9._~+/=-]{8,}`), "${pre}" + Mask},
	// URL avec identifiants : scheme://user:motdepasse@hôte.
	{regexp.MustCompile(`(?P<pre>[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]+:)[^\s@/]+(?P<post>@)`), "${pre}" + Mask + "${post}"},
	// Jetons à préfixe reconnaissable.
	{regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`), Mask},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`), Mask},
	{regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}\b`), Mask},
	{regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}\b`), Mask},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), Mask},
	{regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}\b`), Mask},
	{regexp.MustCompile(`\bhv[sbr]\.[A-Za-z0-9_-]{20,}\b`), Mask},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), Mask},
	{regexp.MustCompile(`https://discord(?:app)?\.com/api/webhooks/\d+/[A-Za-z0-9_-]+`), "https://discord.com/api/webhooks/" + Mask},
	{regexp.MustCompile(`https://hooks\.slack\.com/services/[A-Za-z0-9/_-]+`), "https://hooks.slack.com/services/" + Mask},
	// JWT (en-tête et charge utile commencent par « {" », soit eyJ en base64).
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), Mask},
	// Stripe, npm, PyPI.
	{regexp.MustCompile(`\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}\b`), Mask},
	{regexp.MustCompile(`\bwhsec_[A-Za-z0-9]{24,}\b`), Mask},
	{regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`), Mask},
	{regexp.MustCompile(`\bpypi-AgE[A-Za-z0-9_-]{50,}`), Mask},
	// Option suivie d'une espace puis de la valeur : --password valeur,
	// --token "valeur". --password-file /chemin ne correspond pas.
	{regexp.MustCompile(`(?i)(?P<pre>(?:^|[\s"'])--(?:password|passwd|pass|token|auth-token|secret|client-secret|api-key|apikey|api_key|access-key)\s+)(?:"[^"\n]*"|'[^'\n]*'|[^\s"'-][^\s"']*)`), "${pre}" + Mask},
	// Mot de passe collé à -p pour les clients MySQL (-pS3cret ; -P est le port).
	{regexp.MustCompile(`(?P<pre>\b(?:mysql|mariadb|mysqldump|mysqladmin)\b[^\n|;&]*?\s-p)[^\s"'|;&]+`), "${pre}" + Mask},
	// curl -u utilisateur:motdepasse.
	{regexp.MustCompile(`(?P<pre>\bcurl\b[^\n|;&]*?\s(?:-u|--user)\s*["']?[^\s:"']+:)[^\s"'|;&]+`), "${pre}" + Mask},
}

// Affectations nom=valeur ou nom: valeur dont le nom désigne un secret
// (fichiers .env, YAML, lignes de commande, JSON aplati), y compris sur une
// ligne ajoutée d'un diff (« +DB_PASS=… »).
var assignRe = regexp.MustCompile(`(?im)(?:^\+?|[\s"'{,;&?]|--)(` + secretName + `)("?\s*[:=]\s*"?)([^\s"',;&]{3,})`)

// String masque les secrets d'un texte.
func String(s string) string {
	if s == "" {
		return s
	}
	for _, r := range rules {
		s = r.re.ReplaceAllString(s, r.repl)
	}
	return assignRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := assignRe.FindStringSubmatch(m)
		name, value := sub[1], sub[3]
		if !isSecretKey(name) || value == Mask || strings.HasPrefix(value, Mask) {
			return m
		}
		return m[:len(m)-len(value)] + Mask
	})
}

// Value masque récursivement toutes les chaînes d'une valeur JSON décodée
// (map[string]any, []any, string…). Une clé dont le nom désigne un secret
// voit sa valeur entièrement masquée, quel que soit son type.
func Value(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSecretKey(k) {
				if val != nil && val != "" {
					t[k] = Mask
				}
				continue
			}
			t[k] = Value(val)
		}
		return t
	case []any:
		for i := range t {
			t[i] = Value(t[i])
		}
		return t
	case string:
		return String(t)
	default:
		return v
	}
}

// JSON masque un document JSON. Si le document est invalide, il est traité
// comme du texte.
func JSON(b []byte) []byte {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return []byte(String(string(b)))
	}
	out, err := json.Marshal(Value(v))
	if err != nil {
		return []byte(String(string(b)))
	}
	return out
}

var secretKeyRe = regexp.MustCompile(`(?i)^` + secretName + `$`)

// Clés qui contiennent « token » ou « auth » sans être des secrets :
// compteurs de tokens et champs de Claude Code.
var notSecretKeys = map[string]bool{
	"input_tokens":                true,
	"output_tokens":               true,
	"cache_creation_input_tokens": true,
	"cache_read_input_tokens":     true,
	"total_tokens":                true,
	"max_tokens":                  true,
	"tokens":                      true,
	"token_count":                 true,
	"context_tokens":              true,
}

func isSecretKey(k string) bool {
	lk := strings.ToLower(k)
	if notSecretKeys[lk] || strings.HasSuffix(lk, "tokens") || strings.HasSuffix(lk, "_count") {
		return false
	}
	return secretKeyRe.MatchString(k)
}
