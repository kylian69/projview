package pin

import (
	"strings"
	"testing"
	"time"
)

func checker(t *testing.T, p string) *Checker {
	t.Helper()
	h, err := HashWith(p, 1000)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(h, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestValid(t *testing.T) {
	for p, want := range map[string]bool{"123456": true, "000000": true, "12345": false, "1234567": false, "12345a": false, "": false, "١٢٣٤٥٦": false} {
		if Valid(p) != want {
			t.Errorf("Valid(%q) != %v", p, want)
		}
	}
	if _, err := Hash("12a456"); err == nil {
		t.Error("PIN invalide accepté")
	}
}

func TestParse(t *testing.T) {
	h, err := HashWith("123456", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "pbkdf2-sha256$1000$") || strings.Contains(h, "123456") {
		t.Fatalf("empreinte : %s", h)
	}
	if _, err := Parse(h, MinIterations); err == nil {
		t.Error("trop peu de tours accepté")
	}
	for _, bad := range []string{"", "123456", "pbkdf2-sha256$x$a$b", "bcrypt$1$a$b", "pbkdf2-sha256$1000$!!$!!"} {
		if _, err := Parse(bad, 1); err == nil {
			t.Errorf("empreinte acceptée : %q", bad)
		}
	}
}

func TestCheckEtBlocage(t *testing.T) {
	c := checker(t, "482913")
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	if r := c.Check("482913"); !r.OK {
		t.Fatal("PIN juste refusé")
	}
	for i := 1; i < MaxFailures; i++ {
		if r := c.Check("000000"); r.OK || r.Remaining != MaxFailures-i || r.JustLocked {
			t.Fatalf("erreur %d : %+v", i, r)
		}
	}
	// Un succès remet le compteur à zéro.
	if r := c.Check("482913"); !r.OK {
		t.Fatal("PIN juste refusé avant blocage")
	}
	for i := 1; i < MaxFailures; i++ {
		c.Check("111111")
	}
	r := c.Check("111111")
	if !r.JustLocked || !r.LockedUntil.Equal(now.Add(LockFor)) {
		t.Fatalf("blocage : %+v", r)
	}
	if r := c.Check("482913"); r.OK || r.LockedUntil.IsZero() || r.JustLocked {
		t.Fatalf("PIN juste accepté pendant le blocage : %+v", r)
	}
	now = now.Add(LockFor)
	if r := c.Check("482913"); !r.OK {
		t.Fatalf("après le blocage : %+v", r)
	}
}
