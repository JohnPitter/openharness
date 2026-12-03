//go:build !windows

package syspath

func registryVar(string) (string, bool) { return "", false }

func registryPaths() []string { return nil }
