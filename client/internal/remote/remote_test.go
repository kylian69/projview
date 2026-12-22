package remote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	sid    = "4d2c1b0a-9f8e-4d7c-b6a5-4f3e2d1c0b9a"
	bridge = "session_01ExempleAbCdEfGhIjKlMn"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func entry(session, id, updated string) string {
	return `{"pid":1,"sessionId":"` + session + `","bridgeSessionId":"` + id + `","updatedAt":` + updated + `,"cwd":"/home/dev/p"}`
}

func TestID(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"bon fichier parmi plusieurs": {map[string]string{
			"1.json": entry("autre", "session_01AutreAbCdEfGhIjKlMn", "9"),
			"2.json": entry(sid, bridge, "5"),
			"3.json": "{illisible",
		}, bridge},
		"le plus récent": {map[string]string{
			"1.json": entry(sid, "session_01AncienAbCdEfGhIjKl", "4"),
			"2.json": entry(sid, bridge, "5"),
			"3.json": entry(sid, "session_01VieuxAbCdEfGhIjKlM", "3"),
		}, bridge},
		"sans Remote Control":  {map[string]string{"1.json": `{"sessionId":"` + sid + `"}`}, ""},
		"identifiant invalide": {map[string]string{"1.json": entry(sid, "session_../../x?y=1", "5")}, ""},
		"autre type":           {map[string]string{"1.json": `{"sessionId":"` + sid + `","bridgeSessionId":42}`}, ""},
		"clé jamais lue":       {map[string]string{"1.abc.key": entry(sid, bridge, "5")}, ""},
		"trop gros":            {map[string]string{"1.json": entry(sid, bridge, "5") + strings.Repeat(" ", maxFile)}, ""},
		"dossier vide":         {nil, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for f, content := range c.files {
				write(t, dir, f, content)
			}
			if got := ID(dir, sid); got != c.want {
				t.Errorf("ID = %q, attendu %q", got, c.want)
			}
		})
	}
	if ID("", sid) != "" || ID(filepath.Join(t.TempDir(), "absent"), sid) != "" || ID(t.TempDir(), "") != "" {
		t.Error("identifiant trouvé sans dossier ou sans session")
	}
}
