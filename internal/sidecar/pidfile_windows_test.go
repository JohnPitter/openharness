//go:build windows

package sidecar

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func startHang(t *testing.T) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^$")
	cmd.Env = append(os.Environ(), fakeEnv+"=hang")
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	return cmd
}

func waitExit(cmd *exec.Cmd, d time.Duration) bool {
	done := make(chan struct{})
	go func() { _, _ = cmd.Process.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// With the system Node the sidecar's image is outside Root; the pid record
// lets the next boot end a leftover sidecar.
func TestKillRecordedSidecar(t *testing.T) {
	root := t.TempDir()
	cmd := startHang(t)
	recordSidecar(root, cmd.Process.Pid)
	if _, err := os.Stat(filepath.Join(root, pidFile)); err != nil {
		t.Fatal(err)
	}
	killRecordedSidecar(root)
	if !waitExit(cmd, 5*time.Second) {
		t.Fatal("recorded sidecar survived")
	}
	if _, err := os.Stat(filepath.Join(root, pidFile)); !os.IsNotExist(err) {
		t.Fatal("pid file not removed")
	}
}

// A reused pid (creation time differs) must never be killed.
func TestKillRecordedSidecarIgnoresReusedPid(t *testing.T) {
	root := t.TempDir()
	cmd := startHang(t)
	if err := os.WriteFile(filepath.Join(root, pidFile), []byte(fmt.Sprintf("%d 12345\n", cmd.Process.Pid)), 0o644); err != nil {
		t.Fatal(err)
	}
	killRecordedSidecar(root)
	if waitExit(cmd, 500*time.Millisecond) {
		t.Fatal("killed a process whose creation time did not match")
	}
}
