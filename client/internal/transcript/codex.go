package transcript

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/usagedata"
)

// Les champs de cache sont inclus dans l'entrée, le raisonnement dans la sortie.
type codexCounts struct {
	Input   int64 `json:"input_tokens"`
	Cached  int64 `json:"cached_input_tokens"`
	Written int64 `json:"cache_write_input_tokens"`
	Output  int64 `json:"output_tokens"`
}

type codexLine struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Payload   struct {
		Type   string       `json:"type"`
		Model  string       `json:"model"`
		Thread string       `json:"thread_id"`
		Usage  *codexCounts `json:"usage"`
		Total  *codexCounts `json:"thread_token_usage"`
		Info   *struct {
			Last   *codexCounts `json:"last_token_usage"`
			Total  *codexCounts `json:"total_token_usage"`
			Window int64        `json:"model_context_window"`
		} `json:"info"`
		Limits *codexLimits `json:"rate_limits"`
	} `json:"payload"`
}

type codexWindow struct {
	Used    float64 `json:"used_percent"`
	Minutes int64   `json:"window_minutes"`
	Resets  int64   `json:"resets_at"`
}

type codexLimits struct {
	ID        string       `json:"limit_id"`
	Primary   *codexWindow `json:"primary"`
	Secondary *codexWindow `json:"secondary"`
}

// status traduit les quotas de Codex dans ceux de la barre d'état ; nil sans
// fenêtre de 5 h ni de 7 jours, ou pour la limite d'un autre produit.
func (l *codexLimits) status(session, cwd, ts string) *usagedata.Status {
	if l == nil || (l.ID != "" && l.ID != "codex") {
		return nil
	}
	st := &usagedata.Status{Event: usagedata.EventStatus, SessionID: session, Cwd: cwd, TS: ts}
	for _, w := range []*codexWindow{l.Primary, l.Secondary} {
		if w == nil {
			continue
		}
		q := &usagedata.RateLimit{UsedPercentage: w.Used, ResetsAt: w.Resets}
		switch w.Minutes {
		case 300:
			st.FiveHour = q
		case 7 * 24 * 60:
			st.SevenDay = q
		}
	}
	if st.FiveHour == nil && st.SevenDay == nil {
		return nil
	}
	data, _ := json.Marshal(st)
	if _, err := usagedata.ParseStatus(data); err != nil {
		return nil
	}
	return st
}

func (rd *Reader) parseCodex(raw []byte, fs *FileState, session, cwd string, res *Result) bool {
	if !bytes.Contains(raw, []byte(`"token_count"`)) && !bytes.Contains(raw, []byte(`"token_usage_record"`)) && !bytes.Contains(raw, []byte(`"turn_context"`)) {
		return true
	}
	var line codexLine
	if json.Unmarshal(raw, &line) != nil {
		return true
	}
	p := line.Payload
	var last, total *codexCounts
	var window int64
	switch line.Type {
	case "turn_context":
		fs.Model = p.Model
		return true
	case "token_usage_record":
		if p.Thread != "" && p.Thread != strings.TrimPrefix(session, "codex-") {
			return true
		}
		last, total = p.Usage, p.Total
	case "event_msg":
		if p.Type == "token_count" {
			if st := p.Limits.status(session, cwd, line.Timestamp); st != nil {
				res.Status = st
			}
		}
		if p.Type != "token_count" || p.Info == nil {
			return true
		}
		last, total, window = p.Info.Last, p.Info.Total, p.Info.Window
	default:
		return true
	}
	if last == nil || total == nil || total.Input < last.Input || total.Output < last.Output ||
		last.Input < 0 || last.Output < 0 || last.Cached < 0 || last.Written < 0 ||
		last.Cached > last.Input || last.Written > last.Input-last.Cached || last.Input+last.Output <= 0 {
		return true
	}
	if _, err := time.Parse(time.RFC3339Nano, line.Timestamp); err != nil {
		return true
	}
	// Les deux formats partagent le même cumul. SQLite déduplique aussi
	// les relectures après perte du curseur ou envoi différé.
	id := fmt.Sprintf("codex:%d:%d", total.Input, total.Output)
	if id == fs.LastID && (window <= 0 || window == fs.Window) {
		return true
	}
	if res.Records() >= rd.MaxRecords && id != fs.LastID {
		return false
	}
	if p.Model != "" {
		fs.Model = p.Model
	}
	u := usagedata.Usage{Event: usagedata.EventUsage, SessionID: session, Cwd: cwd, MessageID: id, TS: line.Timestamp, Model: fs.Model,
		Input: last.Input - last.Cached - last.Written, CacheRead: last.Cached, CacheWrite: last.Written, Output: last.Output, CompactWindow: window}
	data, _ := json.Marshal(u)
	if _, err := usagedata.ParseUsage(data); err != nil {
		return true
	}
	if id == fs.LastID && len(res.Usages) > 0 && res.Usages[len(res.Usages)-1].MessageID == id {
		res.Usages[len(res.Usages)-1].CompactWindow = window
	} else {
		res.Usages = append(res.Usages, u)
	}
	fs.LastID, fs.Window = id, window
	return true
}
