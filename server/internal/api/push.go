package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/webpush"
)

// Notifications Web Push (phase 10, D42). La lecture suffit pour voir les
// appareils ; s'abonner, changer les réglages ou retirer un appareil passent
// par requireUIWrite (cookie, X-Projview, Origin), comme l'épingle (D29).

// pushInfo : clé publique VAPID, état et appareils abonnés.
func (s *Server) pushInfo(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"enabled": s.Alerts.PushEnabled(), "kinds": store.PushKinds,
		"defaults": store.DefaultPushKinds(), "devices": []store.PushSubscription{}}
	if s.Alerts.PushEnabled() {
		out["public_key"] = s.Alerts.Push.Sender.VAPID.PublicKey()
	}
	subs, err := s.Store.ListPushSubscriptions(r.Context())
	if err != nil {
		s.Log.Error("push : appareils", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	out["devices"] = subs
	writeJSON(w, http.StatusOK, out)
}

type pushSubscribeBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Label string           `json:"label"`
	Prefs *store.PushPrefs `json:"prefs"`
}

// pushSubscribe enregistre l'abonnement de cet appareil (ou le met à jour).
func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	if !s.Alerts.PushEnabled() {
		writeError(w, http.StatusConflict, "notifications push non configurées sur le serveur")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var b pushSubscribeBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeError(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if err := webpush.ValidEndpoint(b.Endpoint); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(b.Keys.P256dh) < 80 || len(b.Keys.P256dh) > 120 || len(b.Keys.Auth) < 16 || len(b.Keys.Auth) > 64 {
		writeError(w, http.StatusBadRequest, "clés d'abonnement invalides")
		return
	}
	// Les clés doivent permettre de chiffrer : on l'essaie tout de suite.
	if _, err := webpush.Encrypt(webpush.Subscription{Endpoint: b.Endpoint, P256dh: b.Keys.P256dh,
		Auth: b.Keys.Auth}, []byte("{}")); err != nil {
		writeError(w, http.StatusBadRequest, "clés d'abonnement invalides")
		return
	}
	sub, err := s.Store.UpsertPushSubscription(r.Context(), store.NewPushSubscription{
		Endpoint: b.Endpoint, P256dh: b.Keys.P256dh, Auth: b.Keys.Auth,
		Label: deviceLabel(b.Label), Prefs: b.Prefs,
	}, s.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Log.Info("push : appareil abonné", "appareil", sub.ID, "hôte", sub.Host)
	writeJSON(w, http.StatusOK, map[string]any{"device": sub})
}

func deviceLabel(l string) string {
	l = strings.Join(strings.Fields(l), " ")
	if l == "" {
		l = "Appareil"
	}
	return hookdata.Truncate(l, 64)
}

func (s *Server) pushDeviceID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "appareil inconnu")
		return 0, false
	}
	return id, true
}

type pushUpdateBody struct {
	Label string          `json:"label"`
	Prefs store.PushPrefs `json:"prefs"`
}

// pushUpdate change les réglages d'un appareil.
func (s *Server) pushUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pushDeviceID(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var b pushUpdateBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeError(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	sub, err := s.Store.UpdatePushSubscription(r.Context(), id, deviceLabel(b.Label), b.Prefs, s.Now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "appareil inconnu")
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSON(w, http.StatusOK, map[string]any{"device": sub})
	}
}

// pushDelete retire un appareil.
func (s *Server) pushDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pushDeviceID(w, r)
	if !ok {
		return
	}
	err := s.Store.DeletePushSubscription(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "appareil inconnu")
	case err != nil:
		s.Log.Error("push : retrait", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// pushTest envoie une notification d'essai à un appareil.
func (s *Server) pushTest(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pushDeviceID(w, r)
	if !ok {
		return
	}
	if !s.Alerts.PushEnabled() {
		writeError(w, http.StatusConflict, "notifications push non configurées sur le serveur")
		return
	}
	sub, err := s.Store.GetPushSubscription(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "appareil inconnu")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	if err := s.Alerts.Push.Test(r.Context(), sub); err != nil {
		if errors.Is(err, webpush.ErrGone) {
			writeError(w, http.StatusGone, "abonnement expiré : appareil retiré, réactive les notifications")
			return
		}
		writeError(w, http.StatusBadGateway, "envoi refusé par le service de push")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// badge renvoie le nombre d'actions en attente (badge de l'application).
func (s *Server) badge(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.TodoCount(r.Context(), s.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": n})
}
