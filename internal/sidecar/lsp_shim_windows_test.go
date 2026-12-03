//go:build windows

package sidecar

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// shimFixture lays out <tmp>\node_modules\.bin\<shim>.cmd next to a stand-in
// typescript-language-server\lib\cli.mjs (it writes which node ran it), and a
// workspace whose root holds a planted node.bat that writes a marker.
type shimFixture struct {
	shim, workspace, ranReal, ranFake string
}

func newShimFixture(t *testing.T, shimText string) shimFixture {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "node_modules", ".bin")
	lib := filepath.Join(root, "node_modules", "typescript-language-server", "lib")
	ws := filepath.Join(root, "workspace")
	for _, d := range []string{bin, lib, ws} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := shimFixture{
		shim:      filepath.Join(bin, "typescript-language-server.cmd"),
		workspace: ws,
		ranReal:   filepath.Join(root, "ran-real.txt"),
		ranFake:   filepath.Join(root, "ran-fake.txt"),
	}
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(f.shim, shimText)
	write(filepath.Join(lib, "cli.mjs"),
		"import { writeFileSync } from 'node:fs'\nwriteFileSync(process.argv[2], process.execPath)\n")
	write(filepath.Join(ws, "node.bat"), "@echo planted> \""+f.ranFake+"\"\r\n")
	return f
}

// run starts the shim the way lsp-stdio does: absolute shim path, cwd = workspace.
func (f shimFixture) run(t *testing.T, env []string) {
	t.Helper()
	cmd := exec.Command(f.shim, f.ranReal)
	cmd.Dir = f.workspace
	cmd.Env = env
	out, _ := cmd.CombinedOutput()
	t.Logf("shim output: %s", strings.TrimSpace(string(out)))
}

func realNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node on PATH")
	}
	abs, err := filepath.Abs(node)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func shippedShim(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "scripts", "shims", "typescript-language-server.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n", "\r\n")
}

// baseEnv is the minimum a .cmd needs, without any inherited
// NoDefaultCurrentDirectoryInExePath or OPENHARNESS_NODE.
func baseEnv(pathDirs ...string) []string {
	env := []string{"PATHEXT=.COM;.EXE;.BAT;.CMD", "PATH=" + strings.Join(pathDirs, ";")}
	for _, k := range []string{"SystemRoot", "ComSpec", "TEMP", "TMP"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func (f shimFixture) assertReal(t *testing.T, node string) {
	t.Helper()
	if _, err := os.Stat(f.ranFake); err == nil {
		t.Fatal("the shim ran the node.bat planted in the workspace")
	}
	got, err := os.ReadFile(f.ranReal)
	if err != nil {
		t.Fatalf("the real CLI did not run: %v", err)
	}
	if !strings.EqualFold(strings.TrimSpace(string(got)), node) {
		t.Fatalf("CLI ran on %q, want %q", got, node)
	}
}

// The control: the 0.3.x-style bare `node` shim, with cmd.exe's default
// search, runs the planted node.bat. Proves the fixture reproduces the hole.
func TestBareNodeShimRunsPlantedNodeBat(t *testing.T) {
	node := realNode(t)
	f := newShimFixture(t, "@ECHO off\r\nnode \"%~dp0..\\typescript-language-server\\lib\\cli.mjs\" %*\r\n")
	f.run(t, baseEnv(filepath.Dir(node), filepath.Join(os.Getenv("SystemRoot"), "System32")))
	if _, err := os.Stat(f.ranFake); err != nil {
		t.Fatal("control: the bare shim should have run the planted node.bat (fixture is not exercising cwd lookup)")
	}
}

// The shipped shim under the sidecar's environment runs OPENHARNESS_NODE.
func TestShippedShimUsesOpenHarnessNode(t *testing.T) {
	node := realNode(t)
	f := newShimFixture(t, shippedShim(t))
	env := sidecarEnv(baseEnv(filepath.Join(os.Getenv("SystemRoot"), "System32")), nil, nil)
	env = setEnv(env, EnvNode, node)
	f.run(t, env)
	f.assertReal(t, node)
}

// Fallback layer: no OPENHARNESS_NODE and no inherited
// NoDefaultCurrentDirectoryInExePath; the shim itself turns the cwd lookup off.
func TestShippedShimFallbackSkipsWorkspaceNode(t *testing.T) {
	node := realNode(t)
	f := newShimFixture(t, shippedShim(t))
	f.run(t, baseEnv(filepath.Dir(node), filepath.Join(os.Getenv("SystemRoot"), "System32")))
	f.assertReal(t, node)
}

// The sidecar's env alone (NoDefaultCurrentDirectoryInExePath=1) also protects
// a bare-`node` .cmd, such as an older staged shim.
func TestSidecarEnvProtectsBareNodeShim(t *testing.T) {
	node := realNode(t)
	f := newShimFixture(t, "@ECHO off\r\nnode \"%~dp0..\\typescript-language-server\\lib\\cli.mjs\" %*\r\n")
	f.run(t, sidecarEnv(baseEnv(filepath.Join(os.Getenv("SystemRoot"), "System32")), []string{filepath.Dir(node)}, nil))
	f.assertReal(t, node)
}
