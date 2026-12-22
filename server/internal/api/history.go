package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/kylian69/projview/server/internal/store"
)

// getHistory : GET /api/history?q=&kind=&project=&machine=&agent=&from=&to=&before=
// (phase 8, D39). Sans q : le journal des sessions ; avec q : les sessions
// trouvées et leurs extraits. kind : types séparés par des virgules.
func (s *Server) getHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.HistoryFilter{Query: q.Get("q"), Machine: q.Get("machine"), From: q.Get("from"),
		To: q.Get("to"), Before: q.Get("before"), Agent: q.Get("agent")}
	if f.Agent != "" && !slices.Contains(store.Agents, f.Agent) {
		writeError(w, http.StatusBadRequest, "agent inconnu")
		return
	}
	if len(f.Query) > 200 || len(f.Machine) > 128 || len(f.Before) > 300 {
		writeError(w, http.StatusBadRequest, "paramètre trop long")
		return
	}
	for _, k := range strings.Split(q.Get("kind"), ",") {
		if k = strings.TrimSpace(k); k == "" {
			continue
		}
		known := false
		for _, x := range store.HistoryKinds {
			known = known || x == k
		}
		if !known {
			writeError(w, http.StatusBadRequest, "type inconnu : "+k)
			return
		}
		f.Kinds = append(f.Kinds, k)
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
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			writeError(w, http.StatusBadRequest, "limit invalide (1 à 50)")
			return
		}
		f.Limit = n
	}
	page, err := s.Store.History(r.Context(), f)
	if errors.Is(err, store.ErrBadDate) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.Log.Error("historique", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, page)
}
