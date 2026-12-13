package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/kylian69/projview/internal/analysisdata"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/store"
)

// postAnalysis : POST /api/analyses (jeton d'écriture), envoyé par
// « projview analyse » (D33). Le résultat est relu, borné et masqué ici,
// comme au client.
func (s *Server) postAnalysis(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	var env hookdata.Envelope
	if !decodeBody(w, r, &env) {
		return
	}
	machine := hookdata.Truncate(env.Machine, 128)
	if machine == "" {
		writeError(w, http.StatusBadRequest, "machine absente")
		return
	}
	var a analysisdata.Analysis
	dec := json.NewDecoder(bytes.NewReader(env.Event))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		writeError(w, http.StatusBadRequest, "analyse illisible : "+err.Error())
		return
	}
	if err := a.Clean(); err != nil {
		writeError(w, http.StatusBadRequest, "analyse invalide : "+err.Error())
		return
	}
	saved, err := s.Store.InsertAnalysis(r.Context(), machine, a)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "projet inconnu : lancer d'abord projview dans son dossier")
		return
	}
	if err != nil {
		s.Log.Error("enregistrement d'une analyse", "err", err)
		writeError(w, http.StatusInternalServerError, "enregistrement impossible")
		return
	}
	s.Hub.Publish("project", map[string]any{"id": saved.ProjectID})
	writeJSON(w, http.StatusCreated, map[string]any{"analysis": saved})
}

// lookupProject : GET /api/projects/lookup?key=… (jeton d'écriture), pour que
// le client sache si un projet est enregistré avant de lancer une analyse.
func (s *Server) lookupProject(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" || len(key) > 1024 {
		writeError(w, http.StatusBadRequest, "clé absente")
		return
	}
	id, reg, err := s.Store.LookupProject(r.Context(), key)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "projet inconnu")
		return
	}
	if err != nil {
		s.Log.Error("recherche d'un projet", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "registered": reg})
}

// projectAnalyses : GET /api/projects/{id}/analyses?limit=N (lecture).
func (s *Server) projectAnalyses(w http.ResponseWriter, r *http.Request) {
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			writeError(w, http.StatusBadRequest, "limit entre 1 et 200")
			return
		}
		limit = n
	}
	list, err := s.Store.ProjectAnalyses(r.Context(), id, limit)
	if err != nil {
		s.Log.Error("lecture des analyses", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"analyses": list})
}
