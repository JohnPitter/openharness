//go:build !windows

package prereq

import "os/exec"

func hideWindow(*exec.Cmd) {}
