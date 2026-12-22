package usage

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCost(t *testing.T) {
	pr := New(Defaults())
	// Message réel d'Opus 5.5 : 2 entrée, 152 sortie, 39 661 lus, 29 421 écrits (1 h).
	c, ok := pr.Cost("claude-opus-5-5", Tokens{Input: 2, Output: 152, CacheRead: 39661, CacheWrite: 29421, CacheWrite1h: 29421})
	want := (2*4 + 152*20 + 39661*0.20 + 29421*8) / 1e6
	if !ok || !near(c, want) {
		t.Fatalf("coût = %v, attendu %v", c, want)
	}
	// Écriture 5 min : 1,25 × l'entrée.
	c, _ = pr.Cost("claude-sonnet-5-5", Tokens{CacheWrite: 1_000_000})
	if !near(c, 2.5) {
		t.Errorf("écriture 5 min = %v", c)
	}
	// Suffixe [1m] et date ignorés ; « claude-opus-5 » ne prend pas le tarif 5.5.
	if p, _ := pr.Lookup("claude-opus-5-5[1m]"); p.Input != 4 {
		t.Errorf("[1m] : %+v", p)
	}
	if p, _ := pr.Lookup("claude-opus-5-20260101"); p.Input != 5 {
		t.Errorf("daté : %+v", p)
	}
	if p, _ := pr.Lookup("claude-opus-5"); p.Input != 5 {
		t.Errorf("opus 5 : %+v", p)
	}
	if _, ok := pr.Lookup("gpt-x"); ok {
		t.Error("modèle inconnu trouvé")
	}
	if _, ok := pr.Cost("gpt-x", Tokens{Input: 1}); ok {
		t.Error("coût d'un modèle inconnu")
	}
	for _, m := range []string{"<synthetic>", "synthetic"} {
		if c, ok := pr.Cost(m, Tokens{Input: 1}); !ok || c != 0 {
			t.Errorf("message fabriqué (%s) : %v %v", m, c, ok)
		}
	}
	// Haiku 5.5 au-delà de 100 000 tokens d'entrée.
	short, _ := pr.Cost("claude-haiku-5-5", Tokens{Input: 100_000})
	long, _ := pr.Cost("claude-haiku-5-5", Tokens{Input: 100_001})
	if !near(short, 0.01) || !near(long, 100_001*0.50/1e6) {
		t.Errorf("haiku : %v %v", short, long)
	}
}

func TestOpenAI(t *testing.T) {
	pr := New(Defaults())
	// 272 000 tokens d'entrée, cache compris : tarif court ; un de plus : long.
	for _, c := range []struct {
		tk   Tokens
		want float64
	}{
		{Tokens{Input: 72_000, CacheRead: 200_000, Output: 1000}, (72_000*8 + 200_000*0.40 + 1000*40) / 1e6},
		{Tokens{Input: 72_001, CacheRead: 200_000, Output: 1000}, (72_001*16 + 200_000*0.80 + 1000*60) / 1e6},
		{Tokens{CacheWrite: 1000}, 1000 * 10 / 1e6},
	} {
		if got, ok := pr.Cost("gpt-6.3-astra", c.tk); !ok || !near(got, c.want) {
			t.Errorf("%+v : %v, attendu %v", c.tk, got, c.want)
		}
	}
	if _, ok := pr.Lookup("codex-auto-review"); ok {
		t.Error("modèle sans tarif public trouvé")
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "p.json")
	_ = os.WriteFile(f, []byte(`{"claude-opus-5-5":{"input":1,"output":2,"cache_read":0.1},"maison-1":{"input":3,"output":4,"cache_read":0.3}}`), 0o600)
	pr, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := pr.Lookup("claude-opus-5-5"); p.Input != 1 || p.CacheWrite5m != 1.25 || p.CacheWrite1h != 2 {
		t.Errorf("remplacé : %+v", p)
	}
	if _, ok := pr.Lookup("maison-1"); !ok {
		t.Error("ajout absent")
	}
	if p, _ := pr.Lookup("claude-sonnet-5-5"); p.Input != 2 {
		t.Error("table intégrée perdue")
	}
	_ = os.WriteFile(f, []byte(`{"x":{"input":-1}}`), 0o600)
	if _, err := Load(f); err == nil {
		t.Error("négatif accepté")
	}
	if _, err := Load(filepath.Join(dir, "absent")); err == nil {
		t.Error("fichier absent accepté")
	}
}

func TestWindow(t *testing.T) {
	cases := []struct {
		cw, compact int64
		model       string
		want        int64
		est         bool
	}{
		{1_000_000, 0, "claude-haiku-5-5", 400_000, false}, // /context : « 34.5k/400k »
		{1_000_000, 500_000, "", 500_000, false},
		{200_000, 0, "", 200_000, false},
		{200_000, 500_000, "", 200_000, false}, // plafonnée à la fenêtre du modèle
		{0, 0, "claude-opus-5-5", 400_000, true},
		{0, 0, "claude-haiku-4-5", 200_000, true},
		{0, 0, "", 200_000, true},
	}
	for _, c := range cases {
		w, est := Window(c.cw, c.compact, c.model)
		if w != c.want || est != c.est {
			t.Errorf("Window(%d, %d, %q) = %d %v, attendu %d %v", c.cw, c.compact, c.model, w, est, c.want, c.est)
		}
	}
}
