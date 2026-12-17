package codex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/kylian69/projview/internal/hookdata"
)

// La source du fil ne suffit pas : exec resume peut reprendre un fil interactif.
// Lire seulement les métadonnées locales du fil et du tour courant. Sans preuve
// positive, conserver la demande native. Le format des traces peut évoluer.
func interactiveTurn(path, session string, src map[string]any) bool {
	turn := hookdata.Str(src, "turn_id")
	if path == "" || !validID.MatchString(turn) || src["agent_id"] != nil || src["agent_type"] != nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	var meta struct {
		Type    string
		Payload struct {
			ID, Source   string
			ThreadSource string `json:"thread_source"`
		}
	}
	if json.NewDecoder(io.LimitReader(f, 256<<10)).Decode(&meta) != nil || meta.Type != "session_meta" || meta.Payload.ID != session {
		return false
	}
	switch meta.Payload.Source {
	case "cli", "vscode":
	default:
		return false
	}
	switch meta.Payload.ThreadSource {
	case "", "user", "agent_created_thread":
	default:
		return false
	}

	// Borne le travail même sur les longs fils. Ignorer la première ligne
	// tronquée. Une fin incomplète peut cacher un changement de revue.
	start := max(int64(0), info.Size()-(4<<20))
	r := bufio.NewReaderSize(io.NewSectionReader(f, start, info.Size()-start), 64<<10)
	if start != 0 {
		if _, err := r.ReadBytes('\n'); err != nil {
			return false
		}
	}
	interactive, human := false, false
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return errors.Is(err, io.EOF) && len(line) == 0 && interactive && human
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
			return false
		}
		if ev.Payload.Turn != turn {
			continue
		}
		if ev.Type == "turn_context" {
			// Chaque contexte remplace le précédent, même sans champ de revue.
			human = ev.Payload.Reviewer == "user"
			continue
		}
		if ev.Type != "event_msg" || ev.Payload.Type != "task_started" {
			continue
		}
		a := ev.Payload.Attribution
		if a.Turn != turn || a.Root != turn || a.Parent != nil {
			return false
		}
		switch a.Trigger {
		case "composer", "remote_ios":
			interactive = true
		case "user":
			if meta.Payload.Source != "cli" {
				return false
			}
			interactive = true
		default:
			return false
		}
	}
}
