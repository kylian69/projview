package config

import (
	"errors"
	"net/http"
	"strings"
)

// Erreurs de réglage de l'accès par le tunnel (D55). Rien n'est envoyé : les
// événements restent en file.
var (
	ErrAccessIncomplete = errors.New("PROJVIEW_ACCESS_CLIENT_ID et PROJVIEW_ACCESS_CLIENT_SECRET vont ensemble : rien n'est envoyé")
	ErrAccessInsecure   = errors.New("un jeton Access demande une adresse https:// : rien n'est envoyé")
)

// Access indique si un jeton de service Cloudflare Access est réglé, même en partie.
func (c Config) Access() bool { return c.AccessID != "" || c.AccessSecret != "" }

// CheckAccess vérifie que le jeton Access est complet et que l'adresse est en
// HTTPS : une machine réglée pour le tunnel n'envoie jamais rien en clair.
func (c Config) CheckAccess() error {
	switch {
	case !c.Access():
		return nil
	case c.AccessID == "" || c.AccessSecret == "":
		return ErrAccessIncomplete
	case !strings.HasPrefix(strings.ToLower(c.URL), "https://"):
		return ErrAccessInsecure
	}
	return nil
}

// HTTPClient rend le client de toutes les requêtes vers le serveur. Il ajoute
// le jeton Access s'il est réglé, et ne suit aucune redirection : la page de
// connexion d'Access ne doit pas passer pour une réponse du serveur.
func (c Config) HTTPClient() *http.Client {
	return &http.Client{
		Transport:     accessTransport{cfg: c},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type accessTransport struct{ cfg Config }

func (t accessTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.cfg.Access() {
		err := t.cfg.CheckAccess()
		if err == nil && req.URL.Scheme != "https" {
			err = ErrAccessInsecure
		}
		if err != nil {
			if req.Body != nil {
				_ = req.Body.Close()
			}
			return nil, err
		}
		req = req.Clone(req.Context())
		req.Header.Set("CF-Access-Client-Id", t.cfg.AccessID)
		req.Header.Set("CF-Access-Client-Secret", t.cfg.AccessSecret)
	}
	return http.DefaultTransport.RoundTrip(req)
}
