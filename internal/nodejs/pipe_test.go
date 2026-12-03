package nodejs

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a fake shim: in "parent" mode it prints
// FAKE_PIPE_OUT, starts itself in "hold" mode with the same stdout (a
// grandchild keeping the pipe open for 30 s, like a Volta shim's child) and
// exits 0 right away.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_PIPE_MODE") {
	case "parent":
		fmt.Println(os.Getenv("FAKE_PIPE_OUT"))
		self, _ := os.Executable()
		child := exec.Command(self)
		child.Env = append(os.Environ(), "FAKE_PIPE_MODE=hold")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			os.Exit(5)
		}
		_ = os.WriteFile(os.Getenv("FAKE_PIPE_PIDFILE"), []byte(strconv.Itoa(child.Process.Pid)), 0o644)
		os.Exit(0)
	case "hold":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// StartHoldingShim prepares the env for a fake shim run and returns a cleanup
// that kills the grandchild.
func startHoldingShim(t *testing.T, out string) string {
	t.Helper()
	pidfile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv("FAKE_PIPE_MODE", "parent")
	t.Setenv("FAKE_PIPE_OUT", out)
	t.Setenv("FAKE_PIPE_PIDFILE", pidfile)
	t.Cleanup(func() {
		raw, err := os.ReadFile(pidfile)
		if err != nil {
			return
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		}
	})
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return self
}

// A shim whose child keeps stdout open must not hold the probe past PipeGrace.
func TestExecProbeDoesNotWaitForGrandchildHoldingThePipe(t *testing.T) {
	exe := startHoldingShim(t, `["v24.22.3","x64","C:\\fake\\node.exe"]`)
	start := time.Now()
	p, err := ExecProbe(context.Background(), exe)
	took := time.Since(start)
	if err != nil {
		t.Fatalf("ExecProbe: %v", err)
	}
	if p.Version != "v24.22.3" || p.Arch != "x64" {
		t.Fatalf("got %+v", p)
	}
	if took > PipeGrace+5*time.Second {
		t.Fatalf("probe took %s with a grandchild holding stdout (grace %s)", took, PipeGrace)
	}
	t.Logf("probe returned in %s", took.Round(time.Millisecond))
}
