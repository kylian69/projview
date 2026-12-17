package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/projectdata"
	"github.com/kylian69/projview/server/internal/pin"
	"github.com/kylian69/projview/server/internal/store"
)

// Réponse aux demandes d'autorisation depuis l'interface (phase 6, D36).
//
// « projview permission », hook PermissionRequest synchrone, dépose la
// demande (POST /api/permissions) puis attend la décision par tranches
// (GET /api/permissions/{id}/wait). La boîte de dialogue de Claude Code reste
// affichée pendant ce temps : la première réponse l'emporte (essai du
// 14/12/2026). L'interface répond par PUT /api/permissions/{id}.

const (
	// MaxPermissionWait borne l'attente d'une demande.
	MaxPermissionWait = 15 * time.Minute
	// PermissionPoll est la durée maximale d'une attente longue.
	PermissionPoll = 25 * time.Second
	// PermissionTick est l'intervalle de relecture pendant l'attente longue.
	PermissionTick = 250 * time.Millisecond
	// maxPermissionBody borne le corps de POST /api/permissions.
	maxPermissionBody = 256 << 10
)

// closingEvents clôt une demande en attente : la boîte de dialogue a été
// utilisée, ou le tour a avancé sans elle.
var closingEvents = map[string]bool{
	"PostToolUse": true, "PostToolUseFailure": true, "PermissionDenied": true,
	"Stop": true, "StopFailure": true, "UserPromptSubmit": true, "SessionEnd": true,
}

func (s *Server) postPermission(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Machine string          `json:"machine"`
		WaitS   int             `json:"wait_s"`
		Event   json.RawMessage `json:"event"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxPermissionBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corps invalide")
		return
	}
	wait := time.Duration(body.WaitS) * time.Second
	if wait < 10*time.Second || wait > MaxPermissionWait || body.Machine == "" || len(body.Machine) > 128 {
		writeError(w, http.StatusBadRequest, "machine ou délai invalide")
		return
	}
	ev, _, err := hookdata.Prepare(body.Event)
	if err != nil || hookdata.Str(ev, "hook_event_name") != "PermissionRequest" {
		writeError(w, http.StatusBadRequest, "événement PermissionRequest attendu")
		return
	}
	sid := hookdata.Str(ev, "session_id")
	if sid == "" || len(sid) > 128 {
		writeError(w, http.StatusBadRequest, "session_id invalide")
		return
	}
	input := store.PermissionInput(ev)
	p, closed, err := s.Store.CreatePermission(r.Context(), store.NewPermission{
		SessionID: sid,
		Machine:   body.Machine,
		Cwd:       projectdata.NormPath(hookdata.Truncate(hookdata.Str(ev, "cwd"), 1024)),
		Tool:      hookdata.Truncate(hookdata.Str(ev, "tool_name"), 128),
		Summary:   hookdata.Summarize(ev),
		ToolInput: input,
		Now:       s.Now(),
		Wait:      wait,
	})
	if err != nil {
		s.Log.Error("demande d'autorisation", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	s.publishPermissions(closed)
	if p.Status == store.PermDisabled {
		writeJSON(w, http.StatusOK, map[string]any{"status": p.Status})
		return
	}
	s.Hub.Publish("permission", p)
	writeJSON(w, http.StatusCreated, map[string]any{"id": p.ID, "status": p.Status, "expires_at": p.ExpiresAt})
}

// waitPermission attend la décision au plus PermissionPoll (ou ?timeout=N s).
func (s *Server) waitPermission(w http.ResponseWriter, r *http.Request) {
	poll := PermissionPoll
	if v := r.URL.Query().Get("timeout"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > int(PermissionPoll/time.Second) {
			writeError(w, http.StatusBadRequest, "timeout invalide")
			return
		}
		poll = time.Duration(n) * time.Second
	}
	id := hookdata.Truncate(r.PathValue("id"), 64)
	deadline := time.Now().Add(poll)
	for {
		p, err := s.Store.GetPermission(r.Context(), id, s.Now())
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "demande inconnue")
			return
		}
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			s.Log.Error("attente d'autorisation", "err", err)
			writeError(w, http.StatusInternalServerError, "lecture impossible")
			return
		}
		if p.Status != store.PermPending || !time.Now().Before(deadline) {
			if p.Status == store.PermExpired && p.AnsweredVia == "" {
				s.Hub.Publish("permission", p)
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "status": p.Status})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(PermissionTick):
		}
	}
}

// answerPermission enregistre la décision prise dans l'interface ; même
// autorisation que l'épingle (D29).
func (s *Server) answerPermission(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Decision string `json:"decision"`
		PIN      string `json:"pin"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "corps invalide")
		return
	}
	status := map[string]string{"allow": store.PermAllowed, "deny": store.PermDenied}[body.Decision]
	if status == "" {
		writeError(w, http.StatusBadRequest, "décision attendue : allow ou deny")
		return
	}
	// Autoriser exige le PIN (D40) ; refuser ne fait jamais de mal et n'en demande pas.
	if status == store.PermAllowed && !s.checkPIN(w, r, body.PIN) {
		return
	}
	via := "lan"
	if isHTTPS(r) {
		via = "tunnel"
	}
	p, err := s.Store.AnswerPermission(r.Context(), hookdata.Truncate(r.PathValue("id"), 64), status, via, s.Now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "demande inconnue")
		return
	case errors.Is(err, store.ErrConflict):
		s.Hub.Publish("permission", p)
		writeJSON(w, http.StatusConflict, map[string]any{"error": "la demande n'attend plus de réponse", "permission": p})
		return
	case err != nil:
		s.Log.Error("réponse d'autorisation", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	s.Log.Info("autorisation depuis l'interface", "decision", p.Status, "via", via, "session", p.SessionID,
		"outil", p.Tool, "resume", p.Summary)
	s.Hub.Publish("permission", p)
	writeJSON(w, http.StatusOK, map[string]any{"permission": p})
}

// checkPIN vérifie le PIN d'une autorisation et répond à sa place en cas
// d'échec. Le PIN n'est jamais journalisé.
func (s *Server) checkPIN(w http.ResponseWriter, r *http.Request, p string) bool {
	if s.PIN == nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"code": "pin_unconfigured",
			"error": "aucun PIN configuré sur le serveur (PROJVIEW_PERMISSION_PIN_HASH) : autoriser depuis projview est impossible"})
		return false
	}
	res := s.PIN.Check(p)
	switch {
	case res.OK:
		return true
	case res.JustLocked:
		s.Log.Warn("PIN : trop d'erreurs, autorisations bloquées", "jusqu_a", res.LockedUntil, "id", r.PathValue("id"))
		s.notifyPINLocked(r, res.LockedUntil)
		fallthrough
	case !res.LockedUntil.IsZero():
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"code": "pin_locked",
			"error": "trop d'erreurs de PIN : autorisations bloquées", "locked_until": res.LockedUntil.UTC().Format(time.RFC3339)})
	default:
		s.Log.Warn("PIN incorrect", "essais_restants", res.Remaining, "id", r.PathValue("id"))
		writeJSON(w, http.StatusForbidden, map[string]any{"code": "pin_invalid",
			"error": "PIN incorrect", "remaining": res.Remaining})
	}
	return false
}

// notifyPINLocked prévient sur Discord qu'un blocage vient de commencer.
func (s *Server) notifyPINLocked(r *http.Request, until time.Time) {
	p, err := s.Store.GetPermission(r.Context(), hookdata.Truncate(r.PathValue("id"), 64), s.Now())
	if err != nil {
		return // l'alerte est rattachée à une session : sans demande connue, journal seulement
	}
	via := "réseau local"
	if isHTTPS(r) {
		via = "tunnel Cloudflare"
	}
	s.Alerts.NotifyText(p.SessionID, "pin_locked", "pin-locked:"+until.UTC().Format(time.RFC3339),
		"🔒 projview : "+strconv.Itoa(pin.MaxFailures)+" PIN incorrects d'affilée ("+via+
			"). Les autorisations depuis projview sont bloquées jusqu'à "+until.In(time.Local).Format("15:04")+".")
}

func (s *Server) listPermissions(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.PendingPermissions(r.Context(), s.Now())
	if err != nil {
		s.Log.Error("demandes d'autorisation", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissions": list})
}

// setRemotePermissions active (PUT) ou coupe (DELETE) la fonction pour un projet.
func (s *Server) setRemotePermissions(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "identifiant invalide")
		return
	}
	on := r.Method == http.MethodPut
	closed, err := s.Store.SetRemotePermissions(r.Context(), id, on, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "projet inconnu")
		return
	}
	if err != nil {
		s.Log.Error("réglage des autorisations", "err", err)
		writeError(w, http.StatusInternalServerError, "écriture impossible")
		return
	}
	s.Log.Info("réponse aux autorisations depuis l'interface", "projet", id, "active", on)
	s.publishPermissions(closed)
	s.Hub.Publish("project", map[string]any{"id": id})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "remote_permissions": on})
}

// closePermissionsAfter clôt les demandes d'une session quand un événement
// montre que la boîte de dialogue a répondu ou que le tour a avancé.
// Pour Codex, qui exécute d'autres commandes pendant l'attente, seule la fin de
// la commande demandée clôt sa demande (D41).
func (s *Server) closePermissionsAfter(ctx context.Context, sessionID, typ string, ev map[string]any) {
	if !closingEvents[typ] {
		return
	}
	var closed []store.Permission
	var err error
	if store.IsCodexSession(sessionID) && (typ == "PostToolUse" || typ == "PostToolUseFailure") {
		closed, err = s.Store.ClosePermissionsFor(ctx, sessionID, store.PermissionInput(ev), s.Now())
	} else {
		closed, err = s.Store.ClosePermissions(ctx, sessionID, s.Now())
	}
	if err != nil {
		s.Log.Error("clôture des autorisations", "err", err)
		return
	}
	s.publishPermissions(closed)
}

func (s *Server) publishPermissions(list []store.Permission) {
	for _, p := range list {
		s.Hub.Publish("permission", p)
	}
}
