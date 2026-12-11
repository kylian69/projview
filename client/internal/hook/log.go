package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MaxLogBytes est la taille au-delà de laquelle le journal est renommé en .1.
const MaxLogBytes = 1 << 20

// Logger écrit les erreurs du hook dans un fichier (jamais de contenu
// d'événement ni de jeton). Un Logger nil n'écrit rien.
type Logger struct {
	Path string
}

// Printf ajoute une ligne horodatée ; toute erreur d'écriture est ignorée.
func (l *Logger) Printf(format string, args ...any) {
	if l == nil || l.Path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(l.Path), 0o700)
	if st, err := os.Stat(l.Path); err == nil && st.Size() > MaxLogBytes {
		_ = os.Rename(l.Path, l.Path+".1")
	}
	f, err := os.OpenFile(l.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	msg := strings.ReplaceAll(fmt.Sprintf(format, args...), "\n", " ")
	_, _ = fmt.Fprintf(f, "%s %d %s\n", time.Now().Format(time.RFC3339), os.Getpid(), msg)
}
