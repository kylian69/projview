package limits

import (
	"testing"
	"time"
)

func TestResetAt(t *testing.T) {
	at := time.Date(2026, 12, 11, 22, 16, 41, 0, time.UTC) // arrêt réel du 11/12
	paris, _ := time.LoadLocation("Europe/Paris")
	cases := []struct {
		msg  string
		want time.Time
	}{
		{"You've hit your 5-hour limit · resets 1:40am (UTC)", time.Date(2026, 12, 12, 1, 40, 0, 0, time.UTC)},
		{"You've hit your 5-hour limit · resets 11pm (UTC)", time.Date(2026, 12, 11, 23, 0, 0, 0, time.UTC)},
		{"resets 12am (UTC)", time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)},
		{"resets 12:30pm (UTC)", time.Date(2026, 12, 12, 12, 30, 0, 0, time.UTC)},
		{"limit reached ∙ resets 9pm (Europe/Paris)", time.Date(2026, 12, 12, 21, 0, 0, 0, paris)},
		{"You've hit your weekly limit · resets Dec 14, 9am (Europe/Paris)", time.Date(2026, 12, 14, 9, 0, 0, 0, paris)},
		{"weekly limit · resets Jan 2 at 6:15pm (UTC)", time.Date(2027, 1, 2, 18, 15, 0, 0, time.UTC)},
		{"resets 23:10 (UTC)", time.Date(2026, 12, 11, 23, 10, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got, ok := ResetAt(c.msg, at)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%q : %v %v, attendu %v", c.msg, got, ok, c.want)
		}
	}
	for _, msg := range []string{"API Error: Rate limit reached", "", "resets 5", "resets 9pm (Mars/Olympus)", "resets 25:00 (UTC)", "resets Foo 3, 9am (UTC)"} {
		if got, ok := ResetAt(msg, at); ok {
			t.Errorf("%q accepté : %v", msg, got)
		}
	}
}
