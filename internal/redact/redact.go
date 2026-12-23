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
	// hint est un texte, en minuscules, toujours présent quand re correspond :
	// sans lui, l'expression n'est pas essayée (le hook doit rester rapide).
	// Vide : toujours essayée.
	hint string
}

// Noms de clés qui désignent un secret : token, secret, password, passwd,
// api_key, apikey, access_key, private_key, client_secret, credential(s),
// passphrase, mot_de_passe, mdp, et pass ou pwd en fin de nom après un séparateur (DB_PASS, MYSQL_PWD).
// PWD seul (dossier courant), OLDPWD, bypass, compass et author ne sont
// volontairement pas couverts.
const secretName = `(?:[A-Za-z0-9_.-]*(?:token|secret|passw(?:or)?d|passphrase|mot_de_passe|api[_-]?key|access[_-]?key|private[_-]?key|credentials?)[A-Za-z0-9_.-]*|[A-Za-z0-9.-]*[A-Za-z0-9][_.-](?:pass|pwd)|(?:[A-Za-z0-9_.-]*[_.-])?mdp)` //nolint:gosec // motif de détection, pas un secret

// Valeur donnée à une option de commande, entre guillemets ou non. Une
// référence ($VAR, "$VAR", $(commande)) n'est pas un secret : elle reste
// lisible, et la commande reste autorisable à distance.
const cliValue = `(?:"[^"$\n][^"\n]*"|'[^'\n]+'|[^\s"'|;&$-][^\s"'|;&]*)`

var rules = []rule{
	// Blocs de clé privée PEM (RSA, EC, OPENSSH, PGP…), sur plusieurs lignes.
	{regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`), Mask, "private key"},
	// En-tête Authorization (Bearer, Basic, jeton brut).
	{regexp.MustCompile(`(?i)(?P<pre>\bauthorization\s*[:=]\s*"?(?:bearer|basic|token)?\s*)[^\s"',;]+`), "${pre}" + Mask, "authorization"},
	// Bearer isolé (par ex. « -H 'Bearer xyz' »).
	{regexp.MustCompile(`(?i)(?P<pre>\bbearer\s+)[A-Za-z0-9._~+/=-]{8,}`), "${pre}" + Mask, "bearer"},
	// URL avec identifiants : scheme://user:motdepasse@hôte.
	{regexp.MustCompile(`(?P<pre>[a-zA-Z][a-zA-Z0-9+.-]*://[^\s:/@]+:)[^\s@/]+(?P<post>@)`), "${pre}" + Mask + "${post}", "://"},
	// Jetons à préfixe reconnaissable.
	{regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b`), Mask, "gh"},
	{regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`), Mask, "github_pat_"},
	{regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}\b`), Mask, "glpat-"},
	{regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}\b`), Mask, "sk-"},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), Mask, ""},
	{regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}\b`), Mask, "xox"},
	{regexp.MustCompile(`\bhv[sbr]\.[A-Za-z0-9_-]{20,}\b`), Mask, "hv"},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), Mask, "aiza"},
	{regexp.MustCompile(`https://(?:(?:ptb|canary)\.)?discord(?:app)?\.com/api/(?:v\d+/)?webhooks/\d+/[A-Za-z0-9_-]+`), "https://discord.com/api/webhooks/" + Mask, "/webhooks/"},
	{regexp.MustCompile(`https://hooks\.slack\.com/services/[A-Za-z0-9/_-]+`), "https://hooks.slack.com/services/" + Mask, "hooks.slack.com"},
	// JWT (en-tête et charge utile commencent par « {" », soit eyJ en base64).
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), Mask, "eyj"},
	// Stripe, npm, PyPI.
	{regexp.MustCompile(`\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}\b`), Mask, "k_"},
	{regexp.MustCompile(`\bwhsec_[A-Za-z0-9]{24,}\b`), Mask, "whsec_"},
	{regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`), Mask, "npm_"},
	{regexp.MustCompile(`\bpypi-AgE[A-Za-z0-9_-]{50,}`), Mask, "pypi-"},
	// Clé age, jeton de tunnel Cloudflare (JSON {"a":"… en base64, sans point),
	// DigitalOcean, Tailscale, Docker Hub, Hugging Face.
	{regexp.MustCompile(`\bAGE-SECRET-KEY-1[0-9A-Z]{20,}\b`), Mask, "age-secret"},
	{regexp.MustCompile(`\beyJhIjoi[A-Za-z0-9+/_-]{40,}=*`), Mask, "eyjhijoi"},
	{regexp.MustCompile(`\bdop_v1_[a-f0-9]{64}\b`), Mask, "dop_v1_"},
	{regexp.MustCompile(`\btskey-[a-z]+-[A-Za-z0-9-]{16,}`), Mask, "tskey-"},
	{regexp.MustCompile(`\bdckr_pat_[A-Za-z0-9_-]{20,}`), Mask, "dckr_pat_"},
	{regexp.MustCompile(`\bhf_[A-Za-z0-9]{30,}\b`), Mask, "hf_"},
	// Adresse signée (Azure, S3).
	{regexp.MustCompile(`(?i)(?P<pre>[?&](?:sig|signature|x-amz-signature)=)[^\s"'&]{16,}`), "${pre}" + Mask, "sig"},
	// Cookies : en-têtes Cookie et Set-Cookie, puis curl -b nom=valeur.
	{regexp.MustCompile(`(?i)(?P<pre>\b(?:set-)?cookie\s*:\s*[^\s"'=;]+=)[^\n"']+`), "${pre}" + Mask, "cookie"},
	{regexp.MustCompile(`(?P<pre>\bcurl\b[^\n|;&]*?\s(?:-b|--cookie)[\s=]*["'][^\s"'=;]+=)[^\n"']+`), "${pre}" + Mask, "curl"},
	{regexp.MustCompile(`(?P<pre>\bcurl\b[^\n|;&]*?\s(?:-b|--cookie)[\s=]*[^\s"'=;|&]+=)[^\s"'|;&$][^\s"'|;&]*`), "${pre}" + Mask, "curl"},
	// Option suivie d'une espace puis de la valeur : --password valeur,
	// --token "valeur". --password-file /chemin ne correspond pas.
	{regexp.MustCompile(`(?i)(?P<pre>(?:^|[\s"'])--(?:password|passwd|pass|token|auth-token|secret|client-secret|api-key|apikey|api_key|access-key)\s+)(?:"[^"\n]*"|'[^'\n]*'|[^\s"'-][^\s"']*)`), "${pre}" + Mask, "--"},
	// Mot de passe collé à -p pour les clients MySQL (-pS3cret ; -P est le port).
	{regexp.MustCompile(`(?P<pre>\b(?:mysql|mariadb|mysqldump|mysqladmin)\b[^\n|;&]*?\s-p)[^\s"'|;&]+`), "${pre}" + Mask, "-p"},
	// curl -u utilisateur:motdepasse.
	{regexp.MustCompile(`(?P<pre>\bcurl\b[^\n|;&]*?\s(?:-u|--user)\s*["']?[^\s:"']+:)[^\s"'|;&]+`), "${pre}" + Mask, "curl"},
	// Mot de passe donné à sshpass, docker login (et proches), redis-cli, openssl.
	{regexp.MustCompile(`(?P<pre>\bsshpass\b[^\n|;&]*?\s-p\s*)` + cliValue), "${pre}" + Mask, "sshpass"},
	{regexp.MustCompile(`(?P<pre>\b(?:docker|podman|buildah|skopeo|helm\s+registry)\s+login\b[^\n|;&]*?\s-p\s*)` + cliValue), "${pre}" + Mask, "login"},
	{regexp.MustCompile(`(?P<pre>\bredis-cli\b[^\n|;&]*?\s-a\s*)` + cliValue), "${pre}" + Mask, "redis-cli"},
	{regexp.MustCompile(`(?P<pre>\bopenssl\b[^\n|;&]*?\s-[kK]\s+)` + cliValue), "${pre}" + Mask, "openssl"},
	{regexp.MustCompile(`(?P<pre>\s-pass(?:in|out)?\s+["']?pass:)[^\s"'|;&$][^\s"'|;&]*`), "${pre}" + Mask, "pass:"},
	// Secret écrit en clair puis passé à --password-stdin.
	{regexp.MustCompile(`(?P<pre>\b(?:echo|printf)\s+(?:-n\s+)?(?:["']?%s["']?\s+)?)` + cliValue + `(?P<post>\s*\|[^\n|;&]*--password-stdin\b)`), "${pre}" + Mask + "${post}", "--password-stdin"},
	// Ancien format des jetons Vault (s.…), trop court pour être cherché partout.
	{regexp.MustCompile(`(?P<pre>\bvault\s+login\s+)s\.[A-Za-z0-9]{20,}`), "${pre}" + Mask, "vault"},
	// Code PIN annoncé dans un texte (« PIN : 123456 », « le PIN est 123456 »).
	{regexp.MustCompile(`(?i)(?P<pre>\bpin\s*(?:est|is|:|=)\s*)\d{4,8}\b`), "${pre}" + Mask, "pin"},
}

// vault kv put chemin clé=valeur… : toutes les valeurs, quel que soit le nom
// de la clé. clé=@fichier, clé=- et clé=$VAR ne contiennent pas le secret.
var (
	vaultPutRe  = regexp.MustCompile(`\bvault\s+kv\s+(?:put|patch)\b[^\n|;&]*`)
	vaultPairRe = regexp.MustCompile(`(\s[A-Za-z0-9_][A-Za-z0-9_.-]*=)(?:"[^"$\n][^"\n]*"|'[^'\n]+'|[^\s"'@$-][^\s"']*)`)
)

// Mot de passe annoncé dans une phrase (« le mot de passe est … »). La valeur
// n'est masquée que si elle ressemble à un secret, sinon « le mot de passe est
// demandé » deviendrait illisible.
var proseRe = regexp.MustCompile("(?i)(\\b(?:mot de passe|password|passphrase|mdp)\\s*(?:est|is|:|=)\\s*[\"'`«]?\\s?)([^\\s\"'`»]{6,})")

// isReference reconnaît une valeur qui ne contient pas le secret lui-même :
// gabarit Ansible ou Helm, option « credentials » de fetch.
func isReference(name, v string) bool {
	if strings.HasPrefix(v, "{{") {
		return true
	}
	return strings.EqualFold(name, "credentials") && (v == "same-origin" || v == "include" || v == "omit")
}

func looksSecret(v string) bool {
	return !strings.HasPrefix(v, "$") && !strings.HasPrefix(v, "/") && strings.ContainsAny(v, "0123456789!@#$%^&*+=?_")
}

// Affectations nom=valeur ou nom: valeur dont le nom désigne un secret
// (fichiers .env, YAML, lignes de commande, JSON aplati), y compris sur une
// ligne ajoutée d'un diff (« +DB_PASS=… »). Une valeur entre guillemets est
// prise en entier, espaces compris.
var assignRe = regexp.MustCompile(`(?im)(?:^\+?|[\s"'{,;&?]|--)(` + secretName + `)(\\?["']?\s*[:=]\s*)("[^\s"][^"\n]{2,}"|'[^\s'][^'\n]{2,}'|\\?["']?(?:[^\s"',;&\\]|\\[^\s"']){3,})`)

// secretWords : tout nom reconnu par secretName et toute phrase reconnue par
// proseRe contient l'un de ces mots (vault : vaultPutRe).
var secretWords = []string{"token", "secret", "pass", "pwd", "mdp", "api", "access", "private", "credential", "vault"}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// String masque les secrets d'un texte.
func String(s string) string {
	if s == "" {
		return s
	}
	// Le masquage ne fait que retirer du texte : low reste valable ensuite.
	low := strings.ToLower(s)
	for _, r := range rules {
		if r.hint != "" && !strings.Contains(low, r.hint) {
			continue
		}
		s = r.re.ReplaceAllString(s, r.repl)
	}
	if !containsAny(low, secretWords) {
		return s
	}
	s = vaultPutRe.ReplaceAllStringFunc(s, func(m string) string {
		return vaultPairRe.ReplaceAllString(m, "${1}"+Mask)
	})
	s = assignRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := assignRe.FindStringSubmatch(m)
		name, value := sub[1], sub[3]
		// Les guillemets restent en place autour du masque.
		inner := strings.TrimLeft(value, "\\\"'")
		open := value[:len(value)-len(inner)]
		inner = strings.TrimRight(inner, "\"'")
		if !isSecretKey(name) || strings.HasPrefix(inner, Mask) || isReference(name, inner) {
			return m
		}
		end := value[len(open)+len(inner):]
		return m[:len(m)-len(value)] + open + Mask + end
	})
	return proseRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := proseRe.FindStringSubmatch(m)
		if strings.HasPrefix(sub[2], Mask) || !looksSecret(sub[2]) {
			return m
		}
		return sub[1] + Mask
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
	"tokens_in":                   true,
	"tokens_out":                  true,
	"tokenize":                    true,
	"tokenizer":                   true,
}

func isSecretKey(k string) bool {
	lk := strings.ToLower(k)
	if notSecretKeys[lk] || strings.HasSuffix(lk, "tokens") || strings.HasSuffix(lk, "_count") {
		return false
	}
	return secretKeyRe.MatchString(k)
}
