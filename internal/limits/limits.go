// Package limits lit l'heure de levée d'une limite d'usage dans le message
// d'erreur de Claude Code, par exemple « You've hit your 5-hour limit ·
// resets 1:40am (UTC) » (événement StopFailure, error = rate_limit).
package limits

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var resetRe = regexp.MustCompile(`(?i)\bresets?\s+(?:(?:on\s+)?([A-Z][a-z]{2})[a-z]*\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(?:at\s+)?)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)?\s*(?:\(([^)]+)\))?`)

var months = map[string]time.Month{
	"jan": time.January, "feb": time.February, "mar": time.March, "apr": time.April,
	"may": time.May, "jun": time.June, "jul": time.July, "aug": time.August,
	"sep": time.September, "oct": time.October, "nov": time.November, "dec": time.December,
}

// ResetAt renvoie l'heure de levée annoncée par msg, la première après at
// (heure de l'arrêt). ok est faux si le message ne contient pas d'heure
// lisible ou si son fuseau est inconnu.
func ResetAt(msg string, at time.Time) (time.Time, bool) {
	m := resetRe.FindStringSubmatch(msg)
	if m == nil {
		return time.Time{}, false
	}
	hour, _ := strconv.Atoi(m[3])
	minute := 0
	if m[4] != "" {
		minute, _ = strconv.Atoi(m[4])
	}
	switch strings.ToLower(m[5]) {
	case "am":
		if hour == 12 {
			hour = 0
		}
	case "pm":
		if hour != 12 {
			hour += 12
		}
	case "":
		if m[4] == "" { // ni minutes ni am/pm : trop ambigu (« resets 5 »)
			return time.Time{}, false
		}
	}
	if hour > 23 || minute > 59 {
		return time.Time{}, false
	}
	loc := time.Local
	if tz := strings.TrimSpace(m[6]); tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil {
			return time.Time{}, false
		}
		loc = l
	}
	local := at.In(loc)
	if m[1] != "" {
		mon, ok := months[strings.ToLower(m[1])]
		day, _ := strconv.Atoi(m[2])
		if !ok || day < 1 || day > 31 {
			return time.Time{}, false
		}
		t := time.Date(local.Year(), mon, day, hour, minute, 0, 0, loc)
		if t.Before(at.Add(-24 * time.Hour)) { // décembre → janvier
			t = t.AddDate(1, 0, 0)
		}
		return t, true
	}
	t := time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, loc)
	if !t.After(at) {
		t = t.AddDate(0, 0, 1)
	}
	return t, true
}
