// Package nodejs acha o Node.js instalado no sistema e confere se ele roda o
// DeepSeek Harness. O OpenHarness não embute mais o node.exe: o sidecar usa
// o Node do usuário.
package nodejs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"openharness/internal/syspath"
)

// EngineRange é o `engines.node` do harness (deepseek-harness/package.json e
// apps/cli/package.json). O teste do pacote falha se o upstream mudar a faixa
// sem este arquivo acompanhar.
const EngineRange = "^24.22.3 || >=26.13.1"

// Requirement é a faixa em texto para a tela de pré-requisitos.
const Requirement = "24.22.3 ou mais nova da linha 24, ou 26.13.1 ou mais nova"

// DownloadURL é a página oficial de download.
const DownloadURL = "https://nodejs.org/en/download"

// EnvDirs substitui a busca inteira por estas pastas (separadas por ";"):
// nem PATH, nem registro, nem pastas padrão. Serve para apontar um Node fora
// dos lugares conhecidos e para testar a tela de pré-requisitos.
const EnvDirs = "OPENHARNESS_NODE_DIRS"

// Version é major.minor.patch.
type Version struct{ Major, Minor, Patch int }

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Less compara versões.
func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}

// ParseVersion aceita "v24.22.3", "24.22.3" e sufixos "-rc.1"/"+build".
func ParseVersion(s string) (Version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, false
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return Version{}, false
		}
		n[i] = v
	}
	return Version{n[0], n[1], n[2]}, true
}

type span struct {
	min   Version
	below Version // zero = sem teto
}

// spans codifica EngineRange: ^24.22.3 (>=24.22.3 <25) || >=26.13.1.
var spans = []span{
	{min: Version{24, 22, 3}, below: Version{25, 0, 0}},
	{min: Version{26, 13, 1}},
}

// Satisfies diz se v está em EngineRange.
func Satisfies(v Version) bool {
	for _, s := range spans {
		if v.Less(s.min) {
			continue
		}
		if s.below != (Version{}) && !v.Less(s.below) {
			continue
		}
		return true
	}
	return false
}

// WantArch é a arquitetura exigida: o runtime empacotado só traz addons
// nativos win32-x64 (sharp, koffi, node-pty, cursor-sdk).
func WantArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	case "386":
		return "ia32"
	}
	return runtime.GOARCH
}

// Probe é o que um node.exe responde sobre si mesmo.
type Probe struct {
	Version  string
	Arch     string
	ExecPath string
}

// Prober executa um candidato e devolve a resposta.
type Prober func(ctx context.Context, exe string) (Probe, error)

// Status de Result.
const (
	StatusOK       = "ok"
	StatusMissing  = "missing"
	StatusOutdated = "outdated"
	StatusArch     = "arch"
	StatusBroken   = "broken"
)

// Result é o veredito da busca.
type Result struct {
	Status   string
	Path     string // node.exe a usar (execPath real quando OK)
	Version  string // sem "v"
	Arch     string
	Source   string // de onde veio o candidato escolhido/mostrado
	Detail   string // causa quando não OK
	Hint     string // o que fazer, quando há um caminho conhecido (ex.: ARM)
	Searched int    // quantas pastas foram olhadas
}

// ARMHint aparece quando o Node achado é arm64 (Windows ARM). O exe é x64 e
// os addons nativos do runtime são win32-x64: não carregam num Node arm64,
// mas o Node x64 roda no Windows ARM por emulação.
const ARMHint = "Windows ARM: instale o Node.js x64 (no site, Windows Installer x64). Ele roda no ARM por emulação. " +
	"O Node arm64 não serve: os módulos nativos do runtime (sharp, koffi, node-pty) só existem em x64. " +
	"Se o Node x64 e o arm64 ficarem instalados juntos, o OpenHarness escolhe o x64 sozinho."

// OK diz se o Node achado serve.
func (r Result) OK() bool { return r.Status == StatusOK }

// Dir é uma pasta candidata com a origem dela.
type Dir struct{ Path, Source string }

// Finder procura node.exe. Campos nil usam o sistema real.
type Finder struct {
	Getenv       func(string) string
	ProcessDirs  func() []string
	RegistryDirs func() []string
	DefaultDirs  func(getenv func(string) string) []string
	Exists       func(path string) bool
	Probe        Prober
}

const (
	SourceOverride = EnvDirs
	SourceProcess  = "PATH do processo"
	SourceRegistry = "PATH do Windows (registro)"
	SourceDefault  = "pasta padrão de instalação"
)

func (f Finder) fill() Finder {
	if f.Getenv == nil {
		f.Getenv = syspath.Lookup
	}
	if f.ProcessDirs == nil {
		f.ProcessDirs = syspath.ProcessDirs
	}
	if f.RegistryDirs == nil {
		f.RegistryDirs = syspath.RegistryDirs
	}
	if f.DefaultDirs == nil {
		f.DefaultDirs = defaultDirs
	}
	if f.Exists == nil {
		f.Exists = func(p string) bool {
			fi, err := os.Stat(p)
			return err == nil && !fi.IsDir()
		}
	}
	if f.Probe == nil {
		f.Probe = ExecProbe
	}
	return f
}

// Dirs lista as pastas na ordem de busca, sem repetição.
func (f Finder) Dirs() []Dir {
	f = f.fill()
	if override := f.Getenv(EnvDirs); override != "" {
		return tag(syspath.Split(override), SourceOverride)
	}
	var out []Dir
	seen := map[string]bool{}
	for _, group := range []struct {
		dirs   []string
		source string
	}{
		{f.ProcessDirs(), SourceProcess},
		{f.RegistryDirs(), SourceRegistry},
		{f.DefaultDirs(f.Getenv), SourceDefault},
	} {
		for _, d := range group.dirs {
			k := syspath.Key(d)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, Dir{Path: d, Source: group.source})
		}
	}
	return out
}

func tag(dirs []string, source string) []Dir {
	out := make([]Dir, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, Dir{Path: d, Source: source})
	}
	return out
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "node.exe"
	}
	return "node"
}

// Resolve sonda cada node.exe achado, na ordem, e fica com o primeiro que
// atende EngineRange e a arquitetura. Sem nenhum que sirva, descreve o melhor
// encontrado (versão mais alta) para a tela dizer o que trocar.
func (f Finder) Resolve(ctx context.Context) Result {
	f = f.fill()
	dirs := f.Dirs()
	want := WantArch()
	var best *Result
	var bestVer Version
	probed := map[string]bool{}
	for _, d := range dirs {
		exe := filepath.Join(d.Path, exeName())
		if !f.Exists(exe) {
			continue
		}
		p, err := f.Probe(ctx, exe)
		if err != nil {
			if best == nil {
				best = &Result{Status: StatusBroken, Path: exe, Source: d.Source,
					Detail: fmt.Sprintf("%s não respondeu à verificação de versão: %v", exe, err)}
			}
			continue
		}
		real := exe
		if p.ExecPath != "" && f.Exists(p.ExecPath) {
			real = p.ExecPath
		}
		if probed[syspath.Key(real)] {
			continue
		}
		probed[syspath.Key(real)] = true
		v, ok := ParseVersion(p.Version)
		res := Result{Path: real, Version: strings.TrimPrefix(p.Version, "v"), Arch: p.Arch, Source: d.Source}
		switch {
		case !ok:
			res.Status = StatusBroken
			res.Detail = fmt.Sprintf("versão ilegível %q em %s", p.Version, real)
		case !Satisfies(v):
			res.Status = StatusOutdated
			res.Detail = fmt.Sprintf("Node %s em %s está fora da faixa exigida (%s)", v, real, Requirement)
		case p.Arch != want:
			res.Status = StatusArch
			res.Detail = fmt.Sprintf("Node %s em %s é %s; o OpenHarness precisa do Node %s", v, real, p.Arch, want)
			if p.Arch == "arm64" && want == "x64" {
				res.Hint = ARMHint
			}
		default:
			res.Status = StatusOK
			res.Searched = len(dirs)
			return res
		}
		if ok && (best == nil || best.Status == StatusBroken || bestVer.Less(v)) {
			r := res
			best, bestVer = &r, v
		} else if best == nil {
			r := res
			best = &r
		}
	}
	if best == nil {
		where := fmt.Sprintf("em %d pastas (PATH do processo, PATH do Windows e pastas padrão de instalação)", len(dirs))
		if f.Getenv(EnvDirs) != "" {
			where = fmt.Sprintf("nas pastas de %s (%s)", EnvDirs, f.Getenv(EnvDirs))
		}
		return Result{Status: StatusMissing, Searched: len(dirs), Detail: "node.exe não encontrado " + where}
	}
	best.Searched = len(dirs)
	return *best
}

// probeTimeout cobre uma máquina carregada: o node responde em ~100 ms normalmente.
const probeTimeout = 20 * time.Second

// PipeGrace limita quanto Output espera pelo stdout depois que o processo
// sai (ou o timeout vence). Um shim (Volta, git do Scoop) cujo filho herdou o
// stdout e continua vivo seguraria o pipe aberto e travaria "Verificando…"
// além de qualquer timeout.
const PipeGrace = 2 * time.Second

// ExecProbe roda `node -p` uma vez para ler versão, arquitetura e execPath
// (o execPath resolve shims como o do Volta para o node.exe real).
func ExecProbe(ctx context.Context, exe string) (Probe, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-p", "JSON.stringify([process.version,process.arch,process.execPath])")
	hideWindow(cmd)
	cmd.Env = append(os.Environ(), "NODE_OPTIONS=")
	cmd.WaitDelay = PipeGrace
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return Probe{}, fmt.Errorf("sem resposta em %s", probeTimeout)
	}
	// The process exited 0 and only a leftover child kept the pipe open:
	// what it printed is still the answer.
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			msg := strings.TrimSpace(string(ee.Stderr))
			if len(msg) > 300 {
				msg = msg[:300]
			}
			return Probe{}, fmt.Errorf("%v: %s", err, msg)
		}
		return Probe{}, err
	}
	return parseProbe(out)
}

func parseProbe(out []byte) (Probe, error) {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	var fields []string
	if err := json.Unmarshal([]byte(last), &fields); err != nil || len(fields) != 3 {
		return Probe{}, fmt.Errorf("resposta inesperada: %q", last)
	}
	return Probe{Version: fields[0], Arch: fields[1], ExecPath: fields[2]}, nil
}
