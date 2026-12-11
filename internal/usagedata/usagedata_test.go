package usagedata

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseUsage(t *testing.T) {
	ok := `{"hook_event_name":"projview:usage","session_id":"s-1","message_id":"msg_01","ts":"2026-12-11T10:29:15.549Z",
		"model":"claude-opus-5-5","version":"2.1.345","input_tokens":2,"output_tokens":152,"cache_read_tokens":39661,
		"cache_write_tokens":29421,"cache_write_1h_tokens":29421,"tool_calls":1}`
	u, err := ParseUsage([]byte(ok))
	if err != nil {
		t.Fatal(err)
	}
	if u.Context() != 2+39661+29421 {
		t.Errorf("contexte = %d", u.Context())
	}
	bad := map[string]string{
		"champ inconnu": strings.Replace(ok, `"tool_calls":1`, `"tool_calls":1,"texte":"x"`, 1),
		"négatif":       strings.Replace(ok, `"input_tokens":2`, `"input_tokens":-2`, 1),
		"ts":            strings.Replace(ok, `2026-12-11T10:29:15.549Z`, `hier`, 1),
		"modèle":        strings.Replace(ok, `claude-opus-5-5`, `<script>`, 1),
		"type":          strings.Replace(ok, `projview:usage`, `projview:compact`, 1),
		"1h > total":    strings.Replace(ok, `"cache_write_1h_tokens":29421`, `"cache_write_1h_tokens":99999`, 1),
		"message_id":    strings.Replace(ok, `msg_01`, `a b`, 1),
	}
	for name, raw := range bad {
		if _, err := ParseUsage([]byte(raw)); err == nil {
			t.Errorf("%s accepté", name)
		}
	}
}

func TestParseCompactStatus(t *testing.T) {
	c := `{"hook_event_name":"projview:compact","session_id":"s","uuid":"u-1","ts":"2026-12-11T10:00:00Z","trigger":"auto","pre_tokens":366800,"post_tokens":27855}`
	if _, err := ParseCompact([]byte(c)); err != nil {
		t.Fatal(err)
	}
	cost, pct := 0.0096, 9.0
	st := Status{Event: EventStatus, SessionID: "s", TS: "2026-12-11T10:00:00.000Z", CostUSD: &cost, UsedPct: &pct,
		ContextTokens: 34520, ContextWindow: 1000000, FiveHour: &RateLimit{UsedPercentage: 14, ResetsAt: 1797021600}}
	raw, _ := json.Marshal(st)
	if _, err := ParseStatus(raw); err != nil {
		t.Fatal(err)
	}
	neg := -1.0
	st.CostUSD = &neg
	raw, _ = json.Marshal(st)
	if _, err := ParseStatus(raw); err == nil {
		t.Error("coût négatif accepté")
	}
}

func TestClean(t *testing.T) {
	if got := Clean("claude-opus-5-5[1m]"); got != "claude-opus-5-5[1m]" {
		t.Errorf("Clean = %q", got)
	}
	if got := Clean("a\"<b>é"); got != "ab" {
		t.Errorf("Clean = %q", got)
	}
	if !IsSynthetic(EventUsage) || IsSynthetic("Stop") {
		t.Error("IsSynthetic")
	}
}
