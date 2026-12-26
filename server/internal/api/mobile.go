package api

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kylian69/projview/server/internal/sessions"
	"github.com/kylian69/projview/server/internal/store"
)

const (
	// MaxMobileSessions borne le résumé de l'iPhone (Summary.maxSessions côté Swift).
	MaxMobileSessions = 8
	// MaxMobileBytes est la limite d'ActivityKit pour l'état d'une Live
	// Activity : l'app refuse un résumé qui l'atteint.
	MaxMobileBytes = 4096
	// maxMobileText borne les noms de projet et de branche, en caractères.
	maxMobileText = 40
)

// mobileSummary est le contrat de ios/Shared/Summary.swift (D45). Il s'affiche
// sur l'écran verrouillé : ni chemin, ni prompt, ni commande, ni détail
// d'attente, ni machine.
type mobileSummary struct {
	GeneratedAt string          `json:"generated_at"`
	Waiting     int             `json:"waiting"`
	Active      int             `json:"active"`
	Sessions    []mobileSession `json:"sessions"`
}

type mobileSession struct {
	ID           string   `json:"id"`
	Agent        string   `json:"agent"`
	Project      string   `json:"project"`
	Branch       string   `json:"branch,omitempty"` // worktrees seulement
	State        string   `json:"state"`
	WaitingKind  string   `json:"waiting_kind,omitempty"`
	ContextPct   *float64 `json:"context_pct,omitempty"`
	Tokens       int64    `json:"tokens,omitempty"`
	CostUSD      float64  `json:"cost_usd,omitempty"`
	StartedAt    string   `json:"started_at"`
	LastEventAt  string   `json:"last_event_at"`
	LimitedUntil string   `json:"limited_until,omitempty"`
	ResumeAt     string   `json:"resume_at,omitempty"`
	Pinned       bool     `json:"pinned"`
	RemoteID     string   `json:"remote_id,omitempty"` // lien « Ouvrir dans Claude » (phase 13)
}

// requireMobile n'accepte que le jeton mobile en Bearer : ni le jeton de
// lecture, ni le cookie de l'interface. Sans jeton configuré, la route
// n'existe pas.
func (s *Server) requireMobile(next http.Handler) http.Handler {
	if s.MobileToken == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "route inconnue")
		})
	}
	return s.requireToken(s.MobileToken, next)
}

// MobileHandler est le routeur du port HTTPS local de l'app (D46) : le résumé,
// et rien d'autre. À construire après Handler, qui partage ce Server.
func (s *Server) MobileHandler() http.Handler {
	s.defaults()
	mux := http.NewServeMux()
	mux.Handle("GET /api/mobile/summary", s.requireMobile(http.HandlerFunc(s.mobileSummary)))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "route inconnue")
	})
	return s.logRequests(securityHeaders(mux))
}

func (s *Server) mobileSummary(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	list, err := s.Store.ListSessions(r.Context(), now, 200)
	if err != nil {
		s.Log.Error("résumé mobile", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	// Même compte que le badge des notifications.
	todo, err := s.Store.TodoCount(r.Context(), now)
	if err != nil {
		s.Log.Error("résumé mobile", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	for i := range list {
		list[i] = s.view(list[i])
	}
	body, err := encodeMobile(buildMobile(list, todo, now))
	if err != nil {
		s.Log.Error("résumé mobile", "err", err)
		writeError(w, http.StatusInternalServerError, "lecture impossible")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
	s.saveAppExpiry(r, now)
}

// headerAppExpires porte la fin de validité de l'app iOS (RFC 3339), envoyée à
// chaque lecture ; elle sert au rappel Discord (D54).
const headerAppExpires = "X-Projview-App-Expires"

// saveAppExpiry garde l'échéance transmise. Une valeur absente, illisible,
// passée ou à plus de 370 jours est ignorée ; le résumé est déjà parti.
func (s *Server) saveAppExpiry(r *http.Request, now time.Time) {
	at, err := time.Parse(time.RFC3339, r.Header.Get(headerAppExpires))
	if err != nil || at.Before(now) || at.After(now.AddDate(0, 0, 370)) {
		return
	}
	changed, err := s.Store.SetAppExpiry(context.WithoutCancel(r.Context()), at)
	if err != nil {
		s.Log.Error("expiration de l'app : enregistrement", "err", err)
	} else if changed {
		s.Log.Info("expiration de l'app", "date", mobileDate(at))
	}
}

// buildMobile résume des sessions déjà passées par view (état effectif).
func buildMobile(list []store.Session, todo int, now time.Time) mobileSummary {
	open := make([]store.Session, 0, len(list))
	for _, sess := range list {
		if sess.State != string(sessions.Closed) && sess.State != string(sessions.Silent) {
			open = append(open, sess)
		}
	}
	slices.SortStableFunc(open, func(a, b store.Session) int {
		if d := mobileRank(a) - mobileRank(b); d != 0 {
			return d
		}
		return mobileTime(b.LastEventAt).Compare(mobileTime(a.LastEventAt))
	})
	out := mobileSummary{GeneratedAt: mobileDate(now), Waiting: todo, Active: len(open), Sessions: []mobileSession{}}
	for _, sess := range open[:min(len(open), MaxMobileSessions)] {
		out.Sessions = append(out.Sessions, toMobile(sess, now))
	}
	return out
}

// mobileRank ordonne les sessions : à traiter, épinglées, en pause, au
// travail, puis les autres.
func mobileRank(sess store.Session) int {
	st := sessions.State(sess.State)
	switch {
	case st == sessions.Waiting, st == sessions.Error,
		st == sessions.Limited && (sess.ResumeAt == "" || sess.AutoresumeCancelled):
		return 0
	case sess.PinnedAt != "":
		return 1
	case st == sessions.Limited:
		return 2
	case st == sessions.Working:
		return 3
	}
	return 4
}

func toMobile(sess store.Session, now time.Time) mobileSession {
	last := mobileTime(sess.LastEventAt)
	if last.IsZero() {
		last = now
	}
	started := mobileTime(sess.StartedAt)
	if started.IsZero() {
		started = last
	}
	// Sans les lectures du cache : le contexte relu à chaque message ferait
	// l'essentiel du total (97 % sur une longue session).
	m := mobileSession{
		ID: sess.ID, Agent: "claude", Project: mobileProject(sess), State: sess.State,
		Tokens:    sess.TokensIn + sess.TokensOut + sess.CacheWrite,
		StartedAt: mobileDate(started), LastEventAt: mobileDate(last), Pinned: sess.PinnedAt != "",
		RemoteID: sess.RemoteID,
	}
	if m.State == "" {
		m.State = string(sessions.Unknown)
	}
	if store.IsCodexSession(sess.ID) {
		m.Agent = "codex" // contrat de l'app iOS (D45) : pas de coût pour Codex
	} else {
		m.CostUSD = math.Round(sess.CostUSD*100) / 100
	}
	if sess.Worktree {
		m.Branch = clip(sess.Branch)
	}
	if sess.ContextPct != nil {
		pct := math.Round(*sess.ContextPct*10) / 10
		m.ContextPct = &pct
	}
	switch sessions.State(sess.State) {
	case sessions.Waiting:
		m.WaitingKind = sess.WaitingReason
	case sessions.Limited:
		if t := mobileTime(sess.LimitedUntil); !t.IsZero() {
			m.LimitedUntil = mobileDate(t)
		}
		if t := mobileTime(sess.ResumeAt); !t.IsZero() && !sess.AutoresumeCancelled {
			m.ResumeAt = mobileDate(t)
		}
	}
	return m
}

// mobileProject renvoie le nom du projet, sinon le seul nom du dossier
// (jamais le chemin), sinon « ? ».
func mobileProject(sess store.Session) string {
	name := strings.TrimSpace(sess.ProjectName)
	if name == "" {
		dir := strings.TrimRight(sess.Cwd, `/\`)
		name = strings.TrimSpace(dir[strings.LastIndexAny(dir, `/\`)+1:])
	}
	if name == "" {
		return "?"
	}
	return clip(name)
}

func clip(s string) string {
	if r := []rune(s); len(r) > maxMobileText {
		return string(r[:maxMobileText-1]) + "…"
	}
	return s
}

func mobileTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// mobileDate écrit une date en UTC sans fractions de seconde.
func mobileDate(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// encodeMobile encode le résumé sous MaxMobileBytes, en retirant au besoin les
// dernières sessions ; waiting et active gardent les vrais totaux.
func encodeMobile(m mobileSummary) ([]byte, error) {
	for {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(m); err != nil {
			return nil, err
		}
		if buf.Len() < MaxMobileBytes || len(m.Sessions) == 0 {
			return buf.Bytes(), nil
		}
		m.Sessions = m.Sessions[:len(m.Sessions)-1]
	}
}
