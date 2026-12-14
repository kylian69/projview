package queue

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestPutClaimDone(t *testing.T) {
	q := New(filepath.Join(t.TempDir(), "queue"))
	for i := range 5 {
		if _, err := q.Put([]byte(fmt.Sprintf(`{"n":%d}`, i)), fmt.Sprintf("uid-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := os.Stat(q.Dir)
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 { // droits par ACL sous Windows
		t.Errorf("droits du dossier : %v", st.Mode().Perm())
	}
	items := q.Claim(3, 1<<20)
	if len(items) != 3 || string(items[0].Data) != `{"n":0}` || string(items[2].Data) != `{"n":2}` {
		t.Fatalf("ordre : %+v", items)
	}
	info, _ := os.Stat(items[0].path)
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("droits du fichier : %v", info.Mode().Perm())
	}
	if q.Len() != 5 {
		t.Fatalf("Len = %d", q.Len())
	}
	q.Release(items[2:])
	q.Done(items[:2])
	if q.Len() != 3 {
		t.Fatalf("Len = %d", q.Len())
	}
	if items = q.Claim(10, 1<<20); len(items) != 3 || string(items[0].Data) != `{"n":2}` {
		t.Fatalf("après remise : %+v", items)
	}
}

func TestClaimByteBudget(t *testing.T) {
	q := New(t.TempDir())
	for i := range 3 {
		_, _ = q.Put(make([]byte, 100), fmt.Sprint(i))
	}
	if items := q.Claim(10, 250); len(items) != 2 {
		t.Fatalf("%d éléments pour 250 octets", len(items))
	}
	// Un élément plus gros que le budget passe quand même s'il est seul.
	q2 := New(t.TempDir())
	_, _ = q2.Put(make([]byte, 1000), "x")
	if items := q2.Claim(10, 10); len(items) != 1 {
		t.Fatal("élément trop gros jamais envoyé")
	}
}

func TestConcurrentClaims(t *testing.T) {
	q := New(t.TempDir())
	const n = 200
	for i := range n {
		_, _ = q.Put([]byte(fmt.Sprint(i)), fmt.Sprint(i))
	}
	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Même pid dans les goroutines : chaque Claim réclame des fichiers distincts
			// car le renommage d'un fichier déjà renommé échoue.
			for _, it := range q.Claim(50, 1<<20) {
				mu.Lock()
				seen[string(it.Data)]++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	for k, c := range seen {
		if c != 1 {
			t.Fatalf("%s réclamé %d fois", k, c)
		}
	}
}

func TestStaleRecovered(t *testing.T) {
	q := New(t.TempDir())
	_, _ = q.Put([]byte("a"), "a")
	items := q.Claim(1, 100)
	if len(items) != 1 || len(q.Claim(1, 100)) != 0 {
		t.Fatal("réclamation")
	}
	old := time.Now().Add(-3 * time.Minute)
	_ = os.Chtimes(items[0].path, old, old)
	if again := q.Claim(1, 100); len(again) != 1 || string(again[0].Data) != "a" {
		t.Fatal("fichier abandonné non repris")
	}
}

func TestMaxFiles(t *testing.T) {
	q := New(t.TempDir())
	q.Max = 3
	dropped := 0
	for i := range 5 {
		d, _ := q.Put([]byte(fmt.Sprint(i)), fmt.Sprint(i))
		dropped += d
	}
	items := q.Claim(10, 1<<20)
	if dropped != 2 || len(items) != 3 || string(items[0].Data) != "2" {
		t.Fatalf("dropped=%d items=%d", dropped, len(items))
	}
	entries, _ := os.ReadDir(q.Dir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == "" && e.Name()[0] == '.' {
			t.Errorf("fichier temporaire restant : %s", e.Name())
		}
	}
}

func TestOrphanMarker(t *testing.T) {
	q := New(t.TempDir())
	_, _ = q.Put([]byte("a"), "a")
	name := q.pending()[0]
	// Processus tué entre le témoin et le renommage : l'événement reste bloqué
	// jusqu'à ce que le témoin soit périmé.
	if err := os.WriteFile(q.marker(name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if len(q.Claim(1, 100)) != 0 {
		t.Fatal("témoin ignoré")
	}
	old := time.Now().Add(-3 * time.Minute)
	_ = os.Chtimes(q.marker(name), old, old)
	items := q.Claim(1, 100)
	if len(items) != 1 {
		t.Fatal("témoin périmé non retiré")
	}
	q.Done(items)
	if entries, _ := os.ReadDir(q.Dir); len(entries) != 0 {
		t.Fatalf("restes : %v", entries)
	}
}
