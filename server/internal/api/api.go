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

	"github.com/kylian69/projview/internal/redact"
	"github.com/kylian69/projview/server/internal/store"
)

// MaxBodyBytes limite la taille d'un événement reçu.
const MaxBodyBytes = 1 << 20

// Server porte les dépendances des gestionnaires HTTP.
type Server struct {
	Store      *store.Store
	WriteToken string
	ReadToken  string
	Version    string
	UI         fs.FS // contenu web compilé ; nil pour ne servir que l'API
	Log        *slog.Logger
	Now        func() time.Time
}

// Handler construit le routeur.
func (s *Server) Handler() http.Handler {
	if s.Now == nil {
		s.Now = time.Now
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.Handle("POST /api/events", s.requireToken(s.WriteToken, http.HandlerFunc(s.postEvent)))
	mux.Handle("GET /api/events", s.requireToken(s.ReadToken, http.HandlerFunc(s.listEvents)))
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
			files.ServeHTTP(w, r)
		})
	}
	return s.logRequests(mux)
}

// requireToken vérifie l'en-tête « Authorization: Bearer <jeton> » en temps constant.
func (s *Server) requireToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="projview"`)
			writeError(w, http.StatusUnauthorized, "jeton absent ou invalide")
			return
		}
		next.ServeHTTP(w, r)
	})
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

// envelope est le format envoyé par les machines émettrices : l'événement brut
// du hook Claude Code, accompagné de la machine, de l'utilisateur et de l'heure d'envoi.
type envelope struct {
	Machine string          `json:"machine"`
	User    string          `json:"user"`
	SentAt  string          `json:"sent_at"`
	Event   json.RawMessage `json:"event"`
}

type hookFields struct {
	SessionID     string          `json:"session_id"`
	HookEventName string          `json:"hook_event_name"`
	Cwd           string          `json:"cwd"`
	ToolName      string          `json:"tool_name"`
	ToolInput     json.RawMessage `json:"tool_input"`
	Prompt        string          `json:"prompt"`
	Message       string          `json:"message"`
}

func (s *Server) postEvent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	var env envelope
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&env); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "événement trop volumineux")
			return
		}
		writeError(w, http.StatusBadRequest, "JSON invalide")
		return
	}
	if len(env.Event) == 0 || env.Event[0] != '{' {
		writeError(w, http.StatusBadRequest, "champ event absent ou non objet")
		return
	}
	var h hookFields
	if err := json.Unmarshal(env.Event, &h); err != nil {
		writeError(w, http.StatusBadRequest, "champ event invalide")
		return
	}
	if h.SessionID == "" || h.HookEventName == "" {
		writeError(w, http.StatusBadRequest, "session_id et hook_event_name sont obligatoires")
		return
	}

	now := s.Now()
	ts := now
	if env.SentAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, env.SentAt); err == nil {
			ts = t
		}
	}
	id, err := s.Store.InsertEvent(r.Context(), store.NewEvent{
		SessionID:  truncate(h.SessionID, 128),
		Type:       truncate(h.HookEventName, 64),
		TS:         ts,
		ReceivedAt: now,
		Machine:    truncate(env.Machine, 128),
		OSUser:     truncate(env.User, 128),
		Cwd:        truncate(h.Cwd, 1024),
		Tool:       truncate(h.ToolName, 128),
		Summary:    redact.String(summarize(h)),
		Content:    redact.JSON(env.Event),
	})
	if err != nil {
		s.Log.Error("enregistrement d'un événement", "err", err)
		writeError(w, http.StatusInternalServerError, "enregistrement impossible")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			writeError(w, http.StatusBadRequest, "limit doit être compris entre 1 et 500")
			return
		}
		limit = n
	}
	evs, err := s.Store.RecentEvents(r.Context(), limit)
	if err != nil {
		s.Log.Error("lecture des événements", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": evs})
}

// summarize produit un résumé court et lisible de l'événement.
func summarize(h hookFields) string {
	var in struct {
		Command     string `json:"command"`
		FilePath    string `json:"file_path"`
		Pattern     string `json:"pattern"`
		URL         string `json:"url"`
		Description string `json:"description"`
	}
	if len(h.ToolInput) > 0 {
		_ = json.Unmarshal(h.ToolInput, &in)
	}
	for _, v := range []string{in.Command, in.FilePath, in.Pattern, in.URL, in.Description, h.Prompt, h.Message} {
		if v = strings.TrimSpace(v); v != "" {
			return truncate(strings.Join(strings.Fields(v), " "), 200)
		}
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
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

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
