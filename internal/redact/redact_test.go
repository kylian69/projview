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
		// Essai du 23/12/2026 : formats encore en clair.
		{"sshpass", "sshpass -p S3cretXYZ ssh root@10.0.0.1", "S3cretXYZ", "ssh root@10.0.0.1"},
		{"sshpass collé", "sshpass -p'S3cret XYZ' ssh root@10.0.0.1", "S3cret XYZ", "ssh root@10.0.0.1"},
		{"docker login -p", "docker login ghcr.io -u moi -p S3cretXYZ", "S3cretXYZ", "docker login ghcr.io -u moi -p"},
		{"redis-cli -a", "redis-cli -h redis -a S3cretXYZ ping", "S3cretXYZ", " ping"},
		{"openssl -k", "openssl enc -aes-256-cbc -k S3cretXYZ -in a", "S3cretXYZ", " -in a"},
		{"openssl pass:", "openssl rsa -passin pass:S3cretXYZ -in a", "S3cretXYZ", "-passin pass:"},
		{"password-stdin", "echo 'S3cretXYZ' | docker login -u moi --password-stdin", "S3cretXYZ", "--password-stdin"},
		{"vault login", "vault login s." + fake("", 24), fake("", 24), "vault login"},
		{"vault kv put", "vault kv put secret/app cle=S3cretXYZ note='autre valeur'", "S3cretXYZ", "secret/app cle="},
		{"vault kv put, seconde clé", "vault kv put secret/app cle=S3cretXYZ note='autre valeur'", "autre valeur", "note="},
		{"age", "clé AGE-SECRET-KEY-1" + strings.Repeat("QPZRY9X8", 7), "QPZRY9X8", "clé"},
		{"tunnel cloudflare", "cloudflared service install eyJhIjoi" + fake("", 90), fake("", 90), "service install"},
		{"cookie", "curl -H 'Cookie: session=" + fake("", 30) + "; b=S3cretXYZ' https://x", "S3cretXYZ", "Cookie: session="},
		{"set-cookie", "Set-Cookie: projview=" + fake("", 30) + "; HttpOnly", fake("", 30), "projview="},
		{"curl -b", "curl -b 'a=1; session=S3cretXYZ' https://x", "S3cretXYZ", "https://x"},
		{"curl -b sans guillemets", "curl -b session=S3cretXYZ https://x", "S3cretXYZ", "https://x"},
		{"discord webhook versionné", "https://discord.com/api/v10/webhooks/123456/abcDEF_ghi", "abcDEF_ghi", "discord.com/api/webhooks/"},
		{"discord webhook ptb", "https://ptb.discord.com/api/webhooks/123456/abcDEF_ghi", "abcDEF_ghi", "discord.com/api/webhooks/"},
		{"adresse signée", "https://x/y?a=1&sig=" + fake("", 40) + "&b=2", fake("", 40), "&b=2"},
		{"digitalocean", "dop_v1_" + strings.Repeat("a1b2c3d4", 8), "a1b2c3d4", ""},
		{"tailscale", "tskey-auth-" + fake("", 30), fake("", 30), ""},
		{"docker hub", fake("dckr_pat_", 27), fake("dckr_pat_", 27), ""},
		{"yaml entre apostrophes", "MYSQL_ROOT_PASSWORD: 'S3cretXYZ'", "S3cretXYZ", "MYSQL_ROOT_PASSWORD: '"},
		{"valeur avec espaces", `PASSWORD="un S3cretXYZ long" cmd`, "S3cretXYZ long", `" cmd`},
		{"json échappé", `curl -d "{\"password\":\"S3cretXYZ\",\"b\":1}"`, "S3cretXYZ", `\"b\":1`},
		{"valeur avec barre inverse", `GH_TOKEN=ab\cdS3cretXYZ cmd`, "S3cretXYZ", " cmd"},
		{"passphrase", "passphrase=S3cretXYZ", "S3cretXYZ", "passphrase="},
		{"mdp", "mdp: S3cretXYZ", "S3cretXYZ", "mdp:"},
		{"mot de passe", "le mot de passe est S3cretXYZ pour la base", "S3cretXYZ", "pour la base"},
		{"mot de passe entre accents graves", "Mot de passe : `S3cretXYZ`", "S3cretXYZ", "Mot de passe"},
		{"code PIN", "le PIN est 493817, merci", "493817", ", merci"},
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
		// Essai du 23/12/2026 : références et phrases sans secret.
		`sshpass -p "$SSH_PW" ssh root@10.0.0.1`,
		"sshpass -f /run/secrets/ssh ssh root@10.0.0.1",
		`echo "$GHCR_PAT" | docker login ghcr.io -u moi --password-stdin`,
		"docker run -p 8090:8090 projview",
		"mkdir -p a/b && docker login ghcr.io",
		"vault kv put -mount=secret app cle=@valeur.txt autre=- encore=$VALEUR",
		"vault kv get -field=cle secret/app",
		"curl -b cookies.txt -c cookies.txt https://x",
		"le mot de passe est demandé à chaque ouverture",
		"mot de passe : voir Vault",
		"le PIN est demandé, 5 essais au plus",
		`url := "token=" + valeur + "&b=1"`,
		`PASSWORD="" cmd`,
		"fetch(path, { credentials: 'same-origin' })",
		"USING fts5(texte, tokenize='unicode61 remove_diacritics 2')",
		"{'tokens_in': 3160, 'tokens_out': 4512}",
		`postgres_password: "{{ vault_postgres_password }}"`,
	}
	for _, in := range cases {
		if got := String(in); got != in {
			t.Errorf("modifié à tort :\n  entrée %q\n  sortie %q", in, got)
		}
	}
}

func TestStringIdempotent(t *testing.T) {
	in := "API_KEY=abcdef123 et Authorization: Bearer xyz12345678 ; mysql -pS3cret ; curl -u a:b1c2 x ; --token abc123 ; DB_PASS=zzz999" +
		" ; sshpass -p abc123 ssh x ; vault kv put a b='c d' ; Cookie: a=b\nPASSWORD='un deux' ; mot de passe : abc123 ; PIN : 1234"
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
