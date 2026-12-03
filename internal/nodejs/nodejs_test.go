package nodejs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Go range must follow the harness's own engines field.
func TestEngineRangeMatchesHarness(t *testing.T) {
	for _, rel := range []string{"package.json", filepath.Join("apps", "cli", "package.json")} {
		path := filepath.Join("..", "..", "deepseek-harness", rel)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var pkg struct {
			Engines struct {
				Node string `json:"node"`
			} `json:"engines"`
		}
		if err := json.Unmarshal(raw, &pkg); err != nil {
			t.Fatal(err)
		}
		if pkg.Engines.Node != EngineRange {
			t.Fatalf("%s engines.node = %q, nodejs.EngineRange = %q: update spans/Requirement", rel, pkg.Engines.Node, EngineRange)
		}
	}
}

func TestSatisfies(t *testing.T) {
	cases := map[string]bool{
		"v20.18.0":      false,
		"v22.12.0":      false,
		"v24.9.0":       false,
		"v24.22.2":      false,
		"v24.22.3":      true,
		"v24.30.0":      true,
		"v25.0.0":       false,
		"v25.9.9":       false,
		"v26.13.0":      false,
		"v26.13.1":      true,
		"v27.0.0":       true,
		"24.22.3":       true,
		"v24.23.0-rc.1": true,
	}
	for in, want := range cases {
		v, ok := ParseVersion(in)
		if !ok {
			t.Fatalf("ParseVersion(%q) failed", in)
		}
		if got := Satisfies(v); got != want {
			t.Errorf("Satisfies(%s) = %v, want %v", in, got, want)
		}
	}
	for _, bad := range []string{"", "v24", "v24.x.1", "node"} {
		if _, ok := ParseVersion(bad); ok {
			t.Errorf("ParseVersion(%q) accepted", bad)
		}
	}
}

type fakeNode struct {
	version, arch string
	err           error
}

// fakeFinder builds a Finder over in-memory dirs; nodes maps a dir to the node.exe inside it.
func fakeFinder(env map[string]string, process, registry []string, nodes map[string]fakeNode) (Finder, *[]string) {
	var probed []string
	return Finder{
		Getenv:       func(k string) string { return env[k] },
		ProcessDirs:  func() []string { return process },
		RegistryDirs: func() []string { return registry },
		DefaultDirs:  func(func(string) string) []string { return []string{`C:\Program Files\nodejs`} },
		Exists: func(p string) bool {
			_, ok := nodes[filepath.Dir(p)]
			return ok && filepath.Base(p) == exeName()
		},
		Probe: func(_ context.Context, exe string) (Probe, error) {
			probed = append(probed, exe)
			n := nodes[filepath.Dir(exe)]
			if n.err != nil {
				return Probe{}, n.err
			}
			return Probe{Version: n.version, Arch: n.arch, ExecPath: exe}, nil
		},
	}, &probed
}

func TestResolveMissing(t *testing.T) {
	f, _ := fakeFinder(nil, []string{`C:\Windows`}, []string{`C:\Tools`}, nil)
	r := f.Resolve(context.Background())
	if r.Status != StatusMissing || r.OK() {
		t.Fatalf("got %+v", r)
	}
	if r.Searched != 3 {
		t.Fatalf("searched %d dirs, want 3 (process, registry, default)", r.Searched)
	}
}

// A stale Explorer PATH misses Node; the registry PATH still has it.
func TestResolveFromRegistryWhenProcessPathIsStale(t *testing.T) {
	f, _ := fakeFinder(nil, []string{`C:\Windows`}, []string{`D:\node24`}, map[string]fakeNode{
		`D:\node24`: {version: "v24.22.3", arch: WantArch()},
	})
	r := f.Resolve(context.Background())
	if !r.OK() || r.Path != filepath.Join(`D:\node24`, exeName()) || r.Source != SourceRegistry {
		t.Fatalf("got %+v", r)
	}
}

// An old node first on PATH must not hide a good one later.
func TestResolveSkipsOutdatedForLaterGood(t *testing.T) {
	f, probed := fakeFinder(nil, []string{`C:\old`, `C:\new`}, nil, map[string]fakeNode{
		`C:\old`: {version: "v22.12.0", arch: WantArch()},
		`C:\new`: {version: "v26.13.1", arch: WantArch()},
	})
	r := f.Resolve(context.Background())
	if !r.OK() || r.Version != "26.13.1" {
		t.Fatalf("got %+v", r)
	}
	if len(*probed) != 2 {
		t.Fatalf("probed %v", *probed)
	}
}

func TestResolveReportsBestOutdated(t *testing.T) {
	f, _ := fakeFinder(nil, []string{`C:\a`, `C:\b`}, nil, map[string]fakeNode{
		`C:\a`: {version: "v20.1.0", arch: WantArch()},
		`C:\b`: {version: "v25.2.0", arch: WantArch()},
	})
	r := f.Resolve(context.Background())
	if r.Status != StatusOutdated || r.Version != "25.2.0" {
		t.Fatalf("got %+v", r)
	}
	if !strings.Contains(r.Detail, Requirement) {
		t.Fatalf("detail %q lacks the requirement", r.Detail)
	}
}

func TestResolveWrongArch(t *testing.T) {
	f, _ := fakeFinder(nil, []string{`C:\x86`}, nil, map[string]fakeNode{
		`C:\x86`: {version: "v24.22.3", arch: "some-other-arch"},
	})
	r := f.Resolve(context.Background())
	if r.Status != StatusArch {
		t.Fatalf("got %+v", r)
	}
}

// Windows ARM with only an arm64 Node: wrong arch, with the x64 hint. An x64
// Node later on the search wins.
func TestResolveArm64NodeOnWindowsArm(t *testing.T) {
	if WantArch() != "x64" {
		t.Skip("the hint is for the x64 exe")
	}
	f, _ := fakeFinder(nil, []string{`C:\arm`}, nil, map[string]fakeNode{
		`C:\arm`: {version: "v24.22.3", arch: "arm64"},
	})
	r := f.Resolve(context.Background())
	if r.Status != StatusArch || r.Hint != ARMHint || !strings.Contains(r.Hint, "x64") {
		t.Fatalf("got %+v", r)
	}
	f, _ = fakeFinder(nil, []string{`C:\arm`, `C:\x64`}, nil, map[string]fakeNode{
		`C:\arm`: {version: "v24.22.3", arch: "arm64"},
		`C:\x64`: {version: "v24.22.3", arch: "x64"},
	})
	if r := f.Resolve(context.Background()); !r.OK() || r.Hint != "" {
		t.Fatalf("x64 node after arm64 one: %+v", r)
	}
	// Other arch mismatches get no ARM hint.
	f, _ = fakeFinder(nil, []string{`C:\x86`}, nil, map[string]fakeNode{
		`C:\x86`: {version: "v24.22.3", arch: "ia32"},
	})
	if r := f.Resolve(context.Background()); r.Status != StatusArch || r.Hint != "" {
		t.Fatalf("ia32: %+v", r)
	}
}

func TestResolveBrokenNode(t *testing.T) {
	f, _ := fakeFinder(nil, []string{`C:\bad`}, nil, map[string]fakeNode{
		`C:\bad`: {err: errors.New("exit status 3221225781")},
	})
	r := f.Resolve(context.Background())
	if r.Status != StatusBroken || !strings.Contains(r.Detail, "3221225781") {
		t.Fatalf("got %+v", r)
	}
}

// OPENHARNESS_NODE_DIRS replaces every other source.
func TestResolveOverrideReplacesSearch(t *testing.T) {
	nodes := map[string]fakeNode{
		`C:\Program Files\nodejs`: {version: "v24.22.3", arch: WantArch()},
	}
	f, _ := fakeFinder(map[string]string{EnvDirs: `C:\empty`}, []string{`C:\Program Files\nodejs`}, nil, nodes)
	if r := f.Resolve(context.Background()); r.Status != StatusMissing || r.Searched != 1 {
		t.Fatalf("override still searched elsewhere: %+v", r)
	}
	f, _ = fakeFinder(map[string]string{EnvDirs: `C:\empty;C:\Program Files\nodejs`}, nil, nil, nodes)
	if r := f.Resolve(context.Background()); !r.OK() || r.Source != SourceOverride {
		t.Fatalf("got %+v", r)
	}
}

func TestDirsDedupesAcrossSources(t *testing.T) {
	f, _ := fakeFinder(nil, []string{`C:\Program Files\nodejs\`}, []string{`c:\program files\NODEJS`}, nil)
	dirs := f.Dirs()
	if len(dirs) != 1 && os.PathSeparator == '\\' {
		t.Fatalf("dirs = %+v", dirs)
	}
}

func TestParseProbe(t *testing.T) {
	p, err := parseProbe([]byte("(node:1) Warning: something\r\n[\"v24.22.3\",\"x64\",\"C:\\\\Program Files\\\\nodejs\\\\node.exe\"]\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != "v24.22.3" || p.Arch != "x64" || p.ExecPath != `C:\Program Files\nodejs\node.exe` {
		t.Fatalf("got %+v", p)
	}
	if _, err := parseProbe([]byte("garbage")); err == nil {
		t.Fatal("garbage accepted")
	}
}

// ExecProbe against the real node on this machine, when there is one.
func TestExecProbeRealNode(t *testing.T) {
	r := Finder{}.Resolve(context.Background())
	if r.Status == StatusMissing || r.Status == StatusBroken {
		t.Skipf("no working node.exe on this machine: %+v", r)
	}
	if r.Version == "" || r.Arch == "" {
		t.Fatalf("real probe returned %+v", r)
	}
	t.Logf("system node: %+v", r)
}
