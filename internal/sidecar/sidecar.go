// Package sidecar extrai o runtime embutido do DeepSeek Harness (a árvore
// node_modules buildada) e o executa com o Node.js do sistema como processo
// local (`dsh web`), expondo a URL HTTP local para o shell Wails.
package sidecar

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"openharness/internal/datadir"
	"openharness/internal/syspath"
)

// stampFile marks a complete extraction so a later launch can skip unzip.
// v3: the stamp covers only the runtime zip (node.exe is no longer embedded).
const (
	stampFile    = ".openharness-stamp"
	stampVersion = "v3:"
)

// Limites do boot. O sidecar normalmente anuncia a URL em segundos; numa
// máquina carregada (outro build/teste comendo CPU e disco, Defender varrendo
// os 62 mil arquivos do runtime) já passou de 120 s. Por isso o processo vivo
// não é mais morto em 120 s: depois de DefaultSlowAfter a tela avisa que está
// lento e mostra o fim do stderr; só DefaultBootTimeout (5× o limite antigo)
// encerra, com a causa. Um limite existe para nunca esperar para sempre um
// processo travado.
const (
	DefaultSlowAfter   = 45 * time.Second
	DefaultBootTimeout = 10 * time.Minute
)

// Fases do boot expostas em Status.
const (
	PhaseExtracting = "extracting"
	PhaseStarting   = "starting"
)

// sidecarJob é a cerca de processo do sidecar (job object no Windows, pgid no POSIX).
type sidecarJob interface {
	killAndClose()
}

// Manager gerencia a extração e o processo do harness.
type Manager struct {
	Root string // %LOCALAPPDATA%\openharness ou OPENHARNESS_DATA_DIR
	// Node é o node.exe do sistema que roda o harness (resolvido pelo prereq).
	Node string
	// ExtraPath entra no fim do PATH do sidecar (PATH do registro que o
	// processo, aberto pelo Explorer, pode não ter herdado).
	ExtraPath []string
	// SlowAfter e BootTimeout: zero usa os Default*.
	SlowAfter   time.Duration
	BootTimeout time.Duration

	cmd     *exec.Cmd
	job     sidecarJob
	mu      sync.Mutex
	stopped bool
	URL     string

	st       sync.Mutex // guarda os campos de status abaixo
	phase    string
	since    time.Time // início do Start
	phaseAt  time.Time
	stderr   *tailBuffer
	progress extractProgress
}

type extractProgress struct {
	done, total atomic.Int64
}

// Status é o retrato do boot para a tela de carregamento.
type Status struct {
	Phase        string
	Elapsed      time.Duration // desde o início do Start
	PhaseElapsed time.Duration
	Slow         bool          // passou de SlowAfter na fase starting
	Limit        time.Duration // BootTimeout efetivo
	Done, Total  int64         // arquivos extraídos / total (fase extracting)
	Detail       string        // fim do stderr quando Slow
}

func NewManager() (*Manager, error) {
	base, err := datadir.Base()
	if err != nil {
		return nil, err
	}
	return &Manager{Root: base}, nil
}

func (m *Manager) slowAfter() time.Duration {
	if m.SlowAfter > 0 {
		return m.SlowAfter
	}
	return DefaultSlowAfter
}

func (m *Manager) bootTimeout() time.Duration {
	if m.BootTimeout > 0 {
		return m.BootTimeout
	}
	return DefaultBootTimeout
}

func (m *Manager) setPhase(p string) {
	m.st.Lock()
	defer m.st.Unlock()
	m.phase = p
	m.phaseAt = time.Now()
	if m.since.IsZero() {
		m.since = m.phaseAt
	}
}

// Status lê a fase atual; vazio antes do Start e depois da URL.
func (m *Manager) Status() Status {
	m.st.Lock()
	defer m.st.Unlock()
	s := Status{Phase: m.phase, Limit: m.bootTimeout()}
	if m.phase == "" {
		return s
	}
	now := time.Now()
	s.Elapsed = now.Sub(m.since)
	s.PhaseElapsed = now.Sub(m.phaseAt)
	s.Done, s.Total = m.progress.done.Load(), m.progress.total.Load()
	if m.phase == PhaseStarting && s.PhaseElapsed >= m.slowAfter() {
		s.Slow = true
		if m.stderr != nil {
			s.Detail = stderrDigest(m.stderr.String(), 12, 2000)
		}
	}
	return s
}

// ensureExtracted coloca o zip em Root/runtime, reusando a pasta quando o
// conteúdo embutido (CRC dos arquivos do zip) é o mesmo. Rezipar o runtime
// sem mudar arquivos não força extração de novo; só uma árvore diferente
// substitui o cache.
//
// Substituição nunca começa com RemoveAll da árvore viva: no Windows o
// libvips/sharp fica mapeado pelo node do sidecar anterior e o unlink falha
// com Access is denied. Overlay ignora arquivos cujo CRC já bate; se mesmo
// assim a escrita falhar, extrai para um sibling runtime-<stamp>.
func (m *Manager) ensureExtracted() (string, error) {
	stamp, err := contentStamp(runtimeZip)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(m.Root, "runtime")
	if m.adoptRuntime(dir, stamp) {
		m.pruneStaleRuntimes(dir)
		return dir, nil
	}
	if alt, ok := m.adoptHashedRuntime(stamp); ok {
		m.pruneStaleRuntimes(alt)
		return alt, nil
	}
	killRecordedSidecar(m.Root)
	killSidecarNodes(m.Root)
	if err := m.installRuntime(dir, stamp); err == nil {
		m.pruneStaleRuntimes(dir)
		return dir, nil
	}
	alt := filepath.Join(m.Root, "runtime-"+shortStamp(stamp))
	if err := m.installRuntime(alt, stamp); err != nil {
		return "", err
	}
	m.pruneStaleRuntimes(alt)
	return alt, nil
}

func shortStamp(stamp string) string {
	if len(stamp) > 12 {
		return stamp[:12]
	}
	return stamp
}

func (m *Manager) installRuntime(dir, stamp string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m.setPhase(PhaseExtracting)
	defer m.setPhase(PhaseStarting)
	// Versões até a 0.3.x extraíam o próprio node.exe aqui (~94 MB). O
	// sidecar usa o Node do sistema agora; o legado só ocupa disco.
	_ = os.Remove(filepath.Join(dir, "node.exe"))
	if err := unzipRuntime(runtimeZip, dir, &m.progress); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, stampFile), []byte(stampVersion+stamp+"\n"), 0o644); err != nil {
		return err
	}
	if !runtimeReady(dir, stamp) {
		return fmt.Errorf("runtime incompleto em %s", dir)
	}
	return nil
}

func (m *Manager) adoptRuntime(dir, stamp string) bool {
	_ = flattenNestedRuntime(dir)
	if runtimeReady(dir, stamp) {
		return true
	}
	return m.installRuntime(dir, stamp) == nil
}

func (m *Manager) adoptHashedRuntime(stamp string) (string, bool) {
	entries, err := os.ReadDir(m.Root)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "runtime-") {
			continue
		}
		cand := filepath.Join(m.Root, e.Name())
		_ = flattenNestedRuntime(cand)
		if runtimeReady(cand, stamp) {
			return cand, true
		}
		if err := m.installRuntime(cand, stamp); err == nil {
			return cand, true
		}
	}
	return "", false
}

func runtimeReady(dir, stamp string) bool {
	got, err := os.ReadFile(filepath.Join(dir, stampFile))
	if err != nil {
		return false
	}
	if strings.TrimSpace(string(got)) != stampVersion+stamp {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "dsh-runtime", "lib", "bin.js")); err != nil {
		return false
	}
	return true
}

func fileCRC(path string) (uint32, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return 0, err
	}
	return h.Sum32(), nil
}

// flattenNestedRuntime corrige zip extraído para dest/dsh-runtime quando o
// arquivo já vinha com o prefixo dsh-runtime/ (ficava dsh-runtime/dsh-runtime).
func flattenNestedRuntime(dir string) error {
	good := filepath.Join(dir, "dsh-runtime", "lib", "bin.js")
	if _, err := os.Stat(good); err == nil {
		return nil
	}
	nested := filepath.Join(dir, "dsh-runtime", "dsh-runtime")
	if _, err := os.Stat(filepath.Join(nested, "lib", "bin.js")); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".dsh-runtime-flat")
	_ = os.RemoveAll(tmp)
	if err := os.Rename(nested, tmp); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, "dsh-runtime")); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "dsh-runtime"))
}

func zipHasPrefix(zipBytes []byte, prefix string) bool {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return false
	}
	prefix = strings.ReplaceAll(prefix, "\\", "/")
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	saw := false
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if !strings.HasPrefix(name, prefix) {
			return false
		}
		saw = true
	}
	return saw
}

func unzipRuntime(zipBytes []byte, dir string, prog *extractProgress) error {
	dest := filepath.Join(dir, "dsh-runtime")
	if zipHasPrefix(zipBytes, "dsh-runtime/") {
		dest = dir
	}
	return unzip(zipBytes, dest, prog)
}

// contentStamp is stable across re-zips of the same files: it hashes each zip
// entry's name, CRC-32, and uncompressed size — not the zip bytes.
func contentStamp(zipBytes []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return "", err
	}
	type row struct {
		name string
		crc  uint32
		size uint64
	}
	rows := make([]row, 0, len(r.File))
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rows = append(rows, row{name: f.Name, crc: f.CRC32, size: f.UncompressedSize64})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	h := sha1.New()
	for _, row := range rows {
		fmt.Fprintf(h, "%s %08x %d\n", row.name, row.crc, row.size)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// pruneStaleRuntimes remove pastas runtime-<hash> que não são a árvore ativa.
func (m *Manager) pruneStaleRuntimes(keep string) {
	entries, err := os.ReadDir(m.Root)
	if err != nil {
		return
	}
	keep, _ = filepath.Abs(keep)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "runtime-") {
			continue
		}
		cand := filepath.Join(m.Root, e.Name())
		abs, err := filepath.Abs(cand)
		if err == nil && abs == keep {
			continue
		}
		_ = os.RemoveAll(cand)
	}
}

func unzip(data []byte, dest string, prog *extractProgress) error {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if prog == nil {
		prog = &extractProgress{}
	}
	files := int64(0)
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(filepath.Join(dest, f.Name), 0o755); err != nil {
				return err
			}
			continue
		}
		files++
	}
	prog.done.Store(0)
	prog.total.Store(files)
	// Extração paralela: milhares de arquivos pequenos são gargalo de I/O no
	// Windows (Defender verifica cada arquivo criado).
	tasks := make(chan *zip.File)
	errCh := make(chan error, 1)
	var wg sync.WaitGroup
	for range min(runtime.NumCPU(), 8) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range tasks {
				if err := extractFile(f, dest); err != nil {
					select {
					case errCh <- err:
					default:
					}
				}
				prog.done.Add(1)
			}
		}()
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		select {
		case err := <-errCh:
			close(tasks)
			wg.Wait()
			return err
		case tasks <- f:
		}
	}
	close(tasks)
	wg.Wait()
	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}

func extractFile(f *zip.File, dest string) error {
	p := filepath.Join(dest, f.Name)
	if !strings.HasPrefix(p, filepath.Clean(dest)+string(os.PathSeparator)) {
		return nil // traversal guard
	}
	if zipEntryUnchanged(p, f) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, cpyErr := io.Copy(out, rc)
	if err := out.Close(); err != nil {
		return err
	}
	return cpyErr
}

func zipEntryUnchanged(path string, f *zip.File) bool {
	fi, err := os.Stat(path)
	if err != nil || uint64(fi.Size()) != f.UncompressedSize64 {
		return false
	}
	got, err := fileCRC(path)
	return err == nil && got == f.CRC32
}

// tailBuffer is an io.Writer that keeps only the last max bytes written.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func newTailBuffer(max int) *tailBuffer { return &tailBuffer{max: max} }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

func urlFromLine(line string) (string, bool) {
	i := strings.Index(line, "http://127.0.0.1:")
	if i < 0 {
		return "", false
	}
	rest := strings.TrimSpace(line[i:])
	u, _, _ := strings.Cut(rest, " ")
	return u, strings.HasPrefix(u, "http://127.0.0.1:")
}

// exitCodeText formata o código de saída; no Windows os NTSTATUS (ex.:
// 0xC0000135, DLL ausente) só fazem sentido em hexadecimal.
func exitCodeText(state *os.ProcessState) string {
	if state == nil {
		return "desconhecido"
	}
	code := state.ExitCode()
	if code < 0 {
		return state.String()
	}
	if runtime.GOOS == "windows" && uint32(code) >= 0x80000000 {
		return fmt.Sprintf("%d (0x%08X)", uint32(code), uint32(code))
	}
	return fmt.Sprintf("%d", code)
}

var tokenParam = regexp.MustCompile(`(?i)(token=)[^&\s"']+`)

// stderrDigest devolve as últimas linhas não vazias do stderr (até maxBytes),
// sem tokens de URL.
func stderrDigest(stderr string, lines, maxBytes int) string {
	var keep []string
	for _, l := range strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			keep = append(keep, strings.TrimRight(l, " \t\r"))
		}
	}
	if len(keep) > lines {
		keep = keep[len(keep)-lines:]
	}
	out := tokenParam.ReplaceAllString(strings.Join(keep, "\n"), "${1}…")
	if len(out) > maxBytes {
		out = "…" + out[len(out)-maxBytes:]
	}
	return out
}

func stderrSection(stderr string) string {
	if d := stderrDigest(stderr, 40, 6000); d != "" {
		return "Fim do stderr:\n" + d
	}
	return "O processo não escreveu nada no stderr."
}

// exitWithoutURL explica um sidecar que morreu antes de anunciar a URL.
func exitWithoutURL(state *os.ProcessState, waitErr error, stderr string) string {
	head := "O harness encerrou antes de ficar pronto"
	switch {
	case state != nil:
		head += fmt.Sprintf(" (código de saída %s).", exitCodeText(state))
	case waitErr != nil:
		head += fmt.Sprintf(" (%v).", waitErr)
	default:
		head += "."
	}
	return head + "\n" + stderrSection(stderr)
}

// bootTimeoutReport explica um sidecar vivo que passou do limite sem URL.
func bootTimeoutReport(limit time.Duration, pid int, stderr string) string {
	return fmt.Sprintf("O harness não ficou pronto em %s: o processo node (pid %d) continuava vivo, sem anunciar a URL, e foi encerrado. "+
		"Feche programas pesados (builds, testes) e tente de novo.\n%s", limit.Round(time.Second), pid, stderrSection(stderr))
}

// sidecarEnv rebuilds the process environment for the sidecar's PATH:
// first (the runtime's node_modules/.bin, then the system Node's folder),
// the inherited PATH, then last (registry PATH entries the process lacks).
// Existing PATH/Path entries are dropped (PATHEXT is kept) and replaced with
// one PATH=. lsp-stdio resolveExecutable and the harness's own `node` children
// use that PATH; the Node folder rides along because an app opened from
// Explorer can have a PATH from before Node was installed.
//
// It also sets NoDefaultCurrentDirectoryInExePath=1: the harness runs tools and
// the LSP with cwd = the open workspace, and cmd.exe (the .cmd shims, `cmd /c`)
// would otherwise run a node.exe / node.bat / git.bat sitting at the root of
// that repo before anything on PATH.
func sidecarEnv(environ []string, first, last []string) []string {
	oldPath := ""
	out := make([]string, 0, len(environ)+2)
	for _, kv := range environ {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			out = append(out, kv)
			continue
		}
		if envKeyIs(key, "PATH") {
			if oldPath == "" {
				oldPath = val
			}
			continue
		}
		if envKeyIs(key, EnvNoCwdExePath) {
			continue
		}
		out = append(out, kv)
	}
	dirs := syspath.Merge(first, syspath.Split(oldPath), last)
	return append(out, "PATH="+strings.Join(dirs, string(os.PathListSeparator)), EnvNoCwdExePath+"=1")
}

// EnvNoCwdExePath turns off cmd.exe's current-directory-first executable search.
const EnvNoCwdExePath = "NoDefaultCurrentDirectoryInExePath"

// EnvNode carries the absolute path of the resolved Node to the sidecar's
// children; the typescript-language-server shims run it instead of a bare
// `node` (see scripts/stage-runtime.mjs writeLspShims).
const EnvNode = "OPENHARNESS_NODE"

// setEnv replaces every inherited key (case-insensitive on Windows) with one value.
func setEnv(environ []string, key, val string) []string {
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if k, _, ok := strings.Cut(kv, "="); ok && envKeyIs(k, key) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, key+"="+val)
}

func envKeyIs(key, want string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(key, want)
	}
	return key == want
}

var errStopped = errors.New("harness encerrado")

// Start extrai (se preciso) e sobe `dsh web` com o Node do sistema em porta
// livre, retornando a URL.
func (m *Manager) Start(ctx context.Context) (string, error) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return "", errStopped
	}
	m.mu.Unlock()
	if m.Node == "" {
		return "", fmt.Errorf("Node.js não encontrado: o harness precisa do Node do sistema")
	}
	// A sidecar left by a previous run of this data folder (the single-
	// instance lock is per data folder, so it is not another live app's).
	killRecordedSidecar(m.Root)
	m.setPhase(PhaseStarting)
	dir, err := m.ensureExtracted()
	if err != nil {
		return "", fmt.Errorf("extração do runtime: %w", err)
	}
	if err := sanitizeRuntimeManifest(dir); err != nil {
		return "", err
	}
	runtimeDir := filepath.Join(dir, "dsh-runtime")
	binPath := filepath.Join(runtimeDir, "lib", "bin.js")
	// lsp-stdio resolveExecutable looks up typescript-language-server on PATH
	// at preset mount. A Wails GUI often inherits a PATH without npm globals,
	// so the extracted runtime's node_modules/.bin must come first. Its shim
	// runs OPENHARNESS_NODE (absolute, never looked up in the workspace cwd);
	// the Node folder on PATH covers the harness's own bare `node` children.
	env := sidecarEnv(append(os.Environ(),
		"DSH_HOME="+filepath.Join(m.Root, "dsh-home"),
	), []string{filepath.Join(runtimeDir, "node_modules", ".bin"), filepath.Dir(m.Node)}, m.ExtraPath)
	env = setEnv(env, EnvNode, m.Node)
	argv := []string{m.Node, binPath, "web", "--no-open", "--host", "127.0.0.1", "--port", "0"}
	return m.launch(ctx, argv, runtimeDir, env)
}

// launch sobe o processo e espera a linha da URL. Enquanto o processo vive,
// espera até BootTimeout (Status avisa a partir de SlowAfter); morte antes da
// URL ou o limite viram erro com o código de saída e o fim do stderr.
func (m *Manager) launch(ctx context.Context, argv []string, dir string, env []string) (string, error) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return "", errStopped
	}
	m.cmd = exec.Command(argv[0], argv[1:]...)
	m.cmd.Dir = dir
	m.cmd.Env = env
	prepareSidecarCmd(m.cmd)
	stdout, err := m.cmd.StdoutPipe()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	// stderr keeps only a bounded tail for the error report and the slow-boot
	// detail: the sidecar runs for hours and an unbounded buffer grows forever.
	stderr := newTailBuffer(64 * 1024)
	m.cmd.Stderr = stderr
	m.st.Lock()
	m.stderr = stderr
	m.st.Unlock()
	// The phase clock starts before CreateProcess: an antivirus scan of the
	// node image on a busy machine is part of a slow start, too.
	m.setPhase(PhaseStarting)
	if err := m.cmd.Start(); err != nil {
		m.mu.Unlock()
		return "", fmt.Errorf("falha ao iniciar o harness com %s: %w", argv[0], err)
	}
	m.job = attachSidecarJob(m.cmd.Process)
	resumeSidecar(m.cmd.Process)
	pid := m.cmd.Process.Pid
	recordSidecar(m.Root, pid)
	m.mu.Unlock()

	urlCh := make(chan string, 1)
	errCh := make(chan error, 1)
	cmd := m.cmd
	go func() {
		r := bufio.NewReaderSize(stdout, 64*1024)
		announced := false
		for {
			line, err := r.ReadString('\n')
			if !announced {
				if url, ok := urlFromLine(line); ok {
					announced = true
					urlCh <- url
				}
			}
			if err != nil {
				break
			}
		}
		// Keep draining stdout for the sidecar's whole life (the loop above
		// only ends at EOF). Stopping after the URL line left the pipe
		// unread: once its buffer filled, every console.log in the harness
		// blocked or queued without bound, stalling the UI over time.
		waitErr := cmd.Wait()
		if !announced {
			errCh <- errors.New(exitWithoutURL(cmd.ProcessState, waitErr, stderr.String()))
		}
	}()

	limit := m.bootTimeout()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case url := <-urlCh:
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.stopped {
			m.stopLocked()
			return "", errStopped
		}
		m.URL = url
		m.setPhase("")
		return url, nil
	case err := <-errCh:
		m.Stop()
		return "", err
	case <-timer.C:
		tail := stderr.String()
		m.Stop()
		return "", errors.New(bootTimeoutReport(limit, pid, tail))
	case <-ctx.Done():
		m.Stop()
		return "", ctx.Err()
	}
}

// Stop encerra o sidecar, a árvore de filhos e qualquer processo ainda vivo
// sob o runtime extraído. É idempotente: fechar a janela no meio do boot
// marca stopped para o Start não deixar órfão depois.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopped = true
	m.stopLocked()
}

func (m *Manager) stopLocked() {
	pid := 0
	if m.cmd != nil && m.cmd.Process != nil {
		pid = m.cmd.Process.Pid
	}
	if m.job != nil {
		m.job.killAndClose()
		m.job = nil
	}
	if m.cmd != nil && m.cmd.Process != nil {
		p := m.cmd.Process
		_ = p.Kill()
		done := make(chan struct{})
		go func() {
			_, _ = p.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	if pid > 0 {
		killProcessTree(pid)
		forgetSidecar(m.Root)
	}
	// Helpers extraídos sob Root (ripgrep, conpty) que escaparam da árvore.
	killSidecarNodes(m.Root)
	m.cmd = nil
	m.URL = ""
	m.setPhase("")
}
