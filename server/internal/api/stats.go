package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/kylian69/projview/server/internal/store"
)

// getStats : GET /api/stats?from=&to=&project=&machine=&agent= (phase 7, D38).
// from et to sont des jours AAAA-MM-JJ du fuseau du serveur, to compris ;
// sans from, depuis la première donnée. project=0 ou absent : tous les
// projets ; project=none : sessions hors projet.
func (s *Server) getStats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.StatsFilter{From: q.Get("from"), To: q.Get("to"), Machine: q.Get("machine"), Agent: q.Get("agent")}
	if f.Agent != "" && !slices.Contains(store.Agents, f.Agent) {
		writeError(w, http.StatusBadRequest, "agent inconnu")
		return
	}
	if len(f.Machine) > 128 {
		writeError(w, http.StatusBadRequest, "machine invalide")
		return
	}
	switch p := q.Get("project"); p {
	case "", "0":
	case "none":
		f.ProjectID = -1
	default:
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "projet invalide")
			return
		}
		f.ProjectID = id
	}
	st, err := s.Store.Stats(r.Context(), f, s.Now())
	if errors.Is(err, store.ErrBadDate) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.Log.Error("statistiques", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, st)
}
