// Package config lit la configuration du serveur dans les variables d'environnement.
package config

import (
	"errors"
	"os"
	"strings"
)

// Config du serveur.
type Config struct {
	Addr       string // adresse d'écoute, par ex. ":8090"
	DBPath     string // chemin du fichier SQLite
	WriteToken string // jeton d'écriture (machines émettrices)
	ReadToken  string // jeton de lecture (interface, API de lecture)
}

// FromEnv lit PROJVIEW_ADDR, PROJVIEW_DB, PROJVIEW_WRITE_TOKEN et PROJVIEW_READ_TOKEN.
// Les deux jetons sont obligatoires.
func FromEnv() (Config, error) {
	c := Config{
		Addr:       env("PROJVIEW_ADDR", ":8090"),
		DBPath:     env("PROJVIEW_DB", "/data/projview.db"),
		WriteToken: strings.TrimSpace(os.Getenv("PROJVIEW_WRITE_TOKEN")),
		ReadToken:  strings.TrimSpace(os.Getenv("PROJVIEW_READ_TOKEN")),
	}
	var errs []error
	if len(c.WriteToken) < 16 {
		errs = append(errs, errors.New("PROJVIEW_WRITE_TOKEN absent ou trop court (16 caractères minimum)"))
	}
	if len(c.ReadToken) < 16 {
		errs = append(errs, errors.New("PROJVIEW_READ_TOKEN absent ou trop court (16 caractères minimum)"))
	}
	return c, errors.Join(errs...)
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
