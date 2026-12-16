package stateutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/live"
	"znile/internal/where"
	"znile/internal/wire"
)

// LiveUnavailable and LiveTimeout match livecall.luau's exit codes.
const (
	LiveUnavailable = 3
	LiveTimeout     = 75
	liveRetryAfter  = 60 * time.Second
	liveOneShot     = 2 * time.Second
)

// FiledReview describes one review or refutation file staged by a commit.
type FiledReview struct {
	Kind     string
	Unit     string
	Raft     string
	Activity string
	Round    int
}

var (
	liveAllowedFields = map[string]bool{
		"worker":    true,
		"cli":       true,
		"unit":      true,
		"activity":  true,
		"raft":      true,
		"project":   true,
		"tributary": true,
		"risk":      true,
		"round":     true,
		"model":     true,
		"outcome":   true,
		"tokens":    true,
		"seconds":   true,
		"wall":      true,
		"ref":       true,
	}
	stagedReviewPathRe = regexp.MustCompile(`([^/]+)/([A-Za-z0-9-]+)-(\d{3})\.md$`)
	stagedStreamStemRe = regexp.MustCompile(`^(.*)-([fdc]\d{4})$`)
	stagedRaftDirRe    = regexp.MustCompile(`^R\d{4}$`)
	defaultLiveEmitter = NewEmitter()
)

// Emitter sends best-effort live-layer events and pokes with a process-scoped first-failure latch.
type Emitter struct {
	mu      sync.Mutex
	goneAt  time.Time
	hasGone bool
	quietAt time.Time
	hasQ    bool
	now     func() time.Time
}

// NewEmitter returns an Emitter with a fresh first-failure latch.
func NewEmitter() *Emitter {
	return &Emitter{now: time.Now}
}

// DefaultEmitter returns the process-wide Wave C live emitter.
func DefaultEmitter() *Emitter {
	return defaultLiveEmitter
}

// Reset clears the emitter's latched unavailability state (for tests).
func (e *Emitter) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hasGone = false
	e.hasQ = false
	e.now = time.Now
}

func (e *Emitter) nowTime() time.Time {
	if e.now != nil {
		return e.now()
	}
	return time.Now()
}

func (e *Emitter) isGoneLocked(now time.Time) bool {
	if !e.hasGone {
		return false
	}
	if now.Sub(e.goneAt) < liveRetryAfter {
		return true
	}
	e.hasGone = false
	return false
}

func (e *Emitter) isQuietLocked(now time.Time) bool {
	if !e.hasQ {
		return false
	}
	if now.Sub(e.quietAt) < liveRetryAfter {
		return true
	}
	e.hasQ = false
	return false
}

// ClipLiveReason sanitizes control bytes to spaces and clips text to 500 bytes on a valid UTF-8 boundary.
func ClipLiveReason(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c < 0x20 || c == 0x7f {
			b.WriteByte(' ')
		} else {
			b.WriteByte(c)
		}
	}
	clean := b.String()
	if len(clean) <= 500 {
		return clean
	}
	cut := 500
	for step := 0; step < 3 && cut > 0; step++ {
		c := clean[cut]
		if c < 0x80 || c >= 0xc0 {
			break
		}
		cut--
	}
	return clean[:cut]
}

// BuildEmitArgs formats sorted livecall.luau emit CLI flags for kind and fields, returning args and ignored field names.
func BuildEmitArgs(kind string, fields map[string]any) (args []string, ignored []string) {
	args = []string{kind}
	if len(fields) == 0 {
		return args, nil
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		if liveAllowedFields[name] {
			names = append(names, name)
		} else {
			ignored = append(ignored, name)
		}
	}
	sort.Strings(names)
	sort.Strings(ignored)
	for _, name := range names {
		raw := fields[name]
		if raw == nil {
			continue
		}
		var val string
		switch v := raw.(type) {
		case string:
			val = v
		case int:
			val = strconv.Itoa(v)
		case int64:
			val = strconv.FormatInt(v, 10)
		case float64:
			val = strconv.FormatInt(int64(math.Floor(v+0.5)), 10)
		case float32:
			val = strconv.FormatInt(int64(math.Floor(float64(v)+0.5)), 10)
		default:
			val = fmt.Sprint(v)
		}
		if val != "" {
			args = append(args, "--"+name, val)
		}
	}
	return args, ignored
}

// LiveCallBudget is the time one call of the live layer may take: ZN_LIVE_CALL_BUDGET seconds, or the default.
func LiveCallBudget(env []string) time.Duration {
	if v := cli.EnvLookup(env, "ZN_LIVE_CALL_BUDGET"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			return time.Duration(f * float64(time.Second))
		}
	}
	return liveOneShot
}

func isTestBinary(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasSuffix(filepath.Base(filepath.Clean(path)), ".test") {
		return true
	}
	if realPath, err := filepath.EvalSymlinks(path); err == nil {
		if strings.HasSuffix(filepath.Base(filepath.Clean(realPath)), ".test") {
			return true
		}
	}
	return false
}

func checkAutostartExecutable(self string, inTest bool) error {
	if inTest || isTestBinary(self) {
		return fmt.Errorf("refusing live daemon autostart from test binary %q without ZN_LIVE_BIN", self)
	}
	return nil
}

// RunLiveBin runs one op of the live binary bin under the call budget and returns its exit code and its first line of JSON; any failure is
// LiveUnavailable.
func RunLiveBin(ctx context.Context, env guardutil.Env, bin, op string, args []string) (int, live.Reply) {
	if isTestBinary(bin) {
		return LiveUnavailable, nil
	}
	if !guardutil.IsFile(bin) {
		return LiveUnavailable, nil
	}
	budget := LiveCallBudget(env.Environ)
	runCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	childEnv := WithEnvOverride(env.Environ, "ZN_LIVE_CALL_BUDGET", fmt.Sprintf("%g", budget.Seconds()))
	tmpDir := cli.EnvLookup(env.Environ, "TMPDIR")
	if tmpDir == "" {
		tmpDir = os.TempDir()
	}
	outFile, err := os.CreateTemp(tmpDir, "zn-livecall-*")
	if err != nil {
		return LiveUnavailable, nil
	}
	outPath := outFile.Name()
	_ = outFile.Close()
	defer os.Remove(outPath)

	argv := append([]string{op}, args...)
	cmd, err := CommandInEnv(runCtx, env.RepoRoot, childEnv, bin, argv...)
	if err != nil {
		return LiveUnavailable, nil
	}
	f, err := os.OpenFile(outPath, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return LiveUnavailable, nil
	}
	cmd.Stdout = f
	cmd.Stderr = nil
	cmd.Stdin = nil
	runErr := cmd.Run()
	_ = f.Close()

	code := 0
	if runErr != nil {
		if runCtx.Err() != nil {
			return LiveUnavailable, nil
		}
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			return LiveUnavailable, nil
		}
	}
	if code != 0 && code != 1 && code != 2 && code != 3 && code != 75 {
		return LiveUnavailable, nil
	}
	raw, _ := os.ReadFile(outPath)
	var reply live.Reply
	firstLine := string(raw)
	if nl := strings.IndexByte(firstLine, '\n'); nl >= 0 {
		firstLine = firstLine[:nl]
	}
	firstLine = strings.TrimSpace(firstLine)
	if firstLine != "" {
		var decoded map[string]any
		if json.Unmarshal([]byte(firstLine), &decoded) == nil {
			reply = decoded
		}
	}
	if code == 1 && reply == nil {
		return LiveUnavailable, nil
	}
	return code, reply
}

// ResolveInProcessLiveDir resolves the live daemon state directory strictly from env, enforcing check-fence default-dir refusal.
func ResolveInProcessLiveDir(cwd string, env []string) (dir string, named bool, err error) {
	if cwd == "" {
		cwd = "."
	}
	liveDirEnv := cli.EnvLookup(env, "ZN_LIVE_DIR")
	if liveDirEnv != "" && !filepath.IsAbs(liveDirEnv) {
		return "", false, fmt.Errorf("ZN_LIVE_DIR=%q is not absolute", liveDirEnv)
	}
	dir, err = where.StateDir("", liveDirEnv, cwd)
	if err != nil {
		return "", false, err
	}
	isDefault := where.IsDefaultDir(dir, cwd)
	if isDefault && cli.EnvLookup(env, "ZN_LIVE_ALLOW_DEFAULT") != "1" {
		for _, marker := range []string{"PICKMAN_FENCE_SPECS", "PICKMAN_TEST_FENCE", "ZN_BOUNDED_DEADLINE"} {
			if cli.EnvLookup(env, marker) != "" {
				return "", false, fmt.Errorf("refusing default live state directory %s under %s", dir, marker)
			}
		}
	}
	return dir, !isDefault, nil
}

func liveAutostartDaemonEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "PATH", "HOME", "USER", "LOGNAME", "LANG", "TZ":
			out = append(out, kv)
		default:
			if strings.HasPrefix(name, "LC_") {
				out = append(out, kv)
			}
		}
	}
	return out
}

// startLiveDaemon is the daemon autostart runLiveInProcess uses; a test swaps it to count starts without spawning.
var startLiveDaemon = autostartLiveDaemon

func autostartLiveDaemon(realDir string, named bool, env []string, budget time.Duration) (net.Conn, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if err := checkAutostartExecutable(self, testing.Testing()); err != nil {
		return nil, err
	}
	sockDir, err := where.SocketDir(named, cli.EnvLookup(env, "ZN_LIVE_SOCKDIR"))
	if err != nil {
		return nil, err
	}
	args := []string{"live", "serve", "--dir", realDir, "--sock-dir", sockDir}
	if named {
		for _, pair := range [][2]string{
			{"lost-after", cli.EnvLookup(env, "ZN_LIVE_LOST_AFTER")},
			{"idle-exit", cli.EnvLookup(env, "ZN_LIVE_IDLE_EXIT")},
		} {
			if pair[1] != "" {
				args = append(args, "--"+pair[0], pair[1])
			}
		}
	}
	logPath := filepath.Join(realDir, "daemon.log")
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, args...)
	cmd.Env = liveAutostartDaemonEnv(env)
	cmd.Stderr = logf
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = logf.Close()
	if err != nil {
		return nil, err
	}
	go func() { // owner: autostartLiveDaemon; reaps detached serve child and exits when child exits
		_ = cmd.Wait()
	}()
	lock := filepath.Join(realDir, "lock")
	deadline := time.Now().Add(budget)
	for time.Now().Before(deadline) {
		conn, dialErr := wire.Dial(where.ClientSocket(realDir), lock)
		if dialErr == nil {
			return conn, nil
		}
		if errors.Is(dialErr, wire.ErrForeign) {
			return nil, dialErr
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, errors.New("live daemon did not answer in time")
}

func runLiveInProcess(ctx context.Context, env guardutil.Env, req live.Request, mayAutoStart bool) (int, live.Reply) {
	if ctx != nil && ctx.Err() != nil {
		return LiveUnavailable, nil
	}
	dir, named, err := ResolveInProcessLiveDir(env.RepoRoot, env.Environ)
	if err != nil {
		return LiveUnavailable, nil
	}
	canStart := mayAutoStart && cli.EnvLookup(env.Environ, "ZN_LIVE_NO_START") != "1"
	var realDir string
	if canStart {
		realDir, err = where.Prepare(dir)
	} else {
		realDir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return LiveUnavailable, nil
	}
	budget := LiveCallBudget(env.Environ)
	lock := filepath.Join(realDir, "lock")
	conn, err := wire.Dial(where.ClientSocket(realDir), lock)
	if err != nil && canStart && !errors.Is(err, wire.ErrForeign) {
		conn, err = startLiveDaemon(realDir, named, env.Environ, budget)
	}
	if err != nil {
		return LiveUnavailable, nil
	}
	req.Proto = live.Proto
	req.Dir = realDir
	res, err := wire.Call(conn, req, budget, nil)
	if err != nil {
		return LiveUnavailable, nil
	}
	if res.End == "timeout" {
		return LiveTimeout, nil
	}
	if res.Reply != nil && !res.Reply.OK() {
		return 1, res.Reply
	}
	return 0, res.Reply
}

// ask makes one call to the live layer, whatever an earlier one came to; env is normalized.
func ask(ctx context.Context, env guardutil.Env, op string, binArgs []string, req live.Request, mayAutoStart bool) (int, live.Reply) {
	if cli.EnvLookup(env.Environ, "ZN_LIVE") == "off" {
		return LiveUnavailable, nil
	}
	if bin := cli.EnvLookup(env.Environ, "ZN_LIVE_BIN"); bin != "" {
		return RunLiveBin(ctx, env, bin, op, binArgs)
	}
	return runLiveInProcess(ctx, env, req, mayAutoStart)
}

// call is ask with the emitter's memory: after a failed call it does not try again for a while.
func (e *Emitter) call(ctx context.Context, env guardutil.Env, op string, binArgs []string, req live.Request, mayAutoStart bool) (int, live.Reply) {
	norm := env.Normalized()
	if cli.EnvLookup(norm.Environ, "ZN_LIVE") == "off" {
		return LiveUnavailable, nil
	}
	now := e.nowTime()
	e.mu.Lock()
	if e.isGoneLocked(now) {
		e.mu.Unlock()
		return LiveUnavailable, nil
	}
	if op == "poke" && e.isQuietLocked(now) {
		e.mu.Unlock()
		return LiveUnavailable, nil
	}
	e.mu.Unlock()

	started := time.Now()
	code, reply := ask(ctx, norm, op, binArgs, req, mayAutoStart)

	e.mu.Lock()
	defer e.mu.Unlock()
	if code == LiveUnavailable {
		if op == "poke" {
			e.quietAt = e.nowTime()
			e.hasQ = true
			if time.Since(started) > LiveCallBudget(norm.Environ)/2 {
				e.goneAt = e.quietAt
				e.hasGone = true
			}
		} else {
			e.goneAt = e.nowTime()
			e.hasGone = true
		}
	} else if op != "poke" {
		e.hasQ = false
	}
	return code, reply
}

// Emit sends a best-effort live event, returning the livecall exit code without ever failing the caller.
func (e *Emitter) Emit(ctx context.Context, env guardutil.Env, kind string, fields map[string]any) int {
	binArgs, _ := BuildEmitArgs(kind, fields)
	req := live.Request{Op: "emit", Kind: kind}
	strField := func(k string) string {
		if v, ok := fields[k]; ok && v != nil {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	intField := func(k string) int {
		if v, ok := fields[k]; ok && v != nil {
			switch n := v.(type) {
			case int:
				return n
			case int64:
				return int(n)
			case float64:
				return int(math.Floor(n + 0.5))
			}
		}
		return 0
	}
	req.Worker = strField("worker")
	req.CLI = strField("cli")
	req.Unit = strField("unit")
	req.Activity = strField("activity")
	req.Outcome = strField("outcome")
	req.Ref = strField("ref")
	req.Tokens = int64(intField("tokens"))
	req.Seconds = int64(intField("seconds"))
	req.Wall = int64(intField("wall"))
	req.Tags = live.Tags{
		Raft:      strField("raft"),
		Project:   strField("project"),
		Tributary: strField("tributary"),
		Risk:      strField("risk"),
		Round:     intField("round"),
		Model:     strField("model"),
	}
	code, _ := e.call(ctx, env, "emit", binArgs, req, true)
	return code
}

// Poke wakes waiters after a publish without starting a daemon.
func (e *Emitter) Poke(ctx context.Context, env guardutil.Env, reason, ref string) int {
	args := make([]string, 0, 4)
	clipped := ""
	if reason != "" {
		clipped = ClipLiveReason(reason)
		args = append(args, "--reason", clipped)
	}
	if ref != "" {
		args = append(args, "--ref", ref)
	}
	code, _ := e.call(ctx, env, "poke", args, live.Request{
		Op:     "poke",
		Reason: clipped,
		Ref:    ref,
	}, false)
	return code
}

// Spent emits one spent event for a recorded spend row.
func (e *Emitter) Spent(ctx context.Context, env guardutil.Env, unit, activity, model string, tokens int64, seconds, wall float64) {
	fields := map[string]any{
		"unit":     unit,
		"activity": activity,
	}
	if model != "" {
		fields["model"] = model
	}
	if tokens > 0 {
		fields["tokens"] = tokens
	}
	if seconds > 0 {
		fields["seconds"] = seconds
	}
	if wall > 0 {
		fields["wall"] = wall
	}
	e.Emit(ctx, env, "spent", fields)
}

// StagedReviews collects newly added review and refutation files from the git index when the live layer is enabled.
func (e *Emitter) StagedReviews(ctx context.Context, env guardutil.Env) []FiledReview {
	norm := env.Normalized()
	if cli.EnvLookup(norm.Environ, "ZN_LIVE") == "off" {
		return nil
	}
	e.mu.Lock()
	gone := e.isGoneLocked(e.nowTime())
	e.mu.Unlock()
	if gone {
		return nil
	}
	if _, _, code, err := cli.GitRun(ctx, norm.RepoRoot, norm.Environ, "rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil && code == 0 {
		return nil
	}
	out, _, code, err := cli.GitRun(ctx, norm.RepoRoot, norm.Environ,
		"diff", "--cached", "--name-only", "--diff-filter=A", "--",
		"*review-[0-9][0-9][0-9].md",
		"*refute-[0-9][0-9][0-9].md",
		"*review-[fdc][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9].md",
		"*refute-[fdc][0-9][0-9][0-9][0-9]-[0-9][0-9][0-9].md",
	)
	if err != nil || code != 0 {
		return nil
	}
	filed := make([]FiledReview, 0)
	for _, p := range strings.Split(out, "\n") {
		if p == "" {
			continue
		}
		m := stagedReviewPathRe.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		dir, stem, nStr := m[1], m[2], m[3]
		round, _ := strconv.Atoi(nStr)
		activity := stem
		streamOf := ""
		if sm := stagedStreamStemRe.FindStringSubmatch(stem); sm != nil {
			activity = sm[1]
			streamOf = sm[2]
		}
		isRaft := streamOf == "" && stagedRaftDirRe.MatchString(dir)
		kind := "review-filed"
		if strings.Contains(stem, "refute") {
			kind = "answer-filed"
		}
		unit := dir
		if streamOf != "" {
			unit = streamOf
		}
		raft := ""
		if isRaft {
			raft = dir
		}
		filed = append(filed, FiledReview{
			Kind:     kind,
			Unit:     unit,
			Raft:     raft,
			Activity: activity,
			Round:    round,
		})
	}
	return filed
}

// ReviewsFiled emits review-filed and answer-filed events for each review collected by StagedReviews.
func (e *Emitter) ReviewsFiled(ctx context.Context, env guardutil.Env, filed []FiledReview) {
	for _, f := range filed {
		fields := map[string]any{
			"unit":     f.Unit,
			"activity": f.Activity,
			"round":    f.Round,
		}
		if f.Raft != "" {
			fields["raft"] = f.Raft
		}
		e.Emit(ctx, env, f.Kind, fields)
	}
}

// ReleaseUnit queries active live claims and releases any claim on unit with outcome.
func (e *Emitter) ReleaseUnit(ctx context.Context, env guardutil.Env, unit, outcome string) {
	code, reply := e.call(ctx, env, "claims", nil, live.Request{Op: "claims"}, false)
	if code != 0 || reply == nil {
		return
	}
	claimsRaw, ok := reply["claims"].([]any)
	if !ok {
		return
	}
	for _, entry := range claimsRaw {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		u, _ := m["unit"].(string)
		w, _ := m["worker"].(string)
		if u == unit && w != "" {
			args := []string{"--worker", w, "--unit", unit, "--outcome", outcome}
			_, _ = e.call(ctx, env, "release", args, live.Request{
				Op:      "release",
				Worker:  w,
				Unit:    unit,
				Outcome: outcome,
			}, true)
		}
	}
}
