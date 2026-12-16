package live

import (
	"testing"
)

func TestDiffusion(t *testing.T) {
	h := NewHub()
	a, stopA := h.Subscribe()
	b, stopB := h.Subscribe()
	if h.Count() != 2 {
		t.Fatalf("abonnés : %d", h.Count())
	}
	h.Publish("session", map[string]any{"id": "s1"})
	for _, ch := range []<-chan Message{a, b} {
		m := <-ch
		if m.Type != "session" || string(m.Data) != `{"id":"s1"}` {
			t.Errorf("message : %s %s", m.Type, m.Data)
		}
	}
	stopA()
	stopA() // sans effet la seconde fois
	if _, ok := <-a; ok {
		t.Error("canal ouvert après désabonnement")
	}
	h.Publish("event", 1)
	if m := <-b; m.Type != "event" {
		t.Errorf("après désabonnement de a : %+v", m)
	}
	stopB()
	if h.Count() != 0 {
		t.Errorf("abonnés restants : %d", h.Count())
	}
	// Valeur impossible à encoder : rien n'est diffusé, sans panique.
	h.Publish("x", func() {})
}

// Un abonné qui ne lit plus est déconnecté au lieu de bloquer la diffusion.
func TestAbonneLentDeconnecte(t *testing.T) {
	h := &Hub{subs: map[chan Message]struct{}{}, Buffer: 2}
	slow, stopSlow := h.Subscribe()
	defer stopSlow()
	fast, stopFast := h.Subscribe()
	defer stopFast()
	for i := range 3 {
		h.Publish("event", i)
		<-fast
	}
	if h.Count() != 1 {
		t.Fatalf("abonnés : %d, attendu 1", h.Count())
	}
	n := 0
	for range slow {
		n++
	}
	if n != 2 {
		t.Errorf("messages reçus avant la déconnexion : %d", n)
	}
	stopSlow() // désabonnement d'un abonné déjà déconnecté : sans effet
}
