package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadEnvFileAndOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir sous Windows
	t.Setenv("PROJVIEW_URL", "")
	t.Setenv("PROJVIEW_TOKEN", "")
	t.Setenv("PROJVIEW_MACHINE", "")
	dir := filepath.Join(home, ".config", "projview")
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(filepath.Join(dir, "env"), []byte("# commentaire\nexport PROJVIEW_URL=\"http://srv:8090/\"\nPROJVIEW_TOKEN='abc'\nAUTRE\n"), 0o600)
	secret := filepath.Join(t.TempDir(), "secret") // chemin absolu sur chaque système
	_ = os.WriteFile(filepath.Join(dir, "exclude"), []byte("~/travail\n# x\n\nrelatif\n"+secret+string(filepath.Separator)+"\n"), 0o600)
	c := Load()
	if c.URL != "http://srv:8090" || c.Token != "abc" || c.EnvFileMode == 0 || c.Machine == "" ||
		(runtime.GOOS != "windows" && c.EnvFileMode != 0o600) {
		t.Fatalf("%+v", c)
	}
	if len(c.Excludes) != 2 || c.Excludes[0] != filepath.Join(home, "travail") || c.Excludes[1] != secret {
		t.Fatalf("exclusions : %v", c.Excludes)
	}
	t.Setenv("PROJVIEW_TOKEN", "env")
	t.Setenv("PROJVIEW_MACHINE", "vm27")
	if c = Load(); c.Token != "env" || c.Machine != "vm27" {
		t.Fatalf("la variable d'environnement doit primer : %+v", c)
	}
	t.Setenv("PROJVIEW_AUTORESUME", "")
	if !Load().AutoResume {
		t.Fatal("reprise automatique active par défaut")
	}
	t.Setenv("PROJVIEW_AUTORESUME", "0")
	if Load().AutoResume {
		t.Fatal("PROJVIEW_AUTORESUME=0 ignoré")
	}
	for _, k := range []string{"PROJVIEW_ANALYSE_AUTO", "PROJVIEW_ANALYSE_MODEL", "PROJVIEW_ANALYSE_BUDGET"} {
		t.Setenv(k, "")
	}
	if c = Load(); c.AnalyseAuto || c.AnalyseModel != "" || c.AnalyseBudget != 0 {
		t.Fatalf("analyse : valeurs par défaut %+v", c)
	}
	t.Setenv("PROJVIEW_ANALYSE_AUTO", "1")
	t.Setenv("PROJVIEW_ANALYSE_MODEL", "sonnet")
	t.Setenv("PROJVIEW_ANALYSE_BUDGET", "0,5")
	if c = Load(); !c.AnalyseAuto || c.AnalyseModel != "sonnet" || c.AnalyseBudget != 0.5 {
		t.Fatalf("analyse : %+v", c)
	}
	t.Setenv("PROJVIEW_ANALYSE_BUDGET", "500")
	if Load().AnalyseBudget != 0 {
		t.Fatal("budget hors bornes accepté")
	}
}

func TestExcluded(t *testing.T) {
	c := Config{Excludes: []string{"/home/dev/travail"}}
	for dir, want := range map[string]bool{
		"/home/dev/travail":          true,
		"/home/dev/travail/":         true,
		"/home/dev/travail/a/b":      true,
		"/home/dev/travail-perso":    false,
		"/home/dev":                  false,
		"/home/dev/travail/../autre": false,
		"":                           false,
	} {
		if got := c.Excluded(dir); got != want {
			t.Errorf("%q : %v", dir, got)
		}
	}
}
