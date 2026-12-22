package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

// Les faux secrets sont construits à l'exécution pour ne jamais ressembler,
// dans le dépôt, à un vrai jeton (et ne pas déclencher les scanners).
func fake(prefix string, n int) string {
	return prefix + strings.Repeat("x7Q", n/3+1)[:n]
}

func TestStringMasque(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		secret string // doit avoir disparu
		keep   string // doit rester (contexte)
	}{
		{"github classic", "push avec " + fake("ghp_", 36), fake("ghp_", 36), "push avec"},
		{"github fine-grained", "GH=" + fake("github_pat_", 60), fake("github_pat_", 60), ""},
		{"anthropic", "clé " + fake("sk-ant-", 40), fake("sk-ant-", 40), "clé"},
		{"openai", fake("sk-proj-", 40), fake("sk-proj-", 40), ""},
		{"aws", "AKIA" + "ABCDEFGHIJKLMNOP", "AKIAABCDEFGHIJKLMNOP", ""},
		{"slack", fake("xoxb-", 30), fake("xoxb-", 30), ""},
		{"vault", "VAULT_TOKEN " + fake("hvs.", 30), fake("hvs.", 30), "VAULT_TOKEN"},
		{"authorization", `curl -H "Authorization: Bearer abc.def.ghi123"`, "abc.def.ghi123", "Authorization: Bearer"},
		{"authorization basic", "Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz", "Authorization"},
		{"bearer seul", "-H 'Bearer 0123456789abcdef'", "0123456789abcdef", "Bearer"},
		{"password=", "mysql --password=hunter2xyz -u root", "hunter2xyz", "--password="},
		{"env file", "DB_HOST=localhost\nDB_PASSWORD=s3cr3t!\nAPI_KEY=zzz999", "s3cr3t!", "DB_HOST=localhost"},
		{"env api key", "DB_PASSWORD=s3cr3t!\nAPI_KEY=zzz999", "zzz999", "API_KEY="},
		{"ligne ajoutée d'un diff", "@@\n+DB_PASS=hunter2xyz", "hunter2xyz", "+DB_PASS="},
		{"yaml", "client_secret: abcdef123", "abcdef123", "client_secret:"},
		{"json aplati", `{"token":"abcdefgh"}`, "abcdefgh", `"token"`},
		{"url avec identifiants", "postgres://app:motdepasse@db:5432/x", "motdepasse", "postgres://app:"},
		{"discord webhook", "https://discord.com/api/webhooks/123456/abcDEF_ghi-jkl", "abcDEF_ghi-jkl", "discord.com/api/webhooks/"},
		{"clé privée", "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAA\n-----END OPENSSH PRIVATE KEY-----", "b3BlbnNzaC1rZXktdjEAAAA", ""},
		{"clé privée tronquée", "-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA", "MIIEpAIBAAKCAQEA", ""},
		// Revue du 16/12/2026.
		{"suffixe _PASS", "DB_PASS=hunter2xyz", "hunter2xyz", "DB_PASS="},
		{"suffixe _PWD", "MYSQL_PWD=abc123x mysql", "abc123x", "MYSQL_PWD="},
		{"suffixe .pass yaml", "smtp.pass: s3cretvalue", "s3cretvalue", "smtp.pass:"},
		{"option avec espace", "cmd --password s3cretvalue -v", "s3cretvalue", "--password"},
		{"option token avec espace", "deploy --token abcdefabcdef123", "abcdefabcdef123", "--token"},
		{"option entre guillemets", `cli --api-key "abc def 123"`, "abc def 123", "--api-key"},
		{"mysql -p collé", "mysql -uroot -pS3cretPass base", "S3cretPass", "mysql -uroot -p"},
		{"mysqldump -p collé", "mysqldump -h db -pS3cretPass base | gzip", "S3cretPass", "| gzip"},
		{"curl -u", "curl -u admin:S3cretXYZ https://x", "S3cretXYZ", "curl -u admin:"},
		{"curl --user", "curl --user 'admin:S3cretXYZ' https://x", "S3cretXYZ", "admin:"},
		{"jwt", "jeton " + "eyJ" + fake("", 20) + ".eyJ" + fake("", 30) + "." + fake("", 40), fake("", 40), "jeton"},
		{"stripe", "clé " + fake("sk_live_", 30), fake("sk_live_", 30), "clé"},
		{"stripe restreinte", fake("rk_test_", 30), fake("rk_test_", 30), ""},
		{"npm", "//registry.npmjs.org/:_authToken " + "npm_" + fake("", 36), "npm_" + fake("", 36), "registry"},
		{"pypi", "pypi-AgE" + fake("", 60), "pypi-AgE" + fake("", 60), ""},
		{"slack webhook", "https://hooks.slack.com/services/T000/B000/" + fake("", 24), fake("", 24), "hooks.slack.com/services/"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := String(c.in)
			if strings.Contains(got, c.secret) {
				t.Errorf("secret encore présent : %q", got)
			}
			if !strings.Contains(got, Mask) {
				t.Errorf("marqueur absent : %q", got)
			}
			if c.keep != "" && !strings.Contains(got, c.keep) {
				t.Errorf("contexte perdu (%q) : %q", c.keep, got)
			}
		})
	}
}

func TestStringFauxPositifs(t *testing.T) {
	cases := []string{
		"",
		"go test ./... && git status",
		"PWD=/home/homelab/projview",
		"git log --author=Kylian",
		`"input_tokens": 1234, "output_tokens": 56`,
		"max_tokens: 4096",
		"cache_read_input_tokens=100",
		"le fichier token.go contient la fonction ParseToken",
		"https://github.com/kylian69/projview",
		"sk-short",
		"tokenizer := New()",
		// Revue du 16/12/2026 : à ne pas masquer.
		"OLDPWD=/home/homelab",
		"compass=north",
		"bypass=true",
		"cmd --password-file /run/secrets/db",
		"claude -p --max-tokens 100",
		"mysql -u root -p base",
		"mysql -P 3306 -h db",
		"curl -u admin https://x",
		"DB_PASS_FILE=/run/secrets/db",
	}
	for _, in := range cases {
		if got := String(in); got != in {
			t.Errorf("modifié à tort :\n  entrée %q\n  sortie %q", in, got)
		}
	}
}

func TestStringIdempotent(t *testing.T) {
	in := "API_KEY=abcdef123 et Authorization: Bearer xyz12345678 ; mysql -pS3cret ; curl -u a:b1c2 x ; --token abc123 ; DB_PASS=zzz999"
	once := String(in)
	if twice := String(once); twice != once {
		t.Errorf("non idempotent :\n%q\n%q", once, twice)
	}
}

func TestJSON(t *testing.T) {
	gh := fake("ghp_", 36)
	in := `{
		"session_id": "abc",
		"hook_event_name": "PreToolUse",
		"tool_input": {"command": "git push https://x:` + gh + `@github.com/a/b", "env": {"API_TOKEN": "v", "HOME": "/home/u"}},
		"password": 1234,
		"usage": {"input_tokens": 10, "output_tokens": 20},
		"list": ["ok", "Bearer 0123456789abcdef"]
	}`
	out := JSON([]byte(in))
	s := string(out)
	if strings.Contains(s, gh) || strings.Contains(s, "0123456789abcdef") {
		t.Fatalf("secret présent : %s", s)
	}
	var v map[string]any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("JSON invalide : %v", err)
	}
	if v["password"] != Mask {
		t.Errorf("password non masqué : %v", v["password"])
	}
	env := v["tool_input"].(map[string]any)["env"].(map[string]any)
	if env["API_TOKEN"] != Mask || env["HOME"] != "/home/u" {
		t.Errorf("env mal masqué : %v", env)
	}
	usage := v["usage"].(map[string]any)
	if usage["input_tokens"] != float64(10) {
		t.Errorf("compteur de tokens masqué à tort : %v", usage)
	}
	if v["session_id"] != "abc" {
		t.Errorf("session_id modifié : %v", v["session_id"])
	}
}

func TestJSONInvalide(t *testing.T) {
	out := JSON([]byte("pas du json password=abcdef"))
	if strings.Contains(string(out), "abcdef") {
		t.Errorf("secret présent : %s", out)
	}
}
