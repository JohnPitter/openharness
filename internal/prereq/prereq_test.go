package prereq

import (
	"context"
	"path/filepath"
	"testing"

	"openharness/internal/nodejs"
)

func finderWith(version string) nodejs.Finder {
	return nodejs.Finder{
		Getenv:       func(string) string { return "" },
		ProcessDirs:  func() []string { return []string{`C:\n`} },
		RegistryDirs: func() []string { return nil },
		DefaultDirs:  func(func(string) string) []string { return nil },
		Exists:       func(p string) bool { return version != "" && filepath.Dir(p) == `C:\n` },
		Probe: func(_ context.Context, exe string) (nodejs.Probe, error) {
			return nodejs.Probe{Version: version, Arch: nodejs.WantArch(), ExecPath: exe}, nil
		},
	}
}

func noGit(context.Context) Item {
	return Item{ID: "git", Required: false, Status: StatusMissing}
}

func TestCheckBlocksWithoutNode(t *testing.T) {
	rep := Checker{Node: finderWith(""), Git: noGit}.Check(context.Background())
	if rep.OK || rep.NodePath != "" {
		t.Fatalf("got %+v", rep)
	}
	if rep.Items[0].ID != "node" || rep.Items[0].Status != nodejs.StatusMissing || rep.Items[0].URL != nodejs.DownloadURL {
		t.Fatalf("node item %+v", rep.Items[0])
	}
}

func TestCheckOutdatedNodeShowsFoundAndWanted(t *testing.T) {
	rep := Checker{Node: finderWith("v22.12.0"), Git: noGit}.Check(context.Background())
	it := rep.Items[0]
	if rep.OK || it.Status != nodejs.StatusOutdated || it.Found != "22.12.0 ("+nodejs.WantArch()+")" || it.Want == "" {
		t.Fatalf("got %+v", it)
	}
}

// Windows ARM with an arm64 Node: the item blocks and carries the x64 hint.
func TestCheckArm64NodeCarriesHint(t *testing.T) {
	if nodejs.WantArch() != "x64" {
		t.Skip("the hint is for the x64 exe")
	}
	f := finderWith("v24.22.3")
	f.Probe = func(_ context.Context, exe string) (nodejs.Probe, error) {
		return nodejs.Probe{Version: "v24.22.3", Arch: "arm64", ExecPath: exe}, nil
	}
	rep := Checker{Node: f, Git: noGit}.Check(context.Background())
	it := rep.Items[0]
	if rep.OK || it.Status != nodejs.StatusArch || it.Hint != nodejs.ARMHint || it.Found != "24.22.3 (arm64)" {
		t.Fatalf("got %+v", it)
	}
}

// Git is optional: missing Git never blocks the harness.
func TestCheckOptionalGitDoesNotBlock(t *testing.T) {
	rep := Checker{Node: finderWith("v24.22.3"), Git: noGit}.Check(context.Background())
	if !rep.OK || rep.NodePath != filepath.Join(`C:\n`, "node.exe") && rep.NodePath != filepath.Join(`C:\n`, "node") {
		t.Fatalf("got %+v", rep)
	}
	if rep.Items[1].Required {
		t.Fatal("git must be optional")
	}
}
