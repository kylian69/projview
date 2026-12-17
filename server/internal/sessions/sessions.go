// Package sessions contient la machine d'états d'une session Claude Code.
//
// Apply est une fonction pure : elle reçoit l'état courant et un événement, et
// renvoie le nouvel état. Les règles suivent PLAN.md §3 « États d'une
// session », corrigées par les captures réelles (voir docs/decisions.md, D18).
package sessions

import (
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/limits"
)

// State est l'état d'une session.
type State string

// États possibles. Silent n'est jamais stocké : il est calculé à la lecture.
const (
	Unknown State = "unknown"
	Idle    State = "idle"    // tour terminé, ou session ouverte sans prompt
	Working State = "working" // Claude travaille
	Waiting State = "waiting" // attend une action (permission, question…)
	Error   State = "error"   // erreur d'API ou échecs d'outil répétés
	Limited State = "limited" // limite d'usage atteinte, en attente de sa levée (D32)
	Closed  State = "closed"  // SessionEnd reçu
	Silent  State = "silent"  // aucun événement depuis SilentAfter
)

// Motifs d'attente.
const (
	ReasonPermission  = "permission"
	ReasonInput       = "input"
	ReasonElicitation = "elicitation"
	ReasonIdle        = "idle"
)

// SilentAfter est la durée sans événement au-delà de laquelle une session
// non fermée est considérée comme silencieuse.
const SilentAfter = 30 * time.Minute

// FailureLimit est le nombre d'échecs d'outil consécutifs qui met la session en erreur.
const FailureLimit = 3

// Snapshot est l'état d'une session utile à la machine d'états.
type Snapshot struct {
	State         State
	StateAt       time.Time // horodatage de l'événement qui a fixé l'état
	WaitingReason string
	WaitingDetail string
	WaitingSince  time.Time
	FailureStreak int
	ErrorDetail   string
	// Limite d'usage (D32) : heure de levée annoncée, heure de reprise prévue
	// par projview resume-wait (zéro si aucune), reprises lancées.
	LimitedUntil time.Time
	ResumeAt     time.Time
	Resumes      int
}

// EventResume est l'événement synthétique envoyé par projview resume-wait.
const EventResume = "projview:resume"

// Input est un événement réduit aux champs utiles.
type Input struct {
	Codex            bool
	PermissionHeld   bool   // Codex : une demande attend dans projview (voir transition)
	Type             string // hook_event_name
	TS               time.Time
	Summary          string // résumé masqué de l'événement
	Tool             string
	NotificationType string
	Source           string // SessionStart
	IsInterrupt      bool   // PostToolUseFailure
	Error            string // StopFailure : type d'erreur (rate_limit…)
	Message          string // StopFailure : message d'erreur (heure de levée)
	Phase            string // projview:resume : planned, fired, skipped
	ResetsAt         time.Time
	ResumeAt         time.Time
}

// Change décrit l'effet d'un événement.
type Change struct {
	Applied      bool // l'événement était assez récent pour être pris en compte
	EnteredWait  bool // début d'un épisode d'attente
	LeftWait     bool // fin d'un épisode d'attente
	EnteredLimit bool // limite d'usage atteinte
	Planned      bool // reprise automatique prévue (projview:resume planned)
	Resumed      bool // session réveillée (projview:resume fired)
	EndedTurn    bool // fin de tour (Stop pris en compte), pour les notifications push
	EnteredError bool // passage en erreur
}

// Apply calcule le nouvel état. Un événement plus ancien que l'état courant
// (arrivé en retard par la file d'attente du client) ne change rien.
func Apply(s Snapshot, in Input) (Snapshot, Change) {
	if !s.StateAt.IsZero() && in.TS.Before(s.StateAt) {
		return s, Change{}
	}
	prev := s
	next, ok := transition(s, in)
	if !ok {
		return s, Change{}
	}
	next.StateAt = in.TS
	if next.State != Waiting {
		next.WaitingReason, next.WaitingDetail, next.WaitingSince = "", "", time.Time{}
	}
	if next.State != Error {
		next.ErrorDetail = ""
	}
	if next.State != Limited {
		next.LimitedUntil, next.ResumeAt = time.Time{}, time.Time{}
	}
	return next, Change{
		Applied:      true,
		EnteredWait:  next.State == Waiting && prev.State != Waiting,
		LeftWait:     prev.State == Waiting && next.State != Waiting,
		EnteredLimit: next.State == Limited && prev.State != Limited,
		Planned:      in.Type == EventResume && in.Phase == "planned",
		Resumed:      in.Type == EventResume && in.Phase == "fired",
		EndedTurn:    in.Type == "Stop" && next.State == Idle,
		EnteredError: next.State == Error && prev.State != Error,
	}
}

// transition renvoie le nouvel état et false si l'événement ne change pas l'état.
func transition(s Snapshot, in Input) (Snapshot, bool) {
	// Une session fermée ne se rouvre que par un nouveau départ ou un prompt.
	if s.State == Closed && in.Type != "SessionStart" && in.Type != "UserPromptSubmit" {
		return s, false
	}
	if in.Codex && s.State == Waiting && s.WaitingReason == ReasonPermission {
		switch in.Type {
		case "PreToolUse":
			// Codex livre le PreToolUse de la commande demandée en même temps
			// que la demande, parfois juste après.
			if in.PermissionHeld || joinDetail(in.Tool, in.Summary) == s.WaitingDetail {
				return s, false
			}
		case "PostToolUse", "PostToolUseFailure":
			// Codex exécute d'autres commandes pendant qu'une demande attend
			// dans projview : seule la fin de la commande demandée compte.
			if in.PermissionHeld {
				return s, false
			}
		}
	}
	switch in.Type {
	case "SessionStart":
		// Codex peut livrer le démarrage asynchrone après le premier prompt.
		if in.Codex && (s.State == Working || s.State == Waiting) {
			return s, false
		}
		// source "compact" : la compaction automatique a lieu au milieu d'un
		// tour, Claude continue de travailler.
		if in.Source == "compact" && s.State != Closed && s.State != Unknown && s.State != "" {
			return s, false
		}
		s.State, s.FailureStreak = Idle, 0
	case "UserPromptSubmit":
		s.State, s.FailureStreak = Working, 0
	case "PreToolUse", "PermissionDenied":
		s.State = Working
	case "PostToolUse":
		s.State, s.FailureStreak = Working, 0
	case "PostToolUseFailure":
		if in.IsInterrupt {
			s.State = Working
			break
		}
		s.FailureStreak++
		if s.FailureStreak >= FailureLimit {
			s.State, s.ErrorDetail = Error, in.Summary
		} else {
			s.State = Working
		}
	case "PermissionRequest":
		s = wait(s, in, ReasonPermission, in.Summary)
		if in.Tool != "" {
			s.WaitingDetail = joinDetail(in.Tool, in.Summary)
		}
	case "Notification":
		reason := notificationReason(in.NotificationType)
		if reason == "" {
			return s, false
		}
		// La notification permission_prompt suit la PermissionRequest et ne
		// porte qu'un message générique : on garde le détail déjà connu.
		if s.State == Waiting && s.WaitingDetail != "" {
			if s.WaitingReason == reason {
				return s, false
			}
			s.WaitingReason = reason
			return s, true
		}
		s = wait(s, in, reason, in.Summary)
	case "Stop":
		s.State = Idle
	case "StopFailure":
		if in.Error != "rate_limit" {
			s.State, s.ErrorDetail = Error, in.Summary
			break
		}
		s.State, s.ResumeAt = Limited, time.Time{}
		s.LimitedUntil, _ = limits.ResetAt(in.Message, in.TS)
	case EventResume:
		switch in.Phase {
		case "planned":
			if s.State != Limited {
				return s, false // limite déjà levée par une reprise manuelle
			}
			s.ResumeAt = in.ResumeAt
			if s.LimitedUntil.IsZero() {
				s.LimitedUntil = in.ResetsAt
			}
		case "fired":
			if s.State != Limited {
				return s, false
			}
			s.State, s.Resumes = Working, s.Resumes+1
		case "skipped":
			if s.State != Limited {
				return s, false
			}
			s.ResumeAt = time.Time{}
		default:
			return s, false
		}
	case "SessionEnd":
		s.State = Closed
	default:
		// SubagentStart/Stop, TaskCreated/Completed, PreCompact/PostCompact… :
		// enregistrés, sans effet sur l'état. Un SubagentStop interne arrive
		// après le Stop du tour (capture du 11/12/2026).
		return s, false
	}
	return s, true
}

func wait(s Snapshot, in Input, reason, detail string) Snapshot {
	if s.State != Waiting {
		s.WaitingSince = in.TS
	}
	s.State, s.WaitingReason, s.WaitingDetail = Waiting, reason, detail
	return s
}

func joinDetail(tool, summary string) string {
	if summary == "" {
		return tool
	}
	return tool + " : " + summary
}

func notificationReason(t string) string {
	switch t {
	case "permission_prompt":
		return ReasonPermission
	case "agent_needs_input":
		return ReasonInput
	case "elicitation_dialog", "elicitation_url_dialog":
		return ReasonElicitation
	case "idle_prompt":
		return ReasonIdle
	default:
		return ""
	}
}

// Effective renvoie l'état affiché : Silent si la session n'est pas fermée et
// n'a rien envoyé depuis SilentAfter. Une session en pause (limite) reste en
// pause jusqu'à une heure après la levée ou la reprise prévue (pause comprise).
func Effective(state State, lastEvent, now time.Time, pausedUntil ...time.Time) State {
	if state == Limited {
		for _, t := range pausedUntil {
			if !t.IsZero() && now.Before(t.Add(time.Hour)) {
				return state
			}
		}
	}
	if state != Closed && !lastEvent.IsZero() && now.Sub(lastEvent) > SilentAfter {
		return Silent
	}
	return state
}

// FromEvent construit l'Input à partir d'un événement décodé (et déjà préparé
// par hookdata.Prepare).
func FromEvent(ev map[string]any, ts time.Time) Input {
	in := Input{
		Codex:            strings.HasPrefix(hookdata.Str(ev, "session_id"), "codex-"),
		Type:             hookdata.Str(ev, "hook_event_name"),
		TS:               ts,
		Summary:          hookdata.Summarize(ev),
		Tool:             hookdata.Str(ev, "tool_name"),
		NotificationType: hookdata.Str(ev, "notification_type"),
		Source:           hookdata.Str(ev, "source"),
	}
	in.IsInterrupt, _ = ev["is_interrupt"].(bool)
	in.Error = hookdata.Str(ev, "error")
	in.Message = hookdata.Str(ev, "last_assistant_message") + " " + hookdata.Str(ev, "error_details")
	in.Phase = hookdata.Str(ev, "phase")
	in.ResetsAt, _ = time.Parse(time.RFC3339, hookdata.Str(ev, "resets_at"))
	in.ResumeAt, _ = time.Parse(time.RFC3339, hookdata.Str(ev, "resume_at"))
	return in
}
