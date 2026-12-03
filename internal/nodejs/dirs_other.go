//go:build !windows

package nodejs

import (
	"os/exec"
	"path/filepath"
)

func hideWindow(*exec.Cmd) {}

func defaultDirs(getenv func(string) string) []string {
	out := []string{"/usr/local/bin", "/opt/homebrew/bin", "/usr/bin"}
	if home := getenv("HOME"); home != "" {
		out = append(out, filepath.Join(home, ".volta", "bin"))
	}
	return out
}
