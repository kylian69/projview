package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/projectdata"
	"github.com/kylian69/projview/server/internal/sessions"
	"github.com/kylian69/projview/server/internal/store"
)

// ingestSnapshot enregistre un instantané de projet (projview:snapshot), reçu
// d'un hook ou de la commande projview, et prévient l'interface.
func (s *Server) ingestSnapshot(ctx context.Context, env hookdata.Envelope) (int64, error) {
	sn, err := projectdata.ParseSnapshot(env.Event)
	if err != nil {
		return 0, errInvalid(err.Error())
	}
	machine := hookdata.Truncate(env.Machine, 128)
	if machine == "" {
		return 0, errInvalid("machine absente")
	}
	id, err := s.Store.IngestSnapshot(ctx, store.NewSnapshot{
		Machine: machine, OSUser: hookdata.Truncate(env.User, 128), Snap: sn, ReceivedAt: s.Now(),
	})
	if err != nil {
		return 0, err
	}
	s.Hub.Publish("project", map[string]any{"id": id})
	return id, nil
}

// ingestHistory enregistre une session passée (projview:history).
func (s *Server) ingestHistory(ctx context.Context, env hookdata.Envelope) error {
	h, err := projectdata.ParseHistory(env.Event)
	if err != nil {
		return errInvalid(err.Error())
	}
	_, err = s.Store.IngestHistory(ctx, store.NewHistory{
		Machine: hookdata.Truncate(env.Machine, 128), OSUser: hookdata.Truncate(env.User, 128), H: h,
	})
	return err
}

// postProject : POST /api/projects, appelé par la commande projview. Il rend
// l'identifiant du projet pour afficher l'adresse de sa page.
func (s *Server) postProject(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	var env hookdata.Envelope
	if !decodeBody(w, r, &env) {
		return
	}
	if peekType(env.Event) != projectdata.EventSnapshot {
		writeError(w, http.StatusBadRequest, "instantané attendu (projview:snapshot)")
		return
	}
	id, err := s.ingestSnapshot(r.Context(), env)
	var inv errInvalid
	switch {
	case errors.As(err, &inv):
		writeError(w, http.StatusBadRequest, inv.Error())
	case err != nil:
		s.Log.Error("enregistrement d'un projet", "err", err)
		writeError(w, http.StatusInternalServerError, "enregistrement impossible")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"id": id})
	}
}

func projectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "projet inconnu")
		return 0, false
	}
	return id, true
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListProjects(r.Context(), s.Now())
	if err != nil {
		s.Log.Error("lecture des projets", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": list})
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	p, err := s.Store.GetProject(r.Context(), id, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "projet inconnu")
		return
	}
	if err != nil {
		s.Log.Error("lecture d'un projet", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": p})
}

func (s *Server) projectTimeline(w http.ResponseWriter, r *http.Request) {
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	t, err := s.Store.ProjectTimeline(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "projet inconnu")
		return
	}
	if err != nil {
		s.Log.Error("lecture de la frise", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	now := s.Now()
	for i := range t.Sessions {
		last, err := time.Parse(time.RFC3339Nano, t.Sessions[i].End)
		if err == nil {
			t.Sessions[i].State = string(sessions.Effective(sessions.State(t.Sessions[i].State), last, now))
		}
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) projectSessions(w http.ResponseWriter, r *http.Request) {
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	limit, ok := queryLimit(w, r, 20)
	if !ok {
		return
	}
	before := r.URL.Query().Get("before")
	if before != "" {
		if _, err := time.Parse(time.RFC3339Nano, before); err != nil {
			writeError(w, http.StatusBadRequest, "before invalide")
			return
		}
	}
	list, err := s.Store.ProjectSessions(r.Context(), id, before, limit)
	if err != nil {
		s.Log.Error("lecture des sessions d'un projet", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	for i := range list {
		list[i] = s.view(list[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}
