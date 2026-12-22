package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/kylian69/projview/server/internal/store"
)

// Notifications lues et non lues (phase 12). Lire une notification ne répond à
// aucune demande : la session reste à traiter et le badge ne change pas.

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListNotifications(r.Context())
	if err != nil {
		s.Log.Error("notifications", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": list})
}

func decodeSmall(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// readNotification marque comme lue la notification vue par l'appareil (key).
func (s *Server) readNotification(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key string `json:"key"`
	}
	if err := decodeSmall(r, &body); err != nil || body.Key == "" {
		writeError(w, http.StatusBadRequest, "corps invalide")
		return
	}
	n, err := s.Store.ReadNotification(r.Context(), r.PathValue("session"), body.Key, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "aucune notification pour cette session")
		return
	}
	if err != nil {
		s.Log.Error("lecture d'une notification", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	s.Hub.Publish("notification", n)
	writeJSON(w, http.StatusOK, map[string]any{"notification": n})
}

// readNotifications marque comme lues celles que l'appareil affichait (until :
// date de la plus récente).
func (s *Server) readNotifications(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Until time.Time `json:"until"`
	}
	if err := decodeSmall(r, &body); err != nil || body.Until.IsZero() {
		writeError(w, http.StatusBadRequest, "date until attendue")
		return
	}
	now := s.Now()
	n, err := s.Store.ReadNotificationsUntil(r.Context(), body.Until, now)
	if err != nil {
		s.Log.Error("lecture des notifications", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	res := map[string]any{"until": body.Until.UTC().Format(store.TimeFormat), "read_at": now.UTC().Format(store.TimeFormat), "read": n}
	s.Hub.Publish("notifications-read", res)
	writeJSON(w, http.StatusOK, res)
}
