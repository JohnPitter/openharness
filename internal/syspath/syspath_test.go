package syspath

import (
	"runtime"
	"testing"
)

func TestExpand(t *testing.T) {
	vars := map[string]string{"ProgramFiles": `C:\Program Files`, "NVM_SYMLINK": `C:\nvm4w\nodejs`}
	lookup := func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
	cases := map[string]string{
		`%ProgramFiles%\nodejs`:        `C:\Program Files\nodejs`,
		`%NVM_SYMLINK%`:                `C:\nvm4w\nodejs`,
		`%UNKNOWN%\bin`:                `%UNKNOWN%\bin`,
		`50% off`:                      `50% off`,
		`C:\plain`:                     `C:\plain`,
		`%ProgramFiles%;%NVM_SYMLINK%`: `C:\Program Files;C:\nvm4w\nodejs`,
	}
	for in, want := range cases {
		if got := Expand(in, lookup); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitAndMerge(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows list separator")
	}
	got := Merge(Split(`C:\a; "C:\b" ;;C:\A\`), []string{`c:\b`, `C:\c`})
	want := []string{`C:\a`, `C:\b`, `C:\c`}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
