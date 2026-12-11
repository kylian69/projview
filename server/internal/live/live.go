// Package live diffuse les changements (sessions, événements) aux navigateurs
// abonnés au flux SSE.
package live

import (
	"encoding/json"
	"sync"
)

// Message est un message diffusé : Type devient le nom de l'événement SSE.
type Message struct {
	Type string
	Data []byte // JSON
}

// Hub répartit les messages entre les abonnés. Un abonné trop lent (tampon
// plein) est déconnecté plutôt que de bloquer l'ingestion.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Message]struct{}
	// Buffer est la taille du tampon de chaque abonné.
	Buffer int
}

// NewHub crée un hub.
func NewHub() *Hub {
	return &Hub{subs: map[chan Message]struct{}{}, Buffer: 256}
}

// Subscribe renvoie le canal de l'abonné et la fonction de désabonnement. Le
// canal est fermé si l'abonné est déconnecté.
func (h *Hub) Subscribe() (<-chan Message, func()) {
	ch := make(chan Message, h.Buffer)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

// Publish diffuse v, encodé en JSON, sous le type donné.
func (h *Hub) Publish(typ string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := Message{Type: typ, Data: data}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

// Count renvoie le nombre d'abonnés.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
