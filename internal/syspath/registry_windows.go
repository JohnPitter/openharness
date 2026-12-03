//go:build windows

package syspath

import "golang.org/x/sys/windows/registry"

const machineEnvKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

func readValue(root registry.Key, path, name string) (string, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil || v == "" {
		return "", false
	}
	return v, true
}

// registryVar lê uma variável sem expandir: usuário primeiro, depois máquina.
func registryVar(name string) (string, bool) {
	if v, ok := readValue(registry.CURRENT_USER, "Environment", name); ok {
		return v, true
	}
	return readValue(registry.LOCAL_MACHINE, machineEnvKey, name)
}

func registryPaths() []string {
	var out []string
	if v, ok := readValue(registry.LOCAL_MACHINE, machineEnvKey, "Path"); ok {
		out = append(out, v)
	}
	if v, ok := readValue(registry.CURRENT_USER, "Environment", "Path"); ok {
		out = append(out, v)
	}
	return out
}
