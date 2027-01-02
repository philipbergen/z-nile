package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/proc"
	"znile/internal/workprofile"
)

// DefaultTime is the default wall-clock limit in seconds when --time is omitted.
const DefaultTime = 60

// MaxTime is the maximum allowed --time limit in seconds (36 hours).
const MaxTime = 129600

// MaxCPU is the maximum allowed --cpu limit in seconds, and the most an omitted --cpu takes from --time.
const MaxCPU = 3600

// ExitUsage is the exit code returned when command-line options are invalid.
const ExitUsage = 2

// ExitStarterGone is the exit code returned when the starter process exits.
const ExitStarterGone = proc.ExitStarterGone

// ExitTimeout is the exit code returned when the wall-clock limit expires.
const ExitTimeout = proc.ExitTimeout

// ExitCPULimit is the exit code returned when the command hits the CPU limit.
const ExitCPULimit = proc.ExitCPULimit

// ParsedArgs holds validated options and command arguments parsed for zn run.
type ParsedArgs struct {
	Help       bool
	TimeSec    int
	CPUSec     int
	ReportPath string
	Command    []string
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseArgs validates leading bounded-runner options and returns the parsed configuration.
func ParseArgs(args []string) (ParsedArgs, error) {
	var (
		timeVal   int
		hasTime   bool
		cpuVal    int
		hasCPU    bool
		report    string
		hasReport bool
	)
	i := 0
	for i < len(args) && strings.HasPrefix(args[i], "-") {
		o := args[i]
		i++
		if o == "--" {
			break
		}
		if o == "-h" || o == "--help" {
			return ParsedArgs{Help: true}, nil
		}
		if o == "--report" {
			if i >= len(args) || args[i] == "" {
				return ParsedArgs{}, errors.New("--report needs a path")
			}
			if hasReport {
				return ParsedArgs{}, errors.New("--report given twice")
			}
			report = args[i]
			hasReport = true
			i++
			continue
		}
		if o != "--time" && o != "--cpu" {
			return ParsedArgs{}, fmt.Errorf("unknown option %s", o)
		}
		if i >= len(args) || !isDigits(args[i]) {
			return ParsedArgs{}, fmt.Errorf("%s needs a whole number of seconds", o)
		}
		raw := args[i]
		i++
		n, err := strconv.Atoi(raw)
		limit := MaxTime
		if o == "--cpu" {
			limit = MaxCPU
		}
		if err != nil || n < 1 || n > limit {
			return ParsedArgs{}, fmt.Errorf("%s must be 1..%d seconds (got %s)", o, limit, raw)
		}
		if o == "--time" {
			if hasTime {
				return ParsedArgs{}, errors.New("--time given twice")
			}
			timeVal = n
			hasTime = true
		} else {
			if hasCPU {
				return ParsedArgs{}, errors.New("--cpu given twice")
			}
			cpuVal = n
			hasCPU = true
		}
	}
	if i >= len(args) {
		return ParsedArgs{}, errors.New("no command given")
	}
	if !hasTime {
		timeVal = DefaultTime
	}
	if !hasCPU {
		cpuVal = min(timeVal, MaxCPU)
	}
	cmd := make([]string, len(args)-i)
	copy(cmd, args[i:])
	return ParsedArgs{
		TimeSec:    timeVal,
		CPUSec:     cpuVal,
		ReportPath: report,
		Command:    cmd,
	}, nil
}

// FormatUsage renders the usage error text matching bounded.pl.
func FormatUsage(reason string) string {
	return fmt.Sprintf(
		"bounded: %s\nusage: zn run [--time S] [--cpu S] [--report FILE] [--] <command> [args...] (S: whole seconds, --time 1..%d, default %d)\n",
		reason, MaxTime, DefaultTime,
	)
}

// EffectiveCPU enforces the lower-only inherited RLIMIT_CPU rule and returns any warning message.
func EffectiveCPU(requested int, inherited uint64, hasLimit bool) (int, string) {
	if hasLimit && inherited < uint64(requested) {
		return int(inherited), fmt.Sprintf("bounded: the caller's CPU limit of %d s is lower than --cpu %d: it stays\n", inherited, requested)
	}
	return requested, ""
}

// CommandKind identifies whether a command is a direct executable or a Rokit tool shim.
type CommandKind string

const (
	// CommandKindUnknown preserves legacy classification when the caller omits execution provenance.
	CommandKindUnknown CommandKind = ""
	// CommandKindDirect marks an executable expected to terminate directly with SIGXCPU (128+SIGXCPU).
	CommandKindDirect CommandKind = "direct"
	// CommandKindRokitShim marks a Rokit tool shim that turns child SIGXCPU into exit status 1.
	CommandKindRokitShim CommandKind = "rokit-shim"
)

// ClassifyInput holds the execution outcome inputs for ClassifyExit.
type ClassifyInput struct {
	Command      string
	ExitCode     int
	TimedOut     bool
	StarterGone  bool
	Signalled    int
	TimeSec      int
	EffectiveCPU int
	CPUSeconds   float64
	WallSeconds  float64
	CommandKind  CommandKind
}

func singleProcessCPULimit(in ClassifyInput) bool {
	upperCPU := math.Max(1.5*float64(in.EffectiveCPU), float64(in.EffectiveCPU)+1.0)
	return in.CPUSeconds <= upperCPU && (in.WallSeconds <= 0 || in.CPUSeconds <= in.WallSeconds*1.15+0.05)
}

// Classification holds the final exit code and optional stderr diagnostic for a bounded command.
type Classification struct {
	ExitCode int
	Stderr   string
}

// ClassifyExit maps a completed bounded execution to its exit code and diagnostic message.
func ClassifyExit(in ClassifyInput) Classification {
	if in.Signalled > 0 {
		return Classification{ExitCode: 128 + in.Signalled}
	}
	if in.StarterGone {
		return Classification{
			ExitCode: ExitStarterGone,
			Stderr:   fmt.Sprintf("bounded: the process that started it is gone: stopped: %s\n", in.Command),
		}
	}
	if in.TimedOut {
		return Classification{
			ExitCode: ExitTimeout,
			Stderr:   fmt.Sprintf("bounded: stopped at the wall-clock limit (--time %d s): %s\n", in.TimeSec, in.Command),
		}
	}
	xcpu := 128 + int(syscall.SIGXCPU)
	if in.ExitCode != 0 && in.EffectiveCPU > 0 && in.CPUSeconds >= 0.9*float64(in.EffectiveCPU) {
		isCPULimit := in.ExitCode == xcpu || (in.ExitCode == 1 && (in.CommandKind == CommandKindRokitShim || in.CommandKind == CommandKindUnknown) && singleProcessCPULimit(in))
		if isCPULimit {
			return Classification{
				ExitCode: ExitCPULimit,
				Stderr:   fmt.Sprintf("bounded: stopped at the CPU limit (--cpu %d s, used %.1f s): %s\n", in.EffectiveCPU, in.CPUSeconds, in.Command),
			}
		}
		return Classification{
			ExitCode: in.ExitCode,
			Stderr:   fmt.Sprintf("bounded: note: the command and its children used %.1f s of CPU (limit %d s per process)\n", in.CPUSeconds, in.EffectiveCPU),
		}
	}
	return Classification{ExitCode: in.ExitCode}
}

// Options configures dependency-injected runtime I/O and hooks for Run.
type Options struct {
	Dir          string
	Env          []string
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	Grace        time.Duration
	PollInterval time.Duration
	GetCPULimit  func() (uint64, bool)
	GitTop       func(dir string, env []string) (top, branch, head string, ok bool)
	Runner       func(ctx context.Context, name string, args []string, opts proc.RunOptions) (proc.RunResult, error)
	Signals      <-chan os.Signal
}

// measurement is the labels of the one row a run buffers.
type measurement struct{ kind, phase, subject string }

// OwnRowVar names the one row a caller asks of this zn run alone, "<kind>\t<phase>\t<subject>", or "-" for none. The
// gate and the spec runner set it on the zn run they start, as they once passed their labels to bounded.pl. Unlike
// ZN_MEASURE_*, which a run resets whatever its caller left (c0521), it is never inherited: a run takes it out of its
// command's environment.
const OwnRowVar = "ZN_RUN_ROW"

// ownRow is the row OwnRowVar asks for over the defaults m, and whether it asks for one at all. A malformed value is
// ignored.
func ownRow(env []string, m measurement) (measurement, bool) {
	v := envLookup(env, OwnRowVar)
	if v == "-" {
		return m, false
	}
	if parts := strings.Split(v, "\t"); len(parts) == 3 && parts[0] != "" && parts[1] != "" && parts[2] != "" {
		return measurement{kind: parts[0], phase: parts[1], subject: parts[2]}, true
	}
	return m, true
}

func envLookup(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if v, ok := strings.CutPrefix(entry, prefix); ok {
			return v
		}
	}
	return ""
}

func setEnv(env []string, set map[string]string) []string {
	out := make([]string, 0, len(env)+len(set))
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		if _, replaced := set[k]; !replaced {
			out = append(out, entry)
		}
	}
	for k, v := range set {
		out = append(out, k+"="+v)
	}
	return out
}

func removeEnv(env []string, key string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		if k != key {
			out = append(out, entry)
		}
	}
	return out
}

func cleanGitEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR":
			continue
		}
		out = append(out, entry)
	}
	return out
}

func prependRokitBin(env []string) []string {
	home := envLookup(env, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return env
	}
	rokit := filepath.Join(home, ".rokit", "bin")
	oldPath := envLookup(env, "PATH")
	newPath := rokit
	if oldPath != "" {
		newPath = rokit + ":" + oldPath
	}
	return setEnv(env, map[string]string{"PATH": newPath})
}

func detectCommandKind(resolvedPath string, env []string) CommandKind {
	if resolvedPath == "" {
		return CommandKindDirect
	}
	home := envLookup(env, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return CommandKindDirect
	}
	rokitDir := filepath.Join(home, ".rokit", "bin")
	rokitInfo, err := os.Stat(rokitDir)
	if err != nil || !rokitInfo.IsDir() {
		return CommandKindDirect
	}
	candidate := resolvedPath
	if resolved, err := filepath.EvalSymlinks(resolvedPath); err == nil {
		candidate = resolved
	}
	if filepath.Base(candidate) == "rokit" {
		return CommandKindDirect
	}
	candDirInfo, err := os.Stat(filepath.Dir(candidate))
	if err != nil {
		return CommandKindDirect
	}
	if os.SameFile(candDirInfo, rokitInfo) {
		return CommandKindRokitShim
	}
	return CommandKindDirect
}

func defaultGetCPULimit() (uint64, bool) {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil {
		return 0, false
	}
	if rl.Cur >= math.MaxInt64 { // RLIM_INFINITY is the largest signed value on Darwin, the largest unsigned on Linux
		return 0, false
	}
	return rl.Cur, true
}

func defaultGitTop(dir string, env []string) (top, branch, head string, ok bool) {
	if dir == "" {
		return "", "", "", false
	}
	cleanEnv := cleanGitEnv(env)
	runGit := func(cwd string, args ...string) (string, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		lookupEnv := cleanEnv
		if lookupEnv == nil {
			lookupEnv = os.Environ()
		}
		gitPath, err := gitx.LookGitInEnv(cwd, lookupEnv)
		if err != nil {
			return "", false
		}
		cmd := exec.CommandContext(ctx, gitPath, append([]string{"-C", cwd}, args...)...)
		cmd.Env = cleanEnv
		out, err := cmd.Output()
		if err != nil {
			return "", false
		}
		return strings.TrimSpace(string(out)), true
	}
	rawTop, ok := runGit(dir, "rev-parse", "--path-format=absolute", "--show-toplevel")
	if !ok || rawTop == "" {
		return "", "", "", false
	}
	realTop := rawTop
	if r, err := filepath.EvalSymlinks(rawTop); err == nil {
		realTop = r
	}
	br, _ := runGit(realTop, "rev-parse", "--abbrev-ref", "HEAD")
	if br == "HEAD" {
		br = ""
	}
	hd, _ := runGit(realTop, "rev-parse", "HEAD")
	return realTop, br, hd, true
}

func resolveCommand(name, dir, pathEnv string) (string, error) {
	if name == "" {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	baseDir := dir
	if baseDir != "" && !filepath.IsAbs(baseDir) {
		if abs, err := filepath.Abs(baseDir); err == nil {
			baseDir = abs
		}
	}
	if strings.ContainsRune(name, '/') {
		candidate := name
		if !filepath.IsAbs(candidate) && baseDir != "" {
			candidate = filepath.Join(baseDir, candidate)
		}
		if !strings.ContainsRune(candidate, '/') {
			candidate = "./" + candidate
		}
		info, err := os.Stat(candidate)
		if err != nil {
			return "", err
		}
		if info.IsDir() || info.Mode()&0o111 == 0 {
			return "", &os.PathError{Op: "exec", Path: name, Err: syscall.EACCES}
		}
		return candidate, nil
	}
	if pathEnv == "" {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	var permErr error
	for _, entry := range filepath.SplitList(pathEnv) {
		searchDir := entry
		if searchDir == "" {
			searchDir = "."
		}
		if !filepath.IsAbs(searchDir) && baseDir != "" {
			searchDir = filepath.Join(baseDir, searchDir)
		}
		candidate := filepath.Join(searchDir, name)
		if !strings.ContainsRune(candidate, '/') {
			candidate = "./" + candidate
		}
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		if info.Mode()&0o111 != 0 {
			return candidate, nil
		}
		if permErr == nil {
			permErr = &os.PathError{Op: "exec", Path: candidate, Err: syscall.EACCES}
		}
	}
	if permErr != nil {
		return "", permErr
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// Run executes the bounded runner command and returns the resulting exit status.
func Run(ctx context.Context, args []string, opts Options) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	stdin := opts.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	parsed, err := ParseArgs(args)
	if err != nil {
		_, _ = io.WriteString(stderr, FormatUsage(err.Error()))
		return ExitUsage
	}
	if parsed.Help {
		_, _ = fmt.Fprintf(stdout, "usage: zn run [--time S] [--cpu S] [--report FILE] [--] <command> [args...] (S: whole seconds, --time 1..%d, default %d)\n", MaxTime, DefaultTime)
		return 0
	}

	var env []string
	if opts.Env == nil {
		env = os.Environ()
	} else {
		env = append([]string(nil), opts.Env...)
	}

	dir := opts.Dir
	if dir == "" {
		dir, _ = os.Getwd()
	}

	getLimit := opts.GetCPULimit
	if getLimit == nil {
		getLimit = defaultGetCPULimit
	}
	inherited, hasLimit := getLimit()
	effective, warn := EffectiveCPU(parsed.CPUSec, inherited, hasLimit)
	if warn != "" {
		_, _ = io.WriteString(stderr, warn)
	}

	measured := envLookup(env, "ZN_MEASURED")
	reportPath := parsed.ReportPath
	if envLookup(env, "ZN_RUN_RECORD") != "" && measured == "" && reportPath == "" {
		tmpDir := envLookup(env, "TMPDIR")
		if tmpDir == "" {
			tmpDir = "/tmp"
		}
		reportPath = filepath.Join(tmpDir, fmt.Sprintf("zn-run-%d.txt", os.Getpid()))
	}

	childEnv := prependRokitBin(env)
	gitTopFn := opts.GitTop
	if gitTopFn == nil {
		gitTopFn = defaultGitTop
	}
	top, branch, head, gitOK := gitTopFn(dir, env)
	m, wantRow := ownRow(env, measurement{kind: "run", phase: "other", subject: "run"})
	childEnv = removeEnv(childEnv, OwnRowVar)
	shouldBuffer := measured == "" && gitOK && top != "" && wantRow
	if shouldBuffer {
		childEnv = setEnv(childEnv, map[string]string{
			"ZN_TOP":             top,
			"ZN_MEASURE_BUFFER":  "1",
			"ZN_MEASURE_KIND":    m.kind,
			"ZN_MEASURE_PHASE":   m.phase,
			"ZN_MEASURE_SUBJECT": m.subject,
			"ZN_MEASURE_BRANCH":  branch,
			"ZN_MEASURE_HEAD":    head,
		})
	} else {
		childEnv = removeEnv(childEnv, "ZN_MEASURE_BUFFER")
	}

	var execName string
	var execArgs []string
	if !hasLimit || uint64(effective) < inherited {
		execName = "sh"
		execArgs = make([]string, 0, 4+len(parsed.Command))
		execArgs = append(execArgs, "-c", `ulimit -t "$1" || exit 126; shift; exec "$@"`, "sh", strconv.Itoa(effective))
		execArgs = append(execArgs, parsed.Command...)
	} else {
		execName = parsed.Command[0]
		execArgs = parsed.Command[1:]
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var sigCh <-chan os.Signal
	if opts.Signals != nil {
		sigCh = opts.Signals
	} else {
		ch := make(chan os.Signal, 4)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(ch)
		sigCh = ch
	}

	var signalled atomic.Int32
	stopSig := make(chan struct{})
	sigDone := make(chan struct{})
	go func() {
		defer close(sigDone)
		select {
		case s := <-sigCh:
			if ss, ok := s.(syscall.Signal); ok {
				signalled.Store(int32(ss))
			}
			cancel()
		case <-stopSig:
		}
	}()

	runner := opts.Runner
	directExec := hasLimit && uint64(effective) >= inherited
	resolvedForKind, rerr := resolveCommand(parsed.Command[0], dir, envLookup(childEnv, "PATH"))
	cmdKind := CommandKindDirect
	if rerr == nil {
		cmdKind = detectCommandKind(resolvedForKind, env)
	}
	var res proc.RunResult
	var runErr error
	if runner == nil && directExec {
		if rerr != nil {
			runErr = rerr
		} else {
			execName = resolvedForKind
		}
	}
	if runErr == nil {
		if runner == nil {
			runner = proc.RunBounded
		}
		res, runErr = runner(runCtx, execName, execArgs, proc.RunOptions{
			Dir:          dir,
			Env:          childEnv,
			Stdin:        stdin,
			Stdout:       stdout,
			Stderr:       stderr,
			Timeout:      time.Duration(parsed.TimeSec) * time.Second,
			Grace:        opts.Grace,
			PollInterval: opts.PollInterval,
		})
	}
	close(stopSig)
	<-sigDone

	sig := int(signalled.Load())
	if runErr != nil && sig == 0 {
		_, _ = fmt.Fprintf(stderr, "bounded: cannot run %s: %v\n", parsed.Command[0], runErr)
		if errors.Is(runErr, exec.ErrNotFound) || errors.Is(runErr, os.ErrNotExist) {
			return 127
		}
		return 126
	}

	if reportPath != "" {
		_ = fsx.ReplaceFile(reportPath, []byte(res.Timing.Format()+"\n"), 0o644)
	}
	if shouldBuffer {
		id := envLookup(env, "ZN_MEASURE_ID")
		if id == "" {
			id = readFocusID(top)
		}
		profile, _ := workprofile.RawFromEnv(env)
		_ = AppendBuffer(top, BufferRow{
			MS:          time.Now().UnixMilli(),
			Kind:        m.kind,
			Phase:       m.phase,
			Subject:     m.subject,
			WallSec:     res.Timing.Wall.Seconds(),
			CPUSec:      res.Timing.CPU.Seconds(),
			ID:          id,
			Branch:      branch,
			Head:        head,
			WorkProfile: profile,
		})
	}

	cl := ClassifyExit(ClassifyInput{
		Command:      parsed.Command[0],
		ExitCode:     res.ExitCode,
		TimedOut:     res.TimedOut,
		StarterGone:  res.StarterGone,
		Signalled:    sig,
		TimeSec:      parsed.TimeSec,
		EffectiveCPU: effective,
		CPUSeconds:   res.Timing.CPU.Seconds(),
		WallSeconds:  res.Timing.Wall.Seconds(),
		CommandKind:  cmdKind,
	})
	if cl.Stderr != "" {
		_, _ = io.WriteString(stderr, cl.Stderr)
	}
	return cl.ExitCode
}
