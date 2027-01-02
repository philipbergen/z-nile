package livecmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"znile/internal/live"
	"znile/internal/scratch"
	"znile/internal/testpool"
	"znile/internal/where"
	"znile/internal/wire"
)

type repeatableStrings []string

// String formats repeatableStrings as a comma-separated list for flag.Value.
func (r *repeatableStrings) String() string { return strings.Join(*r, ",") }

// Set appends one value to repeatableStrings for flag.Value.
func (r *repeatableStrings) Set(v string) error {
	*r = append(*r, v)
	return nil
}

// WirePoolExec adapts testpool.Pool.Exec to wire.Server.PoolExec.
func WirePoolExec(p *testpool.Pool) func(context.Context, live.PoolRequest, func(string, []byte) error) (live.Reply, error) {
	return func(ctx context.Context, req live.PoolRequest, onStream func(string, []byte) error) (live.Reply, error) {
		res, err := p.Exec(ctx, testpool.ExecRequest{
			CheckoutRoot: req.CheckoutRoot,
			Home:         req.Home,
			Kind:         req.Kind,
			ToolPin:      req.ToolPin,
			Cwd:          req.Cwd,
			Command:      req.Command,
			Env:          req.Env,
			Ceilings:     req.Ceilings,
			CPULimit:     req.CPULimit,
			CallerCPU:    req.CallerCPU,
			ScratchDir:   req.ScratchDir,
			RealGitDirs:  req.RealGitDirs,
		}, onStream)
		if err != nil && errors.Is(err, context.DeadlineExceeded) && res.WorkerID != "" {
			// the request's own limit stopped a run that had started: it ran, and the client says so in words
			return live.Reply{
				"ok":              true,
				"exit_code":       ExitTimedOut,
				"timed_out":       true,
				"worker_id":       res.WorkerID,
				"worker_pid":      res.WorkerPID,
				"sandbox_reused":  res.SandboxReused,
				"scratch_mode":    res.ScratchMode,
				"scratch_removed": res.ScratchRemoved,
				"recycled_reason": res.RecycledReason,
			}, nil
		}
		if err != nil {
			switch {
			case errors.Is(err, testpool.ErrDisallowedCommand):
				return live.Reply{"ok": false, "refused": "disallowed", "why": err.Error()}, nil
			case errors.Is(err, testpool.ErrBadScratchDir):
				return live.Reply{"ok": false, "refused": "usage", "why": err.Error()}, nil
			case errors.Is(err, testpool.ErrCheckoutScope):
				return live.Reply{"ok": false, "refused": "scope", "why": err.Error()}, nil
			case errors.Is(err, testpool.ErrUnsupportedOS),
				errors.Is(err, testpool.ErrSandboxUnavailable),
				errors.Is(err, testpool.ErrCPULimit),
				errors.Is(err, testpool.ErrSetupFailed),
				errors.Is(err, testpool.ErrNoSocketRoom),
				errors.Is(err, testpool.ErrPoolClosed):
				return live.Reply{"ok": false, "refused": "unavailable", "why": err.Error()}, nil
			default:
				return live.Reply{"ok": false, "refused": "error", "why": err.Error()}, nil
			}
		}
		return live.Reply{
			"ok":               true,
			"exit_code":        res.ExitCode,
			"worker_id":        res.WorkerID,
			"worker_pid":       res.WorkerPID,
			"sandbox_reused":   res.SandboxReused,
			"scratch_mode":     res.ScratchMode,
			"scratch_removed":  res.ScratchRemoved,
			"browser_violated": res.BrowserViolated,
			"recycled_reason":  res.RecycledReason,
		}, nil
	}
}

// WirePoolStatus adapts testpool.Pool.Status to wire.Server.PoolStatus.
func WirePoolStatus(p *testpool.Pool) func() live.Reply {
	return func() live.Reply {
		st := p.Status()
		return live.Reply{
			"ok":               true,
			"goos":             st.GOOS,
			"can_sandbox":      st.CanSandbox,
			"max_workers":      st.MaxWorkers,
			"max_per_key":      st.MaxPerKey,
			"idle_timeout_sec": st.IdleTimeoutSec,
			"cpu_limit":        st.CPULimit,
			"total_spawns":     st.TotalSpawns,
			"total_requests":   st.TotalRequests,
			"total_reuses":     st.TotalReuses,
			"recycle_reasons":  st.RecycleReasons,
			"setup_failed":     st.SetupFailed,
			"no_socket_room":   st.NoSocketRoom,
			"workers":          st.Workers,
		}
	}
}

// WirePoolDrain adapts testpool.Pool.Drain to wire.Server.PoolDrain.
func WirePoolDrain(p *testpool.Pool) func(checkout, kind string) live.Reply {
	return func(checkout, kind string) live.Reply {
		n := p.Drain(checkout, kind)
		return live.Reply{"ok": true, "drained": n}
	}
}

func bindPoolCommonFlags(fs *flag.FlagSet, o *optsState) {
	fs.StringVar(&o.dir, "dir", "", "state directory")
	fs.StringVar(&o.lostAfter, "lost-after", "", "lost-after")
	fs.StringVar(&o.idleExit, "idle-exit", "", "idle-exit")
	fs.StringVar(&o.tickEvery, "tick-every", "", "tick-every")
	fs.StringVar(&o.checkEvery, "check-every", "", "check-every")
	fs.StringVar(&o.sockDir, "sock-dir", "", "sock-dir")
	fs.IntVar(&o.poolMax, "pool-max", 0, "max warm pool workers (named --dir only)")
	fs.IntVar(&o.poolPerKey, "pool-per-key", 0, "max warm pool workers per key (named --dir only)")
	fs.StringVar(&o.poolIdle, "pool-idle", "", "idle timeout for pool workers (named --dir only)")
	fs.StringVar(&o.poolScratch, "pool-scratch", "", "scratch root for pool workers (named --dir only)")
}

func dialPool(op string, o *optsState, opts Options, allowStart bool) (conn net.Conn, real string, named bool, code int, err error) {
	env := opts.envList()
	if flagged := timingFlags(o); len(flagged) > 0 && o.dir == "" && envLookup(env, "ZN_LIVE_DIR") == "" {
		return nil, "", false, ExitUsage, fmt.Errorf("%s configure the shared daemon and are for tests: use them only with --dir or ZN_LIVE_DIR naming a throwaway state directory", strings.Join(flagged, ", "))
	}
	dir, named, err := resolveDirForOp(o, op, env)
	if err != nil {
		return nil, "", false, ExitUnavailable, fmt.Errorf("cannot find the state directory (%v). Run it inside the repository, or pass --dir", err)
	}
	if flagged := timingFlags(o); len(flagged) > 0 && !named {
		return nil, "", false, ExitUsage, fmt.Errorf("%s configure the shared daemon and are for tests: use them only with --dir or ZN_LIVE_DIR naming a throwaway state directory", strings.Join(flagged, ", "))
	}

	// Warm read-only dial first: zero filesystem writes and zero sandbox-exec probes on warm calls.
	if r, rerr := filepath.EvalSymlinks(dir); rerr == nil {
		c, cerr := wire.Dial(where.ClientSocket(r), filepath.Join(r, "lock"))
		if cerr == nil {
			return c, r, named, ExitOK, nil
		}
		if errors.Is(cerr, wire.ErrForeign) {
			return nil, r, named, ExitUnavailable, cerr
		}
	}

	mayStart := allowStart && envLookup(env, "ZN_LIVE_NO_START") != "1"
	if !mayStart {
		return nil, dir, named, ExitUnavailable, fmt.Errorf("live daemon not running for %s", dir)
	}

	// Cold default-dir autostart guard: refuse before creating <main>/.cache/live if inside an outer sandbox.
	if !named {
		if err := defaultAutostartRefusal(testpool.ClientOuterConfined, testpool.ProbeSandboxExec, testpool.OwnHardCPULimit); err != nil {
			return nil, dir, named, ExitUnavailable, err
		}
	}

	real, err = where.Prepare(dir)
	if err != nil {
		return nil, dir, named, ExitUnavailable, err
	}
	conn, err = autostart(real, o, named, opts)
	if err != nil {
		return nil, real, named, ExitUnavailable, err
	}
	return conn, real, named, ExitOK, nil
}

// defaultAutostartRefusal is why a pool call may not start the shared daemon, or nil: an outer sandbox (or a
// sandbox-exec that cannot apply a profile) would start a crippled one, and a daemon keeps the hard CPU-time limit it
// was born with, which every pooled run inherits, so a caller under one (./zn run, ./zn itself) uses a running daemon
// but never starts the shared one (final-review-001 F3). Its three readers are passed in so the table is tested with
// fakes (final-review-002 F3).
func defaultAutostartRefusal(outerConfined, probeSandbox func() bool, ownHardCPU func() uint64) error {
	if !testpool.CanAutostartDefault(outerConfined, probeSandbox) {
		return errors.New("outer sandbox prevents autostarting the default daemon")
	}
	if hard := ownHardCPU(); hard > 0 {
		return fmt.Errorf("will not start the shared daemon under a CPU-time limit of %d s: every pooled run would inherit it", hard)
	}
	return nil
}

func runPoolStatus(args []string, opts Options) int {
	stdout, stderr := opts.out(), opts.err()
	fs := flag.NewFlagSet("pool-status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := &optsState{limit: limits{}}
	bindPoolCommonFlags(fs, o)
	var autoStart bool
	fs.BoolVar(&autoStart, "autostart", false, "autostart daemon if not running")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "znlive pool-status: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	o.visited = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { o.visited[f.Name] = true })

	budget := callBudget()
	callDone := make(chan struct{})
	var once sync.Once
	closeCallDone := func() { once.Do(func() { close(callDone) }) }
	timer := time.AfterFunc(budget, func() {
		select {
		case <-callDone:
			return
		default:
		}
		fmt.Fprintf(stderr, "znlive pool-status: no answer in %v: the live layer is unavailable\n", budget)
		os.Exit(ExitUnavailable)
	})
	defer closeCallDone()
	defer timer.Stop()

	conn, real, _, code, err := dialPool("pool-status", o, opts, autoStart)
	if err != nil {
		fmt.Fprintf(stderr, "znlive pool-status: %v\n", err)
		return code
	}
	r := live.Request{Op: "pool-status", Dir: real, Proto: live.Proto}
	res, err := wire.Call(conn, r, wire.Patience(r), nil)
	timer.Stop()
	closeCallDone()
	if err != nil {
		fmt.Fprintf(stderr, "znlive pool-status: %v\n", err)
		return ExitUnavailable
	}
	if res.Reply != nil && !res.Reply.OK() {
		return refusal("pool-status", real, res, stdout, stderr)
	}
	for _, l := range res.Lines {
		_, _ = stdout.Write(l)
	}
	return ExitOK
}

func runPoolDrain(args []string, opts Options) int {
	stdout, stderr := opts.out(), opts.err()
	fs := flag.NewFlagSet("pool-drain", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := &optsState{limit: limits{}}
	bindPoolCommonFlags(fs, o)
	var checkout, kind string
	fs.StringVar(&checkout, "checkout", "", "filter by checkout root")
	fs.StringVar(&kind, "kind", "", "filter by pool kind (spec|signal)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "znlive pool-drain: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	o.visited = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { o.visited[f.Name] = true })

	conn, real, _, code, err := dialPool("pool-drain", o, opts, false)
	if err != nil {
		fmt.Fprintf(stderr, "znlive pool-drain: %v\n", err)
		return code
	}
	r := live.Request{
		Op:    "pool-drain",
		Dir:   real,
		Proto: live.Proto,
		Kind:  kind,
		Pool:  &live.PoolRequest{CheckoutRoot: checkout, Kind: kind},
	}
	res, err := wire.Call(conn, r, wire.Patience(r), func(line []byte) error {
		var ch struct {
			Challenge string `json:"challenge"`
		}
		if json.Unmarshal(line, &ch) == nil && ch.Challenge != "" {
			return answerChallenge(ch.Challenge)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(stderr, "znlive pool-drain: %v\n", err)
		return ExitUnavailable
	}
	if res.Reply != nil && !res.Reply.OK() {
		return refusal("pool-drain", real, res, stdout, stderr)
	}
	for _, l := range res.Lines {
		_, _ = stdout.Write(l)
	}
	return ExitOK
}

func runPoolExec(args []string, opts Options) int {
	stdout, stderr := opts.out(), opts.err()
	fs := flag.NewFlagSet("pool-exec", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := &optsState{limit: limits{}}
	bindPoolCommonFlags(fs, o)
	var kind, checkout, home, cwd, toolPin, scratchDir, statusFile string
	var cpuLimit int
	var timeoutSec float64
	var ceilings, realGitDirs repeatableStrings
	fs.StringVar(&kind, "kind", "", "pool kind (spec|signal)")
	fs.StringVar(&checkout, "checkout", "", "checkout root directory")
	fs.StringVar(&home, "home", "", "project home name")
	fs.StringVar(&cwd, "cwd", "", "working directory inside checkout")
	fs.StringVar(&toolPin, "tool-pin", "", "deterministic tool-pin hash")
	fs.IntVar(&cpuLimit, "cpu", 0, "per-request RLIMIT_CPU in seconds")
	fs.StringVar(&scratchDir, "scratch-dir", "", "optional ZN_SCRATCH_DIR override")
	fs.StringVar(&statusFile, "status-file", "", "atomic JSON status file written only when executed")
	fs.Float64Var(&timeoutSec, "timeout", 0, "request timeout in seconds (default: the time left to ZN_BOUNDED_DEADLINE, else none)")
	fs.Var(&ceilings, "ceiling", "fence ceiling directory (repeatable)")
	fs.Var(&realGitDirs, "real-git", "protected real git directory (repeatable)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	o.visited = map[string]bool{}
	fs.Visit(func(f *flag.Flag) { o.visited[f.Name] = true })

	cmdArgs := fs.Args()
	if kind == "" || len(cmdArgs) == 0 {
		fmt.Fprintln(stderr, "usage: znlive pool-exec --kind spec|signal [--checkout DIR] [--cwd DIR] [--status-file PATH] -- <command> [args...]")
		return ExitUsage
	}
	if cwd == "" {
		if cur, err := os.Getwd(); err == nil {
			cwd = cur
		}
	}
	if checkout == "" {
		checkout = cwd
	}
	env := opts.envList()
	if !o.visited["scratch-dir"] && scratchDir == "" {
		resolved, _, rerr := scratch.ResolveDir(scratch.EnvSliceLookup(env))
		if rerr != nil {
			fmt.Fprintf(stderr, "znlive pool-exec: %v\n", rerr)
			return ExitUsage
		}
		scratchDir = resolved
	}
	if kind == testpool.KindSpec && len(ceilings) == 0 {
		ceilings = append(ceilings, checkout)
		if cwd != "" && cwd != checkout {
			ceilings = append(ceilings, cwd)
		}
	}
	if toolPin == "" {
		toolPin = defaultToolPin(kind, opts.version(), checkout, cmdArgs, env, scratchDir)
	}
	if timeoutSec <= 0 {
		timeoutSec = boundedTimeLeft(envLookup(env, "ZN_BOUNDED_DEADLINE"), time.Now())
	}

	conn, real, _, code, err := dialPool("pool-exec", o, opts, true)
	if err != nil {
		if !(statusFile != "" && code == ExitUnavailable) {
			fmt.Fprintf(stderr, "znlive pool-exec: %v\n", err)
		}
		return code
	}

	r := live.Request{
		Op:      "pool-exec",
		Dir:     real,
		Proto:   live.Proto,
		Timeout: timeoutSec,
		Pool: &live.PoolRequest{
			CheckoutRoot: checkout,
			Home:         home,
			Kind:         kind,
			ToolPin:      toolPin,
			Cwd:          cwd,
			Command:      cmdArgs,
			Env:          env,
			Ceilings:     ceilings,
			CPULimit:     cpuLimit,
			CallerCPU:    testpool.CallerCPU(),
			ScratchDir:   scratchDir,
			RealGitDirs:  realGitDirs,
		},
	}

	accepted := false
	res, err := wire.Call(conn, r, wire.Patience(r), func(line []byte) error {
		var chunk struct {
			Stream    string `json:"stream"`
			DataB64   string `json:"data_b64"`
			Challenge string `json:"challenge"`
			Accepted  bool   `json:"accepted"`
		}
		if json.Unmarshal(line, &chunk) != nil {
			return nil
		}
		if chunk.Challenge != "" {
			return answerChallenge(chunk.Challenge)
		}
		if chunk.Accepted {
			accepted = true
			return nil
		}
		if chunk.DataB64 == "" {
			return nil
		}
		raw, decErr := base64.StdEncoding.DecodeString(chunk.DataB64)
		if decErr != nil || len(raw) == 0 {
			return nil
		}
		if chunk.Stream == "stderr" {
			_, _ = stderr.Write(raw)
		} else {
			_, _ = stdout.Write(raw)
		}
		return nil
	})
	if (err != nil || res.Reply == nil) && accepted {
		return lostAfterStart(statusFile, err, stderr)
	}
	if err != nil {
		if statusFile == "" {
			fmt.Fprintf(stderr, "znlive pool-exec: %v\n", err)
		}
		return ExitUnavailable
	}
	if res.Reply == nil {
		if statusFile == "" {
			fmt.Fprintln(stderr, "znlive pool-exec: daemon closed connection without a reply")
		}
		return ExitUnavailable
	}
	if !res.Reply.OK() {
		word := res.Reply.Refused()
		why, _ := res.Reply["why"].(string)
		switch word {
		case "unavailable":
			if statusFile == "" {
				fmt.Fprintf(stderr, "znlive pool-exec: %s\n", why)
			}
			return ExitUnavailable
		case "usage":
			if strings.HasPrefix(why, "unknown op ") {
				if statusFile == "" {
					fmt.Fprintf(stderr, "znlive pool-exec: running daemon is an older build that does not know pool-exec\n")
				}
				return ExitUnavailable
			}
			fmt.Fprintf(stderr, "znlive pool-exec: %s\n", why)
			return ExitUsage
		default:
			fmt.Fprintf(stderr, "znlive pool-exec: refused %s: %s\n", word, why)
			return ExitRefused
		}
	}

	exitCode := intFromAny(res.Reply["exit_code"])
	if boolFromAny(res.Reply["timed_out"]) {
		fmt.Fprintf(stderr, "znlive pool-exec: the pool stopped the run at its time limit of %g s (--timeout, or the time left to ZN_BOUNDED_DEADLINE)\n", timeoutSec)
	}
	if statusFile != "" {
		sfDoc := map[string]any{
			"ran":             true,
			"exit_code":       exitCode,
			"worker_id":       res.Reply["worker_id"],
			"worker_pid":      intFromAny(res.Reply["worker_pid"]),
			"sandbox_reused":  boolFromAny(res.Reply["sandbox_reused"]),
			"scratch_mode":    res.Reply["scratch_mode"],
			"scratch_removed": boolFromAny(res.Reply["scratch_removed"]),
		}
		if err := writeJSONAtomic(statusFile, sfDoc); err != nil {
			fmt.Fprintf(stderr, "znlive pool-exec: write status-file %s: %v\n", statusFile, err)
			return ExitUnavailable
		}
	}
	return exitCode
}

// ExitTimedOut is a pooled run stopped at its time limit, as ./zn run's own.
const ExitTimedOut = 124

// answerChallenge creates the file the daemon named, proving this client can write outside a spec jail (wire.Server's
// PoolChallengeDir). It creates nothing but a fresh empty file, and only in a folder named like the daemon's.
func answerChallenge(path string) error {
	if !filepath.IsAbs(path) || !strings.HasSuffix(filepath.Dir(path), ".chal") {
		return fmt.Errorf("the daemon sent a challenge outside its challenge folder: %q", path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return fmt.Errorf("cannot answer the daemon's challenge (a write-jailed caller?): %w", err)
	}
	return f.Close()
}

// lostAfterStart ends a pool-exec whose daemon was lost after it accepted the run: the command may have run in part, so
// it is not run again as if it never ran. It fails with a message that names the lost pool, and its status file says it
// ran (final-review-001 F7).
func lostAfterStart(statusFile string, err error, stderr io.Writer) int {
	why := "the daemon closed the connection without a reply"
	if err != nil {
		why = err.Error()
	}
	fmt.Fprintf(stderr, "znlive pool-exec: the test worker pool was lost after it started the run (%s): the run may have run in part, so the pool does not run it again; you may run it again yourself\n", why)
	if statusFile != "" {
		if werr := writeJSONAtomic(statusFile, map[string]any{"ran": true, "exit_code": ExitRefused, "lost": true}); werr != nil {
			fmt.Fprintf(stderr, "znlive pool-exec: write status-file %s: %v\n", statusFile, werr)
		}
	}
	return ExitRefused
}

// boundedTimeLeft is the seconds left to a ZN_BOUNDED_DEADLINE (epoch seconds), at least 1; 0 when it is unset or not a
// number (no limit).
func boundedTimeLeft(deadline string, now time.Time) float64 {
	d, err := strconv.ParseInt(strings.TrimSpace(deadline), 10, 64)
	if err != nil || d <= 0 {
		return 0
	}
	left := d - now.Unix()
	if left < 1 {
		left = 1
	}
	return float64(left)
}

func defaultToolPin(kind, buildID, checkout string, cmdArgs, env []string, scratchDir string) string {
	toolVer := ""
	if len(cmdArgs) > 0 {
		base := filepath.Base(cmdArgs[0])
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		switch {
		case kind == testpool.KindSpec && base == "lune":
			c := exec.CommandContext(ctx, cmdArgs[0], "--version")
			c.Env = env
			if out, err := c.Output(); err == nil {
				toolVer = strings.TrimSpace(string(out))
			}
		case kind == testpool.KindSignal && base == "go":
			c := exec.CommandContext(ctx, cmdArgs[0], "env", "GOVERSION")
			c.Env = env
			if out, err := c.Output(); err == nil {
				toolVer = strings.TrimSpace(string(out))
			}
		case kind == testpool.KindSignal && strings.HasSuffix(base, ".test"):
			if st, err := os.Stat(cmdArgs[0]); err == nil {
				toolVer = fmt.Sprintf("%s:%d:%d", base, st.Size(), st.ModTime().UnixNano())
			}
		}
	}
	rokit := ""
	if b, err := os.ReadFile(filepath.Join(checkout, "rokit.toml")); err == nil {
		rokit = string(b)
	}
	return testpool.ComputeToolPin(kind, buildID, toolVer, rokit, scratchDir)
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".pool-status-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(append(b, '\n'))
	if err := errors.Join(werr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

func intFromAny(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func boolFromAny(v any) bool {
	b, _ := v.(bool)
	return b
}
