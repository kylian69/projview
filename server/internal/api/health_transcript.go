package api

import (
	"context"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/usagedata"
	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/store"
)

// Seuils de la détection d'une transcription muette (D37).
const (
	SilentStops = 3
	SilentQuiet = 30 * time.Minute
)

// ingestHealth enregistre un signalement de lignes illisibles et alerte à la
// première occurrence d'une version de Claude Code (D37).
func (s *Server) ingestHealth(ctx context.Context, env hookdata.Envelope, h usagedata.Health) error {
	th, first, err := s.Store.RecordTranscriptHealth(ctx, h, s.Now())
	if err != nil {
		return err
	}
	s.Log.Warn("transcription : lignes non lues", "version", th.Version, "non_lues", h.Unreadable,
		"lues", h.Read, "session", h.SessionID, "machine", hookdata.Truncate(env.Machine, 128))
	if !first {
		return nil
	}
	sess, err := s.Store.GetSession(ctx, h.SessionID)
	if err != nil {
		sess = store.Session{ID: h.SessionID, Cwd: h.Cwd, Machine: hookdata.Truncate(env.Machine, 128)}
	}
	s.Alerts.NotifyText(h.SessionID, "transcript-format", "transcript-format:"+th.Version,
		alerts.FormatMessage(sess, th.Version, h.Unreadable, s.alertURL()))
	return nil
}

// checkSilentTranscript alerte une fois quand une session enchaîne les fins
// de tour sans qu'aucune consommation n'arrive (D37).
func (s *Server) checkSilentTranscript(ctx context.Context, sess store.Session) {
	// L’adaptateur Codex ne lit pas les transcriptions Claude Code.
	if sess.Imported || strings.HasPrefix(sess.ID, "codex-") {
		return
	}
	stops, silent, err := s.Store.SilentTranscript(ctx, sess.ID, s.Now(), SilentStops, SilentQuiet)
	if err != nil {
		s.Log.Error("transcription muette", "err", err)
		return
	}
	if !silent {
		return
	}
	s.Log.Warn("transcription muette", "session", sess.ID, "fins_de_tour", stops)
	s.Alerts.NotifyText(sess.ID, "transcript", "transcript", alerts.SilenceMessage(sess, stops, s.alertURL()))
}

// alertURL renvoie l'adresse publique des liens d'alerte (vide sans alerteur).
func (s *Server) alertURL() string {
	if s.Alerts == nil {
		return ""
	}
	return s.Alerts.PublicURL
}
