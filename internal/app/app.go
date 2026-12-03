// Package app é a raiz de composição do shell desktop: sobe o sidecar do
// DeepSeek Harness e expõe a URL ao frontend Wails.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"openharness/internal/harnessproxy"
	"openharness/internal/prereq"
	"openharness/internal/remote"
	"openharness/internal/sidecar"
	"openharness/internal/syspath"
	"openharness/internal/update"
)

type App struct {
	ctx     context.Context
	manager *sidecar.Manager
	remote  remote.Server
	checker prereq.Checker
	// mu guards url/err/manager/frame/missing/checking: the boot goroutine
	// writes them while the frontend polls HarnessState from Wails' binding
	// goroutines.
	mu  sync.Mutex
	url string // dsh web URL with its launch token (Remote proxies it)
	err string
	// frame serves the harness to the shell's iframe: the iframe is another
	// site than the Wails page, so dsh web's SameSite cookie never sticks there.
	frame *harnessproxy.Local
	// missing holds the last prerequisite report while a required item is
	// missing; the sidecar does not start until RecheckPrerequisites passes.
	missing  *prereq.Report
	checking bool
}

// BootStatus é o que a tela de carregamento do shell consulta.
type BootStatus struct {
	URL       string         `json:"url,omitempty"`
	Error     string         `json:"error,omitempty"`
	Phase     string         `json:"phase,omitempty"` // checking | extracting | starting
	ElapsedMs int64          `json:"elapsedMs,omitempty"`
	PhaseMs   int64          `json:"phaseMs,omitempty"`
	LimitMs   int64          `json:"limitMs,omitempty"`
	Slow      bool           `json:"slow,omitempty"`
	Detail    string         `json:"detail,omitempty"`
	Done      int64          `json:"done,omitempty"`
	Total     int64          `json:"total,omitempty"`
	Prereq    *prereq.Report `json:"prereq,omitempty"`
}

// setResult records the outcome of m's boot, unless a restart replaced m.
func (a *App) setResult(m *sidecar.Manager, url string, err error) {
	var frame *harnessproxy.Local
	if err == nil {
		frame, err = harnessproxy.StartLocal(url)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.manager != m {
		frame.Close()
		return
	}
	if err != nil {
		a.err = err.Error()
		return
	}
	a.url = url
	a.frame = frame
}

// closeFrameLocked drops the iframe proxy; the caller holds a.mu.
func (a *App) closeFrameLocked() {
	a.frame.Close()
	a.frame = nil
}

func (a *App) harnessURL() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.url
}

func New() (*App, error) {
	m, err := sidecar.NewManager()
	if err != nil {
		return nil, err
	}
	update.CleanupOld()
	return &App{manager: m}, nil
}

// Startup dispara a checagem de pré-requisitos e a subida do harness em
// background; o frontend consulta HarnessState até receber a URL.
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	a.initNotifications()
	a.mu.Lock()
	a.checking = true
	a.mu.Unlock()
	go a.boot()
}

// boot confere os pré-requisitos e, com todos os obrigatórios presentes, sobe
// o sidecar com o Node achado. Faltando algo, guarda o relatório para a tela
// de pré-requisitos e não sobe nada.
func (a *App) boot() {
	rep := a.checker.Check(a.ctx)
	a.mu.Lock()
	a.checking = false
	if !rep.OK {
		a.missing = &rep
		a.mu.Unlock()
		slog.Warn("pré-requisitos faltando", "items", rep.Items)
		return
	}
	m := a.manager
	m.Node = rep.NodePath
	m.ExtraPath = syspath.RegistryDirs()
	a.mu.Unlock()
	slog.Info("node do sistema", "path", rep.NodePath)
	url, err := m.Start(a.ctx)
	if err != nil {
		slog.Error("sidecar falhou", "err", err)
	} else {
		slog.Info("harness pronto")
	}
	a.setResult(m, url, err)
}

// RecheckPrerequisites refaz a checagem sem reiniciar o app (botão
// "Verificar novamente"); passando, o harness sobe.
func (a *App) RecheckPrerequisites() {
	a.mu.Lock()
	if a.missing == nil || a.checking || a.ctx == nil {
		a.mu.Unlock()
		return
	}
	a.missing = nil
	a.checking = true
	a.mu.Unlock()
	go a.boot()
}

func (a *App) Shutdown(ctx context.Context) {
	a.remote.Stop()
	a.mu.Lock()
	m := a.manager
	a.closeFrameLocked()
	a.mu.Unlock()
	m.Stop()
}

// HarnessState retorna {url} quando o harness está pronto, {error} quando o
// boot falhou, {prereq} quando falta algo obrigatório; enquanto isso, {phase}
// ("checking", "extracting", "starting") com tempo decorrido, limite e, se
// estiver lento, o fim do stderr.
func (a *App) HarnessState() BootStatus {
	a.mu.Lock()
	errMsg, frame, m, missing, checking := a.err, a.frame, a.manager, a.missing, a.checking
	a.mu.Unlock()
	switch {
	case errMsg != "":
		return BootStatus{Error: errMsg}
	case frame != nil:
		return BootStatus{URL: frame.URL}
	case missing != nil:
		return BootStatus{Prereq: missing}
	case checking:
		return BootStatus{Phase: "checking"}
	}
	st := m.Status()
	if st.Phase == "" {
		return BootStatus{}
	}
	return BootStatus{
		Phase:     st.Phase,
		ElapsedMs: st.Elapsed.Milliseconds(),
		PhaseMs:   st.PhaseElapsed.Milliseconds(),
		LimitMs:   st.Limit.Milliseconds(),
		Slow:      st.Slow,
		Detail:    st.Detail,
		Done:      st.Done,
		Total:     st.Total,
	}
}

// RestartHarness reinicia o sidecar (após falha), refazendo a checagem de
// pré-requisitos.
func (a *App) RestartHarness() error {
	if a.ctx == nil {
		return fmt.Errorf("app ainda não iniciado")
	}
	a.remote.Stop()
	m, err := sidecar.NewManager()
	if err != nil {
		return err
	}
	a.mu.Lock()
	old := a.manager
	a.manager = m
	a.err = ""
	a.url = ""
	a.missing = nil
	a.checking = true
	a.closeFrameLocked()
	a.mu.Unlock()
	old.Stop()
	go a.boot()
	return nil
}

// AppVersion is the exe's own semver (no leading v).
func (a *App) AppVersion() string {
	return update.Version
}

// CheckForUpdate asks GitHub Releases whether a newer tag exists.
func (a *App) CheckForUpdate() (update.Info, error) {
	return update.Check()
}

// ApplyUpdate downloads the latest exe, swaps it, and relaunches.
func (a *App) ApplyUpdate() error {
	return update.Apply()
}

// EnableRemote publishes the harness on the public internet behind a random URL and QR.
func (a *App) EnableRemote() (remote.Access, error) {
	url := a.harnessURL()
	if url == "" {
		return remote.Access{}, fmt.Errorf("harness ainda não está pronto")
	}
	return a.remote.Start(url)
}

// DisableRemote closes the public tunnel and the local proxy.
func (a *App) DisableRemote() {
	a.remote.Stop()
}

// WindowIsForeground is true when this process owns the OS foreground window
// (the Wails frame or its WebView2 child). An iframe click still counts —
// the user is in OpenHarness. Another app in front, or a minimized window,
// does not.
func (a *App) WindowIsForeground() bool {
	return windowIsForeground()
}
