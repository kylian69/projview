package settings

import (
	"os"
	"os/exec"
)

// GitBash renvoie le chemin de Git Bash sous Windows, ou "" s'il est absent.
// Claude Code lance les commandes de hooks et de barre d'état avec Git Bash
// quand il le trouve, sinon avec PowerShell (doc hooks et statusline) ; on
// cherche aux mêmes endroits : CLAUDE_CODE_GIT_BASH_PATH, le PATH, puis
// l'emplacement d'installation par défaut de Git for Windows.
func GitBash() string {
	if p := os.Getenv("CLAUDE_CODE_GIT_BASH_PATH"); p != "" {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() { //nolint:gosec // emplacement fixe de Git for Windows ou réglage de Claude Code
			return p
		}
	}
	for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("LOCALAPPDATA") + `\Programs`} {
		if dir == "" || dir == `\Programs` {
			continue
		}
		p := dir + `\Git\bin\bash.exe`
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() { //nolint:gosec // emplacement fixe de Git for Windows ou réglage de Claude Code
			return p
		}
	}
	if p, err := exec.LookPath("bash"); err == nil {
		return p
	}
	return ""
}
