package api

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/kylian69/projview/server/internal/store"
)

// HeaderUIWrite est l'en-tête exigé pour les écritures de l'interface (D29).
// Une page d'un autre site ne peut pas l'ajouter sans requête préalable CORS,
// que le serveur n'accepte pas : il protège des requêtes forgées venant d'un
// autre service de la même machine (SameSite ne tient pas compte du port).
const HeaderUIWrite = "X-Projview"

// requireUIWrite autorise une écriture de l'interface : mêmes droits que la
// lecture (cookie ou jeton de lecture), plus l'en-tête HeaderUIWrite et, s'il
// est présent, un en-tête Origin du même hôte.
func (s *Server) requireUIWrite(next http.Handler) http.Handler {
	return s.requireRead(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(HeaderUIWrite) != "1" {
			writeError(w, http.StatusForbidden, "en-tête "+HeaderUIWrite+" absent")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "origine refusée")
				return
			}
		}
		next.ServeHTTP(w, r)
	}))
}

func (s *Server) pin(w http.ResponseWriter, r *http.Request) {
	at := time.Time{}
	if r.Method == http.MethodPut {
		at = s.Now()
	}
	sess, err := s.Store.SetPinned(r.Context(), r.PathValue("id"), at)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session inconnue")
		return
	}
	if err != nil {
		s.Log.Error("épingle", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	sess = s.view(sess)
	s.Hub.Publish("session", sess)
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}
