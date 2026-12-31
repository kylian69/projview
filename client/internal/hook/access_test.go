package hook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// accessServer imite le tunnel : sans le bon jeton de service, Access renvoie
// vers sa page de connexion, qui répond 200 en HTML.
func accessServer(t *testing.T, f *fakeServer) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/connexion" {
			_, _ = w.Write([]byte("<html>Connexion</html>"))
			return
		}
		if r.Header.Get("CF-Access-Client-Id") != "id" || r.Header.Get("CF-Access-Client-Secret") != "secret" {
			http.Redirect(w, r, "/connexion", http.StatusFound)
			return
		}
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	old := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport // certificat d'essai
	t.Cleanup(func() { http.DefaultTransport = old })
	return srv
}

func TestDeliverThroughAccess(t *testing.T) {
	f := &fakeServer{}
	o := opts(t, accessServer(t, f).URL)
	o.Cfg.AccessID, o.Cfg.AccessSecret = "id", "secret"
	if err := Deliver(context.Background(), o, []byte(`{"uid":"a"}`)); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 1 || f.auth != "Bearer jeton-test" || o.Queue.Len() != 0 {
		t.Fatalf("reçus %d, en file %d", len(f.all()), o.Queue.Len())
	}
}

// Un refus d'Access ou une page qui répond 200 ne doit perdre aucun événement.
func TestDeliverKeepsEventsWhenNotProjview(t *testing.T) {
	f := &fakeServer{}
	tunnel := accessServer(t, f)
	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>Portail Wi-Fi</html>"))
	}))
	defer html.Close()
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer empty.Close()

	for _, tc := range []struct{ name, url, id, secret, want string }{
		{"mauvais secret", tunnel.URL, "id", "faux", "Cloudflare Access"},
		{"jeton incomplet", tunnel.URL, "id", "", "vont ensemble"},
		{"adresse en clair", html.URL, "id", "secret", "https://"},
		{"portail", html.URL, "", "", "inattendue"},
		{"autre JSON", empty.URL, "", "", "inattendue"},
	} {
		o := opts(t, tc.url)
		o.Cfg.AccessID, o.Cfg.AccessSecret = tc.id, tc.secret
		err := Deliver(context.Background(), o, []byte(`{"uid":"a"}`))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s : %v", tc.name, err)
		}
		if err != nil && (strings.Contains(err.Error(), "secret-") || strings.Contains(err.Error(), "jeton-test")) {
			t.Errorf("%s : jeton dans l'erreur", tc.name)
		}
		if o.Queue.Len() != 1 {
			t.Errorf("%s : %d événement en file, 1 attendu", tc.name, o.Queue.Len())
		}
	}
	if len(f.all()) != 0 {
		t.Fatalf("%d événements reçus sans jeton valable", len(f.all()))
	}
}
