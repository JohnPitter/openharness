package prereq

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

	"openharness/internal/nodejs"
)

// The test binary doubles as a fake git shim: in "parent" mode it prints
// FAKE_PIPE_OUT, starts itself in "hold" mode sharing stdout (a grandchild
// that keeps the pipe open for 30 s) and exits 0.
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

func TestCheckGitDoesNotWaitForGrandchildHoldingThePipe(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv("FAKE_PIPE_MODE", "parent")
	t.Setenv("FAKE_PIPE_OUT", "git version 2.47.1.windows.1")
	t.Setenv("FAKE_PIPE_PIDFILE", pidfile)
	t.Cleanup(func() {
		if raw, err := os.ReadFile(pidfile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
				}
			}
		}
	})
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	it := checkGitAt(context.Background(), self)
	took := time.Since(start)
	if it.Status != StatusOK || it.Found != "2.47.1.windows.1" {
		t.Fatalf("got %+v", it)
	}
	if took > nodejs.PipeGrace+5*time.Second {
		t.Fatalf("git check took %s with a grandchild holding stdout", took)
	}
	t.Logf("git check returned in %s", took.Round(time.Millisecond))
}
