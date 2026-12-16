//go:build windows

package main

import (
	"errors"
	"os/exec"
	"syscall"
)

// detach sépare le processus de la console de la session Claude Code.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP}
}

func launchCodex(_ []string) error {
	return errors.New("lancer projview codex sur la machine Linux par SSH")
}
