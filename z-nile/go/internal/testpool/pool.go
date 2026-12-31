package testpool

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/fsx"
	"znile/internal/proc"
	"znile/internal/scratch"
	"znile/internal/where"
)

const (
	mktempWrapperScript = "#!/bin/sh\n" +
		"# the run's mktemp: with no template, into the run's own TMPDIR (the jail closes the user temp folder)\n" +
		"f=; p=tmp\n" +
		"while [ $# -gt 0 ]; do case $1 in -t) p=$2; shift 2 ;; -*) f=\"$f $1\"; shift ;; *) exec /usr/bin/mktemp $f \"$@\" ;; esac; done\n" +
		"exec /usr/bin/mktemp $f \"$TMPDIR/$p.XXXXXXXXXX\"\n"
	openStubScript    = "#!/bin/sh\necho \"open $*\" >> \"$PICKMAN_OPEN_GUARD/opened.log\"\n"
	xdgOpenStubScript = "#!/bin/sh\necho \"xdg-open $*\" >> \"$PICKMAN_OPEN_GUARD/opened.log\"\n"
	abnormalExitMsg   = "tests/run: the pool worker exited abnormally: processes the specs left may still run. Stop and report this.\n"
	// workerExitGrace is how long a worker whose stdin closed may take to sweep its sandbox and exit before its group
	// is killed: longer than SweepSandbox's own bound.
	workerExitGrace = 3 * time.Second
)

type poolWorker struct {
	id          string
	key         PoolKey
	scratchRoot string
	handle      WorkerHandle
	pid         int
	state       string // "idle" or "busy"
	draining    bool
	drainReason string
	requests    int64
	lastUsedAt  time.Time

	msgCh        chan workerMessage
	exitedCh     chan struct{}
	stopRead     chan struct{}
	stopReadOnce sync.Once
	wg           sync.WaitGroup
}

func (w *poolWorker) dead() bool {
	select {
	case <-w.exitedCh:
		return true
	default:
		return false
	}
}

func (w *poolWorker) closeAndClean() {
	w.stopReadOnce.Do(func() {
		if w.stopRead != nil {
			close(w.stopRead)
		}
	})
	if w.handle != nil {
		_ = w.handle.Stdin().Close()
		done := make(chan struct{})
		go func() { // owner: closeAndClean; ends when worker exits
			w.wg.Wait()
			close(done)
		}()
		// the worker sweeps its sandbox when its stdin closes (SweepSandbox: at most 50 passes of about 50 ms); a group
		// kill in the middle of that sweep would leave a detached process it had not reached yet (final-review-001 F11a)
		select {
		case <-done:
		case <-time.After(workerExitGrace):
			_ = w.handle.Kill()
			<-done
		}
	}
	if w.scratchRoot != "" {
		_ = removeTreeWritable(w.scratchRoot)
	}
}

type prodWorkerHandle struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *prodWorkerHandle) PID() int              { return h.cmd.Process.Pid }
func (h *prodWorkerHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *prodWorkerHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *prodWorkerHandle) Wait() error           { return h.cmd.Wait() }
func (h *prodWorkerHandle) Kill() error {
	if h.cmd.Process == nil || h.cmd.Process.Pid <= 1 {
		return nil
	}
	return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond)
}

func spawnProductionWorker(_ context.Context, spec SpawnSpec) (WorkerHandle, error) {
	if spec.WorkerBin == "" {
		return nil, errors.New("testpool: empty WorkerBin")
	}
	args := []string{"-p", spec.Profile, spec.WorkerBin}
	args = append(args, spec.ExecPrefix...)
	args = append(args,
		"test-worker",
		"--kind", spec.Key.Kind,
		"--scratch", spec.ScratchRoot,
		"--parent-pid", strconv.Itoa(os.Getpid()),
		"--exec-bin", spec.WorkerBin,
	)
	for _, pfx := range spec.ExecPrefix {
		args = append(args, "--exec-prefix", pfx)
	}
	cmd := exec.Command("/usr/bin/sandbox-exec", args...)
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = in.Close()
		_ = out.Close()
		return nil, err
	}
	return &prodWorkerHandle{cmd: cmd, stdin: in, stdout: out}, nil
}

// Pool manages a bounded set of warm pre-jailed test worker processes keyed by checkout, home, kind, pin, and scratch base.
type Pool struct {
	cfg        Config
	canSandbox bool
	now        func() time.Time

	mu                  sync.Mutex
	closed              bool
	notifyCh            chan struct{}
	workers             map[string]*poolWorker
	spawning            int
	spawningPerKey      map[PoolKey]int
	totalSpawns         int64
	totalRequests       int64
	totalReuses         int64
	recycleReasons      map[string]int64
	createdScratchRoots map[string]bool
	setupFailed         int64
	noSocketRoom        int64
	setupLogged         map[string]bool

	workerSeq atomic.Int64
	reqSeq    atomic.Int64
	stopCh    chan struct{}
	wg        sync.WaitGroup
}

// New constructs a Pool and starts its idle-recycling janitor goroutine without eagerly creating scratch directories.
func New(cfg Config) (*Pool, error) {
	if cfg.GOOS == "" {
		cfg.GOOS = runtime.GOOS
	}
	if cfg.MaxWorkers <= 0 {
		maxW, err := ResolveMaxWorkers(os.Getenv("ZN_POOL_MAX_WORKERS"))
		if err != nil {
			return nil, err
		}
		cfg.MaxWorkers = maxW
	}
	if cfg.MaxPerKey <= 0 {
		cfg.MaxPerKey = DefaultMaxPerKey
	}
	if cfg.MaxPerKey > cfg.MaxWorkers {
		cfg.MaxPerKey = cfg.MaxWorkers
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = DefaultIdleTimeout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.WorkerBin == "" {
		if self, err := os.Executable(); err == nil {
			cfg.WorkerBin = self
		}
	}
	canSB := false
	switch {
	case cfg.CanSandbox != nil:
		canSB = *cfg.CanSandbox
	case cfg.Spawner != nil:
		canSB = cfg.GOOS == "darwin"
	case cfg.GOOS == "darwin":
		canSB = ProbeSandboxExec()
	}

	p := &Pool{
		cfg:                 cfg,
		canSandbox:          canSB,
		now:                 cfg.Now,
		notifyCh:            make(chan struct{}),
		workers:             map[string]*poolWorker{},
		spawningPerKey:      map[PoolKey]int{},
		recycleReasons:      map[string]int64{},
		createdScratchRoots: map[string]bool{},
		stopCh:              make(chan struct{}),
	}
	p.wg.Add(1)
	go p.janitor() // owner: Pool; ends when stopCh is closed in Close
	return p, nil
}

func (p *Pool) broadcastLocked() {
	close(p.notifyCh)
	p.notifyCh = make(chan struct{})
}

func (p *Pool) janitor() {
	defer p.wg.Done()
	step := p.cfg.IdleTimeout / 2
	if step > 5*time.Second {
		step = 5 * time.Second
	}
	if step < 20*time.Millisecond {
		step = 20 * time.Millisecond
	}
	tk := time.NewTicker(step)
	defer tk.Stop()
	for {
		select {
		case <-p.stopCh:
			return
		case <-tk.C:
			p.reapIdle()
		}
	}
}

func (p *Pool) reapIdle() {
	var expired []*poolWorker
	now := p.now()
	p.mu.Lock()
	for id, w := range p.workers {
		if w.state != "idle" {
			continue
		}
		if w.dead() {
			delete(p.workers, id)
			p.recordRecycleLocked(id, "abnormal-exit")
			expired = append(expired, w)
			continue
		}
		if now.Sub(w.lastUsedAt) >= p.cfg.IdleTimeout {
			delete(p.workers, id)
			p.recordRecycleLocked(id, "idle")
			expired = append(expired, w)
		}
	}
	if len(expired) > 0 {
		p.broadcastLocked()
	}
	p.mu.Unlock()
	for _, w := range expired {
		w.closeAndClean()
	}
}

func (p *Pool) recordRecycleLocked(id, reason string) {
	p.recycleReasons[reason]++
	if p.cfg.OnRecycle != nil {
		p.cfg.OnRecycle(id, reason)
	}
}

// BusyCount returns the number of requests currently running in the pool.
func (p *Pool) BusyCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.spawning
	for _, w := range p.workers {
		if w.state == "busy" {
			n++
		}
	}
	return n
}

// Status returns a snapshot of pool health, capabilities, metrics, and live workers.
func (p *Pool) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	reasons := make(map[string]int64, len(p.recycleReasons))
	for k, v := range p.recycleReasons {
		reasons[k] = v
	}
	workers := make([]WorkerStatus, 0, len(p.workers))
	for _, w := range p.workers {
		workers = append(workers, WorkerStatus{
			ID:           w.id,
			PID:          w.pid,
			CheckoutRoot: w.key.CheckoutRoot,
			Home:         w.key.Home,
			Kind:         w.key.Kind,
			ToolPin:      w.key.ToolPin,
			State:        w.state,
			Requests:     w.requests,
			LastUsedAt:   float64(w.lastUsedAt.UnixNano()) / 1e9,
		})
	}
	sort.Slice(workers, func(i, j int) bool { return workers[i].ID < workers[j].ID })
	return Status{
		GOOS:           p.cfg.GOOS,
		CanSandbox:     p.canSandbox,
		MaxWorkers:     p.cfg.MaxWorkers,
		MaxPerKey:      p.cfg.MaxPerKey,
		IdleTimeoutSec: p.cfg.IdleTimeout.Seconds(),
		CPULimit:       p.ownCPU(),
		TotalSpawns:    p.totalSpawns,
		TotalRequests:  p.totalRequests,
		TotalReuses:    p.totalReuses,
		RecycleReasons: reasons,
		SetupFailed:    p.setupFailed,
		NoSocketRoom:   p.noSocketRoom,
		Workers:        workers,
	}
}

// Drain recycles matching idle workers and marks matching busy workers to recycle upon completion.
func (p *Pool) Drain(checkout, kind string) int {
	if checkout != "" {
		if r, err := filepath.EvalSymlinks(checkout); err == nil {
			checkout = stripTrailingSlash(r)
		} else {
			checkout = stripTrailingSlash(checkout)
		}
	}
	var toClose []*poolWorker
	p.mu.Lock()
	for id, w := range p.workers {
		if checkout != "" && w.key.CheckoutRoot != checkout {
			continue
		}
		if kind != "" && w.key.Kind != kind {
			continue
		}
		if w.state == "idle" {
			delete(p.workers, id)
			p.recordRecycleLocked(id, "drain")
			toClose = append(toClose, w)
		} else {
			w.draining = true
			w.drainReason = "drain"
		}
	}
	if len(toClose) > 0 {
		p.broadcastLocked()
	}
	p.mu.Unlock()
	for _, w := range toClose {
		w.closeAndClean()
	}
	return len(toClose)
}

// Close stops the janitor, kills all workers, waits for goroutines, and removes all created scratch roots.
func (p *Pool) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	close(p.stopCh)
	var toClose []*poolWorker
	for id, w := range p.workers {
		delete(p.workers, id)
		toClose = append(toClose, w)
	}
	roots := make([]string, 0, len(p.createdScratchRoots))
	for r := range p.createdScratchRoots {
		roots = append(roots, r)
	}
	if p.cfg.ScratchRoot != "" {
		roots = append(roots, p.cfg.ScratchRoot)
	}
	p.broadcastLocked()
	p.mu.Unlock()

	p.wg.Wait()
	for _, w := range toClose {
		w.closeAndClean()
	}
	seen := map[string]bool{}
	var firstErr error
	for _, r := range roots {
		if r == "" || r == "/" || seen[r] {
			continue
		}
		seen[r] = true
		if err := removeTreeWritable(r); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (p *Pool) stateHash12() string {
	key := p.cfg.StateDir
	if key == "" {
		key = "default"
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])[:12]
}

// resolvePoolScratchBase is the folder a daemon's templates and workers' roots go in. A request's TMPDIR is
// <base>/w-<n>/pickman-run.r<seq>, and a spec that starts a named daemon puts its socket in that TMPDIR, falling back
// to /tmp (which the jail closes) past 100 bytes (where.SocketPathIn). So the default base is a short private folder,
// /private/tmp/zp-<uid>/<stateHash12>, which keeps the pooled TMPDIR well under the direct path's
// <user temp folder>/pickman-run.XXXXXX (final-review-001 F1). Under ZN_SCRATCH_DIR the base is <phys>/tmp/zp-<h>, the
// caller's own folder; --pool-scratch (a named test daemon) is used as it is.
func (p *Pool) resolvePoolScratchBase(kind, cwd, physScratch string) (string, error) {
	h := p.stateHash12()
	if physScratch != "" {
		tmpDir := filepath.Join(physScratch, "tmp")
		if err := os.MkdirAll(tmpDir, 0o700); err != nil {
			return "", err
		}
		if err := scratch.StampNoIndex(tmpDir); err != nil {
			return "", err
		}
		return filepath.Join(tmpDir, "zp-"+h), nil
	}
	if p.cfg.ScratchRoot != "" {
		return stripTrailingSlash(p.cfg.ScratchRoot), nil
	}
	if p.cfg.PrivateRootParent == "" && kind == KindSpec && cwd != "" {
		cacheDir := filepath.Join(cwd, ".cache")
		if info, err := os.Lstat(cacheDir); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return "", fmt.Errorf("testpool: %s is not a plain directory", cacheDir)
			}
		} else if err := os.Mkdir(cacheDir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		tmpDir := filepath.Join(cacheDir, ".tmp")
		if info, err := os.Lstat(tmpDir); err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return "", fmt.Errorf("testpool: %s is not a plain directory", tmpDir)
			}
		} else if err := os.Mkdir(tmpDir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		if err := scratch.StampNoIndex(tmpDir); err != nil {
			return "", err
		}
		base := filepath.Join(tmpDir, "zp-"+h)
		if err := os.MkdirAll(base, 0o700); err != nil {
			return "", err
		}
		start := "?"
		if s, serr := proc.StartID(os.Getpid()); serr == nil && s != "" {
			start = s
		}
		ownerPath := filepath.Join(base, ".pickman-owner")
		_ = fsx.ReplaceFile(ownerPath, []byte(fmt.Sprintf("%d\t%s\n", os.Getpid(), start)), 0o644)
		return base, nil
	}
	parent := p.cfg.PrivateRootParent
	if parent == "" {
		parent = DefaultPrivateRootParent(p.cfg.GOOS)
	}
	root, err := PrivateScratchRoot(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, h), nil
}

// setupFailure records a failure before the command reached a worker: counted in Status.SetupFailed, said once per
// cause on the daemon's log (the caller falls back to its direct path without a word), and returned as ErrSetupFailed.
func (p *Pool) setupFailure(cause string, err error) error {
	p.mu.Lock()
	p.setupFailed++
	p.mu.Unlock()
	p.logOnce(cause+"\x00"+err.Error(), fmt.Sprintf("setup failed (%s), callers run directly until it is fixed: %v", cause, err))
	return fmt.Errorf("%w (%s): %v", ErrSetupFailed, cause, err)
}

// noRoom records a spec request sent to its direct path because its pooled TMPDIR has no room for a daemon socket:
// counted in Status.NoSocketRoom (no failure: it rises with every such request) and said once per scratch folder on
// the daemon's log, with both lengths (final-review-003 F1).
func (p *Pool) noRoom(directTmp string, err error) error {
	p.mu.Lock()
	p.noSocketRoom++
	p.mu.Unlock()
	p.logOnce("socket-room\x00"+directTmp, fmt.Sprintf("spec requests under this scratch folder run directly (socket-room): %v", err))
	return err
}

// logOnce writes line to the daemon's log the first time key is seen (a cause and its error's text).
func (p *Pool) logOnce(key, line string) {
	p.mu.Lock()
	if p.setupLogged == nil {
		p.setupLogged = map[string]bool{}
	}
	first := !p.setupLogged[key]
	p.setupLogged[key] = true
	p.mu.Unlock()
	if !first {
		return
	}
	out := p.cfg.Log
	if out == nil {
		out = os.Stderr
	}
	_, _ = fmt.Fprintf(out, "znlive pool: %s\n", line)
}

// longestReqDir is the longest request folder the pool could give a request now: a worker it has yet to start, and a
// request counter some way past the current one, so a request that waits does not outgrow the check.
func (p *Pool) longestReqDir(base string) string {
	id := p.workerSeq.Load() + int64(p.cfg.MaxWorkers) + 1
	seq := p.reqSeq.Load() + 1000
	return filepath.Join(base, fmt.Sprintf("w-%d", id), fmt.Sprintf("pickman-run.r%d", seq))
}

// socketRoom refuses a pooled TMPDIR that has no room for a daemon socket where the direct path's TMPDIR has; where
// neither has room the pool is no worse than the direct path and runs.
func socketRoom(pooled, direct string) error {
	if where.SocketFitsIn(pooled) || !where.SocketFitsIn(direct) {
		return nil
	}
	return fmt.Errorf("%w: the pooled TMPDIR would be %d bytes (%s), the direct path's %d (%s)", ErrNoSocketRoom, len(pooled), pooled, len(direct), direct)
}

// DefaultPrivateRootParent is the folder the default scratch root is made in: /private/tmp on macOS, /tmp elsewhere.
func DefaultPrivateRootParent(goos string) string {
	if goos == "darwin" {
		return "/private/tmp"
	}
	return "/tmp"
}

// PrivateScratchRoot is <parent>/zp-<uid>: made 0700, and refused when it is not a plain folder of this user's own that
// is closed to others (the same rule as where.StableDir's /tmp folder).
func PrivateScratchRoot(parent string) (string, error) {
	d := filepath.Join(parent, fmt.Sprintf("zp-%d", os.Getuid()))
	if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	st, err := os.Lstat(d)
	if err != nil {
		return "", err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || !ok || int(sys.Uid) != os.Getuid() || st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("testpool: %s is not a private folder of this user (mode %v): remove it", d, st.Mode())
	}
	return d, nil
}

func (p *Pool) ensureTemplateDir(poolScratchBase, kind string) (string, error) {
	if err := os.MkdirAll(poolScratchBase, 0o700); err != nil {
		return "", err
	}
	if err := scratch.StampNoIndex(poolScratchBase); err != nil {
		return "", err
	}
	p.mu.Lock()
	p.createdScratchRoots[poolScratchBase] = true
	p.mu.Unlock()

	name := "template-" + kind
	tmpl := filepath.Join(poolScratchBase, name)
	if kind == KindSpec {
		binDir := filepath.Join(tmpl, "bin")
		guardDir := filepath.Join(tmpl, "guard")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			return "", err
		}
		if err := os.MkdirAll(guardDir, 0o755); err != nil {
			return "", err
		}
		if err := ensureExecutableFile(filepath.Join(binDir, "mktemp"), mktempWrapperScript); err != nil {
			return "", err
		}
		if err := ensureExecutableFile(filepath.Join(guardDir, "open"), openStubScript); err != nil {
			return "", err
		}
		if err := ensureExecutableFile(filepath.Join(guardDir, "xdg-open"), xdgOpenStubScript); err != nil {
			return "", err
		}
	} else {
		if err := os.MkdirAll(tmpl, 0o700); err != nil {
			return "", err
		}
	}
	if err := scratch.StampNoIndex(tmpl); err != nil {
		return "", err
	}
	return tmpl, nil
}

func ensureExecutableFile(path, content string) error {
	if b, err := os.ReadFile(path); err == nil && string(b) == content {
		return os.Chmod(path, 0o755)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}

// Exec validates req, acquires or spawns a pre-jailed warm worker, runs the command in a fresh CoW scratch dir, streams output, and tears down scratch deterministically.
func (p *Pool) Exec(ctx context.Context, req ExecRequest, onStream StreamFunc) (ExecResult, error) {
	if p.cfg.GOOS != "darwin" {
		return ExecResult{}, ErrUnsupportedOS
	}
	if err := ValidateCommand(req.Kind, req.Command); err != nil {
		return ExecResult{}, err
	}
	if req.CheckoutRoot == "" {
		return ExecResult{}, errors.New("testpool: empty CheckoutRoot")
	}
	coRoot, err := filepath.EvalSymlinks(req.CheckoutRoot)
	if err != nil {
		return ExecResult{}, fmt.Errorf("testpool: resolve CheckoutRoot %q: %w", req.CheckoutRoot, err)
	}
	coRoot = stripTrailingSlash(coRoot)
	cwdRaw := req.Cwd
	if cwdRaw == "" {
		cwdRaw = coRoot
	}
	cwd, err := filepath.EvalSymlinks(cwdRaw)
	if err != nil {
		return ExecResult{}, fmt.Errorf("testpool: resolve Cwd %q: %w", cwdRaw, err)
	}
	cwd = stripTrailingSlash(cwd)
	if cwd != coRoot && !strings.HasPrefix(cwd, coRoot+"/") {
		return ExecResult{}, fmt.Errorf("testpool: Cwd %q is outside CheckoutRoot %q", cwd, coRoot)
	}

	var mainOfCheckout string
	if mc, mcErr := where.MainCheckout(coRoot); mcErr == nil {
		if resolved, rerr := filepath.EvalSymlinks(mc); rerr == nil {
			mainOfCheckout = stripTrailingSlash(resolved)
		} else {
			mainOfCheckout = stripTrailingSlash(mc)
		}
	}
	if p.cfg.MainCheckout != "" {
		pMain := stripTrailingSlash(p.cfg.MainCheckout)
		if resolved, rerr := filepath.EvalSymlinks(pMain); rerr == nil {
			pMain = stripTrailingSlash(resolved)
		}
		if mainOfCheckout == "" || mainOfCheckout != pMain {
			return ExecResult{}, fmt.Errorf("%w: %s (daemon main is %s)", ErrCheckoutScope, coRoot, pMain)
		}
	}

	protectedRoots := []string{coRoot, cwd}
	if p.cfg.MainCheckout != "" {
		protectedRoots = append(protectedRoots, p.cfg.MainCheckout)
	}
	if mainOfCheckout != "" {
		protectedRoots = append(protectedRoots, mainOfCheckout, filepath.Join(mainOfCheckout, ".git"))
	}
	protectedRoots = append(protectedRoots, req.RealGitDirs...)
	physScratch, err := ValidateScratchDir(req.ScratchDir, protectedRoots)
	if err != nil {
		return ExecResult{}, err
	}

	if p.cfg.Spawner == nil && !p.canSandbox {
		return ExecResult{}, ErrSandboxUnavailable
	}

	poolScratchBase, err := p.resolvePoolScratchBase(req.Kind, cwd, physScratch)
	if err != nil {
		return ExecResult{}, p.setupFailure("scratch-root", err)
	}
	cacheDir := filepath.Join(cwd, ".cache")
	key := PoolKey{
		CheckoutRoot: coRoot,
		Home:         req.Home,
		Kind:         req.Kind,
		ToolPin:      req.ToolPin,
		ScratchBase:  poolScratchBase,
		CacheDir:     cacheDir,
	}

	cpuLimit, err := ChildCPULimit(req.Kind, req.CPULimit, req.CallerCPU, p.ownCPU())
	if err != nil {
		return ExecResult{}, err
	}

	// A spec that starts a named daemon puts its socket in TMPDIR. When the pooled one has no room for it and the direct
	// path's would, the direct path runs the request (final-review-002 F1): checked first on the longest folder this
	// request could get, before any worker is touched, and again on the real one below.
	directTmp := ""
	if req.Kind == KindSpec {
		if physScratch != "" {
			directTmp = filepath.Join(physScratch, "tmp", "pickman-run.XXXXXX")
		} else if p.cfg.ScratchRoot == "" && p.cfg.PrivateRootParent == "" && cwd != "" {
			directTmp = filepath.Join(cwd, ".cache", ".tmp", "pickman-run.XXXXXX")
		}
		if directTmp != "" {
			if err := socketRoom(p.longestReqDir(poolScratchBase), directTmp); err != nil {
				return ExecResult{}, p.noRoom(directTmp, err)
			}
		}
	}

	w, reused, err := p.acquireWorker(ctx, key, cacheDir)
	if err != nil {
		return ExecResult{}, err
	}

	// Ensure template exists right before cloning (recreate if deleted externally).
	tmplDir, err := p.ensureTemplateDir(poolScratchBase, req.Kind)
	if err != nil {
		p.releaseWorker(w, "setup-failed", true)
		return ExecResult{}, p.setupFailure("template", err)
	}
	seq := p.reqSeq.Add(1)
	reqDir := filepath.Join(w.scratchRoot, fmt.Sprintf("pickman-run.r%d", seq))
	if directTmp != "" {
		// reached only when many requests or new workers pass while this one waits; no test reaches it
		if err := socketRoom(reqDir, directTmp); err != nil {
			p.releaseWorker(w, "", false)
			return ExecResult{}, p.noRoom(directTmp, err)
		}
	}
	scratchMode, err := CloneDir(tmplDir, reqDir)
	if err != nil {
		p.releaseWorker(w, "setup-failed", true)
		return ExecResult{}, p.setupFailure("clone", err)
	}

	realGitDirs := append([]string{}, req.RealGitDirs...)
	if req.Kind == KindSpec && len(realGitDirs) == 0 && mainOfCheckout != "" {
		gitDir := filepath.Join(mainOfCheckout, ".git")
		if st, serr := os.Stat(gitDir); serr == nil && st.IsDir() {
			realGitDirs = append(realGitDirs, gitDir)
		}
	}
	var childEnv []string
	if req.Kind == KindSpec {
		_ = os.MkdirAll(filepath.Join(cacheDir, "gh-none"), 0o755)
		scratchBase := ""
		if physScratch != "" {
			scratchBase = filepath.Join(physScratch, "tmp")
		}
		childEnv = SanitizeSpecEnv(req.Env, SpecEnvOpts{
			Here:        cwd,
			Ceilings:    req.Ceilings,
			RealGitDirs: realGitDirs,
			WorkerID:    w.id,
			ReqDir:      reqDir,
			ScratchBase: scratchBase,
		})
	} else {
		childEnv = sanitizeSignalEnv(req.Env, w.id)
	}

	reqID := fmt.Sprintf("r-%d", seq)
	wReq := workerRequest{
		ReqID:    reqID,
		Cwd:      cwd,
		Command:  req.Command,
		Env:      childEnv,
		CPULimit: int(cpuLimit),
	}

	msg, abnormal, canceled, sendErr := p.dispatchToWorker(ctx, w, wReq, onStream)
	if sendErr != nil {
		abnormal = true
	}

	// Always inspect browser guard BEFORE removing reqDir (for KindSpec on normal completion).
	browserViolated := false
	browserLog := ""
	if req.Kind == KindSpec && !abnormal && !canceled && msg.SweepError == "" {
		violated, logText, _ := ReadGuardLog(reqDir)
		if violated {
			browserViolated = true
			browserLog = logText
		}
	}

	if req.Kind == KindSpec {
		unlinkTopLevelSymlinks(cacheDir)
	}

	// Deterministic scratch teardown before returning reply or releasing worker.
	teardownErr := teardownWorkerScratch(w.scratchRoot, reqDir)

	if abnormal {
		if req.Kind == KindSpec {
			removeSpecCacheStageFiles(cacheDir)
		}
		p.releaseWorker(w, "abnormal-exit", true)
		if onStream != nil {
			_ = onStream("stderr", []byte(abnormalExitMsg))
		}
		return ExecResult{
			ExitCode:       1,
			WorkerID:       w.id,
			WorkerPID:      w.pid,
			SandboxReused:  reused,
			ScratchMode:    scratchMode,
			ScratchRemoved: teardownErr == nil,
			RecycledReason: "abnormal-exit",
		}, nil
	}
	if canceled {
		if req.Kind == KindSpec {
			removeSpecCacheStageFiles(cacheDir)
		}
		p.releaseWorker(w, "canceled", true)
		return ExecResult{
			ExitCode:       137,
			WorkerID:       w.id,
			WorkerPID:      w.pid,
			SandboxReused:  reused,
			ScratchMode:    scratchMode,
			ScratchRemoved: teardownErr == nil,
			RecycledReason: "canceled",
		}, ctx.Err()
	}
	if msg.SweepError != "" {
		if req.Kind == KindSpec {
			removeSpecCacheStageFiles(cacheDir)
		}
		p.releaseWorker(w, "sweep-failed", true)
		return ExecResult{
			ExitCode:       1,
			WorkerID:       w.id,
			WorkerPID:      w.pid,
			SandboxReused:  reused,
			ScratchMode:    scratchMode,
			ScratchRemoved: teardownErr == nil,
			RecycledReason: "sweep-failed",
		}, nil
	}
	if teardownErr != nil {
		p.releaseWorker(w, "teardown-failed", true)
		return ExecResult{
			ExitCode:       1,
			WorkerID:       w.id,
			WorkerPID:      w.pid,
			SandboxReused:  reused,
			ScratchMode:    scratchMode,
			ScratchRemoved: false,
			RecycledReason: "teardown-failed",
		}, teardownErr
	}

	exitCode := msg.ExitCode
	if browserViolated {
		if req.Kind == KindSpec {
			removeSpecCacheStageFiles(cacheDir)
		}
		if onStream != nil {
			_ = onStream("stdout", []byte("FAIL a spec started a browser (tracker.sh board without -O, or an unstubbed opener):\n"+browserLog+"\n"))
		}
		exitCode = 1
	}

	p.releaseWorker(w, "", false)
	return ExecResult{
		ExitCode:        exitCode,
		WorkerID:        w.id,
		WorkerPID:       w.pid,
		SandboxReused:   reused,
		ScratchMode:     scratchMode,
		ScratchRemoved:  true,
		BrowserViolated: browserViolated,
	}, nil
}

func (p *Pool) dispatchToWorker(ctx context.Context, w *poolWorker, req workerRequest, onStream StreamFunc) (msg workerMessage, abnormal bool, canceled bool, sendErr error) {
	line, err := json.Marshal(req)
	if err != nil {
		return workerMessage{}, true, false, err
	}
	if _, err := w.handle.Stdin().Write(append(line, '\n')); err != nil {
		return workerMessage{}, true, false, err
	}
	cancelSent := false
	ctxDone := ctx.Done()
	var cancelDeadline <-chan time.Time
	for {
		select {
		case m, ok := <-w.msgCh:
			if !ok {
				if cancelSent {
					return workerMessage{}, false, true, nil
				}
				return workerMessage{}, true, false, nil
			}
			if m.ReqID != req.ReqID {
				continue
			}
			if m.Done {
				if cancelSent {
					return m, false, true, nil
				}
				return m, false, false, nil
			}
			if m.DataB64 != "" && onStream != nil {
				raw, decErr := base64.StdEncoding.DecodeString(m.DataB64)
				if decErr == nil && len(raw) > 0 {
					if serr := onStream(m.Stream, raw); serr != nil {
						if !cancelSent {
							cancelSent = true
							ctxDone = nil
							cb, _ := json.Marshal(workerRequest{ReqID: req.ReqID, Cancel: true})
							_, _ = w.handle.Stdin().Write(append(cb, '\n'))
							cancelDeadline = time.After(2 * time.Second)
						}
					}
				}
			}
		case <-ctxDone:
			ctxDone = nil
			if !cancelSent {
				cancelSent = true
				cb, _ := json.Marshal(workerRequest{ReqID: req.ReqID, Cancel: true})
				_, _ = w.handle.Stdin().Write(append(cb, '\n'))
				cancelDeadline = time.After(2 * time.Second)
			}
		case <-cancelDeadline:
			return workerMessage{}, false, true, nil
		}
	}
}

func sameKeyBase(a, b PoolKey) bool {
	return a.CheckoutRoot == b.CheckoutRoot && a.Home == b.Home && a.Kind == b.Kind && a.ScratchBase == b.ScratchBase &&
		a.CacheDir == b.CacheDir
}

func (p *Pool) ownCPU() uint64 {
	if p.cfg.OwnCPULimit != nil {
		return p.cfg.OwnCPULimit()
	}
	return ownCPULimit()
}

func (p *Pool) acquireWorker(ctx context.Context, key PoolKey, cacheDir string) (*poolWorker, bool, error) {
	for {
		var toRecycle []*poolWorker
		var evicted *poolWorker
		var waitCh chan struct{}
		canSpawn := false

		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return nil, false, ErrPoolClosed
		}
		// Recycle or mark draining any worker for the same (CheckoutRoot, Home, Kind, ScratchBase) with a stale ToolPin.
		for id, w := range p.workers {
			if sameKeyBase(w.key, key) && w.key.ToolPin != key.ToolPin {
				if w.state == "idle" {
					delete(p.workers, id)
					p.recordRecycleLocked(id, "tool-pin")
					toRecycle = append(toRecycle, w)
				} else {
					w.draining = true
					w.drainReason = "tool-pin"
				}
			}
		}

		// Try to reuse a healthy idle worker matching key.
		var chosen *poolWorker
		for id, w := range p.workers {
			if w.key != key || w.state != "idle" || w.draining {
				continue
			}
			if w.dead() {
				delete(p.workers, id)
				p.recordRecycleLocked(id, "abnormal-exit")
				toRecycle = append(toRecycle, w)
				continue
			}
			chosen = w
			break
		}
		if chosen != nil {
			chosen.state = "busy"
			chosen.requests++
			p.totalReuses++
			p.totalRequests++
			p.mu.Unlock()
			for _, old := range toRecycle {
				old.closeAndClean()
			}
			return chosen, true, nil
		}

		perKeyCount := p.spawningPerKey[key]
		for _, w := range p.workers {
			if w.key == key {
				perKeyCount++
			}
		}
		totalCount := len(p.workers) + p.spawning
		if perKeyCount < p.cfg.MaxPerKey {
			if totalCount < p.cfg.MaxWorkers {
				canSpawn = true
			} else {
				// Evict least-recently-used idle worker across all keys.
				var lru *poolWorker
				for _, w := range p.workers {
					if w.state != "idle" {
						continue
					}
					if lru == nil || w.lastUsedAt.Before(lru.lastUsedAt) {
						lru = w
					}
				}
				if lru != nil {
					delete(p.workers, lru.id)
					p.recordRecycleLocked(lru.id, "evict")
					evicted = lru
					canSpawn = true
				}
			}
		}

		if canSpawn {
			p.spawning++
			p.spawningPerKey[key]++
			if len(toRecycle) > 0 || evicted != nil {
				p.broadcastLocked()
			}
			p.mu.Unlock()
			for _, old := range toRecycle {
				old.closeAndClean()
			}
			if evicted != nil {
				evicted.closeAndClean()
			}
			w, err := p.spawnWorker(ctx, key, cacheDir)
			p.mu.Lock()
			p.spawning--
			p.spawningPerKey[key]--
			if p.spawningPerKey[key] <= 0 {
				delete(p.spawningPerKey, key)
			}
			if err != nil {
				p.broadcastLocked()
				p.mu.Unlock()
				return nil, false, p.setupFailure("worker-start", err)
			}
			if p.closed {
				p.broadcastLocked()
				p.mu.Unlock()
				w.closeAndClean()
				return nil, false, ErrPoolClosed
			}
			w.state = "busy"
			w.requests = 1
			p.workers[w.id] = w
			p.totalSpawns++
			p.totalRequests++
			p.mu.Unlock()
			return w, false, nil
		}

		waitCh = p.notifyCh
		p.mu.Unlock()
		for _, old := range toRecycle {
			old.closeAndClean()
		}
		select {
		case <-waitCh:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-p.stopCh:
			return nil, false, ErrPoolClosed
		}
	}
}

func (p *Pool) spawnWorker(ctx context.Context, key PoolKey, cacheDir string) (*poolWorker, error) {
	if _, err := p.ensureTemplateDir(key.ScratchBase, key.Kind); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("w-%d", p.workerSeq.Add(1))
	workerScratch := filepath.Join(key.ScratchBase, id)
	if err := os.MkdirAll(workerScratch, 0o700); err != nil {
		return nil, err
	}
	if err := scratch.StampNoIndex(workerScratch); err != nil {
		_ = removeTreeWritable(workerScratch)
		return nil, err
	}
	var profile string
	var err error
	if key.Kind == KindSpec {
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			_ = removeTreeWritable(workerScratch)
			return nil, err
		}
		profile, err = BuildSpecProfile(cacheDir, workerScratch, p.cfg.SockPath)
		if err != nil {
			_ = removeTreeWritable(workerScratch)
			return nil, err
		}
	} else {
		profile = BuildSignalProfile()
	}
	spawner := p.cfg.Spawner
	if spawner == nil {
		spawner = spawnProductionWorker
	}
	handle, err := spawner(ctx, SpawnSpec{
		ID:          id,
		Key:         key,
		ScratchRoot: workerScratch,
		Profile:     profile,
		SockPath:    p.cfg.SockPath,
		WorkerBin:   p.cfg.WorkerBin,
		ExecPrefix:  p.cfg.ExecPrefix,
	})
	if err != nil {
		_ = removeTreeWritable(workerScratch)
		return nil, err
	}
	w := &poolWorker{
		id:          id,
		key:         key,
		scratchRoot: workerScratch,
		handle:      handle,
		pid:         handle.PID(),
		state:       "busy",
		lastUsedAt:  p.now(),
		msgCh:       make(chan workerMessage, 64),
		exitedCh:    make(chan struct{}),
		stopRead:    make(chan struct{}),
	}
	w.wg.Add(2)
	go func() { // owner: poolWorker; ends when worker stdout closes or stopRead closes
		defer w.wg.Done()
		defer close(w.msgCh)
		br := bufio.NewReaderSize(handle.Stdout(), 1<<16)
		for {
			line, rerr := br.ReadBytes('\n')
			if len(line) > 0 {
				var m workerMessage
				if json.Unmarshal(line, &m) == nil {
					select {
					case w.msgCh <- m:
					case <-w.stopRead:
						return
					}
				}
			}
			if rerr != nil {
				return
			}
		}
	}()
	go func() { // owner: poolWorker; ends when worker process exits
		defer w.wg.Done()
		defer close(w.exitedCh)
		_ = handle.Wait()
	}()
	return w, nil
}

func (p *Pool) releaseWorker(w *poolWorker, reason string, forceRecycle bool) {
	p.mu.Lock()
	recycle := forceRecycle || p.closed || w.draining || w.dead()
	if recycle {
		r := reason
		if r == "" {
			if w.drainReason != "" {
				r = w.drainReason
			} else if p.closed {
				r = "close"
			} else {
				r = "abnormal-exit"
			}
		}
		if _, present := p.workers[w.id]; present {
			delete(p.workers, w.id)
			p.recordRecycleLocked(w.id, r)
		}
	} else {
		w.state = "idle"
		w.lastUsedAt = p.now()
	}
	p.broadcastLocked()
	p.mu.Unlock()
	if recycle {
		w.closeAndClean()
	}
}

func unlinkTopLevelSymlinks(cacheDir string) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		full := filepath.Join(cacheDir, e.Name())
		if st, err := os.Lstat(full); err == nil && st.Mode()&os.ModeSymlink != 0 {
			_ = os.Remove(full)
		}
	}
}

func removeSpecCacheStageFiles(cacheDir string) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "spec-cache-stage-") && strings.HasSuffix(name, ".json") {
			_ = os.Remove(filepath.Join(cacheDir, name))
		}
	}
}

func teardownWorkerScratch(workerScratch, reqDir string) error {
	st, err := os.Lstat(workerScratch)
	if err != nil {
		return fmt.Errorf("testpool: worker scratch missing %s: %w", workerScratch, err)
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("testpool: worker scratch %s is not a plain directory", workerScratch)
	}
	entries, err := os.ReadDir(workerScratch)
	if err != nil {
		return fmt.Errorf("testpool: read worker scratch %s: %w", workerScratch, err)
	}
	for _, e := range entries {
		if e.Name() == ".metadata_never_index" {
			continue
		}
		full := filepath.Join(workerScratch, e.Name())
		if err := removeTreeWritable(full); err != nil {
			return fmt.Errorf("testpool: remove scratch entry %s: %w", full, err)
		}
	}
	if _, err := os.Lstat(reqDir); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("testpool: request scratch %s still present after teardown (lstat=%v)", reqDir, err)
	}
	return nil
}

func removeTreeWritable(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return os.Remove(path)
	}
	if err := os.RemoveAll(path); err == nil {
		return nil
	}
	// A folder a spec made unwritable (or unreadable) keeps its entries: walk down from the tree's parent through
	// handles (os.Root), so a folder swapped for a symlink that leaves the tree is never followed, and change each
	// folder's mode from its parent's handle before opening it (final-review-001 F11b, final-review-002 F6a,
	// final-review-003 F3a; makeTreeWritable). Files need no mode change: unlinking one needs only its folder's.
	makeTreeWritable(path)
	return os.RemoveAll(path)
}
