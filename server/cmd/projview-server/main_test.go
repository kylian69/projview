package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kylian69/projview/server/internal/pin"
)

func TestPinHash(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := pinHash(strings.NewReader("482913\n482913\n"), &out, &errOut); code != 0 {
		t.Fatalf("code %d : %s", code, errOut.String())
	}
	h := strings.TrimSpace(out.String())
	c, err := pin.Parse(h, pin.MinIterations)
	if err != nil || !c.Check("482913").OK || strings.Contains(h, "482913") {
		t.Fatalf("empreinte %q : %v", h, err)
	}
	for _, in := range []string{"482913\n", "482913\n482914\n", "12ab56\n12ab56\n", ""} {
		out.Reset()
		if code := pinHash(strings.NewReader(in), &out, &errOut); code == 0 || out.Len() != 0 {
			t.Errorf("entrée %q acceptée", in)
		}
	}
}
