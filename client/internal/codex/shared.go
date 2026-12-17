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

	// Borne le travail même sur les longs fils. Ignorer une première ligne
	// tronquée et une dernière ligne dont l'écriture n'est pas terminée.
	start := max(int64(0), info.Size()-(4<<20))
	r := bufio.NewReaderSize(io.NewSectionReader(f, start, info.Size()-start), 64<<10)
	skip := start != 0
	for {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			skip = true
			continue
		}
		if err != nil {
			return false
		}
		if skip {
			skip = false
			continue
		}
		if !bytes.Contains(line, []byte("task_started")) {
			continue
		}
		var ev struct {
			Type    string
			Payload struct {
				Type        string
				Turn        string `json:"turn_id"`
				Attribution struct {
					Turn    string  `json:"turn_id"`
					Root    string  `json:"root_turn_id"`
					Parent  *string `json:"parent_turn_id"`
					Trigger string  `json:"turn_trigger"`
				} `json:"turn_attribution"`
			}
		}
		if json.Unmarshal(line, &ev) != nil || ev.Type != "event_msg" || ev.Payload.Type != "task_started" || ev.Payload.Turn != turn {
			continue
		}
		a := ev.Payload.Attribution
		if a.Turn != turn || a.Root != turn || a.Parent != nil {
			return false
		}
		switch a.Trigger {
		case "composer", "remote_ios", "remote_web", "remote_desktop":
			return true
		case "user":
			return meta.Payload.Source == "cli"
		default:
			return false
		}
	}
}
