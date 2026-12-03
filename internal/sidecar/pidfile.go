package sidecar

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// pidFile registra o sidecar vivo (pid + instante de criação). Com o Node do
// sistema a imagem do sidecar não vive mais sob Root, então killSidecarNodes
// não o acha; o job object mata a árvore quando o exe fecha, e este registro
// cobre o resto (job não atribuído, exe morto antes de fechar o handle): o
// próximo boot encerra o pid só se o instante de criação ainda bater, nunca
// outro processo que herdou o número.
const pidFile = "sidecar.pid"

func recordSidecar(root string, pid int) {
	created, ok := processCreationTime(pid)
	if !ok || root == "" {
		return
	}
	_ = os.MkdirAll(root, 0o755)
	_ = os.WriteFile(filepath.Join(root, pidFile), []byte(fmt.Sprintf("%d %d\n", pid, created)), 0o644)
}

func forgetSidecar(root string) {
	if root != "" {
		_ = os.Remove(filepath.Join(root, pidFile))
	}
}

// underRuntimeDir diz se path é um arquivo dentro de root\runtime\ ou de um
// root\runtime-<stamp>\ (as árvores que o OpenHarness extrai). Arquivos
// soltos em root, ou em qualquer outra pasta sob ele, não contam.
func underRuntimeDir(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	p, r := filepath.Clean(path), filepath.Clean(root)
	if runtime.GOOS == "windows" {
		p, r = strings.ToLower(p), strings.ToLower(r)
	}
	rel, err := filepath.Rel(r, p)
	if err != nil {
		return false
	}
	parts := strings.SplitN(rel, string(filepath.Separator), 2)
	if len(parts) < 2 || parts[1] == "" {
		return false
	}
	return parts[0] == "runtime" || strings.HasPrefix(parts[0], "runtime-")
}

// killRecordedSidecar encerra a árvore do sidecar registrado se ele ainda for
// o mesmo processo (pid e instante de criação batem) e apaga o registro.
func killRecordedSidecar(root string) {
	if root == "" {
		return
	}
	raw, err := os.ReadFile(filepath.Join(root, pidFile))
	if err != nil {
		return
	}
	var pid int
	var created int64
	if _, err := fmt.Sscan(string(raw), &pid, &created); err == nil && pid > 0 {
		if now, ok := processCreationTime(pid); ok && now == created {
			killProcessTree(pid)
		}
	}
	forgetSidecar(root)
}
