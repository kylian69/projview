//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// detach sépare le processus de la console de la session Claude Code.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP}
}
