package sidecar

import (
	"fmt"
	"os"
	"path/filepath"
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
