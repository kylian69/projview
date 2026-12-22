// Package usage calcule le coût d'un message (équivalent au tarif API, D21)
// et la fenêtre de contexte à laquelle rapporter la jauge.
package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/kylian69/projview/internal/usagedata"
)

// Price est un tarif en dollars par million de tokens.
type Price struct {
	Input        float64 `json:"input"`
	Output       float64 `json:"output"`
	CacheRead    float64 `json:"cache_read"`
	CacheWrite5m float64 `json:"cache_write_5m"`
	CacheWrite1h float64 `json:"cache_write_1h"`
	// LongAbove et Long : tarif appliqué quand l'entrée du message dépasse
	// LongAbove tokens (Haiku 5.5).
	LongAbove int64  `json:"long_above,omitempty"`
	Long      *Price `json:"long,omitempty"`
}

func p(in, out, read float64) Price {
	return Price{Input: in, Output: out, CacheRead: read, CacheWrite5m: in * 1.25, CacheWrite1h: in * 2}
}

// openAI est un tarif d'OpenAI : au-delà de 272 000 tokens d'entrée, cache
// compris, toute la requête passe au tarif long (entrée et cache × 2, sortie
// × 1,5). Écritures du cache : 1,25 × l'entrée (30 min) et 2 × (12 h).
func openAI(in, out, read float64) Price {
	v, long := p(in, out, read), p(in*2, out*1.5, read*2)
	v.LongAbove, v.Long = 272_000, &long
	return v
}

// Defaults est la table intégrée : tarifs publics de l'API Anthropic
// (première partie), relevés le 2026-12-11 dans la documentation de l'API
// (données du 2026-11-03). Écritures du cache : 1,25 × l'entrée (5 min) et
// 2 × l'entrée (1 h). Modèles de Codex : tarif standard de l'API OpenAI,
// relevé le 2026-12-22 (developers.openai.com/api/docs/pricing). Remplaçable par PROJVIEW_PRICING_FILE.
func Defaults() map[string]Price {
	haiku55 := p(0.10, 0.50, 0.01)
	long := p(0.50, 2.50, 0.05)
	haiku55.LongAbove, haiku55.Long = 100_000, &long
	return map[string]Price{
		"claude-fable-5-2":  p(8, 40, 0.20),
		"claude-mythos-5-2": p(8, 40, 0.20),
		"claude-fable-5-1":  p(10, 50, 0.25),
		"claude-mythos-5-1": p(10, 50, 0.25),
		"claude-fable-5":    p(10, 50, 1),
		"claude-mythos-5":   p(10, 50, 1),
		"claude-opus-5-5":   p(4, 20, 0.20),
		"claude-opus-5":     p(5, 25, 0.50),
		"claude-opus-4-8":   p(5, 25, 0.50),
		"claude-opus-4-7":   p(5, 25, 0.50),
		"claude-opus-4-6":   p(5, 25, 0.50),
		"claude-sonnet-5-5": p(2, 10, 0.10),
		"claude-sonnet-5":   p(2, 10, 0.20),
		"claude-sonnet-4-6": p(3, 15, 0.30),
		"claude-haiku-5-5":  haiku55,
		"claude-haiku-4-5":  p(1, 5, 0.10),
		"gpt-6.3-astra":     openAI(8, 40, 0.40),
		"gpt-6.2-astra":     openAI(8, 40, 0.40),
		"gpt-6.2-sol":       openAI(2, 10, 0.10),
		"gpt-6.1-sol":       openAI(2, 10, 0.10),
		"gpt-6.1-terra":     openAI(1, 5, 0.05),
		"gpt-6-astra":       openAI(10, 50, 1),
		"gpt-6-sol":         openAI(2, 10, 0.20),
		"gpt-6-luna":        openAI(0.10, 0.50, 0.01),
	}
}

// Pricing associe un modèle à son tarif.
type Pricing struct {
	prices map[string]Price
	keys   []string // du plus long au plus court, pour la correspondance par préfixe
}

// New construit une table de tarifs.
func New(prices map[string]Price) *Pricing {
	pr := &Pricing{prices: prices}
	for k := range prices {
		pr.keys = append(pr.keys, k)
	}
	sort.Slice(pr.keys, func(i, j int) bool {
		if len(pr.keys[i]) != len(pr.keys[j]) {
			return len(pr.keys[i]) > len(pr.keys[j])
		}
		return pr.keys[i] < pr.keys[j]
	})
	return pr
}

// Load lit un fichier JSON {"modèle": {"input":…, "output":…, …}} qui
// complète ou remplace la table intégrée. Les écritures du cache absentes
// valent 1,25 × et 2 × l'entrée.
func Load(path string) (*Pricing, error) {
	prices := Defaults()
	if path == "" {
		return New(prices), nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("tarifs : %w", err)
	}
	var extra map[string]Price
	if err := json.Unmarshal(b, &extra); err != nil {
		return nil, fmt.Errorf("tarifs : JSON invalide : %w", err)
	}
	for k, v := range extra {
		if v.Input < 0 || v.Output < 0 || v.CacheRead < 0 || v.CacheWrite5m < 0 || v.CacheWrite1h < 0 {
			return nil, fmt.Errorf("tarifs : valeur négative pour %s", k)
		}
		if v.CacheWrite5m == 0 {
			v.CacheWrite5m = v.Input * 1.25
		}
		if v.CacheWrite1h == 0 {
			v.CacheWrite1h = v.Input * 2
		}
		prices[strings.ToLower(k)] = v
	}
	return New(prices), nil
}

// Lookup renvoie le tarif d'un modèle ; le suffixe « [1m] » et une date
// éventuelle sont ignorés par la correspondance par préfixe.
func (pr *Pricing) Lookup(model string) (Price, bool) {
	m := strings.ToLower(model)
	if i := strings.IndexByte(m, '['); i >= 0 {
		m = m[:i]
	}
	if v, ok := pr.prices[m]; ok {
		return v, true
	}
	for _, k := range pr.keys {
		// Préfixe suivi d'un séparateur : « claude-opus-5 » ne doit pas
		// prendre « claude-opus-5-5 » (déjà testé avant, plus long).
		if strings.HasPrefix(m, k) && (len(m) == len(k) || m[len(k)] == '-' || m[len(k)] == '@') {
			return pr.prices[k], true
		}
	}
	return Price{}, false
}

// Tokens est la consommation d'un message.
type Tokens struct {
	Input, Output, CacheRead, CacheWrite, CacheWrite1h int64
}

// Cost renvoie le coût en dollars, et false si le modèle n'a pas de tarif.
func (pr *Pricing) Cost(model string, t Tokens) (float64, bool) {
	// Messages fabriqués par Claude Code (erreur d'API) : rien n'est facturé.
	if usagedata.SyntheticModel(model) {
		return 0, true
	}
	price, ok := pr.Lookup(model)
	if !ok {
		return 0, false
	}
	if price.Long != nil && t.Input+t.CacheRead+t.CacheWrite > price.LongAbove {
		price = *price.Long
	}
	w1h := min(max(t.CacheWrite1h, 0), t.CacheWrite)
	w5m := t.CacheWrite - w1h
	c := float64(t.Input)*price.Input + float64(t.Output)*price.Output +
		float64(t.CacheRead)*price.CacheRead + float64(w5m)*price.CacheWrite5m + float64(w1h)*price.CacheWrite1h
	return c / 1e6, true
}

// AutoCompact1M est la fenêtre d'auto-compaction « auto » des modèles à
// fenêtre native de 1 M (doc Claude Code « model-config », 2026-12-11).
const AutoCompact1M = 400_000

// DefaultWindow est la fenêtre supposée quand rien ne la donne.
const DefaultWindow = 200_000

// Window renvoie la fenêtre à laquelle rapporter le contexte, comme /context :
// la fenêtre d'auto-compaction réglée, sinon « auto » (400 000 sur un modèle
// à 1 M, la fenêtre du modèle en dessous), plafonnée à la fenêtre du modèle.
// estimated vaut true si la fenêtre du modèle n'est pas connue.
func Window(contextWindow, compactWindow int64, model string) (window int64, estimated bool) {
	cw := contextWindow
	if cw <= 0 {
		estimated = true
		cw = guessWindow(model)
	}
	w := cw
	if cw >= 1_000_000 {
		w = AutoCompact1M
	}
	if compactWindow > 0 {
		w = min(compactWindow, cw)
	}
	return w, estimated
}

func guessWindow(model string) int64 {
	m := strings.ToLower(model)
	switch {
	case m == "":
		return DefaultWindow
	case strings.Contains(m, "haiku-4"), strings.Contains(m, "claude-3"), strings.Contains(m, "sonnet-4-5"),
		strings.Contains(m, "opus-4-5"), strings.Contains(m, "opus-4-1"):
		return DefaultWindow
	}
	return 1_000_000
}
