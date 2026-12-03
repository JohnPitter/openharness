package sidecar

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSidecarEnvPrependsBinAndDropsPathDupes(t *testing.T) {
	bin := filepath.FromSlash("C:/extracted/dsh-runtime/node_modules/.bin")
	got := sidecarEnv([]string{
		"PATHEXT=.COM;.EXE;.BAT;.CMD",
		"Path=C:\\Windows\\System32",
		"USERNAME=joao",
		"PATH=C:\\Windows",
		"DSH_HOME=C:\\dsh",
	}, []string{bin}, nil)

	var pathVal string
	pathCount := 0
	hasPathLower := false
	hasPathext := false
	hasUser := false
	hasHome := false
	for _, kv := range got {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch {
		case key == "PATH":
			pathCount++
			pathVal = val
		case key == "Path":
			hasPathLower = true
		case key == "PATHEXT":
			hasPathext = true
		case key == "USERNAME":
			hasUser = true
		case key == "DSH_HOME":
			hasHome = true
		}
	}
	if pathCount != 1 {
		t.Fatalf("want exactly one PATH=, got %d in %v", pathCount, got)
	}
	if hasPathLower {
		t.Fatalf("left a Path= entry: %v", got)
	}
	if !hasPathext {
		t.Fatal("dropped PATHEXT")
	}
	if !hasUser || !hasHome {
		t.Fatalf("dropped unrelated env: %v", got)
	}
	wantPrefix := bin + string(os.PathListSeparator)
	if !strings.HasPrefix(pathVal, wantPrefix) {
		t.Fatalf("PATH=%q does not start with %q", pathVal, wantPrefix)
	}
	if !strings.Contains(pathVal, `C:\Windows\System32`) {
		t.Fatalf("PATH lost the first original value: %q", pathVal)
	}
}

func TestSidecarEnvEmptyOldPath(t *testing.T) {
	got := sidecarEnv([]string{"FOO=1"}, []string{`C:\runtime\dsh-runtime\node_modules\.bin`}, nil)
	found := false
	for _, kv := range got {
		if kv == `PATH=C:\runtime\dsh-runtime\node_modules\.bin` {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("want PATH=binDir alone, got %v", got)
	}
}

func TestIsPathEnvKeyIgnoresPathext(t *testing.T) {
	if isPathEnvKey("PATHEXT") {
		t.Fatal("PATHEXT must not be treated as PATH")
	}
	if !isPathEnvKey("PATH") {
		t.Fatal("PATH must match")
	}
	if runtime.GOOS == "windows" {
		if !isPathEnvKey("Path") {
			t.Fatal("Path must match on Windows")
		}
		return
	}
	if isPathEnvKey("Path") {
		t.Fatal("Path must not match on Unix")
	}
}

// The system Node's folder follows .bin, and registry PATH entries the
// process lacks go last, without repeating what the inherited PATH has.
func TestSidecarEnvAddsNodeDirAndRegistryTail(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	got := sidecarEnv([]string{`Path=C:\Windows;C:\Git\cmd`}, []string{`C:\rt\.bin`, `C:\Program Files\nodejs`},
		[]string{`c:\git\CMD`, `C:\Users\x\AppData\Roaming\npm`})
	want := `PATH=C:\rt\.bin;C:\Program Files\nodejs;C:\Windows;C:\Git\cmd;C:\Users\x\AppData\Roaming\npm`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %v\nwant %s", got, want)
	}
}
