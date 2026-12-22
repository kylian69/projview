package api

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/mobiletls"
)

// TestMobileTLS joue l'app : elle n'envoie sa requête que si la clé publique
// du serveur a la bonne empreinte (D46).
func TestMobileTLS(t *testing.T) {
	var h http.Handler
	newTestServerWith(t, func(s *Server) { s.MobileToken = mobileTok; h = s.MobileHandler() })
	key, err := mobiletls.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	id, err := mobiletls.Parse(key)
	if err != nil {
		t.Fatal(err)
	}
	conf, err := id.Config(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	received := 0
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received++
		h.ServeHTTP(w, r)
	}))
	ts.TLS = conf
	ts.StartTLS()
	defer ts.Close()

	get := func(pin, method, path, token string) (int, error) {
		c := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // l'empreinte remplace la chaîne de confiance
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				cert, err := x509.ParseCertificate(raw[0])
				if err != nil {
					return err
				}
				if mobiletls.Pin(cert.RawSubjectPublicKeyInfo) != pin {
					return errors.New("empreinte inattendue")
				}
				return nil
			},
		}}}
		req, _ := http.NewRequest(method, ts.URL+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := c.Do(req)
		if err != nil {
			return 0, err
		}
		_ = resp.Body.Close()
		return resp.StatusCode, nil
	}
	const summary = "/api/mobile/summary"
	if _, err := get("autre-empreinte", "GET", summary, mobileTok); err == nil || received != 0 {
		t.Fatalf("requête envoyée à un serveur inconnu : %v, %d reçue(s)", err, received)
	}
	for _, c := range []struct {
		method, path, token string
		want                int
	}{
		{"GET", summary, mobileTok, 200}, {"GET", summary, "", 401}, {"GET", summary, readTok, 401},
		{"GET", "/api/sessions", readTok, 404}, {"GET", "/", "", 404},
		{"POST", "/api/login", "", 404}, {"POST", "/api/events", writeTok, 404}, {"GET", "/api/health", "", 404},
	} {
		if code, err := get(id.Pin(), c.method, c.path, c.token); err != nil || code != c.want {
			t.Errorf("%s %s : %d %v, attendu %d", c.method, c.path, code, err, c.want)
		}
	}
}
