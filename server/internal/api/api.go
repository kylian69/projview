// Package api expose l'API HTTP du serveur et l'interface web embarquée.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/projectdata"
	"github.com/kylian69/projview/internal/usagedata"
	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/live"
	"github.com/kylian69/projview/server/internal/pin"
	"github.com/kylian69/projview/server/internal/sessions"
	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/usage"
)

const (
	// MaxBodyBytes limite la taille d'un événement reçu seul.
	MaxBodyBytes = 1 << 20
	// MaxBatchBytes limite la taille d'un lot.
	MaxBatchBytes = 8 << 20
	// MaxBatchEvents limite le nombre d'événements d'un lot.
	MaxBatchEvents = 500
	// ClosedVisibleFor est la durée pendant laquelle une session fermée reste listée.
	ClosedVisibleFor = 24 * time.Hour
)

// Server porte les dépendances des gestionnaires HTTP.
type Server struct {
	Store      *store.Store
	WriteToken string
	ReadToken  string
	// MobileToken ouvre le seul résumé de l'iPhone (D45) ; vide : route absente.
	MobileToken string
	Version     string
	UI          fs.FS // contenu web compilé ; nil pour ne servir que l'API
	Log         *slog.Logger
	Now         func() time.Time
	Hub         *live.Hub
	Alerts      *alerts.Alerter
	// Heartbeat est l'intervalle des battements du flux SSE (25 s par défaut).
	Heartbeat time.Duration
	// Pricing calcule le coût des messages (table intégrée par défaut).
	Pricing *usage.Pricing
	// ContextAlert est le seuil d'alerte de contexte en % (0 : désactivée).
	ContextAlert float64
	// PIN vérifie le PIN des autorisations (D40) ; nil : autoriser est refusé.
	PIN *pin.Checker
}

// MaxUsagePoints borne la courbe renvoyée par /api/sessions/{id}/usage.
const MaxUsagePoints = 5000

// ContextRearm est l'écart sous le seuil qui réarme l'alerte de contexte.
const ContextRearm = 10

// defaults complète les dépendances facultatives.
func (s *Server) defaults() {
	if s.Now == nil {
		s.Now = time.Now
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if s.Hub == nil {
		s.Hub = live.NewHub()
	}
	if s.Heartbeat == 0 {
		s.Heartbeat = 25 * time.Second
	}
	if s.Pricing == nil {
		s.Pricing = usage.New(usage.Defaults())
	}
}

// Handler construit le routeur.
func (s *Server) Handler() http.Handler {
	s.defaults()
	write := func(h http.HandlerFunc) http.Handler { return s.requireToken(s.WriteToken, h) }
	read := func(h http.HandlerFunc) http.Handler { return s.requireRead(h) }

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.Handle("POST /api/events", write(s.postEvent))
	mux.Handle("POST /api/events/batch", write(s.postBatch))
	mux.Handle("GET /api/events", read(s.listEvents))
	mux.Handle("GET /api/sessions", read(s.listSessions))
	mux.Handle("GET /api/sessions/{id}", read(s.getSession))
	mux.Handle("GET /api/sessions/{id}/events", read(s.sessionEvents))
	mux.Handle("GET /api/sessions/{id}/usage", read(s.sessionUsage))
	mux.Handle("GET /api/sessions/{id}/files", read(s.sessionFiles))
	mux.Handle("GET /api/sessions/{id}/commits", read(s.sessionCommits))
	mux.Handle("PUT /api/sessions/{id}/pin", s.requireUIWrite(http.HandlerFunc(s.pin)))
	mux.Handle("DELETE /api/sessions/{id}/pin", s.requireUIWrite(http.HandlerFunc(s.pin)))
	mux.Handle("PUT /api/sessions/{id}/autoresume", s.requireUIWrite(http.HandlerFunc(s.setAutoresume)))
	mux.Handle("DELETE /api/sessions/{id}/autoresume", s.requireUIWrite(http.HandlerFunc(s.setAutoresume)))
	mux.Handle("GET /api/sessions/{id}/autoresume", write(s.getAutoresume))
	mux.Handle("POST /api/projects", write(s.postProject))
	mux.Handle("GET /api/projects", read(s.listProjects))
	mux.Handle("GET /api/projects/{id}", read(s.getProject))
	mux.Handle("GET /api/projects/{id}/timeline", read(s.projectTimeline))
	mux.Handle("GET /api/projects/{id}/sessions", read(s.projectSessions))
	mux.Handle("GET /api/projects/{id}/analyses", read(s.projectAnalyses))
	mux.Handle("GET /api/projects/lookup", write(s.lookupProject))
	mux.Handle("POST /api/analyses", write(s.postAnalysis))
	mux.Handle("POST /api/permissions", write(s.postPermission))
	mux.Handle("GET /api/permissions/{id}/wait", write(s.waitPermission))
	mux.Handle("GET /api/permissions", read(s.listPermissions))
	mux.Handle("PUT /api/permissions/{id}", s.requireUIWrite(http.HandlerFunc(s.answerPermission)))
	mux.Handle("PUT /api/projects/{id}/remote-permissions", s.requireUIWrite(http.HandlerFunc(s.setRemotePermissions)))
	mux.Handle("DELETE /api/projects/{id}/remote-permissions", s.requireUIWrite(http.HandlerFunc(s.setRemotePermissions)))
	mux.Handle("GET /api/push", read(s.pushInfo))
	mux.Handle("POST /api/push/subscriptions", s.requireUIWrite(http.HandlerFunc(s.pushSubscribe)))
	mux.Handle("PUT /api/push/subscriptions/{id}", s.requireUIWrite(http.HandlerFunc(s.pushUpdate)))
	mux.Handle("DELETE /api/push/subscriptions/{id}", s.requireUIWrite(http.HandlerFunc(s.pushDelete)))
	mux.Handle("POST /api/push/subscriptions/{id}/test", s.requireUIWrite(http.HandlerFunc(s.pushTest)))
	mux.Handle("GET /api/notifications", read(s.listNotifications))
	mux.Handle("PUT /api/notifications/read", s.requireUIWrite(http.HandlerFunc(s.readNotifications)))
	mux.Handle("PUT /api/notifications/{session}/read", s.requireUIWrite(http.HandlerFunc(s.readNotification)))
	mux.Handle("GET /api/badge", read(s.badge))
	mux.Handle("GET /api/mobile/summary", s.requireMobile(http.HandlerFunc(s.mobileSummary)))
	mux.Handle("GET /api/stats", read(s.getStats))
	mux.Handle("GET /api/history", read(s.getHistory))
	mux.Handle("GET /api/stream", read(s.stream))
	mux.Handle("GET /api/me", read(func(w http.ResponseWriter, _ *http.Request) {
		// Seuil d'alerte de contexte, repris par le son de contexte (0 : désactivé).
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "context_alert": s.ContextAlert,
			"permission_pin": s.PIN != nil})
	}))
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "route inconnue")
	})
	if s.UI != nil {
		// Motif sans méthode, pour ne pas entrer en conflit avec « /api/ ».
		files := http.FileServerFS(s.UI)
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				writeError(w, http.StatusMethodNotAllowed, "méthode non autorisée")
				return
			}
			w.Header().Set("Cache-Control", uiCacheControl(r.URL.Path))
			if strings.HasSuffix(r.URL.Path, ".webmanifest") {
				// Absent de la table de types de Go (et de l'image distroless).
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			files.ServeHTTP(w, r)
		})
	}
	return s.logRequests(securityHeaders(mux))
}

// requireToken vérifie l'en-tête « Authorization: Bearer <jeton> » en temps constant.
func (s *Server) requireToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r, token) {
			unauthorized(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerOK(r *http.Request, token string) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && token != "" && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(token)) == 1
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="projview"`)
	writeError(w, http.StatusUnauthorized, "jeton absent ou invalide")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	resp := map[string]any{"status": "ok", "db": "ok", "version": s.Version}
	code := http.StatusOK
	if err := s.Store.Ping(ctx); err != nil {
		resp["status"], resp["db"] = "error", "injoignable"
		code = http.StatusServiceUnavailable
	} else if v, err := s.Store.SchemaVersion(ctx); err == nil {
		resp["schema"] = v
	}
	writeJSON(w, code, resp)
}

// errInvalid est une erreur de validation d'un événement (réponse 400).
type errInvalid string

func (e errInvalid) Error() string { return string(e) }

// ingest valide, prépare et enregistre une enveloppe, puis diffuse le
// changement et prévient le module d'alertes.
func (s *Server) ingest(ctx context.Context, env hookdata.Envelope) (store.IngestResult, error) {
	var res store.IngestResult
	if len(env.Event) == 0 || env.Event[0] != '{' {
		return res, errInvalid("champ event absent ou non objet")
	}
	if len(env.UID) > 64 {
		return res, errInvalid("uid trop long")
	}
	peek := peekType(env.Event)
	if peek == sessions.EventResume {
		// Reprise automatique (D32) : validée strictement, puis traitée comme
		// un événement de hook (fil de la session, machine d'états).
		if err := checkResume(env.Event); err != nil {
			return res, err
		}
	} else if usagedata.IsSynthetic(peek) {
		switch peek {
		case projectdata.EventSnapshot:
			_, err := s.ingestSnapshot(ctx, env)
			return res, err
		case projectdata.EventHistory:
			return res, s.ingestHistory(ctx, env)
		}
		return res, s.ingestUsage(ctx, env, peek)
	}
	// Mêmes traitements que le client : réduction et masquage refaits ici.
	ev, content, err := hookdata.Prepare(env.Event)
	if err != nil {
		return res, errInvalid("champ event invalide")
	}
	sid, typ := hookdata.Str(ev, "session_id"), hookdata.Str(ev, "hook_event_name")
	if sid == "" || typ == "" {
		return res, errInvalid("session_id et hook_event_name sont obligatoires")
	}
	now := s.Now()
	ts := now
	if env.SentAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, env.SentAt); err == nil {
			ts = t
		}
	}
	if !hookdata.ValidRemoteID(env.RemoteID) {
		env.RemoteID = "" // un identifiant mal formé ne fait pas perdre l'événement
	}
	res, err = s.Store.Ingest(ctx, store.NewEvent{
		UID:        env.UID,
		RemoteID:   env.RemoteID,
		SessionID:  hookdata.Truncate(sid, 128),
		Type:       hookdata.Truncate(typ, 64),
		TS:         ts,
		ReceivedAt: now,
		Machine:    hookdata.Truncate(env.Machine, 128),
		OSUser:     hookdata.Truncate(env.User, 128),
		Cwd:        projectdata.NormPath(hookdata.Truncate(hookdata.Str(ev, "cwd"), 1024)),
		Tool:       hookdata.Truncate(hookdata.Str(ev, "tool_name"), 128),
		Summary:    hookdata.Summarize(ev),
		Content:    content,
		Parsed:     ev,
	})
	if err != nil || res.Duplicate {
		return res, err
	}
	s.Hub.Publish("event", res.Event)
	s.Hub.Publish("session", s.view(res.Session))
	s.closePermissionsAfter(ctx, res.Event.SessionID, res.Event.Type, ev)
	if res.Event.Type == "Stop" {
		s.checkSilentTranscript(ctx, res.Session)
	}
	if res.Change.EnteredWait {
		s.Alerts.Notify(res.Session)
	}
	if res.Change.Planned {
		s.Alerts.NotifyResume(res.Session, alerts.ResumePlanned)
	}
	if res.Change.Resumed {
		s.Alerts.NotifyResume(res.Session, alerts.ResumeFired)
	}
	// Notifications push seules (phase 10) : Discord ne les signale pas.
	if res.Change.EndedTurn {
		s.Alerts.NotifyPush(res.Session, store.PushTurn)
	}
	if res.Change.EnteredError {
		s.Alerts.NotifyPush(res.Session, store.PushError)
	}
	if res.Change.EnteredLimit {
		s.Alerts.NotifyPush(res.Session, store.PushLimit)
	}
	return res, nil
}

// peekType lit hook_event_name sans décoder tout l'événement.
func peekType(raw []byte) string {
	var e struct {
		Name string `json:"hook_event_name"`
	}
	_ = json.Unmarshal(raw, &e)
	return e.Name
}

// ingestUsage enregistre un événement de consommation (projview:usage,
// projview:compact ou projview:status), validé strictement : chiffres et
// identifiants seulement.
func (s *Server) ingestUsage(ctx context.Context, env hookdata.Envelope, typ string) error {
	n := store.NewUsage{
		Machine:    hookdata.Truncate(env.Machine, 128),
		OSUser:     hookdata.Truncate(env.User, 128),
		ReceivedAt: s.Now(),
	}
	var cwd *string
	switch typ {
	case usagedata.EventUsage:
		u, err := usagedata.ParseUsage(env.Event)
		if err != nil {
			return errInvalid(err.Error())
		}
		n.Usage, cwd = &u, &u.Cwd
		n.Cost, n.CostKnown = s.Pricing.Cost(u.Model, usage.Tokens{Input: u.Input, Output: u.Output,
			CacheRead: u.CacheRead, CacheWrite: u.CacheWrite, CacheWrite1h: u.CacheWrite1h})
	case usagedata.EventCompact:
		c, err := usagedata.ParseCompact(env.Event)
		if err != nil {
			return errInvalid(err.Error())
		}
		n.Compact, cwd = &c, &c.Cwd
	case usagedata.EventHealth:
		h, err := usagedata.ParseHealth(env.Event)
		if err != nil {
			return errInvalid(err.Error())
		}
		return s.ingestHealth(ctx, env, h)
	case usagedata.EventStatus:
		st, err := usagedata.ParseStatus(env.Event)
		if err != nil {
			return errInvalid(err.Error())
		}
		n.Status, cwd = &st, &st.Cwd
	default:
		return errInvalid("type d'événement projview inconnu")
	}
	*cwd = hookdata.Truncate(*cwd, 1024)
	sess, err := s.Store.IngestUsage(ctx, n)
	if err != nil {
		return err
	}
	sess = s.checkContextAlert(ctx, s.view(sess))
	s.Hub.Publish("session", sess)
	return nil
}

// checkContextAlert envoie une alerte quand le contexte franchit le seuil, et
// la réarme quand il redescend nettement en dessous (compaction).
func (s *Server) checkContextAlert(ctx context.Context, sess store.Session) store.Session {
	if s.ContextAlert <= 0 || sess.ContextPct == nil {
		return sess
	}
	pct := *sess.ContextPct
	switch {
	case !sess.ContextAlerted && pct >= s.ContextAlert:
		if err := s.Store.SetContextAlerted(ctx, sess.ID, true); err != nil {
			s.Log.Error("alerte de contexte", "err", err)
			return sess
		}
		sess.ContextAlerted = true
		s.Alerts.NotifyContext(sess, pct)
	case sess.ContextAlerted && pct < s.ContextAlert-ContextRearm:
		if err := s.Store.SetContextAlerted(ctx, sess.ID, false); err != nil {
			s.Log.Error("alerte de contexte", "err", err)
			return sess
		}
		sess.ContextAlerted = false
	}
	return sess
}

func (s *Server) postEvent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	var env hookdata.Envelope
	if !decodeBody(w, r, &env) {
		return
	}
	res, err := s.ingest(r.Context(), env)
	var inv errInvalid
	switch {
	case errors.As(err, &inv):
		writeError(w, http.StatusBadRequest, inv.Error())
	case err != nil:
		s.Log.Error("enregistrement d'un événement", "err", err)
		writeError(w, http.StatusInternalServerError, "enregistrement impossible")
	case res.Duplicate:
		writeJSON(w, http.StatusOK, map[string]any{"duplicate": true})
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"id": res.Event.ID})
	}
}

type rejected struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

func (s *Server) postBatch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBatchBytes)
	var b hookdata.Batch
	if !decodeBody(w, r, &b) {
		return
	}
	if len(b.Events) > MaxBatchEvents {
		writeError(w, http.StatusRequestEntityTooLarge, "trop d'événements dans le lot")
		return
	}
	accepted, duplicates := 0, 0
	rej := []rejected{}
	for i, env := range b.Events {
		res, err := s.ingest(r.Context(), env)
		var inv errInvalid
		switch {
		case errors.As(err, &inv):
			rej = append(rej, rejected{Index: i, Error: inv.Error()})
		case err != nil:
			// Erreur du serveur : le client gardera tout le lot et le renverra
			// (les événements déjà enregistrés seront ignorés grâce à leur uid).
			s.Log.Error("enregistrement d'un lot", "err", err, "index", i)
			writeError(w, http.StatusInternalServerError, "enregistrement impossible")
			return
		case res.Duplicate:
			duplicates++
		default:
			accepted++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accepted": accepted, "duplicates": duplicates, "rejected": rej})
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "corps trop volumineux")
			return false
		}
		writeError(w, http.StatusBadRequest, "JSON invalide")
		return false
	}
	return true
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryLimit(w, r, 50)
	if !ok {
		return
	}
	evs, err := s.Store.RecentEvents(r.Context(), limit)
	if err != nil {
		s.Log.Error("lecture des événements", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs})
}

func queryLimit(w http.ResponseWriter, r *http.Request, def int) (int, bool) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return def, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 500 {
		writeError(w, http.StatusBadRequest, "limit doit être compris entre 1 et 500")
		return 0, false
	}
	return n, true
}

// view renvoie la session telle qu'affichée (état « silencieuse » calculé).
func (s *Server) view(sess store.Session) store.Session {
	last, err := time.Parse(time.RFC3339Nano, sess.LastEventAt)
	if err == nil {
		until, _ := time.Parse(time.RFC3339Nano, sess.LimitedUntil)
		resumeAt, _ := time.Parse(time.RFC3339Nano, sess.ResumeAt)
		sess.State = string(sessions.Effective(sessions.State(sess.State), last, s.Now(), until, resumeAt))
	}
	// Jauge : contexte rapporté à la fenêtre d'auto-compaction, comme /context.
	sess.ContextLimit, sess.ContextEstimated = usage.Window(sess.ContextWindow, sess.CompactWindow, sess.Model)
	if sess.Agent == store.AgentCodex {
		sess.ContextLimit, sess.ContextEstimated = sess.CompactWindow, false
	}
	sess.ContextPct = nil
	if sess.ContextAt != "" && sess.ContextLimit > 0 {
		pct := float64(sess.ContextTokens) * 100 / float64(sess.ContextLimit)
		sess.ContextPct = &pct
	}
	return sess
}

func (s *Server) sessionUsage(w http.ResponseWriter, r *http.Request) {
	series, err := s.Store.SessionUsage(r.Context(), r.PathValue("id"), MaxUsagePoints)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session inconnue")
		return
	}
	if err != nil {
		s.Log.Error("lecture de la consommation", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, series)
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	list, err := s.Store.ListSessions(r.Context(), now.Add(-ClosedVisibleFor), 200)
	if err != nil {
		s.Log.Error("lecture des sessions", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	todo := 0
	for i := range list {
		list[i] = s.view(list[i])
		if list[i].State == string(sessions.Waiting) || list[i].State == string(sessions.Error) {
			todo++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list, "todo": todo,
		"now": now.UTC().Format(store.TimeFormat)})
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, err := s.Store.GetSession(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "session inconnue")
		return
	}
	if err != nil {
		s.Log.Error("lecture d'une session", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	tasks, err := s.Store.Tasks(r.Context(), id)
	if err != nil {
		s.Log.Error("lecture des tâches", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"session": s.view(sess), "tasks": tasks})
}

func (s *Server) sessionEvents(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryLimit(w, r, 100)
	if !ok {
		return
	}
	var before int64
	if v := r.URL.Query().Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "before invalide")
			return
		}
		before = n
	}
	evs, err := s.Store.SessionEvents(r.Context(), r.PathValue("id"), before, limit)
	if err != nil {
		s.Log.Error("lecture du fil", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs})
}

// stream est le flux Server-Sent Events : messages « session » et « event ».
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	ch, unsubscribe := s.Hub.Subscribe()
	defer unsubscribe()
	if _, err := w.Write([]byte("retry: 3000\nevent: hello\ndata: {}\n\n")); err != nil {
		return
	}
	if rc.Flush() != nil {
		return
	}
	tick := time.NewTicker(s.Heartbeat)
	defer tick.Stop()
	for {
		var chunk []byte
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			chunk = []byte(": ping\n\n")
		case msg, ok := <-ch:
			if !ok {
				return // abonné trop lent : le navigateur se reconnectera
			}
			chunk = []byte("event: " + msg.Type + "\ndata: " + string(msg.Data) + "\n\n")
		}
		if _, err := w.Write(chunk); err != nil {
			return
		}
		if rc.Flush() != nil {
			return
		}
	}
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// Le healthcheck Docker interroge /api/health toutes les 30 s : pas de bruit.
		level := slog.LevelInfo
		if r.URL.Path == "/api/health" && rec.status == http.StatusOK {
			level = slog.LevelDebug
		}
		// Jamais d'en-tête ni de corps dans le journal : ils peuvent contenir des secrets.
		s.Log.Log(r.Context(), level, "requête", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duree_ms", time.Since(start).Milliseconds(), "remote", r.RemoteAddr)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap permet à http.ResponseController d'atteindre Flush (flux SSE).
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
