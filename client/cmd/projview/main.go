// Commande projview : client installé sur les machines émettrices.
//
// Phase 0 : squelette, seule la sous-commande « version » existe. Les
// sous-commandes hook, statusline, install, analyse et status arrivent aux
// phases suivantes (voir PLAN.md). Les commandes appelées par Claude Code
// devront toujours sortir avec le code 0.
package main

import (
	"fmt"
	"os"
	"runtime"
)

// version est fixée à la compilation : -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Printf("projview %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
			return
		}
	}
	fmt.Fprintln(os.Stderr, "usage : projview version")
	fmt.Fprintln(os.Stderr, "(les autres commandes arrivent aux phases suivantes)")
}
