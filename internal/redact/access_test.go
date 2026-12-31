package redact

import (
	"strings"
	"testing"
)

// Le jeton de service Cloudflare Access (D55) est masqué sous ses formes usuelles.
func TestAccessServiceToken(t *testing.T) {
	secret := strings.Repeat("0123456789abcdef", 4)
	for _, s := range []string{
		"PROJVIEW_ACCESS_CLIENT_SECRET=" + secret,
		"CF-Access-Client-Secret: " + secret,
		`curl -H "CF-Access-Client-Secret: ` + secret + `" https://projview.example`,
		`{"client_secret":"` + secret + `"}`,
	} {
		if got := String(s); strings.Contains(got, secret) {
			t.Errorf("secret visible : %s", strings.ReplaceAll(got, secret, "<secret>"))
		}
	}
}
