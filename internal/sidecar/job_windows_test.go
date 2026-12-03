//go:build windows

package sidecar

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func startSuspended(t *testing.T, name string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(name, args...)
	prepareSidecarCmd(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	return cmd
}

func TestKillOnCloseJobKillsProcess(t *testing.T) {
	cmd := startSuspended(t, "ping", "-n", "30", "127.0.0.1")
	job := attachSidecarJob(cmd.Process)
	if job == nil {
		t.Fatal("não criou o job object")
	}
	resumeSidecar(cmd.Process)
	job.killAndClose()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("processo sobreviveu ao job")
	}
}

func TestJobKillsGrandchild(t *testing.T) {
	cmd := startSuspended(t, "cmd.exe", "/c", "ping", "-n", "30", "127.0.0.1")
	job := attachSidecarJob(cmd.Process)
	if job == nil {
		t.Fatal("não criou o job object")
	}
	resumeSidecar(cmd.Process)
	time.Sleep(400 * time.Millisecond)
	job.killAndClose()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("árvore sobreviveu ao job")
	}
}

func TestKillSidecarNodesByPath(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "runtime", "node.exe")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := exec.LookPath("ping.exe")
	if err != nil {
		t.Skip("ping.exe ausente")
	}
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(dst)
	if err != nil {
		in.Close()
		t.Fatal(err)
	}
	_, err = io.Copy(out, in)
	in.Close()
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(dst, "-n", "30", "127.0.0.1")
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	killSidecarNodes(root)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("node copiado sobreviveu a killSidecarNodes")
	}
}

func TestKillProcessTreeIsIdempotent(t *testing.T) {
	killProcessTree(0)
	killProcessTree(-1)
	killProcessTree(1 << 30)
}

func TestUnderRuntimeDir(t *testing.T) {
	cases := []struct {
		path, root string
		want       bool
	}{
		{`C:\Users\x\AppData\Local\openharness\runtime\node.exe`, `C:\Users\x\AppData\Local\openharness`, true},
		{`C:\USERS\X\AppData\Local\OpenHarness\Runtime\dsh-runtime\rg.exe`, `c:\users\x\appdata\local\openharness\`, true},
		{`C:\Users\x\AppData\Local\openharness\runtime-ab12cd\rg.exe`, `C:\Users\x\AppData\Local\openharness`, true},
		{`C:\Users\x\AppData\Local\openharness\cloudflared\cloudflared.exe`, `C:\Users\x\AppData\Local\openharness`, false},
		{`C:\Users\x\AppData\Local\openharness\runtime`, `C:\Users\x\AppData\Local\openharness`, false},
		{`C:\Users\x\AppData\Local\openharness\runtimes\x.exe`, `C:\Users\x\AppData\Local\openharness`, false},
		{`C:\Program Files\nodejs\node.exe`, `C:\Users\x\AppData\Local\openharness`, false},
		// OPENHARNESS_DATA_DIR=C:\ must not reach every process on the drive.
		{`C:\Program Files\nodejs\node.exe`, `C:\`, false},
		{`C:\Windows\System32\cmd.exe`, `C:\`, false},
		{`C:\runtime\rg.exe`, `C:\`, true},
		{`D:\openharness\runtime\rg.exe`, `C:\openharness`, false},
		{``, `C:\`, false},
	}
	for _, c := range cases {
		if got := underRuntimeDir(c.path, c.root); got != c.want {
			t.Errorf("underRuntimeDir(%q, %q) = %v, want %v", c.path, c.root, got, c.want)
		}
	}
}

// A process living under the data folder but outside runtime\ survives.
func TestKillSidecarNodesSparesOtherFolders(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "cloudflared", "keep.exe")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := exec.LookPath("ping.exe")
	if err != nil {
		t.Skip("ping.exe ausente")
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(dst, "-n", "30", "127.0.0.1")
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	killSidecarNodes(root)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		t.Fatal("killSidecarNodes matou um processo fora de runtime\\")
	case <-time.After(1500 * time.Millisecond):
	}
}
