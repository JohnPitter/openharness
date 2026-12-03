//go:build windows

package nodejs

import (
	"os/exec"
	"path/filepath"
	"syscall"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
}

// defaultDirs são as pastas dos instaladores conhecidos, para o caso de o
// PATH (processo e registro) não citar o Node: instalador oficial (MSI,
// winget, Chocolatey), nvm-windows, Volta, fnm e Scoop.
func defaultDirs(getenv func(string) string) []string {
	var out []string
	add := func(base string, elems ...string) {
		if base == "" {
			return
		}
		out = append(out, filepath.Join(append([]string{base}, elems...)...))
	}
	add(getenv("ProgramFiles"), "nodejs")
	add(getenv("ProgramW6432"), "nodejs")
	add(getenv("NVM_SYMLINK"))
	add(getenv("VOLTA_HOME"), "bin")
	add(getenv("LOCALAPPDATA"), "Volta", "bin")
	add(getenv("FNM_DIR"), "aliases", "default")
	add(getenv("APPDATA"), "fnm", "aliases", "default")
	add(getenv("USERPROFILE"), "scoop", "apps", "nodejs-lts", "current")
	add(getenv("USERPROFILE"), "scoop", "apps", "nodejs", "current")
	add(getenv("LOCALAPPDATA"), "Programs", "nodejs")
	return out
}
