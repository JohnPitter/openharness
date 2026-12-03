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
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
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

func TestEnvKeyIsIgnoresPathext(t *testing.T) {
	if envKeyIs("PATHEXT", "PATH") {
		t.Fatal("PATHEXT must not be treated as PATH")
	}
	if !envKeyIs("PATH", "PATH") {
		t.Fatal("PATH must match")
	}
	if runtime.GOOS == "windows" {
		if !envKeyIs("Path", "PATH") {
			t.Fatal("Path must match on Windows")
		}
		return
	}
	if envKeyIs("Path", "PATH") {
		t.Fatal("Path must not match on Unix")
	}
}

// cmd.exe must never run an executable from the workspace cwd: exactly one
// NoDefaultCurrentDirectoryInExePath=1, whatever the user had.
func TestSidecarEnvTurnsOffCwdExeSearch(t *testing.T) {
	got := sidecarEnv([]string{"NoDefaultCurrentDirectoryInExePath=0", "FOO=1"}, nil, nil)
	n := 0
	for _, kv := range got {
		if k, v, _ := strings.Cut(kv, "="); envKeyIs(k, EnvNoCwdExePath) {
			n++
			if v != "1" {
				t.Fatalf("%s=%s", k, v)
			}
		}
	}
	if n != 1 {
		t.Fatalf("want one %s, got %d in %v", EnvNoCwdExePath, n, got)
	}
}

func TestSetEnvReplacesInherited(t *testing.T) {
	got := setEnv([]string{"OPENHARNESS_NODE=C:\\evil\\node.exe", "A=1"}, EnvNode, `C:\Program Files\nodejs\node.exe`)
	want := []string{"A=1", `OPENHARNESS_NODE=C:\Program Files\nodejs\node.exe`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v", got)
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
	if len(got) != 2 || got[0] != want || got[1] != EnvNoCwdExePath+"=1" {
		t.Fatalf("got %v\nwant %s", got, want)
	}
}
