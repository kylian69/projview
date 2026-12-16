package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// CookieName est le cookie posé par POST /api/login. Le navigateur ne peut pas
// envoyer d'en-tête Authorization avec EventSource : l'interface s'authentifie
// donc par cookie (D16).
const CookieName = "projview_auth"

// CookieMaxAge est la durée de validité du cookie de connexion.
const CookieMaxAge = 90 * 24 * time.Hour

// cookieVersion distingue la signature des cookies révocables (D40) de
// l'ancien cookie fixe, qui n'est plus accepté.
const cookieVersion = "projview-ui-v2|"

// cookieFor signe l'identifiant d'une connexion avec le jeton de lecture :
// le cookie ne contient pas le jeton, et changer le jeton invalide tous les
// cookies existants.
func (s *Server) cookieFor(id string) string {
	m := hmac.New(sha256.New, []byte(s.ReadToken))
	m.Write([]byte(cookieVersion + id))
	return id + "." + hex.EncodeToString(m.Sum(nil))
}

// cookieID renvoie l'identifiant d'un cookie à la signature valide.
func (s *Server) cookieID(v string) (string, bool) {
	id, _, ok := strings.Cut(v, ".")
	if !ok || len(id) != 64 {
		return "", false
	}
	return id, subtle.ConstantTimeCompare([]byte(v), []byte(s.cookieFor(id))) == 1
}

// requireRead accepte le jeton de lecture en Bearer, ou le cookie d'une
// connexion encore enregistrée (révocable par « Déconnexion », D40).
func (s *Server) requireRead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.ReadToken != "" {
			if bearerOK(r, s.ReadToken) {
				next.ServeHTTP(w, r)
				return
			}
			if c, err := r.Cookie(CookieName); err == nil {
				if id, ok := s.cookieID(c.Value); ok {
					valid, err := s.Store.UISessionValid(r.Context(), id, s.Now())
					if err != nil {
						s.Log.Error("connexion de l'interface", "err", err)
						writeError(w, http.StatusInternalServerError, "lecture impossible")
						return
					}
					if valid {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
		}
		unauthorized(w)
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if s.ReadToken == "" || subtle.ConstantTimeCompare([]byte(body.Token), []byte(s.ReadToken)) != 1 {
		// Ralentit les essais successifs.
		time.Sleep(300 * time.Millisecond)
		writeError(w, http.StatusUnauthorized, "jeton invalide")
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		writeError(w, http.StatusInternalServerError, "aléa indisponible")
		return
	}
	id := hex.EncodeToString(raw)
	if err := s.Store.CreateUISession(r.Context(), id, s.Now()); err != nil {
		s.Log.Error("connexion de l'interface", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	//nolint:gosec // Secure seulement en HTTPS : l'interface est aussi servie en HTTP sur le LAN
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: s.cookieFor(id), Path: "/",
		MaxAge: int(CookieMaxAge.Seconds()), HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if id, ok := s.cookieID(c.Value); ok {
			if err := s.Store.DeleteUISession(r.Context(), id); err != nil {
				s.Log.Error("déconnexion", "err", err)
			}
		}
	}
	//nolint:gosec // Secure seulement en HTTPS : l'interface est aussi servie en HTTP sur le LAN
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: isHTTPS(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// isHTTPS indique si le navigateur parle en HTTPS : directement, ou derrière
// le tunnel Cloudflare (D34), qui transmet X-Forwarded-Proto. Un client du LAN
// qui mentirait sur cet en-tête ne ferait que perdre son propre cookie.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
