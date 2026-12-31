// Package config lit la configuration du client projview.
//
// Ordre de lecture : variables d'environnement, puis ~/.config/projview/env
// (lignes CLE=valeur). Les sessions lancées par systemd (Remote Control) ne
// lisent pas ~/.profile : le client lit ce fichier lui-même.
package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config du client.
type Config struct {
	URL   string // adresse du serveur, sans / final
	Token string // jeton d'écriture
	// AccessID et AccessSecret forment le jeton de service Cloudflare Access
	// d'une machine qui passe par le tunnel (D55) ; vides sur le réseau local.
	AccessID     string
	AccessSecret string
	Machine      string   // nom de la machine émettrice
	User         string   // utilisateur local
	Excludes     []string // dossiers dont rien n'est envoyé (chemins absolus nettoyés)
	Dir          string   // dossier de configuration (~/.config/projview)
	EnvFile      string   // chemin du fichier env
	// EnvFileMode est le mode du fichier env (0 s'il est absent).
	EnvFileMode os.FileMode
	// AutoResume : reprise automatique après une limite d'usage (D32) ;
	// désactivée par PROJVIEW_AUTORESUME=0.
	AutoResume bool
	// Analyse par claude -p (D33) : analyse automatique à SessionEnd
	// (PROJVIEW_ANALYSE_AUTO=1, désactivée par défaut), modèle et budget.
	AnalyseAuto   bool
	AnalyseModel  string
	AnalyseBudget float64
	// Permissions : « projview permission » transmet les demandes
	// d'autorisation à l'interface (PROJVIEW_PERMISSIONS=1, D36).
	Permissions bool
	// CodexShared active les demandes des tours interactifs du serveur partagé.
	CodexShared bool
	// CodexAutoResume relance un fil Codex après une limite d'usage
	// (PROJVIEW_CODEX_AUTORESUME=1, désactivée par défaut).
	CodexAutoResume bool
}

// Load lit la configuration. Une erreur de lecture d'un fichier n'est pas
// bloquante : la valeur reste vide.
func Load() Config {
	home, _ := os.UserHomeDir()
	c := Config{Dir: filepath.Join(home, ".config", "projview")}
	c.EnvFile = filepath.Join(c.Dir, "env")
	file := map[string]string{}
	if st, err := os.Stat(c.EnvFile); err == nil {
		c.EnvFileMode = st.Mode().Perm()
		file = ReadEnvFile(c.EnvFile)
	}
	get := func(k string) string {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
		return file[k]
	}
	c.URL = strings.TrimRight(get("PROJVIEW_URL"), "/")
	c.Token = get("PROJVIEW_TOKEN")
	c.AccessID = get("PROJVIEW_ACCESS_CLIENT_ID")
	c.AccessSecret = get("PROJVIEW_ACCESS_CLIENT_SECRET")
	c.Machine = get("PROJVIEW_MACHINE")
	if c.Machine == "" {
		c.Machine, _ = os.Hostname()
	}
	c.User = os.Getenv("USER")
	if c.User == "" {
		c.User = os.Getenv("USERNAME")
	}
	c.Excludes = ReadExcludes(filepath.Join(c.Dir, "exclude"), home)
	switch strings.ToLower(get("PROJVIEW_AUTORESUME")) {
	case "0", "false", "non", "no", "off":
		c.AutoResume = false
	default:
		c.AutoResume = true
	}
	switch strings.ToLower(get("PROJVIEW_ANALYSE_AUTO")) {
	case "1", "true", "oui", "yes", "on":
		c.AnalyseAuto = true
	}
	switch strings.ToLower(get("PROJVIEW_PERMISSIONS")) {
	case "1", "true", "oui", "yes", "on":
		c.Permissions = true
	}
	c.CodexShared = get("PROJVIEW_CODEX_SHARED") == "1"
	c.CodexAutoResume = get("PROJVIEW_CODEX_AUTORESUME") == "1"
	c.AnalyseModel = get("PROJVIEW_ANALYSE_MODEL")
	if v, err := strconv.ParseFloat(strings.ReplaceAll(get("PROJVIEW_ANALYSE_BUDGET"), ",", "."), 64); err == nil && v > 0 && v <= 50 {
		c.AnalyseBudget = v
	}
	return c
}

// ReadEnvFile lit un fichier de lignes CLE=valeur (commentaires #, préfixe
// « export » et guillemets acceptés).
func ReadEnvFile(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		out[strings.TrimSpace(k)] = v
	}
	return out
}

// ReadExcludes lit la liste des dossiers exclus : un chemin par ligne, « ~ »
// accepté, lignes vides et commentaires # ignorés.
func ReadExcludes(path, home string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		if p == "~" {
			p = home
		} else if rest, ok := strings.CutPrefix(p, "~/"); ok {
			p = filepath.Join(home, rest)
		}
		if filepath.IsAbs(p) {
			out = append(out, filepath.Clean(p))
		}
	}
	return out
}

// Excluded indique si dir est l'un des dossiers exclus ou se trouve dessous.
func (c Config) Excluded(dir string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	for _, e := range c.Excludes {
		if dir == e {
			return true
		}
		rel, err := filepath.Rel(e, dir)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}
