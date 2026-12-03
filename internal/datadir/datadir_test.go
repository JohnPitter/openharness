package datadir

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLockKeyEmptyWithoutOverride(t *testing.T) {
	t.Setenv(EnvOverride, "")
	if k := LockKey(); k != "" {
		t.Fatalf("LockKey() = %q without override", k)
	}
}

// An override spelled differently but naming the default folder shares the
// default instance lock.
func TestLockKeyOverrideNamingDefaultFolder(t *testing.T) {
	def, err := Default()
	if err != nil {
		t.Skip(err)
	}
	spellings := []string{def, def + string(filepath.Separator), filepath.Join(def, "sub", "..")}
	if runtime.GOOS == "windows" {
		spellings = append(spellings, strings.ToUpper(def), strings.ToLower(def)+`\`, strings.ReplaceAll(def, `\`, `/`))
	}
	for _, s := range spellings {
		t.Setenv(EnvOverride, s)
		if k := LockKey(); k != "" {
			t.Errorf("OPENHARNESS_DATA_DIR=%q: LockKey() = %q, want the default lock", s, k)
		}
	}
}

func TestLockKeyOtherFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvOverride, dir)
	k := LockKey()
	if k == "" {
		t.Fatal("a different folder must get its own lock")
	}
	t.Setenv(EnvOverride, dir+string(filepath.Separator))
	if k2 := LockKey(); k2 != k {
		t.Fatalf("trailing separator changed the key: %q vs %q", k2, k)
	}
	if runtime.GOOS == "windows" {
		t.Setenv(EnvOverride, strings.ToUpper(dir))
		if k3 := LockKey(); k3 != k {
			t.Fatalf("case changed the key: %q vs %q", k3, k)
		}
	}
}

func TestLockKeyResolvesLinks(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Skipf("symlink unavailable: %v", err)
		}
		// Unprivileged Windows: a junction needs no privilege.
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); err != nil {
			t.Skipf("no symlink or junction: %v %s", err, out)
		}
	}
	if lockKey(link, real) != "" {
		t.Fatal("a link to the default folder must use the default lock")
	}
}
