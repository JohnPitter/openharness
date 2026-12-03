//go:build !windows

package datadir

import "path/filepath"

func finalPath(p string) (string, bool) {
	real, err := filepath.EvalSymlinks(p)
	return real, err == nil
}
