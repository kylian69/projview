// Package remote retrouve l'identifiant Remote Control d'une session Claude
// Code, celui de son adresse https://claude.ai/code/session_….
//
// Claude Code tient un fichier par session ouverte, sessions/<pid>.json. Ce
// format n'est pas documenté : au moindre doute, il n'y a pas d'identifiant,
// et l'interface n'affiche pas de lien.
package remote

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/kylian69/projview/internal/hookdata"
)

const (
	// maxFile borne la lecture d'un fichier de session (moins de 1 Kio en pratique).
	maxFile = 64 << 10
	// maxFiles borne le nombre de fichiers examinés : la recherche a lieu
	// pendant un hook.
	maxFiles = 200
)

// ID renvoie l'identifiant Remote Control de la session, ou "" si elle n'en a
// pas. dir est le dossier « sessions » de Claude Code ; vide, rien n'est lu.
// Seuls les fichiers .json sont ouverts, jamais les clés (.key) voisines.
func ID(dir, sessionID string) string {
	if dir == "" || sessionID == "" {
		return ""
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return ""
	}
	// Un fichier peut survivre à son processus : le plus récent l'emporte.
	var id string
	var at int64
	for _, f := range files[:min(len(files), maxFiles)] {
		s, ok := read(f)
		if ok && s.SessionID == sessionID && hookdata.ValidRemoteID(s.BridgeID) && (id == "" || s.UpdatedAt > at) {
			id, at = s.BridgeID, s.UpdatedAt
		}
	}
	return id
}

type session struct {
	SessionID string `json:"sessionId"`
	BridgeID  string `json:"bridgeSessionId"`
	UpdatedAt int64  `json:"updatedAt"`
}

func read(path string) (session, bool) {
	var s session
	// Un tube ou un lien vers un périphérique bloquerait le hook.
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxFile {
		return s, false
	}
	f, err := os.Open(path)
	if err != nil {
		return s, false
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxFile))
	return s, err == nil && json.Unmarshal(raw, &s) == nil
}
