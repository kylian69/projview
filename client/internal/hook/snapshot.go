package hook

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/kylian69/projview/client/internal/project"
	"github.com/kylian69/projview/internal/hookdata"
)

// Snapshots règle les instantanés de projet pris par le hook (D26) : à
// SessionStart, Stop et SessionEnd, au plus un toutes les Every par racine,
// seulement dans un dépôt Git.
type Snapshots struct {
	Dir     string        // repères de dernière prise (~/.cache/projview/snapshots)
	Every   time.Duration // 5 min par défaut
	Timeout time.Duration // délai de la détection, 1,5 s par défaut
	Commits int           // commits envoyés, 100 par défaut
}

var snapshotTriggers = map[string]bool{"SessionStart": true, "Stop": true, "SessionEnd": true}

// snapshot ajoute au lot l'instantané du projet de cwd, s'il est dû.
func (o *Options) snapshot(ev map[string]any, cwd, sentAt string, batch [][]byte) [][]byte {
	sn := o.Snapshots
	if sn == nil || !snapshotTriggers[hookdata.Str(ev, "hook_event_name")] {
		return batch
	}
	every, timeout := sn.Every, sn.Timeout
	if every <= 0 {
		every = 5 * time.Minute
	}
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	popt := project.Options{Machine: o.Cfg.Machine, Commits: sn.Commits, Now: o.Now}
	root := project.Root(ctx, cwd, popt)
	if root == "" || o.Cfg.Excluded(root) {
		return batch
	}
	sum := sha256.Sum256([]byte(o.Cfg.Machine + "\x00" + root))
	marker := filepath.Join(sn.Dir, hex.EncodeToString(sum[:12]))
	now := o.Now()
	if st, err := os.Stat(marker); err == nil && now.Sub(st.ModTime()) < every && st.ModTime().Before(now.Add(time.Minute)) {
		return batch
	}
	// Repère posé avant la détection : deux hooks simultanés n'en prennent
	// pas chacun un.
	if err := os.MkdirAll(sn.Dir, 0o700); err != nil {
		return batch
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		return batch
	}
	_ = os.Chtimes(marker, now, now)
	s, err := project.Detect(ctx, root, popt)
	if err != nil || !s.Git {
		return batch
	}
	s.SessionID = hookdata.Str(ev, "session_id")
	s.Cwd = cwd
	data, err := json.Marshal(s)
	if err != nil {
		return batch
	}
	env, err := o.envelope(sentAt, data)
	if err != nil {
		return batch
	}
	return append(batch, env)
}
