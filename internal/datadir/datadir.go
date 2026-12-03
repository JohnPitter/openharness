// Package datadir resolve a pasta de dados do OpenHarness: runtime extraído,
// dsh-home, perfil do WebView2 e cloudflared vivem todos debaixo dela.
package datadir

import (
	"os"
	"path/filepath"
)

// EnvOverride redireciona a base inteira (runtime, dsh-home, webview,
// cloudflared). Serve para testar um exe sem tocar nos dados reais do usuário;
// também separa o lock de instância única, então dá para abrir um exe de teste
// ao lado do OpenHarness de uso diário.
const EnvOverride = "OPENHARNESS_DATA_DIR"

// Base devolve OPENHARNESS_DATA_DIR (absoluto) quando definido, senão
// %LOCALAPPDATA%\openharness (os.UserCacheDir + "openharness").
func Base() (string, error) {
	if dir := Override(); dir != "" {
		return dir, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "openharness"), nil
}

// Override devolve o diretório do override já absoluto, ou "" sem override.
func Override() string {
	dir := os.Getenv(EnvOverride)
	if dir == "" {
		return ""
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return filepath.Clean(dir)
}
