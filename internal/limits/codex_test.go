package limits

import (
	"testing"
	"time"
)

func TestCodexResetAt(t *testing.T) {
	paris, _ := time.LoadLocation("Europe/Paris")
	at := time.Date(2026, 12, 22, 9, 35, 30, 0, time.UTC)
	const head = "You’ve hit your usage limit. Visit https://chatgpt.com/settings/usage to purchase more credits or "
	for _, c := range []struct {
		msg  string
		at   time.Time
		want time.Time
	}{
		{"try again at 10:35 AM.", at, time.Date(2026, 12, 22, 10, 35, 0, 0, time.UTC)},
		{"try again at 9:35 AM.", at, time.Date(2026, 12, 22, 9, 35, 0, 0, time.UTC)},
		{"try again at 1:05 AM.", at, time.Date(2026, 12, 23, 1, 5, 0, 0, time.UTC)},
		{"try again at 12:10 PM.", at.In(paris), time.Date(2026, 12, 22, 11, 10, 0, 0, time.UTC)},
		{"try again at Jan 2nd, 2027 9:35 AM.", at, time.Date(2027, 1, 2, 9, 35, 0, 0, time.UTC)},
	} {
		got, ok := CodexResetAt(head+c.msg, c.at)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%q : %v %v", c.msg, got, ok)
		}
		// Forme transmise au serveur, relue par ResetAt.
		if back, ok := ResetAt("resets "+got.UTC().Format("Jan 2, 3:04pm")+" (UTC)", at); !ok || !back.Equal(c.want) {
			t.Errorf("%q relu : %v %v", c.msg, back, ok)
		}
	}
	for _, msg := range []string{"", "try again later", "try again at 25:99 AM", "try again at Foo 3rd, 2027 9:35 AM"} {
		if got, ok := CodexResetAt(msg, at); ok {
			t.Errorf("%q accepté : %v", msg, got)
		}
	}
}
