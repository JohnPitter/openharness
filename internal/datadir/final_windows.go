//go:build windows

package datadir

import (
	"strings"

	"golang.org/x/sys/windows"
)

// finalPath resolves an existing folder to the path Windows itself uses:
// symlinks and junctions followed (filepath.EvalSymlinks stopped following
// junctions in Go 1.23), 8.3 short names expanded, real casing.
func finalPath(p string) (string, bool) {
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", false
	}
	h, err := windows.CreateFile(name, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	const volumeNameDOS = 0 // FILE_NAME_NORMALIZED | VOLUME_NAME_DOS
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameDOS)
	if err != nil || n == 0 || int(n) > len(buf) {
		return "", false
	}
	out := windows.UTF16ToString(buf[:n])
	switch {
	case strings.HasPrefix(out, `\\?\UNC\`):
		out = `\\` + out[len(`\\?\UNC\`):]
	case strings.HasPrefix(out, `\\?\`):
		out = out[len(`\\?\`):]
	}
	return out, true
}
