package mobiletls

import (
	"crypto/x509"
	"strings"
	"testing"
	"time"
)

func TestIdentity(t *testing.T) {
	priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	a, err := Parse(priv)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Parse(priv)
	other, _ := GenerateKey()
	c, _ := Parse(other)
	if a.Pin() != b.Pin() || a.Pin() == c.Pin() || len(a.Pin()) != 44 {
		t.Fatalf("empreintes : %s %s %s", a.Pin(), b.Pin(), c.Pin())
	}
	// Un nouveau certificat (redémarrage) garde l'empreinte.
	for _, now := range []time.Time{time.Now(), time.Now().AddDate(1, 0, 0)} {
		cfg, err := a.Config(now)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
		if err != nil || Pin(cert.RawSubjectPublicKeyInfo) != a.Pin() {
			t.Fatalf("certificat : %v", err)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, v := range []string{"", "secret-illisible!", b64.EncodeToString(make([]byte, 32)), b64.EncodeToString([]byte("trop court"))} {
		if _, err := Parse(v); err == nil || (v != "" && strings.Contains(err.Error(), v)) {
			t.Errorf("%q : %v", v, err)
		}
	}
}
