package sidecar

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const fakeEnv = "OPENHARNESS_FAKE_SIDECAR"

// TestMain doubles as a fake `dsh web` when fakeEnv is set: the test binary
// re-executes itself as the sidecar process.
func TestMain(m *testing.M) {
	mode := os.Getenv(fakeEnv)
	if mode == "" {
		os.Exit(m.Run())
	}
	delay, _ := strconv.Atoi(os.Getenv("FAKE_DELAY_MS"))
	switch mode {
	case "slow":
		fmt.Fprintln(os.Stderr, "loading plugins (slow machine)")
		time.Sleep(time.Duration(delay) * time.Millisecond)
		fmt.Println("dsh web: http://127.0.0.1:4243/?token=fake-token")
		time.Sleep(time.Minute)
	case "die":
		fmt.Fprintln(os.Stderr, "node:internal/modules/esm/resolve:873")
		fmt.Fprintln(os.Stderr, "Error [ERR_MODULE_NOT_FOUND]: Cannot find package 'cordis'")
		os.Exit(3)
	case "hang":
		fmt.Fprintln(os.Stderr, "mounting presets for http://127.0.0.1:1/?token=SECRET123")
		time.Sleep(time.Hour)
	}
	os.Exit(0)
}

func fakeArgv(t *testing.T) []string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return []string{exe, "-test.run=^$"}
}

func fakeEnvFor(mode string, delay time.Duration) []string {
	return append(os.Environ(), fakeEnv+"="+mode, fmt.Sprintf("FAKE_DELAY_MS=%d", delay.Milliseconds()))
}

func alive(pid int) bool {
	if runtime.GOOS != "windows" {
		p, err := os.FindProcess(pid)
		return err == nil && p.Signal(nil) == nil
	}
	_, ok := processCreationTime(pid)
	return ok
}

// A sidecar that takes longer than SlowAfter is not killed: Status flags it
// as slow (with the stderr tail) and the boot still succeeds.
func TestLaunchSlowSidecarIsNotKilled(t *testing.T) {
	m := &Manager{Root: t.TempDir(), SlowAfter: 200 * time.Millisecond, BootTimeout: 20 * time.Second}
	defer m.Stop()
	type result struct {
		url string
		err error
	}
	done := make(chan result, 1)
	go func() {
		url, err := m.launch(context.Background(), fakeArgv(t), t.TempDir(), fakeEnvFor("slow", 2500*time.Millisecond))
		done <- result{url, err}
	}()
	// Poll until the boot is flagged slow with the stderr tail; the fake only
	// prints its URL 2.5s after it starts, well past SlowAfter.
	deadline := time.Now().Add(15 * time.Second)
	var st Status
	for {
		st = m.Status()
		if st.Phase == PhaseStarting && st.Slow && strings.Contains(st.Detail, "loading plugins") {
			break
		}
		select {
		case r := <-done:
			t.Fatalf("launch returned before the slow status was seen (last %+v): url=%q err=%v", st, r.url, r.err)
		case <-time.After(20 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("never flagged slow: %+v", st)
		}
	}
	if st.Limit != 20*time.Second || st.Elapsed <= 0 {
		t.Fatalf("status limit/elapsed = %+v", st)
	}
	r := <-done
	if r.err != nil {
		t.Fatalf("slow boot failed: %v", r.err)
	}
	if !strings.HasPrefix(r.url, "http://127.0.0.1:4243/") {
		t.Fatalf("url = %q", r.url)
	}
	if got := m.Status(); got.Phase != "" {
		t.Fatalf("status after the URL = %+v", got)
	}
}

// A sidecar that dies before the URL reports its exit code and stderr tail,
// right away (no waiting for any timeout).
func TestLaunchDyingSidecarReportsExitCodeAndStderr(t *testing.T) {
	m := &Manager{Root: t.TempDir(), BootTimeout: time.Minute}
	start := time.Now()
	_, err := m.launch(context.Background(), fakeArgv(t), t.TempDir(), fakeEnvFor("die", 0))
	if err == nil {
		t.Fatal("dead sidecar returned no error")
	}
	msg := err.Error()
	for _, want := range []string{"encerrou antes de ficar pronto", "código de saída 3", "ERR_MODULE_NOT_FOUND"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error lacks %q:\n%s", want, msg)
		}
	}
	if time.Since(start) > 20*time.Second {
		t.Fatalf("took %s to report a dead process", time.Since(start))
	}
}

// A live sidecar that never announces a URL is killed at BootTimeout, with
// the cause; the stderr tail is shown without URL tokens.
func TestLaunchHangingSidecarHitsBootTimeout(t *testing.T) {
	root := t.TempDir()
	m := &Manager{Root: root, SlowAfter: 100 * time.Millisecond, BootTimeout: 1500 * time.Millisecond}
	start := time.Now()
	_, err := m.launch(context.Background(), fakeArgv(t), t.TempDir(), fakeEnvFor("hang", 0))
	if err == nil {
		t.Fatal("hung sidecar returned no error")
	}
	if el := time.Since(start); el < 1400*time.Millisecond || el > 15*time.Second {
		t.Fatalf("timeout fired after %s, want ~1.5s", el)
	}
	msg := err.Error()
	for _, want := range []string{"não ficou pronto em 2s", "pid", "continuava vivo", "mounting presets", "token=…"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "SECRET123") {
		t.Fatalf("token leaked into the error:\n%s", msg)
	}
	var pid int
	if _, err := fmt.Sscanf(msg[strings.Index(msg, "pid "):], "pid %d", &pid); err != nil || pid <= 0 {
		t.Fatalf("no pid in %q", msg)
	}
	time.Sleep(200 * time.Millisecond)
	if alive(pid) {
		t.Fatalf("sidecar pid %d survived the timeout", pid)
	}
	if _, err := os.Stat(filepath.Join(root, pidFile)); !os.IsNotExist(err) {
		t.Fatalf("pid file left behind: %v", err)
	}
}

func TestStderrDigestKeepsLastLinesAndRedactsTokens(t *testing.T) {
	in := "a\n\nb\r\nhttp://127.0.0.1:9/?token=abc&x=1\nc\n"
	got := stderrDigest(in, 3, 1000)
	want := "b\nhttp://127.0.0.1:9/?token=…&x=1\nc"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := stderrDigest(strings.Repeat("x", 50), 5, 10); got != "…xxxxxxxxxx" {
		t.Fatalf("byte cap: %q", got)
	}
}

func TestStartWithoutNodeRefuses(t *testing.T) {
	m := &Manager{Root: t.TempDir()}
	if _, err := m.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "Node.js") {
		t.Fatalf("err = %v", err)
	}
}
