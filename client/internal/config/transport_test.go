package config

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckAccess(t *testing.T) {
	for _, tc := range []struct {
		name            string
		url, id, secret string
		want            error
	}{
		{"réseau local", "http://192.168.1.21:8090", "", "", nil},
		{"tunnel", "https://projview.example", "id", "secret", nil},
		{"sans secret", "https://projview.example", "id", "", ErrAccessIncomplete},
		{"sans identifiant", "https://projview.example", "", "secret", ErrAccessIncomplete},
		{"en clair", "http://192.168.1.21:8090", "id", "secret", ErrAccessInsecure},
		{"sans adresse", "", "id", "secret", ErrAccessInsecure},
	} {
		if err := (Config{URL: tc.url, AccessID: tc.id, AccessSecret: tc.secret}).CheckAccess(); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("%s : %v, attendu %v", tc.name, err, tc.want)
		}
	}
}

// Une machine réglée pour le tunnel n'envoie rien en clair, quelle que soit la requête.
func TestHTTPClientRefusesCleartext(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()
	c := Config{URL: srv.URL, AccessID: "id", AccessSecret: "secret"}
	resp, err := c.HTTPClient().Get(srv.URL) //nolint:noctx // essai local
	if err == nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, ErrAccessInsecure) || hits != 0 {
		t.Fatalf("err = %v, requêtes reçues = %d", err, hits)
	}
}

func TestHTTPClientWithoutAccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("CF-Access-Client-Id") != "" || r.Header.Get("CF-Access-Client-Secret") != "" {
			t.Error("en-têtes Access envoyés sans jeton Access")
		}
		http.Redirect(w, r, "/ailleurs", http.StatusFound)
	}))
	defer srv.Close()
	resp, err := (Config{URL: srv.URL}).HTTPClient().Get(srv.URL) //nolint:noctx // essai local
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("redirection suivie : HTTP %d", resp.StatusCode)
	}
}
