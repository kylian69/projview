package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/kylian69/projview/internal/hookdata"
)

// Un tour peut nécessiter une alerte sans permettre de décision à distance.
// La valeur zéro conserve le suivi et laisse la décision à Codex.
type turnReview struct {
	interactive bool
	reviewer    string
}

func (r turnReview) shared() bool { return r.interactive && r.reviewer == "user" }
func (r turnReview) automatic() bool {
	reviewer := strings.TrimSpace(r.reviewer)
	return reviewer != "" && reviewer != "user"
}

// La source du fil ne suffit pas : exec resume peut reprendre un fil interactif.
// Lire seulement les métadonnées locales du fil et du tour courant. Sans preuve
// positive, conserver la demande native. Le format des traces peut évoluer.
func readTurn(path, session string, src map[string]any) turnReview {
	turn := hookdata.Str(src, "turn_id")
	if path == "" || !validID.MatchString(turn) {
		return turnReview{}
	}
	f, err := os.Open(path)
	if err != nil {
		return turnReview{}
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return turnReview{}
	}
	var meta struct {
		Type    string
		Payload struct {
			ID           string
			Source       any    // Les sous-agents utilisent un objet plutôt qu’une chaîne.
			ThreadSource string `json:"thread_source"`
		}
	}
	if json.NewDecoder(io.LimitReader(f, 256<<10)).Decode(&meta) != nil || meta.Type != "session_meta" || meta.Payload.ID != session {
		return turnReview{}
	}
	// Le démon partagé peut enregistrer un terminal classique sous vscode.
	eligible := (meta.Payload.Source == "cli" || meta.Payload.Source == "vscode") &&
		src["agent_id"] == nil && src["agent_type"] == nil
	switch meta.Payload.ThreadSource {
	case "", "user", "agent_created_thread":
	default:
		eligible = false
	}

	// Borne le travail même sur les longs fils. Ignorer la première ligne
	// tronquée. Une fin incomplète peut cacher un changement de revue.
	start := max(int64(0), info.Size()-(4<<20))
	r := bufio.NewReaderSize(io.NewSectionReader(f, start, info.Size()-start), 64<<10)
	if start != 0 {
		if _, err := r.ReadBytes('\n'); err != nil {
			return turnReview{}
		}
	}
	var review turnReview
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && len(line) == 0 {
				return review
			}
			return turnReview{}
		}
		if !bytes.Contains(line, []byte("task_started")) && !bytes.Contains(line, []byte("turn_context")) {
			continue
		}
		var ev struct {
			Type    string
			Payload struct {
				Type        string
				Turn        string `json:"turn_id"`
				Reviewer    string `json:"approvals_reviewer"`
				Attribution struct {
					Turn    string  `json:"turn_id"`
					Root    string  `json:"root_turn_id"`
					Parent  *string `json:"parent_turn_id"`
					Trigger string  `json:"turn_trigger"`
				} `json:"turn_attribution"`
			}
		}
		if json.Unmarshal(line, &ev) != nil {
			return turnReview{}
		}
		if ev.Payload.Turn != turn {
			continue
		}
		if ev.Type == "turn_context" {
			// Chaque contexte remplace le précédent, même sans champ de revue.
			review.reviewer = ev.Payload.Reviewer
			continue
		}
		if ev.Type != "event_msg" || ev.Payload.Type != "task_started" {
			continue
		}
		a := ev.Payload.Attribution
		if a.Turn != turn || a.Root != turn || a.Parent != nil {
			eligible = false
		}
		switch a.Trigger {
		case "composer", "remote_ios", "user":
		default:
			eligible = false
		}
		// Même un tour non interactif peut avoir un approbateur automatique.
		review.interactive = eligible
	}
}
