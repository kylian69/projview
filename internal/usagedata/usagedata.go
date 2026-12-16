// Package usagedata définit les événements synthétiques de consommation
// envoyés par le client (lecture des transcriptions, barre d'état) au serveur,
// par la même enveloppe et la même file que les hooks (D20).
//
// Ces événements ne portent que des chiffres et des identifiants, jamais de
// texte de conversation.
package usagedata

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Noms d'événements synthétiques (champ hook_event_name).
const (
	EventUsage   = "projview:usage"
	EventCompact = "projview:compact"
	EventStatus  = "projview:status"
	EventHealth  = "projview:transcript-health"
)

// IsSynthetic indique si un nom d'événement est un événement projview.
func IsSynthetic(name string) bool { return strings.HasPrefix(name, "projview:") }

// Usage décrit un message API de la transcription.
type Usage struct {
	Event         string `json:"hook_event_name"`
	SessionID     string `json:"session_id"`
	Cwd           string `json:"cwd,omitempty"`
	MessageID     string `json:"message_id"`
	TS            string `json:"ts"`
	Model         string `json:"model,omitempty"`
	Version       string `json:"version,omitempty"`
	Sidechain     bool   `json:"sidechain,omitempty"`
	AgentID       string `json:"agent_id,omitempty"`
	Input         int64  `json:"input_tokens"`
	Output        int64  `json:"output_tokens"`
	CacheRead     int64  `json:"cache_read_tokens"`
	CacheWrite    int64  `json:"cache_write_tokens"`
	CacheWrite1h  int64  `json:"cache_write_1h_tokens,omitempty"`
	ToolCalls     int64  `json:"tool_calls,omitempty"`
	CompactWindow int64  `json:"compact_window,omitempty"`
}

// Context renvoie le contexte occupé après ce message.
func (u Usage) Context() int64 {
	n := u.Input + u.CacheRead + u.CacheWrite
	if strings.HasPrefix(u.SessionID, "codex-") {
		n += u.Output
	}
	return n
}

// Compact décrit une compaction de la conversation.
type Compact struct {
	Event     string `json:"hook_event_name"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd,omitempty"`
	UUID      string `json:"uuid"`
	TS        string `json:"ts"`
	Trigger   string `json:"trigger,omitempty"`
	Pre       int64  `json:"pre_tokens"`
	Post      int64  `json:"post_tokens"`
}

// Health signale des lignes de transcription que le client n'a pas su lire
// (D37) : envoyé seulement quand Unreadable n'est pas nul.
type Health struct {
	Event      string `json:"hook_event_name"`
	SessionID  string `json:"session_id"`
	Cwd        string `json:"cwd,omitempty"`
	TS         string `json:"ts"`
	Version    string `json:"version,omitempty"`
	Read       int64  `json:"read"`
	Unreadable int64  `json:"unreadable"`
}

// RateLimit est un quota de la barre d'état.
type RateLimit struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
}

// Status est un instantané de la barre d'état.
type Status struct {
	Event         string     `json:"hook_event_name"`
	SessionID     string     `json:"session_id"`
	Cwd           string     `json:"cwd,omitempty"`
	TS            string     `json:"ts"`
	Model         string     `json:"model,omitempty"`
	Version       string     `json:"version,omitempty"`
	CostUSD       *float64   `json:"cost_usd,omitempty"`
	UsedPct       *float64   `json:"used_percentage,omitempty"`
	ContextTokens int64      `json:"context_tokens,omitempty"`
	ContextWindow int64      `json:"context_window_size,omitempty"`
	LinesAdded    int64      `json:"lines_added,omitempty"`
	LinesRemoved  int64      `json:"lines_removed,omitempty"`
	FiveHour      *RateLimit `json:"five_hour,omitempty"`
	SevenDay      *RateLimit `json:"seven_day,omitempty"`
}

var (
	idRe   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	textRe = regexp.MustCompile(`^[A-Za-z0-9._:/ \[\]()-]{0,100}$`)
	tsRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`)
)

const maxTokens = 1 << 40

func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func checkCommon(session, ts string) error {
	if !idRe.MatchString(session) {
		return errors.New("session_id invalide")
	}
	if !tsRe.MatchString(ts) {
		return errors.New("ts invalide")
	}
	return nil
}

func checkText(name, v string) error {
	if !textRe.MatchString(v) {
		return fmt.Errorf("%s invalide", name)
	}
	return nil
}

func checkCount(name string, vs ...int64) error {
	for _, v := range vs {
		if v < 0 || v > maxTokens {
			return fmt.Errorf("%s hors bornes", name)
		}
	}
	return nil
}

// ParseUsage décode et valide un événement projview:usage.
func ParseUsage(raw []byte) (Usage, error) {
	var u Usage
	if err := decodeStrict(raw, &u); err != nil {
		return u, fmt.Errorf("usage : %w", err)
	}
	if u.Event != EventUsage {
		return u, errors.New("usage : type inattendu")
	}
	if err := checkCommon(u.SessionID, u.TS); err != nil {
		return u, err
	}
	if !idRe.MatchString(u.MessageID) {
		return u, errors.New("message_id invalide")
	}
	if u.AgentID != "" && !idRe.MatchString(u.AgentID) {
		return u, errors.New("agent_id invalide")
	}
	if err := checkText("model", u.Model); err != nil {
		return u, err
	}
	if err := checkText("version", u.Version); err != nil {
		return u, err
	}
	if err := checkCount("tokens", u.Input, u.Output, u.CacheRead, u.CacheWrite, u.CacheWrite1h, u.ToolCalls, u.CompactWindow); err != nil {
		return u, err
	}
	if u.CacheWrite1h > u.CacheWrite {
		return u, errors.New("cache_write_1h_tokens supérieur à cache_write_tokens")
	}
	return u, nil
}

// ParseCompact décode et valide un événement projview:compact.
func ParseCompact(raw []byte) (Compact, error) {
	var c Compact
	if err := decodeStrict(raw, &c); err != nil {
		return c, fmt.Errorf("compact : %w", err)
	}
	if c.Event != EventCompact {
		return c, errors.New("compact : type inattendu")
	}
	if err := checkCommon(c.SessionID, c.TS); err != nil {
		return c, err
	}
	if !idRe.MatchString(c.UUID) {
		return c, errors.New("uuid invalide")
	}
	if err := checkText("trigger", c.Trigger); err != nil {
		return c, err
	}
	return c, checkCount("tokens", c.Pre, c.Post)
}

// ParseStatus décode et valide un événement projview:status.
func ParseStatus(raw []byte) (Status, error) {
	var s Status
	if err := decodeStrict(raw, &s); err != nil {
		return s, fmt.Errorf("status : %w", err)
	}
	if s.Event != EventStatus {
		return s, errors.New("status : type inattendu")
	}
	if err := checkCommon(s.SessionID, s.TS); err != nil {
		return s, err
	}
	if err := checkText("model", s.Model); err != nil {
		return s, err
	}
	if err := checkText("version", s.Version); err != nil {
		return s, err
	}
	if err := checkCount("valeurs", s.ContextTokens, s.ContextWindow, s.LinesAdded, s.LinesRemoved); err != nil {
		return s, err
	}
	if s.CostUSD != nil && (*s.CostUSD < 0 || *s.CostUSD > 1e7) {
		return s, errors.New("cost_usd hors bornes")
	}
	if s.UsedPct != nil && (*s.UsedPct < 0 || *s.UsedPct > 1000) {
		return s, errors.New("used_percentage hors bornes")
	}
	for _, r := range []*RateLimit{s.FiveHour, s.SevenDay} {
		if r != nil && (r.UsedPercentage < 0 || r.UsedPercentage > 1000) {
			return s, errors.New("quota hors bornes")
		}
	}
	return s, nil
}

// SyntheticModel indique le modèle des messages fabriqués par Claude Code
// lui-même (erreur d'API, réponse absente) : « <synthetic> » dans la
// transcription, « synthetic » une fois passé par Clean.
func SyntheticModel(m string) bool {
	return m == "synthetic" || m == "<synthetic>"
}

// Clean ramène une chaîne libre (modèle, version) à l'alphabet accepté.
func Clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= 100 {
			break
		}
		if r < 128 && textRe.MatchString(string(r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseHealth décode et valide un événement projview:transcript-health.
func ParseHealth(raw []byte) (Health, error) {
	var h Health
	if err := decodeStrict(raw, &h); err != nil {
		return h, fmt.Errorf("transcript-health : %w", err)
	}
	if h.Event != EventHealth {
		return h, errors.New("transcript-health : type inattendu")
	}
	if err := checkCommon(h.SessionID, h.TS); err != nil {
		return h, err
	}
	if err := checkText("version", h.Version); err != nil {
		return h, err
	}
	if err := checkCount("compteurs", h.Read, h.Unreadable); err != nil {
		return h, err
	}
	if h.Unreadable == 0 {
		return h, errors.New("transcript-health : aucune ligne illisible")
	}
	return h, nil
}
