// Package queue est la file d'attente locale des événements non envoyés.
//
// Un événement est un fichier JSON dans le dossier de la file. Pour l'envoyer,
// un processus le « réclame » : il crée d'abord un témoin .<nom>.claim en
// création exclusive (O_EXCL, atomique sous Linux, macOS et Windows), puis
// renomme le fichier (suffixe .sending-<pid>). Deux hooks lancés en même temps
// n'envoient donc jamais le même fichier, sans dépendre de la sémantique du
// renommage, qui diffère sous Windows. Un fichier réclamé depuis plus de StaleAfter (hook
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
		marker := q.marker(name)
		f, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			continue // réclamé par un autre processus
		}
		_ = f.Close()
		if os.Rename(src, dst) != nil {
			_ = os.Remove(marker)
			continue // déjà envoyé par un autre processus
		}
		now := q.Now()
		_ = os.Chtimes(dst, now, now)
		data, err := os.ReadFile(dst)
		if err != nil || len(data) == 0 {
			_ = os.Remove(dst)
			_ = os.Remove(marker)
			continue
		}
		if total+len(data) > maxBytes && len(items) > 0 {
			_ = os.Rename(dst, src)
			_ = os.Remove(marker)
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
		info, err := e.Info()
		if err != nil || q.Now().Sub(info.ModTime()) < StaleAfter {
			continue
		}
		if strings.HasPrefix(n, ".") && strings.HasSuffix(n, claimSuffix) {
			// Témoin orphelin (processus tué entre le témoin et le renommage).
			if _, err := os.Stat(filepath.Join(q.Dir, strings.TrimSuffix(n[1:], claimSuffix))); err == nil {
				_ = os.Remove(filepath.Join(q.Dir, n))
			}
			continue
		}
		i := strings.Index(n, ".json"+sending)
		if i < 0 {
			continue
		}
		orig := n[:i+len(".json")]
		_ = os.Rename(filepath.Join(q.Dir, n), filepath.Join(q.Dir, orig))
		_ = os.Remove(q.marker(orig))
	}
}

const claimSuffix = ".claim"

// marker est le témoin de réclamation d'un événement ; son nom commence par
// un point, pending et Len l'ignorent.
func (q *Queue) marker(name string) string {
	return filepath.Join(q.Dir, "."+name+claimSuffix)
}

// Done supprime les événements envoyés.
func (q *Queue) Done(items []Item) {
	for _, it := range items {
		_ = os.Remove(it.path)
		_ = os.Remove(q.marker(it.name))
	}
}

// Release remet en file des événements réclamés dont l'envoi a échoué.
func (q *Queue) Release(items []Item) {
	for _, it := range items {
		_ = os.Rename(it.path, filepath.Join(q.Dir, it.name))
		_ = os.Remove(q.marker(it.name))
	}
}
