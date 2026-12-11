// Package ui embarque l'interface web compilée.
//
// dist/ contient une page provisoire commitée ; l'image Docker la remplace
// par le résultat de « npm run build » (web/dist).
package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS renvoie le contenu de dist/ à la racine.
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // impossible : dist/ est embarqué à la compilation
	}
	return sub
}
