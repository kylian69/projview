//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// detach sépare le processus de la session Claude Code : nouveau groupe de
// processus, qui survit à la fin du hook.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// Remplacer le lanceur conserve le terminal et ses signaux. Le serveur
// intégré émet SessionEnd à la sortie, sans arrêter le démon partagé.
func launchCodex(args []string) error {
	path, err := exec.LookPath("codex")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		return exec.ErrDot
	}
	// Le nom est fixé par le client, les arguments viennent directement du terminal.
	// Aucun shell ni paramètre fourni par le serveur ou par un hook.
	return syscall.Exec(path, append([]string{"codex", "--no-daemon"}, args...), os.Environ()) //nolint:gosec // G204 : exec du seul binaire codex résolu ci-dessus.
}
