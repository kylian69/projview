package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/store"
)

// checkResume valide un événement projview:resume (D32) : champs connus,
// phase, motif et dates attendus.
func checkResume(raw []byte) error {
	var e struct {
		Event     string `json:"hook_event_name"`
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Phase     string `json:"phase"`
		Reason    string `json:"reason"`
		ResetsAt  string `json:"resets_at"`
		ResumeAt  string `json:"resume_at"`
		Attempt   int    `json:"attempt"`
		Guessed   bool   `json:"guessed"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return errInvalid("projview:resume : " + err.Error())
	}
	switch e.Phase {
	case "planned", "fired":
		if e.Reason != "" {
			return errInvalid("projview:resume : motif inattendu")
		}
	case "skipped":
		switch e.Reason {
		case "cancelled", "disabled", "max_attempts", "too_far":
		default:
			return errInvalid("projview:resume : motif inconnu")
		}
	default:
		return errInvalid("projview:resume : phase inconnue")
	}
	for _, t := range []string{e.ResetsAt, e.ResumeAt} {
		if t == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339, t); err != nil {
			return errInvalid("projview:resume : date invalide")
		}
	}
	if e.Attempt < 0 || e.Attempt > 10 || len(e.Cwd) > 4096 {
		return errInvalid("projview:resume : valeur hors bornes")
	}
	if e.Phase == "planned" && e.ResumeAt == "" {
		return errInvalid("projview:resume : resume_at absent")
	}
	return nil
}

// setAutoresume annule (DELETE) ou rétablit (PUT) la reprise automatique
// d'une session ; même autorisation que l'épingle (D29).
func (s *Server) setAutoresume(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Store.SetAutoresume(r.Context(), hookdata.Truncate(r.PathValue("id"), 128),
		r.Method == http.MethodDelete)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session inconnue")
		return
	}
	if err != nil {
		s.Log.Error("reprise automatique", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	sess = s.view(sess)
	s.Hub.Publish("session", sess)
	writeJSON(w, http.StatusOK, map[string]any{"session": sess})
}

// getAutoresume est consultée par projview resume-wait juste avant de réveiller
// la session (jeton d'écriture des machines).
func (s *Server) getAutoresume(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Store.GetSession(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session inconnue")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": sess.AutoresumeCancelled})
}
