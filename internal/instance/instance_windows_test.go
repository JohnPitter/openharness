//go:build windows

package instance

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"openharness/internal/datadir"
)

func TestLockNameDefaultFolderSpellings(t *testing.T) {
	def, err := datadir.Default()
	if err != nil {
		t.Skip(err)
	}
	for _, s := range []string{"", def, strings.ToUpper(def) + `\`, strings.ReplaceAll(def, `\`, `/`)} {
		t.Setenv(datadir.EnvOverride, s)
		if got := lockName(); got != mutexName {
			t.Errorf("OPENHARNESS_DATA_DIR=%q: lock %q, want %q", s, got, mutexName)
		}
	}
	// 8.3 short name of the default folder, when the volume has one.
	if buf := make([]uint16, 1024); true {
		p, _ := windows.UTF16PtrFromString(def)
		if n, err := windows.GetShortPathName(p, &buf[0], uint32(len(buf))); err == nil && n > 0 {
			short := windows.UTF16ToString(buf[:n])
			if !strings.EqualFold(short, def) {
				t.Setenv(datadir.EnvOverride, short)
				if got := lockName(); got != mutexName {
					t.Errorf("short name %q: lock %q, want %q", short, got, mutexName)
				}
			}
		}
	}
}

func TestLockNameOtherFolder(t *testing.T) {
	t.Setenv(datadir.EnvOverride, t.TempDir())
	if got := lockName(); got == mutexName || !strings.HasPrefix(got, mutexName+"-") {
		t.Fatalf("lock %q", got)
	}
}
