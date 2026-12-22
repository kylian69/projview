package settings

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexMerge(t *testing.T) {
	original := []byte(`{"autre":true,"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo ok"}]}]}}`)
	exe := "/home/demo/Mon dossier/projview"
	got, err := MergeCodex(original, exe, true, true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := MergeCodex(got, exe, true, true)
	if err != nil || !bytes.Equal(again, got) {
		t.Fatal("fusion non idempotente")
	}
	var cfg struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string
				Async   bool
				Timeout int
			}
		}
	}
	if err := json.Unmarshal(got, &cfg); err != nil {
		t.Fatal(err)
	}
	ask := cfg.Hooks["PermissionRequest"][0].Hooks[0]
	if ask.Async || ask.Timeout != 660 || !strings.HasSuffix(ask.Command, "codex-hook --permissions") {
		t.Fatal(ask)
	}
	if !cfg.Hooks["SessionStart"][0].Hooks[0].Async || cfg.Hooks["SessionEnd"][0].Hooks[0].Async {
		t.Fatal("mode des hooks")
	}
	if h := cfg.Hooks["PostModelRequest"][0].Hooks[0]; !h.Async || h.Timeout != ResumeTimeout {
		t.Fatal(h)
	}
	off, err := MergeCodex(got, exe, true, false)
	if err != nil || strings.Contains(string(off), "--permissions") {
		t.Fatal("désactivation")
	}
	clean, err := MergeCodex(off, "", false, false)
	if err != nil || normalized(clean) != normalized(original) {
		t.Fatal(string(clean))
	}
	if _, err := MergeCodex(original, "/tmp/$(id)", true, true); err == nil {
		t.Fatal("chemin dangereux")
	}
	if _, err := MergeCodex([]byte("{"), exe, true, true); err == nil {
		t.Fatal("JSON invalide")
	}
}
