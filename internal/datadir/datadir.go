// Package datadir resolve a pasta de dados do OpenHarness: runtime extraído,
// dsh-home, perfil do WebView2 e cloudflared vivem todos debaixo dela.
package datadir

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	return Default()
}

// Default devolve a pasta padrão, %LOCALAPPDATA%\openharness.
func Default() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "openharness"), nil
}

// LockKey identifica a pasta de dados para a trava de instância única: ""
// para a pasta padrão, inclusive quando OPENHARNESS_DATA_DIR aponta para ela
// com outra grafia (maiúsculas, barra final, nome curto 8.3, link). Duas
// instâncias na mesma pasta precisam da mesma trava: senão a segunda mataria
// o sidecar vivo da primeira ao subir.
func LockKey() string {
	dir := Override()
	if dir == "" {
		return ""
	}
	def, err := Default()
	if err != nil {
		return normalize(dir)
	}
	return lockKey(dir, def)
}

func lockKey(override, def string) string {
	n := normalize(override)
	if n == normalize(def) {
		return ""
	}
	return n
}

// normalize leva um caminho à forma de comparação: limpo, com links e nomes
// curtos resolvidos quando ele existe, sem separador final e, no Windows, em
// minúsculas.
func normalize(p string) string {
	p = filepath.Clean(p)
	if real, ok := finalPath(p); ok {
		p = real
	}
	p = strings.TrimRight(p, `\/`)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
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
