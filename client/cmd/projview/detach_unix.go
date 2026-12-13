//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach sépare le processus de la session Claude Code : nouveau groupe de
// processus, qui survit à la fin du hook.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
