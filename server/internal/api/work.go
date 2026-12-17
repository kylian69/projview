package api

import (
	"errors"
	"net/http"

	"github.com/kylian69/projview/server/internal/store"
)

// sessionFiles : fichiers modifiés par une session (phase 10, F2).
func (s *Server) sessionFiles(w http.ResponseWriter, r *http.Request) {
	files, err := s.Store.SessionFiles(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session inconnue")
		return
	}
	if err != nil {
		s.Log.Error("fichiers d'une session", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

// sessionCommits : commits faits pendant une session (phase 10, F4).
func (s *Server) sessionCommits(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Store.GetSession(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "session inconnue")
			return
		}
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	commits, err := s.Store.SessionCommits(r.Context(), id)
	if err != nil {
		s.Log.Error("commits d'une session", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"commits": commits})
}
