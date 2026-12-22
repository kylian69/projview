package limits

import (
	"regexp"
	"strings"
	"time"
)

var codexRe = regexp.MustCompile(`(?i)\btry again at (?:([a-z]{3}) (\d{1,2})(?:st|nd|rd|th), (\d{4}) )?(\d{1,2}:\d{2}) (am|pm)`)

// CodexResetAt lit l'heure de levée dans le message de Codex : « … or try
// again at 10:35 AM. », ou « … at Jan 2nd, 2027 9:35 AM. » un autre jour
// (Codex 0.178.0). L'heure est celle de la machine où tourne Codex.
func CodexResetAt(msg string, at time.Time) (time.Time, bool) {
	m := codexRe.FindStringSubmatch(msg)
	if m == nil {
		return time.Time{}, false
	}
	clock := m[4] + " " + strings.ToUpper(m[5])
	if m[1] != "" {
		t, err := time.ParseInLocation("Jan 2 2006 3:04 PM", m[1]+" "+m[2]+" "+m[3]+" "+clock, at.Location())
		return t, err == nil
	}
	c, err := time.Parse("3:04 PM", clock)
	if err != nil {
		return time.Time{}, false
	}
	y, mo, d := at.Date()
	t := time.Date(y, mo, d, c.Hour(), c.Minute(), 0, 0, at.Location())
	// Précision à la minute : une levée dans la minute en cours est déjà là.
	if t.Before(at.Truncate(time.Minute)) {
		t = time.Date(y, mo, d+1, c.Hour(), c.Minute(), 0, 0, at.Location())
	}
	return t, true
}
