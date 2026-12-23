package modelstep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"znile/internal/fsx"
	"znile/internal/proc"
)

// StopFile is the marker in a run's state folder that stops it.
const StopFile = "stop"

// PIDFile holds the group id of the running CLI.
const PIDFile = "pid"

// QuotaWaitSeconds is how long a step may wait for quota without progress before it ends as quota.
const QuotaWaitSeconds = 60

const (
	tickEvery  = 50 * time.Millisecond
	killGrace  = 2 * time.Second
	stderrKept = 4096
)

// Identity names a run so that a later process can tell whether it still lives: its group id and the lock it holds.
type Identity struct {
	PGID     int
	LockFile string
}

// RunOutcome is how a step ended: "ok", "failed", "quota", "cap", "budget-cap", "cap-unknown", "stalled" or "stopped".
type RunOutcome string

// RunRequest is one supervised start of a model CLI.
type RunRequest struct {
	Argv             []string // Argv[0] is the name the program runs as, and the program itself when Program is empty
	Program          string   // the file to execute; a process listing still shows Argv[0]
	Cwd              string
	Env              []string
	Stdin            string
	Adapter          Adapter
	Cap              int      // max_tokens: the running count past it ends the step
	HardCapUSD       float64  // request-time USD hard cap; 0 is none
	Pricing          *Pricing // optional per-token USD rates
	MaxCalls         int      // a call-capped runtime's max_calls; 0 is none
	MaxSeconds       int      // its wall-time ceiling; 0 is none
	StallSeconds     int
	ToolSeconds      int // the stall limit while a tool call runs
	QuotaWaitSeconds int // 0 is QuotaWaitSeconds
	StateDir         string
	BeatFile         string // a nested step's heartbeat in its parent's state folder
	SandboxProfile   string // optional macOS SBPL profile denying writes outside allowed paths
	OnStart          func(Identity)
	OnTick           func()
	OnLine           func(line string, tokens int) // each action the adapter named
}

// RunResult is what a supervised start gave.
type RunResult struct {
	Outcome     RunOutcome
	Detail      string
	Tokens      int
	CostUSD     float64
	Final       *int
	Session     string
	Wall        *float64
	CPU         *float64
	WriteJailed bool
}

// HoldLock takes an exclusive lock on path and keeps it until Release or the end of this process; false when another holds
// it or it cannot be opened.
func HoldLock(path string) (*os.File, bool) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return f, true
}

// Release gives a lock of HoldLock back. Closing the file alone is not enough: a process this one is starting at that moment
// has a copy of it until it runs its program, and the lock would live as long as the copy.
func Release(f *os.File) {
	if f != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
}

// LockHeld reports whether someone holds a lock on path.
func LockHeld(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

// SameRun reports whether id still names a live run: its lock is held and its group id can be signalled.
func SameRun(id Identity) bool { return id.PGID > 1 && id.LockFile != "" && LockHeld(id.LockFile) }

// KillGroup ends a whole process group: TERM, then KILL when it is still there after grace. A group id of 1 or less is
// never signalled: -1 means every process of the user.
func KillGroup(pgid int, grace time.Duration) {
	if grace <= 0 {
		grace = killGrace
	}
	_ = proc.KillGroup(pgid, grace)
}

// KillGroupWith ends a process group through sig (for tests injecting a recording SignalFunc), refusing any pgid <= 1.
func KillGroupWith(pgid int, grace time.Duration, sig proc.SignalFunc) error {
	if grace <= 0 {
		grace = killGrace
	}
	return proc.KillGroupWith(sig, pgid, grace)
}

// lookup is the first value of a name in env, or "".
func lookup(env []string, name string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v
		}
	}
	return ""
}

// group is a started CLI: the leader of a process group that dies with this process. A shell in the group reads a pipe
// only this process holds open, so however this process ends, the group ends too.
type group struct {
	cmd      *exec.Cmd
	pgid     int
	lifeline *exec.Cmd
	hold     *os.File // the pipe's write end
	exited   chan error
	started  time.Time
}

func startGroup(cmd *exec.Cmd) (*group, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	g := &group{cmd: cmd, exited: make(chan error, 1), started: time.Now()}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	g.pgid = cmd.Process.Pid
	if g.pgid <= 1 {
		_ = cmd.Wait()
		return nil, fmt.Errorf("unsafe process group id %d", g.pgid)
	}
	// the watcher joins the group before anyone waits for the CLI: a CLI that has already ended still holds its group
	// until then, so joining it cannot fail
	fail := func(err error) (*group, error) {
		_ = proc.SignalGroup(g.pgid, syscall.SIGKILL)
		_ = cmd.Wait()
		return nil, err
	}
	read, write, err := os.Pipe()
	if err != nil {
		return fail(fmt.Errorf("lifeline pipe: %w", err))
	}
	g.lifeline = exec.Command("/bin/sh", "-c", proc.BoundedLifelineScript(), "sh", strconv.Itoa(g.pgid), "2")
	g.lifeline.Env = []string{"PATH=/usr/bin:/bin"}
	g.lifeline.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: g.pgid}
	g.lifeline.ExtraFiles = []*os.File{read}
	err = g.lifeline.Start()
	_ = read.Close()
	if err != nil {
		_ = write.Close()
		return fail(fmt.Errorf("start the lifeline: %w", err))
	}
	g.hold = write
	go func() { g.exited <- cmd.Wait() }()
	return g, nil
}

// sweep ends what is left of the group once the CLI itself has exited. Called once, before the group's id can be reused:
// the lifeline still holds it.
func (g *group) sweep() {
	_ = proc.SignalGroup(g.pgid, syscall.SIGTERM)
	time.Sleep(tickEvery)
	_ = proc.SignalGroup(g.pgid, syscall.SIGKILL)
	_ = g.hold.Close()
	_ = g.lifeline.Wait()
}

type chunk struct {
	stderr bool
	data   string
	end    bool
}

// pump sends what r gives until it ends. Its owner reads out until both streams have ended or closes stop.
func pump(r *os.File, stderr bool, out chan<- chunk, stop <-chan struct{}) {
	defer r.Close()
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		c := chunk{stderr: stderr, data: string(buf[:n]), end: err != nil}
		select {
		case out <- c:
		case <-stop:
			return
		}
		if err != nil {
			return
		}
	}
}

// reader turns the two streams into the accumulator and the waiting-for-quota state.
type reader struct {
	req         *RunRequest
	acc         *Acc
	out, errs   string // the incomplete last lines
	stderrTail  string
	waiting     string        // the waiting phrase seen since the last progress
	waited      time.Duration // how long it has been there
	quiet       time.Duration // since the last output
	outEnd, end bool          // stdout has ended; stderr has ended
}

func (r *reader) feed(line string) {
	if line == "" {
		return
	}
	before := r.acc.Progress
	r.req.Adapter.Feed(r.acc, line)
	if r.acc.Progress != before {
		r.stderrTail, r.errs, r.waited, r.waiting = "", "", 0, ""
	} else if r.waiting == "" {
		r.waiting = Mentions(r.acc.CLIText, WaitingWords)
	}
}

func (r *reader) feedStderr(line string) {
	if r.req.Adapter.Runtime == "agy-cli" && IsAgyBackgroundIdle(line) {
		r.acc.BackgroundIdle = true
		return
	}
	if line != "" {
		if r.stderrTail != "" {
			line = r.stderrTail + "\n" + line
		}
		r.stderrTail = tail(line, stderrKept)
	}
	if r.waiting == "" {
		r.waiting = Mentions(line, WaitingWords)
	}
}

func (r *reader) take(c chunk) {
	if c.stderr {
		r.errs += c.data
		for {
			line, rest, ok := strings.Cut(r.errs, "\n")
			if !ok {
				break
			}
			r.errs = rest
			r.feedStderr(line)
		}
		if over := len(r.errs) - stderrKept; over > 0 {
			line := r.errs[:over]
			r.errs = r.errs[over:]
			r.feedStderr(line)
		}
		if c.end {
			if r.errs != "" {
				r.feedStderr(r.errs)
				r.errs = ""
			}
			r.end = true
		}
		return
	}
	if c.data != "" {
		r.quiet = 0
	}
	r.out += c.data
	for {
		line, rest, ok := strings.Cut(r.out, "\n")
		if !ok {
			break
		}
		r.out = rest
		r.feed(line)
	}
	if c.end {
		r.feed(r.out)
		r.out, r.outEnd = "", true
	}
}

func (r *reader) done() bool { return r.outEnd && r.end }

// tick counts the time since the last one towards the wait for quota.
func (r *reader) tick(dt time.Duration) {
	if r.waiting == "" && r.errs != "" &&
		(r.req.Adapter.Runtime != "agy-cli" || !IsAgyBackgroundIdlePrefix(r.errs)) {
		r.waiting = Mentions(r.errs, WaitingWords)
	}
	if r.waiting == "" {
		r.waiting = Mentions(r.acc.CLIText+"\n"+r.stderrTail, WaitingWords)
	}
	if r.waiting == "" {
		r.waited = 0
	} else {
		r.waited += dt
	}
}

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }

// limit says why the step must end now, or "".
func (r *reader) limit(elapsed time.Duration, stopFile string) (RunOutcome, string) {
	req, acc := r.req, r.acc
	quotaLimit := req.QuotaWaitSeconds
	if quotaLimit <= 0 {
		quotaLimit = QuotaWaitSeconds
	}
	quietLimit := req.StallSeconds
	if ToolRunning(acc) {
		quietLimit = req.ToolSeconds
	}
	switch {
	case isFile(stopFile):
		return "stopped", "stopped by ./zn dispatch stop"
	case req.HardCapUSD > 0 && acc.LiveCostUSD >= req.HardCapUSD:
		return "budget-cap", fmt.Sprintf("reached hard_cap_usd $%.4f at $%.4f", req.HardCapUSD, acc.LiveCostUSD)
	case req.MaxCalls > 0 && acc.Unknown != "":
		return "cap-unknown", "the call cap can't be trusted on this stream: " + acc.Unknown
	case req.MaxCalls > 0 && acc.Calls > req.MaxCalls:
		return "cap", fmt.Sprintf("passed max_calls %d at call %d", req.MaxCalls, acc.Calls)
	case req.MaxSeconds > 0 && elapsed > seconds(req.MaxSeconds):
		return "cap", fmt.Sprintf("passed max_minutes %s of wall time", word(float64(req.MaxSeconds)/60))
	case acc.Live > req.Cap:
		return "cap", fmt.Sprintf("passed max_tokens %d at %d tokens", req.Cap, acc.Live)
	case acc.StopReason == "" && acc.Quota != "":
		return "quota", acc.Quota
	case acc.StopReason == "" && r.waiting != "" && r.waited >= seconds(quotaLimit):
		return "quota", fmt.Sprintf(`waited for quota ("%s") for %d s`, r.waiting, quotaLimit)
	case acc.StopReason == "" && r.quiet >= seconds(quietLimit) && r.waiting != "":
		// only what the CLI itself printed counts as a wait for quota, never the model's words
		return "quota", fmt.Sprintf(`waited for quota ("%s") with no output for %d s`, r.waiting, quietLimit)
	case r.quiet >= seconds(quietLimit):
		return "stalled", fmt.Sprintf("no output for %d s", quietLimit)
	}
	return "", ""
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// beats reads the heartbeats of the steps nested in stateDir: a changed one counts as this step's own output, so that an
// author waiting on a long review is not stalled, while the quiet review still ends at its own limits.
func beats(stateDir string, seen map[string]string) bool {
	names, err := filepath.Glob(filepath.Join(globQuote(stateDir), "*", "beat"))
	if err != nil {
		return false
	}
	alive := false
	for _, path := range names {
		text, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		old, known := seen[path]
		alive = alive || known && old != string(text)
		seen[path] = string(text)
	}
	return alive
}

func globQuote(path string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}

func failed(detail string) RunResult { return RunResult{Outcome: "failed", Detail: detail} }

// Run runs one CLI to its end under the request's limits. A stop marker that is already there is a stop that came in
// before the start, and the CLI never starts.
func Run(ctx context.Context, req RunRequest) RunResult {
	if err := os.MkdirAll(req.StateDir, 0o755); err != nil {
		return failed(err.Error())
	}
	pidFile, stopFile := filepath.Join(req.StateDir, PIDFile), filepath.Join(req.StateDir, StopFile)
	if err := os.Remove(pidFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return failed(err.Error())
	}
	if isFile(stopFile) {
		return RunResult{Outcome: "stopped", Detail: "stopped by ./zn dispatch stop before it started"}
	}
	if len(req.Argv) == 0 {
		return failed("no command to run")
	}
	lockFile := filepath.Join(req.StateDir, "run.lock")
	lock, ok := HoldLock(lockFile)
	if !ok {
		return failed("the run is held")
	}
	defer Release(lock)
	stdin, err := stdinFile(req)
	if err != nil {
		return failed(err.Error())
	}
	defer stdin.Close()
	programPath := req.Program
	if programPath == "" {
		if programPath = ResolveBin(req.Argv[0], lookup(req.Env, "PATH")); programPath == "" {
			return failed(req.Argv[0] + " is not installed")
		}
	}
	cmdPath, cmdArgs := programPath, req.Argv
	writeJailed := false
	const sandboxExec = "/usr/bin/sandbox-exec"
	if req.SandboxProfile != "" && runtime.GOOS == "darwin" && canApplySandbox(ctx, sandboxExec, req.SandboxProfile) {
		cmdPath = sandboxExec
		cmdArgs = append([]string{sandboxExec, "-p", req.SandboxProfile, "--", programPath}, req.Argv[1:]...)
		writeJailed = true
	}
	var env []string
	if req.Adapter.Runtime == "claude-cli" {
		env, _ = SanitizeClaudeEnv(req.Env)
	} else {
		env = append([]string{}, req.Env...)
	}
	cmd := &exec.Cmd{Path: cmdPath, Args: cmdArgs, Dir: req.Cwd, Env: env, Stdin: stdin}
	chunks, stop := make(chan chunk), make(chan struct{})
	defer close(stop)
	closeOut, err := connect(cmd, chunks, stop)
	if err != nil {
		return failed(err.Error())
	}
	g, err := startGroup(cmd)
	closeOut()
	if err != nil {
		return failed(fmt.Sprintf("start %s: %v", req.Argv[0], err))
	}
	if err := fsx.ReplaceFile(pidFile, []byte(strconv.Itoa(g.pgid)), 0o644); err != nil {
		g.kill()
		return failed(err.Error())
	}
	if req.OnStart != nil {
		req.OnStart(Identity{PGID: g.pgid, LockFile: lockFile})
	}
	acc := NewAcc()
	acc.Pricing = req.Pricing
	r := &reader{req: &req, acc: acc}
	early, detail, exitOK := supervise(ctx, g, r, chunks, stopFile)
	wall := time.Since(g.started).Seconds()
	cpu := (cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()).Seconds()
	readKimi(&req, r.acc)
	res := RunResult{Tokens: Tokens(r.acc), CostUSD: CostUSD(r.acc), Final: r.acc.Final, Session: r.acc.Session, Wall: &wall, CPU: &cpu, WriteJailed: writeJailed}
	if early != "" {
		res.Outcome, res.Detail = early, detail
		return res
	}
	outcome, why := Finish(r.acc, exitOK, r.stderrTail, req.Adapter.Runtime)
	res.Outcome, res.Detail = RunOutcome(outcome), why
	if outcome == "failed" && isFile(stopFile) {
		res.Outcome, res.Detail = "stopped", "stopped by ./zn dispatch stop"
	}
	return res
}

// canApplySandbox reports whether macOS sandbox-exec can apply profile on this host.
func canApplySandbox(ctx context.Context, bin, profile string) bool {
	st, err := os.Stat(bin)
	if err != nil || st.IsDir() {
		return false
	}
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return exec.CommandContext(pctx, bin, "-p", profile, "/usr/bin/true").Run() == nil
}

// stdinFile writes the prompt beside the run's state and opens it, so that the CLI reads a file and never a terminal.
func stdinFile(req RunRequest) (*os.File, error) {
	path := filepath.Join(req.StateDir, "stdin")
	if err := os.WriteFile(path, []byte(req.Stdin), 0o644); err != nil {
		return nil, err
	}
	return os.Open(path)
}

// connect gives cmd two pipes and starts their readers. The returned function closes this process's copies of the write
// ends: until then no stream can end.
func connect(cmd *exec.Cmd, out chan<- chunk, stop <-chan struct{}) (func(), error) {
	outRead, outWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	errRead, errWrite, err := os.Pipe()
	if err != nil {
		_, _ = outRead.Close(), outWrite.Close()
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = outWrite, errWrite
	go pump(outRead, false, out, stop)
	go pump(errRead, true, out, stop)
	return func() { _, _ = outWrite.Close(), errWrite.Close() }, nil
}

func (g *group) kill() {
	_ = proc.SignalGroup(g.pgid, syscall.SIGTERM)
	select {
	case <-g.exited:
	case <-time.After(killGrace):
		_ = proc.SignalGroup(g.pgid, syscall.SIGKILL)
		<-g.exited
	}
	g.sweep()
}

// supervise reads the streams and applies the limits until both streams have ended or a limit is passed. It always
// leaves the group dead and the CLI waited for.
func supervise(ctx context.Context, g *group, r *reader, chunks <-chan chunk, stopFile string) (RunOutcome, string, bool) {
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	var elapsed, beatAt, scanAt time.Duration
	beatAt, scanAt = -time.Second, time.Second
	nested := map[string]string{}
	last, swept, exitOK := time.Now(), false, false
	exited := g.exited
	for !r.done() {
		select {
		case c := <-chunks:
			r.take(c)
			if !c.stderr && r.req.HardCapUSD > 0 {
				if early, detail := r.limit(elapsed, stopFile); early != "" {
					if !swept {
						g.kill()
					}
					drain(r, chunks)
					return early, detail, false
				}
			}
			continue
		case err := <-exited:
			// what the CLI left running goes with it; its streams end once nobody holds them any more
			exited, exitOK, swept = nil, err == nil, true
			g.sweep()
			continue
		case <-ctx.Done():
			if !swept {
				g.kill()
			}
			return "stopped", ctx.Err().Error(), false
		case <-ticker.C:
		}
		dt := time.Since(last)
		r.quiet += dt
		elapsed += dt
		if r.req.BeatFile != "" && elapsed-beatAt >= time.Second {
			// a beat means "alive and within my limits", not "printing"; a lost one is written again in a second
			beatAt = elapsed
			_ = os.WriteFile(r.req.BeatFile, []byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0o644)
		}
		if elapsed >= scanAt {
			scanAt = elapsed + time.Second
			if beats(r.req.StateDir, nested) {
				r.quiet = 0
			}
		}
		if r.req.OnTick != nil {
			r.req.OnTick()
		}
		r.tick(dt)
		if early, detail := r.limit(elapsed, stopFile); early != "" {
			if !swept {
				g.kill()
			}
			drain(r, chunks)
			return early, detail, false
		}
		last = time.Now()
	}
	if !swept {
		exitOK = <-g.exited == nil
		g.sweep()
	}
	return "", "", exitOK
}

// drain takes what the killed CLI had already printed, for at most the kill's grace.
func drain(r *reader, chunks <-chan chunk) {
	for timeout := time.After(killGrace); !r.done(); {
		select {
		case c := <-chunks:
			r.take(c)
		case <-timeout:
			return
		}
	}
}

// readKimi feeds the usage records of a kimi session's wire file: its headless stream names the session and no usage.
func readKimi(req *RunRequest, acc *Acc) {
	if req.Adapter.Runtime != "kimi-cli" || acc.Final != nil || acc.Session == "" {
		return
	}
	root := lookup(req.Env, "PICKMAN_KIMI_SESSIONS")
	if home := lookup(req.Env, "HOME"); root == "" && home != "" {
		root = filepath.Join(home, ".kimi-code", "sessions")
	}
	if root == "" {
		return
	}
	text, _ := ReadKimiWire(root, acc.Session)
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, `"usage.record"`) {
			req.Adapter.Feed(acc, line)
		}
	}
}
