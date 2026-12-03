// Package prereq confere o que precisa estar instalado antes do OpenHarness
// subir o harness. Obrigatório hoje: só o Node.js (o runtime do harness roda
// nele). Opcional: Git (o harness funciona sem ele, mas o resumo de mudanças
// do workspace e plugins vindos de repositório Git ficam indisponíveis). O
// WebView2 é tratado pelo próprio Wails antes de qualquer tela; o shell do
// agente cai no Windows PowerShell do sistema quando não há PowerShell 7; o
// ripgrep e o typescript-language-server vêm dentro do runtime.
package prereq

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"openharness/internal/nodejs"
	"openharness/internal/syspath"
)

// Status de um item; os de Node seguem nodejs.Status*.
const (
	StatusOK      = nodejs.StatusOK
	StatusMissing = nodejs.StatusMissing
)

// Item é uma linha da tela de pré-requisitos.
type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Status   string `json:"status"` // ok | missing | outdated | arch | broken
	Found    string `json:"found,omitempty"`
	Path     string `json:"path,omitempty"`
	Want     string `json:"want,omitempty"`
	Purpose  string `json:"purpose"`
	Detail   string `json:"detail,omitempty"`
	URL      string `json:"url"`
}

// Report é o resultado de uma checagem.
type Report struct {
	OK    bool   `json:"ok"` // todos os obrigatórios ok
	Items []Item `json:"items"`
	// NodePath é o node.exe que o sidecar deve usar quando OK.
	NodePath string `json:"-"`
}

// Checker roda as checagens; campos nil usam o sistema real.
type Checker struct {
	Node nodejs.Finder
	Git  func(ctx context.Context) Item
}

// Check roda todas as checagens.
func (c Checker) Check(ctx context.Context) Report {
	node := c.Node.Resolve(ctx)
	nodeItem := Item{
		ID:       "node",
		Name:     "Node.js",
		Required: true,
		Status:   node.Status,
		Path:     node.Path,
		Want:     nodejs.Requirement + " (" + nodejs.WantArch() + ")",
		Purpose:  "Roda o DeepSeek Harness. O OpenHarness não traz mais um Node próprio.",
		Detail:   node.Detail,
		URL:      nodejs.DownloadURL,
	}
	if node.Version != "" {
		nodeItem.Found = node.Version
		if node.Arch != "" {
			nodeItem.Found += " (" + node.Arch + ")"
		}
	}
	git := c.Git
	if git == nil {
		git = CheckGit
	}
	items := []Item{nodeItem, git(ctx)}
	rep := Report{OK: true, Items: items}
	for _, it := range items {
		if it.Required && it.Status != StatusOK {
			rep.OK = false
		}
	}
	if node.OK() {
		rep.NodePath = node.Path
	}
	return rep
}

// CheckGit procura git.exe no PATH do processo, no PATH do registro e na
// pasta padrão do Git for Windows. Opcional: não bloqueia a abertura.
func CheckGit(ctx context.Context) Item {
	it := Item{
		ID:       "git",
		Name:     "Git",
		Required: false,
		Status:   StatusMissing,
		Purpose:  "Opcional. Sem ele o harness abre, mas o resumo de alterações do workspace e plugins instalados de repositório Git ficam indisponíveis.",
		URL:      "https://git-scm.com/downloads/win",
	}
	exe := findGit()
	if exe == "" {
		it.Detail = "git.exe não encontrado no PATH nem em Program Files\\Git"
		return it
	}
	it.Path = exe
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		it.Status = nodejs.StatusBroken
		it.Detail = "git --version falhou: " + err.Error()
		return it
	}
	it.Status = StatusOK
	it.Found = strings.TrimPrefix(strings.TrimSpace(string(out)), "git version ")
	return it
}

func findGit() string {
	name := "git"
	if runtime.GOOS == "windows" {
		name = "git.exe"
	}
	extra := []string{}
	if pf := syspath.Lookup("ProgramFiles"); pf != "" {
		extra = append(extra, filepath.Join(pf, "Git", "cmd"))
	}
	for _, dir := range syspath.Merge(syspath.ProcessDirs(), syspath.RegistryDirs(), extra) {
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}
