// Package hookdata prépare les événements de hooks Claude Code : réduction de
// la taille, masquage des secrets, résumé lisible et enveloppe d'envoi.
//
// Il est partagé par le client (avant l'envoi et la mise en file d'attente) et
// par le serveur (à l'ingestion, qui refait les mêmes traitements).
package hookdata

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/redact"
)

const (
	// MaxString est la longueur maximale (en caractères) d'une chaîne de l'événement.
	MaxString = 2000
	// MaxResponse est la longueur maximale des chaînes de tool_response :
	// la base ne doit pas contenir le contenu complet des fichiers lus.
	MaxResponse = 500
	// MaxItems est le nombre maximal d'éléments gardés dans un tableau.
	MaxItems = 100
	// MaxToolInput est la taille maximale (JSON, en octets) de l'entrée
	// d'outil gardée avec une demande d'autorisation.
	MaxToolInput = 8 << 10
	// MaxDepth est la profondeur d'imbrication au-delà de laquelle tout est remplacé.
	MaxDepth = 12
	// MaxEventBytes est la taille maximale d'un événement préparé.
	MaxEventBytes = 256 << 10
	// Cut marque une valeur tronquée ou supprimée.
	Cut = "[TRONQUÉ]"
)

// Envelope est le format envoyé par les machines émettrices au serveur.
type Envelope struct {
	// UID est créé par le client ; il permet au serveur d'ignorer un renvoi.
	UID     string          `json:"uid,omitempty"`
	Machine string          `json:"machine"`
	User    string          `json:"user"`
	SentAt  string          `json:"sent_at"`
	Event   json.RawMessage `json:"event"`
	// RemoteID est l'identifiant Remote Control de la session Claude Code
	// (session_…), absent si elle n'en a pas.
	RemoteID string `json:"remote_id,omitempty"`
}

var remoteID = regexp.MustCompile(`^session_[A-Za-z0-9]{10,64}$`)

// ValidRemoteID valide un identifiant Remote Control : il finit dans l'adresse
// d'un lien, et doit donc avoir exactement la forme attendue.
func ValidRemoteID(id string) bool { return remoteID.MatchString(id) }

// Batch est le corps de POST /api/events/batch.
type Batch struct {
	Events []Envelope `json:"events"`
}

// ErrNotObject signale un événement qui n'est pas un objet JSON.
var ErrNotObject = errors.New("l'événement n'est pas un objet JSON")

// Prepare décode l'événement brut, le réduit (Trim), masque ses secrets et le
// réencode. Le résultat est un objet JSON compact.
func Prepare(raw []byte) (map[string]any, []byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, nil, ErrNotObject
	}
	Trim(m)
	redact.Value(m)
	out, err := marshal(m)
	if err != nil {
		return nil, nil, err
	}
	if len(out) > MaxEventBytes {
		// Cas extrême : on garde l'événement mais sans ses données d'outil.
		for _, k := range []string{"tool_response", "tool_input", "last_assistant_message", "prompt"} {
			if _, ok := m[k]; ok {
				m[k] = Cut
			}
		}
		if out, err = marshal(m); err != nil {
			return nil, nil, err
		}
	}
	return m, out, nil
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// Trim réduit l'événement sur place : chaînes tronquées (plus court pour
// tool_response), tableaux limités, imbrication bornée.
func Trim(m map[string]any) {
	for k, v := range m {
		limit := MaxString
		if k == "tool_response" {
			limit = MaxResponse
		}
		m[k] = trimValue(v, limit, 1)
	}
}

func trimValue(v any, limit, depth int) any {
	if depth > MaxDepth {
		return Cut
	}
	switch t := v.(type) {
	case string:
		return Truncate(t, limit)
	case map[string]any:
		for k, val := range t {
			t[k] = trimValue(val, limit, depth+1)
		}
		return t
	case []any:
		if len(t) > MaxItems {
			t = append(t[:MaxItems:MaxItems], Cut)
		}
		for i := range t {
			t[i] = trimValue(t[i], limit, depth+1)
		}
		return t
	default:
		return v
	}
}

// Truncate coupe s à n caractères au plus, en terminant par « … » si besoin.
func Truncate(s string, n int) string {
	if len(s) <= n { // rapide : n octets ≤ n caractères
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Str lit une chaîne dans un objet JSON décodé ("" si absente ou d'un autre type).
func Str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// Obj lit un sous-objet (nil si absent).
func Obj(m map[string]any, key string) map[string]any {
	o, _ := m[key].(map[string]any)
	return o
}

// Summarize produit un résumé court (200 caractères au plus), masqué, de
// l'événement : la commande, le fichier ou le motif de l'outil, le prompt, le
// message de notification…
func Summarize(ev map[string]any) string {
	in := Obj(ev, "tool_input")
	var candidates []string
	switch Str(ev, "hook_event_name") {
	case "UserPromptSubmit":
		candidates = []string{Str(ev, "prompt")}
	case "Notification":
		candidates = []string{Str(ev, "message")}
	case "Stop", "SubagentStop":
		candidates = []string{Str(ev, "last_assistant_message"), Str(ev, "agent_type")}
	case "StopFailure":
		if Str(ev, "error") == "rate_limit" {
			// Le message porte l'heure de levée : « … · resets 1:40am (UTC) ».
			candidates = []string{Str(ev, "last_assistant_message"), Str(ev, "error_details"), Str(ev, "error")}
		} else {
			candidates = []string{Str(ev, "error"), Str(ev, "error_details")}
		}
	case "projview:resume":
		candidates = []string{resumeSummary(ev)}
	case "PostToolUseFailure":
		candidates = []string{firstLine(Str(ev, "error")) + " — " + toolDetail(in)}
	case "TaskCreated", "TaskCompleted":
		candidates = []string{Str(ev, "task_subject")}
	case "SessionStart":
		candidates = []string{Str(ev, "source")}
	case "SessionEnd":
		candidates = []string{Str(ev, "reason")}
	case "SubagentStart":
		candidates = []string{Str(ev, "agent_type")}
	case "PreCompact", "PostCompact":
		candidates = []string{Str(ev, "trigger")}
	default:
		candidates = []string{toolDetail(in)}
	}
	for _, c := range candidates {
		c = strings.Trim(strings.TrimSpace(c), "— ")
		if c != "" {
			return redact.String(Truncate(strings.Join(strings.Fields(c), " "), 200))
		}
	}
	return ""
}

// resumeSummary décrit un événement de reprise automatique (D32).
func resumeSummary(ev map[string]any) string {
	switch Str(ev, "phase") {
	case "planned":
		if t, err := time.Parse(time.RFC3339, Str(ev, "resume_at")); err == nil {
			return "reprise automatique prévue à " + t.UTC().Format("15:04") + " UTC"
		}
		return "reprise automatique prévue"
	case "fired":
		return "reprise automatique lancée"
	case "skipped":
		switch Str(ev, "reason") {
		case "cancelled":
			return "reprise automatique annulée"
		case "disabled":
			return "reprise automatique désactivée (PROJVIEW_AUTORESUME=0)"
		case "max_attempts":
			return "pas de reprise : 3 reprises de suite déjà faites"
		case "too_far":
			return "pas de reprise : limite levée dans plus de 24 h"
		}
		return "pas de reprise automatique"
	}
	return ""
}

// toolDetail extrait l'argument le plus parlant d'un appel d'outil.
func toolDetail(in map[string]any) string {
	if in == nil {
		return ""
	}
	if id := Str(in, "taskId"); id != "" {
		return "tâche " + id + " → " + Str(in, "status")
	}
	for _, k := range []string{"command", "file_path", "pattern", "url", "query", "subject", "description", "prompt", "skill"} {
		if v := Str(in, k); strings.TrimSpace(v) != "" {
			return v
		}
	}
	if files, ok := in["files"].([]any); ok { // patch de Codex
		var names []string
		for _, f := range files {
			if s, _ := f.(string); s != "" {
				names = append(names, s)
			}
		}
		return strings.Join(names, ", ")
	}
	return ""
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}
