// Package queue est la file d'attente locale des événements non envoyés.
//
// Un événement est un fichier JSON dans le dossier de la file. Pour l'envoyer,
// un processus le « réclame » en le renommant (suffixe .sending-<pid>) : le
// renommage est atomique, deux hooks lancés en même temps n'envoient donc
// jamais le même fichier. Un fichier réclamé depuis plus de StaleAfter (hook
// tué pendant l'envoi) est remis en file. Un éventuel double envoi est ignoré
// par le serveur grâce à l'uid de l'événement (D17).
package queue

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// MaxFiles est le nombre maximal d'événements en file ; au-delà, les plus
	// anciens sont supprimés.
	MaxFiles = 5000
	// StaleAfter est la durée après laquelle un fichier réclamé est remis en file.
	StaleAfter = 2 * time.Minute
	sending    = ".sending-"
)

// Queue est une file d'attente sur disque.
type Queue struct {
	Dir string
	Now func() time.Time
	// Max remplace MaxFiles s'il est positif (tests).
	Max int
}

// Item est un événement réclamé.
type Item struct {
	Data []byte
	path string // chemin du fichier réclamé
	name string // nom d'origine (.json)
}

// New crée la file dans dir.
func New(dir string) *Queue { return &Queue{Dir: dir, Now: time.Now} }

// Put ajoute un événement (écriture dans un fichier temporaire puis renommage)
// et renvoie le nombre de fichiers supprimés pour rester sous MaxFiles.
func (q *Queue) Put(data []byte, uid string) (dropped int, err error) {
	if err := os.MkdirAll(q.Dir, 0o700); err != nil {
		return 0, err
	}
	name := fmt.Sprintf("%020d-%s.json", q.Now().UnixNano(), safe(uid))
	tmp, err := os.CreateTemp(q.Dir, ".tmp-*")
	if err != nil {
		return 0, err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return 0, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(q.Dir, name)); err != nil {
		_ = os.Remove(tmp.Name())
		return 0, err
	}
	return q.trim(), nil
}

func safe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= 32 {
			break
		}
	}
	return b.String()
}

// pending renvoie les noms des fichiers en attente, du plus ancien au plus récent.
func (q *Queue) pending() []string {
	entries, err := os.ReadDir(q.Dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasSuffix(n, ".json") && !strings.HasPrefix(n, ".") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

func (q *Queue) trim() int {
	names := q.pending()
	dropped := 0
	limit := MaxFiles
	if q.Max > 0 {
		limit = q.Max
	}
	for len(names)-dropped > limit {
		if os.Remove(filepath.Join(q.Dir, names[dropped])) == nil {
			dropped++
		} else {
			break
		}
	}
	return dropped
}

// Len renvoie le nombre d'événements en attente (réclamés compris).
func (q *Queue) Len() int {
	entries, err := os.ReadDir(q.Dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if name := e.Name(); strings.HasSuffix(name, ".json") || strings.Contains(name, ".json"+sending) {
			n++
		}
	}
	return n
}

// Claim réclame au plus max événements, les plus anciens d'abord, sans
// dépasser maxBytes au total. Les fichiers réclamés depuis trop longtemps par
// un autre processus sont d'abord remis en file.
func (q *Queue) Claim(max, maxBytes int) []Item {
	q.recoverStale()
	var items []Item
	total := 0
	suffix := sending + strconv.Itoa(os.Getpid())
	for _, name := range q.pending() {
		if len(items) >= max {
			break
		}
		src := filepath.Join(q.Dir, name)
		dst := src + suffix
		if os.Rename(src, dst) != nil {
			continue // déjà réclamé par un autre processus
		}
		now := q.Now()
		_ = os.Chtimes(dst, now, now)
		data, err := os.ReadFile(dst)
		if err != nil || len(data) == 0 {
			_ = os.Remove(dst)
			continue
		}
		if total+len(data) > maxBytes && len(items) > 0 {
			_ = os.Rename(dst, src)
			break
		}
		total += len(data)
		items = append(items, Item{Data: data, path: dst, name: name})
	}
	return items
}

func (q *Queue) recoverStale() {
	entries, err := os.ReadDir(q.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		i := strings.Index(n, ".json"+sending)
		if i < 0 {
			continue
		}
		info, err := e.Info()
		if err != nil || q.Now().Sub(info.ModTime()) < StaleAfter {
			continue
		}
		_ = os.Rename(filepath.Join(q.Dir, n), filepath.Join(q.Dir, n[:i+len(".json")]))
	}
}

// Done supprime les événements envoyés.
func (q *Queue) Done(items []Item) {
	for _, it := range items {
		_ = os.Remove(it.path)
	}
}

// Release remet en file des événements réclamés dont l'envoi a échoué.
func (q *Queue) Release(items []Item) {
	for _, it := range items {
		_ = os.Rename(it.path, filepath.Join(q.Dir, it.name))
	}
}
