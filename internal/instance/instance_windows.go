//go:build windows

package instance

import (
	"crypto/sha1"
	"encoding/hex"

	"golang.org/x/sys/windows"

	"openharness/internal/datadir"
)

const mutexName = "Local\\OpenHarness"

var held windows.Handle

// lockName separa a instância única por pasta de dados: um exe de teste com
// OPENHARNESS_DATA_DIR abre ao lado do OpenHarness de uso diário. Um override
// que é a própria pasta padrão (outra grafia) usa a trava padrão.
func lockName() string {
	return lockNameFor(datadir.LockKey())
}

func lockNameFor(key string) string {
	if key == "" {
		return mutexName
	}
	sum := sha1.Sum([]byte(key))
	return mutexName + "-" + hex.EncodeToString(sum[:6])
}

func acquire() bool {
	name, err := windows.UTF16PtrFromString(lockName())
	if err != nil {
		return true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		notifyRunning()
		return false
	}
	if err != nil {
		return true
	}
	held = h
	return true
}

func notifyRunning() {
	caption, _ := windows.UTF16PtrFromString("OpenHarness")
	text, _ := windows.UTF16PtrFromString("O OpenHarness já está em execução.")
	_, _ = windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONINFORMATION)
}
