package ui

import (
	"io/fs"
	"testing"
)

// L'image remplace dist/ par la compilation de web/ ; index.html doit y être.
func TestIndexEmbarque(t *testing.T) {
	b, err := fs.ReadFile(FS(), "index.html")
	if err != nil || len(b) == 0 {
		t.Fatalf("index.html : %v", err)
	}
}
