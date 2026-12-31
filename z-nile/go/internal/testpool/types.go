// Package testpool manages a bounded pool of warm, pre-jailed macOS test worker processes under znlive.
package testpool

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// KindSpec identifies a macOS Seatbelt spec-runner worker pool kind.
	KindSpec = "spec"
	// KindSignal identifies a macOS Seatbelt signal-jail worker pool kind.
	KindSignal = "signal"
	// DefaultMaxPerKey is the default per-PoolKey cap on warm pool workers.
	DefaultMaxPerKey = 4
	// DefaultIdleTimeout is the default idle recycling timeout for warm workers.
	DefaultIdleTimeout = 5 * time.Minute
	// DefaultCPULimit is the default per-request RLIMIT_CPU in seconds.
	DefaultCPULimit = 1200
	// MaxGuardLogBytes caps untrusted browser-guard log reads to 64 KiB.
	MaxGuardLogBytes = 65536
)

var (
	// ErrUnsupportedOS reports that the pre-jailed worker pool is only supported on macOS.
	ErrUnsupportedOS = errors.New("testpool: test worker pool is supported on macOS only")
	// ErrDisallowedCommand reports a non-test command rejected by the pool allowlist.
	ErrDisallowedCommand = errors.New("testpool: general non-test shell commands are not pooled")
	// ErrCheckoutScope reports a checkout root outside the default daemon's repository.
	ErrCheckoutScope = errors.New("testpool: checkout outside daemon repository")
	// ErrBadScratchDir reports an invalid or unsafe ZN_SCRATCH_DIR value.
	ErrBadScratchDir = errors.New("testpool: invalid ZN_SCRATCH_DIR")
	// ErrBadMaxWorkers reports an invalid ZN_POOL_MAX_WORKERS value.
	ErrBadMaxWorkers = errors.New("testpool: invalid ZN_POOL_MAX_WORKERS")
	// ErrSandboxUnavailable reports that sandbox-exec cannot be entered on this host or outer sandbox.
	ErrSandboxUnavailable = errors.New("testpool: sandbox-exec unavailable")
	// ErrPoolClosed reports a request sent to a closed pool.
	ErrPoolClosed = errors.New("testpool: pool is closed")
	// ErrCPULimit reports a request whose CPU-time limit is higher than the daemon's own: the daemon cannot raise a limit
	// it was born with, so the caller runs on its direct path instead (final-review-001 F3).
	ErrCPULimit = errors.New("testpool: the daemon's own CPU-time limit is lower than the request's")
	// ErrSetupFailed reports a failure before the command reached a worker (the scratch root, a template, a clone, a
	// worker whose process cannot be started): nothing ran, so the caller runs on its direct path (final-review-002
	// F2). A worker that starts and then dies is an abnormal exit instead: the run fails with exit 1, the worker is
	// recycled and the next request starts another (final-review-003 F1).
	ErrSetupFailed = errors.New("testpool: the pool could not set up the run")
	// ErrNoSocketRoom reports a spec request whose pooled TMPDIR leaves no room for a daemon's socket where the direct
	// path's would: the caller runs directly (final-review-002 F1).
	ErrNoSocketRoom = errors.New("testpool: the pooled TMPDIR leaves no room for a daemon socket")
)

// StreamFunc receives raw stdout or stderr chunks from a running pooled command.
type StreamFunc func(stream string, data []byte) error

// PoolKey uniquely identifies an isolated worker class; workers are never shared across distinct keys. CacheDir is the
// resolved <cwd>/.cache the worker's jail was built for, so a worker is never reused for a request whose own .cache its
// jail does not open, whatever home label the caller sent (final-review-001 F8).
type PoolKey struct {
	CheckoutRoot string
	Home         string
	Kind         string
	ToolPin      string
	ScratchBase  string
	CacheDir     string
}

// SpawnSpec describes a worker process to be spawned by a Spawner.
type SpawnSpec struct {
	ID          string
	Key         PoolKey
	ScratchRoot string
	Profile     string
	SockPath    string
	WorkerBin   string
	ExecPrefix  []string
}

// WorkerHandle represents a running persistent worker process.
type WorkerHandle interface {
	PID() int
	Stdin() io.WriteCloser
	Stdout() io.ReadCloser
	Wait() error
	Kill() error
}

// Spawner starts one persistent worker process for spec.
type Spawner func(ctx context.Context, spec SpawnSpec) (WorkerHandle, error)

// Config configures a Pool instance.
type Config struct {
	GOOS         string
	MainCheckout string
	StateDir     string
	SockPath     string
	BuildID      string
	WorkerBin    string
	ExecPrefix   []string
	ScratchRoot  string
	MaxWorkers   int
	MaxPerKey    int
	IdleTimeout  time.Duration
	Spawner      Spawner
	CanSandbox   *bool
	Now          func() time.Time
	OnRecycle    func(id, reason string)
	// OwnCPULimit reports the daemon's own soft RLIMIT_CPU in seconds (0 = unlimited); nil reads it with getrlimit.
	OwnCPULimit func() uint64
	// PrivateRootParent is the folder the default scratch root zp-<uid> is made in; empty means
	// DefaultPrivateRootParent(GOOS). A test names a temp folder.
	PrivateRootParent string
	// Log receives the daemon's one line per cause of a failed setup; nil means os.Stderr.
	Log io.Writer
}

// WorkerConfig configures an in-process or standalone test-worker loop.
type WorkerConfig struct {
	Kind        string
	ScratchRoot string
	ParentPID   int
	ExecBin     string
	ExecPrefix  []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Sweep       func(parentPID, selfPID int) (int, error) // nil: no signal is sent and every request reports a sweep error
}

// ExecRequest describes one test execution routed through Pool.Exec.
type ExecRequest struct {
	CheckoutRoot string
	Home         string
	Kind         string
	ToolPin      string
	Cwd          string
	Command      []string
	Env          []string
	Ceilings     []string
	CPULimit     int
	// CallerCPU is the caller's own soft RLIMIT_CPU in seconds, CallerUnlimited when it has none, 0 when it was not sent
	// (an in-process caller, an older client): the child never runs under a higher limit than the caller would have
	// given it on the direct path, and a sent limit higher than the daemon's is refused (final-review-001 F3).
	CallerCPU   int64
	ScratchDir  string
	RealGitDirs []string
}

// ExecResult reports the outcome and telemetry of one Pool.Exec call.
type ExecResult struct {
	ExitCode        int
	WorkerID        string
	WorkerPID       int
	SandboxReused   bool
	ScratchMode     string
	ScratchRemoved  bool
	BrowserViolated bool
	RecycledReason  string
}

// WorkerStatus describes one live worker in Status.
type WorkerStatus struct {
	ID           string  `json:"id"`
	PID          int     `json:"pid"`
	CheckoutRoot string  `json:"checkout_root"`
	Home         string  `json:"home,omitempty"`
	Kind         string  `json:"kind"`
	ToolPin      string  `json:"tool_pin"`
	State        string  `json:"state"`
	Requests     int64   `json:"requests"`
	LastUsedAt   float64 `json:"last_used_at"`
}

// Status reports aggregate pool health, limits, and live workers.
type Status struct {
	GOOS           string           `json:"goos"`
	CanSandbox     bool             `json:"can_sandbox"`
	MaxWorkers     int              `json:"max_workers"`
	MaxPerKey      int              `json:"max_per_key"`
	IdleTimeoutSec float64          `json:"idle_timeout_sec"`
	CPULimit       uint64           `json:"cpu_limit"`
	TotalSpawns    int64            `json:"total_spawns"`
	TotalRequests  int64            `json:"total_requests"`
	TotalReuses    int64            `json:"total_reuses"`
	RecycleReasons map[string]int64 `json:"recycle_reasons"`
	SetupFailed    int64            `json:"setup_failed"`
	NoSocketRoom   int64            `json:"no_socket_room"`
	Workers        []WorkerStatus   `json:"workers"`
}

// SpecEnvOpts supplies per-request sandbox environment parameters for SanitizeSpecEnv.
type SpecEnvOpts struct {
	Here        string
	Ceilings    []string
	RealGitDirs []string
	WorkerID    string
	ReqDir      string
	ScratchBase string
}

// ValidateCommand enforces the strict test-command allowlist for kind, rejecting all general shell commands.
func ValidateCommand(kind string, cmd []string) error {
	if len(cmd) == 0 || cmd[0] == "" {
		return fmt.Errorf("%w: empty command", ErrDisallowedCommand)
	}
	base := filepath.Base(cmd[0])
	switch kind {
	case KindSpec:
		if len(cmd) >= 3 && base == "lune" && cmd[1] == "run" {
			target := strings.TrimSuffix(cmd[2], ".luau")
			if target == "tests/run" || target == "z-nile/tests/run" {
				return nil
			}
		}
		return fmt.Errorf("%w: spec kind allows only lune run tests/run or z-nile/tests/run (got %q)", ErrDisallowedCommand, strings.Join(cmd, " "))
	case KindSignal:
		if len(cmd) >= 2 && base == "go" && (cmd[1] == "test" || cmd[1] == "vet" || cmd[1] == "run") {
			return nil
		}
		if strings.HasSuffix(base, ".test") && len(strings.TrimSuffix(base, ".test")) >= 1 {
			return nil
		}
		return fmt.Errorf("%w: signal kind allows only go test, go vet, go run, or *.test (got %q)", ErrDisallowedCommand, strings.Join(cmd, " "))
	default:
		return fmt.Errorf("%w: unknown pool kind %q", ErrDisallowedCommand, kind)
	}
}

func stripTrailingSlash(p string) string {
	if p == "/" {
		return p
	}
	return strings.TrimRight(p, "/")
}

// ValidateScratchDir validates a raw ZN_SCRATCH_DIR path against protected repository roots and returns its physical path.
func ValidateScratchDir(raw string, roots []string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if !filepath.IsAbs(raw) {
		return "", fmt.Errorf("%w: must be an absolute path (got %q)", ErrBadScratchDir, raw)
	}
	clean := stripTrailingSlash(raw)
	if clean == "" {
		clean = "/"
	}
	st, err := os.Lstat(clean)
	if err != nil {
		return "", fmt.Errorf("%w: directory does not exist (%q): %v", ErrBadScratchDir, raw, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%w: must not be a symlink (got %q)", ErrBadScratchDir, raw)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("%w: must be a directory (got %q)", ErrBadScratchDir, raw)
	}
	phys, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("%w: cannot resolve physical path for %q: %v", ErrBadScratchDir, raw, err)
	}
	phys = stripTrailingSlash(phys)
	if phys == "/" || phys == "" {
		return "", fmt.Errorf("%w: must not resolve to /", ErrBadScratchDir)
	}
	for _, r := range roots {
		if r == "" {
			continue
		}
		pr := stripTrailingSlash(r)
		if resolved, rerr := filepath.EvalSymlinks(pr); rerr == nil {
			pr = stripTrailingSlash(resolved)
		}
		if pr == "" {
			continue
		}
		if phys == pr || strings.HasPrefix(phys, pr+"/") || strings.HasPrefix(pr, phys+"/") {
			return "", fmt.Errorf("%w: %q overlaps protected root %q", ErrBadScratchDir, phys, pr)
		}
	}
	tmpSub := filepath.Join(phys, "tmp")
	if tst, terr := os.Lstat(tmpSub); terr == nil {
		if tst.Mode()&os.ModeSymlink != 0 || !tst.IsDir() {
			return "", fmt.Errorf("%w: %s must be a plain directory", ErrBadScratchDir, tmpSub)
		}
	}
	return phys, nil
}

// ComputeToolPin derives a deterministic SHA-256 hex digest over the worker's kind, build ID, tool version, rokit.toml, and scratch base.
func ComputeToolPin(kind, buildID, toolVersion, rokitTOML, scratchBase string) string {
	h := sha256.New()
	for _, part := range []string{kind, buildID, toolVersion, rokitTOML, scratchBase} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// DefaultMaxWorkers returns the default global cap on warm pool workers derived from runtime.NumCPU() (minimum 1).
func DefaultMaxWorkers() int {
	if n := runtime.NumCPU(); n > 0 {
		return n
	}
	return 1
}

// ResolveMaxWorkers parses an explicit ZN_POOL_MAX_WORKERS value or returns DefaultMaxWorkers() when empty.
func ResolveMaxWorkers(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultMaxWorkers(), nil
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%w: got %q (want positive integer)", ErrBadMaxWorkers, raw)
	}
	return n, nil
}

var strippedSpecVars = map[string]bool{
	// fence.STEP_VARS
	"ZN_DISPATCH":         true,
	"ZN_HEADLESS":         true,
	"ZN_DISPATCH_DIR":     true,
	"ZN_DISPATCH_HOME":    true,
	"ZN_REAL_GIT":         true,
	"ZN_REAL_GH":          true,
	"ZN_PUBLISH_BROKER":   true,
	"ZN_PUBLISH_TOKEN":    true,
	"ZN_DISPATCHER_PID":   true,
	"ZN_DISPATCH_CLI":     true,
	"ZN_CLI":              true,
	"ZN_AGENT_GH_TOKEN":   true,
	"ZN_ACTOR":            true,
	"ZN_VIA":              true,
	"BASH_MAX_TIMEOUT_MS": true,
	"ZN_STAGE_DIR":        true, // f0618: the stage a staged step works in
	"ZN_POOL_MAX_WORKERS": true, // c0816: host pool sizing never leaks into sandboxed specs
	"ZN_STAGE_ROOT":       true, // f0618: the main checkout of that stage
	"ZN_WORK_PROFILE":     true, // c0433: the session's work profile
	// fence.CLI_VARS
	"CLAUDE_CODE_SESSION_ID":      true,
	"KIMI_SESSION_ID":             true,
	"GROK_SESSION_ID":             true,
	"ZN_ACCOUNT":                  true,
	"ANTIGRAVITY_CONVERSATION_ID": true,
	"ANTIGRAVITY_APP_DATA_DIR":    true,
	"ANTIGRAVITY_AGENT":           true,
	// Git repository overrides
	"GIT_DIR":                          true,
	"GIT_WORK_TREE":                    true,
	"GIT_INDEX_FILE":                   true,
	"GIT_COMMON_DIR":                   true,
	"GIT_OBJECT_DIRECTORY":             true,
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_NAMESPACE":                    true,
	"GIT_PREFIX":                       true,
	"GIT_CONFIG_PARAMETERS":            true,
	"GIT_CONFIG_COUNT":                 true,
	// Credentials
	"GH_TOKEN":                true,
	"GITHUB_TOKEN":            true,
	"GH_ENTERPRISE_TOKEN":     true,
	"GITHUB_ENTERPRISE_TOKEN": true,
	"SSH_AUTH_SOCK":           true,
	// Proxies
	"http_proxy":        true,
	"https_proxy":       true,
	"HTTP_PROXY":        true,
	"HTTPS_PROXY":       true,
	"all_proxy":         true,
	"ALL_PROXY":         true,
	"GIT_PROXY_COMMAND": true,
	// Runner internals & scratch
	"PICKMAN_SWEEP_ONLY":        true,
	"ZN_SCRATCH_DIR":            true,
	"PICKMAN_TEST_SCRATCH_BASE": true,
	"PICKMAN_FENCE_HOOKS":       true,
	// Replaced explicitly by SanitizeSpecEnv
	"GIT_CEILING_DIRECTORIES":  true,
	"PICKMAN_FENCE_REAL_GIT":   true,
	"PICKMAN_FENCE_SPECS":      true,
	"PICKMAN_TEST_FENCE":       true,
	"PICKMAN_TEST_JAIL":        true,
	"PICKMAN_TEST_POOL_WORKER": true,
	"ZN_LIVE":                  true,
	"ZN_TEST_POOL":             true,
	"GIT_ALLOW_PROTOCOL":       true,
	"GH_CONFIG_DIR":            true,
	"GIT_TERMINAL_PROMPT":      true,
	"GIT_SSH_COMMAND":          true,
	"TMPDIR":                   true,
	"PICKMAN_OPEN_GUARD":       true,
	"PATH":                     true,
}

func stripZnileBinFromPath(pathVal string) string {
	var kept []string
	for _, entry := range strings.Split(pathVal, ":") {
		if entry == "" {
			continue
		}
		trimmed := strings.TrimRight(entry, "/")
		if strings.HasSuffix(trimmed, "/z-nile/bin") || trimmed == "z-nile/bin" {
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, ":")
}

func appendUniqueColon(existing string, items []string) string {
	seen := map[string]bool{}
	var out []string
	if existing != "" {
		for _, part := range strings.Split(existing, ":") {
			if part != "" && !seen[part] {
				seen[part] = true
				out = append(out, part)
			}
		}
	}
	for _, item := range items {
		if item != "" && !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return strings.Join(out, ":")
}

// SanitizeSpecEnv builds a fresh, sanitized spec-mode environment matching fence.luau and fence.sh.
func SanitizeSpecEnv(callerEnv []string, opts SpecEnvOpts) []string {
	var rawPath, inheritCeiling, inheritRealGit string
	var out []string
	for _, kv := range callerEnv {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			continue
		}
		switch k {
		case "PATH":
			rawPath = v
			continue
		case "GIT_CEILING_DIRECTORIES":
			inheritCeiling = v
			continue
		case "PICKMAN_FENCE_REAL_GIT":
			inheritRealGit = v
			continue
		}
		if strippedSpecVars[k] ||
			strings.HasPrefix(k, "GIT_CONFIG_") ||
			strings.HasPrefix(k, "ZN_LIVE_") ||
			strings.HasPrefix(k, "PICKMAN_REAP_") {
			continue
		}
		out = append(out, kv)
	}

	var ceilingCaches []string
	for _, d := range opts.Ceilings {
		if d != "" {
			ceilingCaches = append(ceilingCaches, stripTrailingSlash(d)+"/.cache")
		}
	}
	if opts.Here != "" {
		ceilingCaches = append(ceilingCaches, stripTrailingSlash(opts.Here)+"/.cache")
	}
	ceilings := appendUniqueColon(inheritCeiling, ceilingCaches)
	realGit := appendUniqueColon(inheritRealGit, opts.RealGitDirs)

	cleanPath := stripZnileBinFromPath(rawPath)
	if cleanPath == "" {
		cleanPath = "/usr/bin:/bin"
	}
	finalPath := cleanPath
	if opts.ReqDir != "" {
		finalPath = filepath.Join(opts.ReqDir, "guard") + ":" + filepath.Join(opts.ReqDir, "bin") + ":" + cleanPath
	}

	here := stripTrailingSlash(opts.Here)
	out = append(out,
		"GIT_CEILING_DIRECTORIES="+ceilings,
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_TEST_FENCE="+here,
		"PICKMAN_TEST_JAIL=sandbox-exec",
		"PICKMAN_TEST_POOL_WORKER="+opts.WorkerID,
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"GIT_ALLOW_PROTOCOL=file",
		"GH_CONFIG_DIR="+filepath.Join(here, ".cache", "gh-none"),
		"GIT_TERMINAL_PROMPT=0",
		`GIT_SSH_COMMAND=echo "fence: a spec tried to use ssh; refused" >&2; exit 1; :`,
		"GIT_CONFIG_COUNT=5",
		"GIT_CONFIG_KEY_0=gc.auto",
		"GIT_CONFIG_VALUE_0=0",
		"GIT_CONFIG_KEY_1=maintenance.auto",
		"GIT_CONFIG_VALUE_1=false",
		"GIT_CONFIG_KEY_2=credential.helper",
		"GIT_CONFIG_VALUE_2=",
		"GIT_CONFIG_KEY_3=protocol.allow",
		"GIT_CONFIG_VALUE_3=never",
		"GIT_CONFIG_KEY_4=protocol.file.allow",
		"GIT_CONFIG_VALUE_4=always",
		"TMPDIR="+opts.ReqDir,
		"PICKMAN_OPEN_GUARD="+filepath.Join(opts.ReqDir, "guard"),
		"PATH="+finalPath,
	)
	if realGit != "" {
		out = append(out, "PICKMAN_FENCE_REAL_GIT="+realGit)
	}
	if opts.ScratchBase != "" {
		out = append(out, "PICKMAN_TEST_SCRATCH_BASE="+opts.ScratchBase)
	}
	return out
}

// sanitizeSignalEnv constructs a fresh per-request environment for KindSignal. It keeps the caller's TMPDIR and GOTMPDIR,
// as the direct signal jail does (it confines signals only): Go's test cache keys a result on the value of every variable
// the test read, so a per-request TMPDIR would make every package that calls t.TempDir() miss the cache (final-review-001
// F4). The request's clone is still made and torn down; the signal kind just does not point TMPDIR at it.
func sanitizeSignalEnv(callerEnv []string, workerID string) []string {
	var out []string
	for _, kv := range callerEnv {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			continue
		}
		switch k {
		case "PICKMAN_SIGNAL_JAIL", "PICKMAN_TEST_POOL_WORKER", "ZN_TEST_POOL", "ZN_LIVE", "ZN_BIND_MEMBERS", "ZN_BIND_EARLY":
			continue
		}
		if strings.HasPrefix(k, "ZN_LIVE_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"PICKMAN_SIGNAL_JAIL=sandbox-pool",
		"PICKMAN_TEST_POOL_WORKER="+workerID,
		"ZN_TEST_POOL=off",
	)
	return out
}

// CallerUnlimited is CallerCPU for a caller with no CPU-time limit.
const CallerUnlimited int64 = -1

// ChildCPULimit is the CPU-time limit in seconds (0 = none) a pooled child runs under: the lowest of the caller's own soft
// limit and the request's --cpu (DefaultCPULimit for the spec kind when unset), the limit zn_lower_cpu gives the child on
// the direct path. Every worker inherits the daemon's own limit (own, 0 = unlimited) and can only lower it, so when the
// caller sent its limit and the child's should be higher than the daemon's, the request is refused with ErrCPULimit
// before any worker is touched, and the caller runs on its direct path (final-review-001 F3). A request that sent none
// (callerCPU 0) keeps the earlier rule: the child gets the lower of the two.
func ChildCPULimit(kind string, cpuLimit int, callerCPU int64, own uint64) (uint64, error) {
	var want uint64
	if cpuLimit > 0 {
		want = uint64(cpuLimit)
	} else if kind == KindSpec {
		want = DefaultCPULimit
	}
	if callerCPU > 0 && (want == 0 || uint64(callerCPU) < want) {
		want = uint64(callerCPU)
	}
	if callerCPU != 0 && own > 0 && (want == 0 || want > own) {
		shown := "unlimited"
		if want > 0 {
			shown = fmt.Sprintf("%d s", want)
		}
		return 0, fmt.Errorf("%w: the daemon runs under %d s, the request asks for %s", ErrCPULimit, own, shown)
	}
	return want, nil
}
