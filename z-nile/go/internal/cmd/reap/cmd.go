package reap

import (
	"bytes"
	"context"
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
	"syscall"
	"time"

	"znile/internal/gitx"
	"znile/internal/proc"
)

// ParsedFlags holds the CLI switches parsed for zn reap.
type ParsedFlags struct {
	DryRun          bool
	Quiet           bool
	Auto            bool
	SessionEnd      bool
	MinAgeRaw       string
	HasMinAge       bool
	Roots           []string
	UnderRaw        string
	HasUnder        bool
	Conversation    string
	HasConversation bool
	LogPath         string
}

// Runner configures dependency-injected OS, command execution, and signaling hooks for Run.
type Runner struct {
	GOOS    string
	UID     int
	PID     int
	Home    string
	Dir     string
	Env     []string
	Now     func() time.Time
	Stdout  io.Writer
	Stderr  io.Writer
	Exec    func(ctx context.Context, dir string, env []string, name string, args ...string) (stdout, stderr string, exitCode int, err error)
	Signal  func(pid int, sig syscall.Signal) error
	Sleep   func(d time.Duration)
	Guarded func(ctx context.Context, repoDir string, env []string) bool
}

var boolFlagSet = map[string]bool{
	"--single":         true,
	"--path":           true,
	"--include-active": true,
	"--open":           true,
	"--fetch":          true,
	"--force":          true,
	"-O":               true,
	"--full":           true,
	"--check":          true,
	"--tags":           true,
	"--graduate":       true,
	"--uncovered":      true,
	"--unattributed":   true,
	"--apply":          true,
	"--dry-run":        true,
	"--quiet":          true,
	"--auto":           true,
	"--session-end":    true,
	"--begin":          true,
	"--sessions":       true,
	"--carry":          true,
	"--one":            true,
	"--queue":          true,
	"--continue":       true,
	"--abort":          true,
	"--parity":         true,
	"--models":         true,
	"--ui":             true,
	"--lessons":        true,
	"--help":           true,
}

// ParseFlags parses zn reap command-line flags matching z-nile/engine/main.luau:flags.
func ParseFlags(args []string) ParsedFlags {
	var f ParsedFlags
	for i := 0; i < len(args); i++ {
		a := args[i]
		if boolFlagSet[a] {
			switch a {
			case "--dry-run":
				f.DryRun = true
			case "--quiet":
				f.Quiet = true
			case "--auto":
				f.Auto = true
			case "--session-end":
				f.SessionEnd = true
			}
			continue
		}
		if strings.HasPrefix(a, "-") && a != "--" {
			val := ""
			if i+1 < len(args) {
				val = args[i+1]
			}
			i++
			switch a {
			case "--min-age":
				if !f.HasMinAge {
					f.MinAgeRaw = val
					f.HasMinAge = true
				}
			case "--root":
				f.Roots = append(f.Roots, val)
			case "--under":
				if !f.HasUnder {
					f.UnderRaw = val
					f.HasUnder = true
				}
			case "--conversation":
				if !f.HasConversation {
					f.Conversation = val
					f.HasConversation = true
				}
			case "--log":
				if f.LogPath == "" {
					f.LogPath = val
				}
			}
		}
	}
	return f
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

func setEnv(env []string, key, val string) []string {
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		if k == key {
			if !replaced {
				out = append(out, key+"="+val)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, key+"="+val)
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

func defaultExec(ctx context.Context, dir string, env []string, name string, args ...string) (string, string, int, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return outBuf.String(), errBuf.String(), exitErr.ExitCode(), nil
		}
		return outBuf.String(), errBuf.String(), 1, err
	}
	return outBuf.String(), errBuf.String(), 0, nil
}

func physicalPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

func resolveVerifiedTop(
	ctx context.Context,
	dir string,
	env []string,
	execFn func(context.Context, string, []string, string, ...string) (string, string, int, error),
) (string, error) {
	cleanEnv := cleanGitEnv(env)
	outClean, errClean, codeClean, err := execFn(ctx, dir, cleanEnv, "git", "-C", dir, "rev-parse", "--path-format=absolute", "--show-toplevel")
	if err != nil || codeClean != 0 || strings.TrimSpace(outClean) == "" {
		return "", fmt.Errorf("git rev-parse --show-toplevel failed: %s", strings.TrimSpace(errClean))
	}
	outAmb, errAmb, codeAmb, err := execFn(ctx, dir, env, "git", "-C", dir, "rev-parse", "--path-format=absolute", "--show-toplevel")
	if err != nil || codeAmb != 0 || strings.TrimSpace(outAmb) == "" {
		return "", fmt.Errorf("git rev-parse --show-toplevel (ambient) failed: %s", strings.TrimSpace(errAmb))
	}
	physClean := physicalPath(strings.TrimSpace(outClean))
	physAmb := physicalPath(strings.TrimSpace(outAmb))
	if physClean != physAmb {
		return "", fmt.Errorf("git repository root mismatch: %q vs %q", physClean, physAmb)
	}
	return physClean, nil
}

func defaultGuarded(
	ctx context.Context,
	goos string,
	dir string,
	env []string,
	execFn func(context.Context, string, []string, string, ...string) (string, string, int, error),
) bool {
	top, err := resolveVerifiedTop(ctx, dir, env, execFn)
	if err != nil || top == "" {
		return true
	}
	guardEnv := setEnv(env, "PWD", top)
	script := `[ -f z-nile/lib/fence.sh ] || exit 3; source z-nile/lib/fence.sh && pickman_guarded "$PWD"`
	if goos == "darwin" {
		script = `[ -f z-nile/lib/fence.sh ] || exit 3; source z-nile/lib/fence.sh || exit 3; ans=$(pickman_guarded "$PWD") || { echo guarded; exit 0; }; [ "$ans" = unguarded ] || { echo guarded; exit 0; }; if type _pickman_signal_jail_outer_confined >/dev/null 2>&1 && _pickman_signal_jail_outer_confined; then echo guarded; else echo unguarded; fi`
	}
	out, _, code, err := execFn(
		ctx,
		top,
		guardEnv,
		"bash",
		"-c",
		script,
	)
	if err != nil || code != 0 {
		return true
	}
	return strings.TrimSpace(out) != "unguarded"
}

func resolveMainDir(
	ctx context.Context,
	dir string,
	env []string,
	execFn func(context.Context, string, []string, string, ...string) (string, string, int, error),
) (string, error) {
	top, err := resolveVerifiedTop(ctx, dir, env, execFn)
	if err != nil {
		return "", err
	}
	cleanEnv := cleanGitEnv(env)
	out, errOut, code, err := execFn(ctx, top, cleanEnv, "git", "-C", top, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || code != 0 {
		return "", fmt.Errorf("git rev-parse --git-common-dir failed: %s", strings.TrimSpace(errOut))
	}
	common := strings.TrimRight(strings.TrimSpace(out), "/")
	if !strings.HasSuffix(common, "/.git") {
		return "", fmt.Errorf("unexpected git common dir %q", common)
	}
	mainDir := physicalPath(strings.TrimSuffix(common, "/.git"))
	if mainDir == "" || mainDir == "/" {
		return "", fmt.Errorf("invalid repository main directory %q", mainDir)
	}
	return mainDir, nil
}

func appendLogLines(logPath string, now time.Time, lines []string) {
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	when := now.Format("2006-01-02 15:04:05 ")
	for _, l := range lines {
		_, _ = f.WriteString(when + l + "\n")
	}
}

type reapError struct {
	code int
	msg  string
}

// Error returns the diagnostic message for a reap runtime failure.
func (e *reapError) Error() string { return e.msg }

func runReapCore(
	ctx context.Context,
	flags ParsedFlags,
	goos string,
	uid int,
	pid int,
	home string,
	dir string,
	env []string,
	nowFn func() time.Time,
	stderr io.Writer,
	execFn func(context.Context, string, []string, string, ...string) (string, string, int, error),
	signalFn func(int, syscall.Signal) error,
	sleepFn func(time.Duration),
) (int, error) {
	quiet := flags.Quiet
	if goos != "darwin" {
		if quiet {
			return 0, nil
		}
		_, _ = io.WriteString(stderr, "reap: supported on macOS only (it reads BSD ps and lsof)\n")
		return 2, nil
	}

	listing := "pid=,ppid=,uid=,etime=,time=,lstart=,command="
	psOut, psErr, psCode, err := execFn(ctx, dir, env, "env", "LC_ALL=C", "ps", "-axww", "-o", listing)
	if err != nil || psCode != 0 {
		return 1, &reapError{code: 1, msg: fmt.Sprintf("ps failed: %s", strings.TrimSpace(psErr))}
	}
	procs, problems := Parse(psOut)
	if len(problems) > 0 {
		if quiet {
			_, _ = fmt.Fprintf(stderr, "reap: skipped (%d unreadable ps lines)\n", len(problems))
			return 0, nil
		}
		_, _ = io.WriteString(stderr, strings.Join(problems, "\n")+"\n")
	}

	byPid := make(map[int]*Proc, len(procs))
	for i := range procs {
		byPid[procs[i].PID] = &procs[i]
	}

	psEnvOut, psEnvErr, psEnvCode, err := execFn(ctx, dir, env, "env", "LC_ALL=C", "ps", "-axww", "-E", "-o", "pid=,command=")
	if err != nil || psEnvCode != 0 {
		return 1, &reapError{code: 1, msg: fmt.Sprintf("ps -E failed: %s", strings.TrimSpace(psEnvErr))}
	}
	for p, dl := range Markers(psEnvOut, procs) {
		if pr, ok := byPid[p]; ok {
			pr.Deadline = dl
		}
	}
	for p, conv := range Conversations(psEnvOut, procs) {
		if pr, ok := byPid[p]; ok {
			pr.Conversation = conv
		}
	}

	if flags.HasConversation {
		if !ValidateConversation(flags.Conversation) {
			_, _ = fmt.Fprintf(stderr, "reap: --conversation %s is not a valid conversation id\n", flags.Conversation)
			return 2, nil
		}
	}

	minAge := 60
	if flags.HasMinAge {
		if !nonEmptyDigits.MatchString(flags.MinAgeRaw) {
			_, _ = io.WriteString(stderr, "reap: --min-age needs a whole number of seconds\n")
			return 2, nil
		}
		n, perr := strconv.Atoi(flags.MinAgeRaw)
		if perr != nil {
			_, _ = io.WriteString(stderr, "reap: --min-age needs a whole number of seconds\n")
			return 2, nil
		}
		minAge = n
	}

	self := []int{pid}
	at := byPid[pid]
	for at != nil && at.PPID > 1 && len(self) < 64 {
		self = append(self, at.PPID)
		at = byPid[at.PPID]
	}

	under := 0
	hasUnder := false
	if flags.HasUnder {
		n, perr := strconv.Atoi(flags.UnderRaw)
		if perr != nil {
			_, _ = fmt.Fprintf(stderr, "reap: --under %s is no session's process\n", flags.UnderRaw)
			return 2, nil
		}
		under = n
		hasUnder = true
	} else if flags.SessionEnd {
		if sr, ok := SessionRoot(procs, self); ok {
			under = sr
			hasUnder = true
		}
	}

	underIsClaude := false
	if hasUnder {
		if up, ok := byPid[under]; ok && SessionCLIs[Name(up.Command)] {
			underIsClaude = true
		}
	}

	if bad := CheckOptions(CheckArgs{
		Roots:         flags.Roots,
		Under:         under,
		HasUnder:      flags.HasUnder,
		UnderIsClaude: underIsClaude,
		MinAge:        minAge,
		Home:          home,
	}); bad != "" {
		_, _ = fmt.Fprintf(stderr, "reap: %s\n", bad)
		return 2, nil
	}

	mainDir := ""
	if len(flags.Roots) == 0 {
		md, merr := resolveMainDir(ctx, dir, env, execFn)
		if merr != nil {
			return 1, &reapError{code: 1, msg: merr.Error()}
		}
		mainDir = md
	}

	tempOut, _, _, _ := execFn(ctx, dir, env, "getconf", "DARWIN_USER_TEMP_DIR")
	temp := strings.TrimRight(strings.TrimSpace(tempOut), "/")
	if temp != "" && !strings.HasPrefix(temp, "/private/") && temp != "/private" {
		temp = "/private" + temp
	}

	scope := BuildScope(mainDir, strconv.Itoa(uid), temp, flags.Roots)
	options := Options{
		UID:             uid,
		Now:             nowFn().Unix(),
		MinAge:          minAge,
		Grace:           5,
		Roots:           scope.Roots,
		Scratch:         scope.Scratch,
		Self:            self,
		Under:           under,
		HasUnder:        hasUnder,
		Conversation:    flags.Conversation,
		SessionAnywhere: scope.SessionAnywhere,
	}

	want := WantCwd(procs, options)
	for i := 0; i < len(want); i += 200 {
		end := i + 200
		if end > len(want) {
			end = len(want)
		}
		chunkStrs := make([]string, end-i)
		for j := i; j < end; j++ {
			chunkStrs[j-i] = strconv.Itoa(want[j])
		}
		lsofOut, _, _, _ := execFn(ctx, dir, env, "lsof", "-a", "-d", "cwd", "-Fpn", "-p", strings.Join(chunkStrs, ","))
		for p, cwd := range ParseLsofCwd(lsofOut) {
			if pr, ok := byPid[p]; ok {
				pr.Cwd = cwd
			}
		}
	}

	targets := Decide(procs, options)
	var lines []string
	failed := false

	type stoppingItem struct {
		target Target
		pids   []int
	}
	var stopping []stoppingItem

	if flags.DryRun {
		for _, tgt := range targets {
			lines = append(lines, FormatLine(tgt, "would stop"))
		}
	} else if len(targets) > 0 {
		snapshot := make(map[int]string)
		for _, tgt := range targets {
			snapshot[tgt.Proc.PID] = tgt.Proc.Start
			for _, d := range tgt.Tree {
				snapshot[d.PID] = d.Start
			}
		}
		ids := make([]int, 0, len(snapshot))
		for id := range snapshot {
			ids = append(ids, id)
		}
		sort.Ints(ids)

		queryRunning := func(ofIDs []int) []int {
			if len(ofIDs) == 0 {
				return nil
			}
			idStrs := make([]string, len(ofIDs))
			for i, id := range ofIDs {
				idStrs[i] = strconv.Itoa(id)
			}
			rOut, _, _, _ := execFn(ctx, dir, env, "env", "LC_ALL=C", "ps", "-o", "pid=,stat=,lstart=", "-p", strings.Join(idStrs, ","))
			same := ParseRunning(rOut, snapshot)
			var left []int
			for _, id := range ofIDs {
				if same[id] {
					left = append(left, id)
				}
			}
			return left
		}

		alive := make(map[int]bool)
		for _, id := range queryRunning(ids) {
			alive[id] = true
		}

		for _, tgt := range targets {
			if alive[tgt.Proc.PID] {
				pids := []int{tgt.Proc.PID}
				for _, d := range tgt.Tree {
					if alive[d.PID] {
						pids = append(pids, d.PID)
					}
				}
				stopping = append(stopping, stoppingItem{target: tgt, pids: pids})
			} else {
				lines = append(lines, FormatLine(tgt, "left alone (changed since the snapshot)"))
			}
		}

		var all []int
		for _, item := range stopping {
			all = append(all, item.pids...)
		}
		if len(all) > 0 {
			for _, p := range all {
				_ = signalFn(p, syscall.SIGTERM)
			}
			left := all
			deadline := nowFn().Add(2 * time.Second)
			for i := 0; i < 20; i++ {
				left = queryRunning(left)
				if len(left) == 0 {
					break
				}
				sleepFn(100 * time.Millisecond)
				if !nowFn().Before(deadline) {
					break
				}
			}
			left = queryRunning(left)
			if len(left) > 0 {
				for _, p := range left {
					_ = signalFn(p, syscall.SIGKILL)
				}
				sleepFn(200 * time.Millisecond)
			}
		}

		remaining := make(map[int]bool)
		for _, p := range queryRunning(all) {
			remaining[p] = true
		}
		for _, item := range stopping {
			stuck := false
			for _, p := range item.pids {
				if remaining[p] {
					stuck = true
					break
				}
			}
			if stuck {
				failed = true
				lines = append(lines, FormatLine(item.target, "COULD NOT STOP"))
			} else {
				lines = append(lines, FormatLine(item.target, "stopped"))
			}
		}
	}

	if len(lines) == 0 && !quiet {
		lines = append(lines, "reap: no leaked processes")
	}
	for _, l := range lines {
		_, _ = io.WriteString(stderr, l+"\n")
	}
	if flags.LogPath != "" && len(targets) > 0 {
		appendLogLines(flags.LogPath, nowFn(), lines)
	}
	if failed {
		return 1, nil
	}
	return 0, nil
}

// Run executes the zn reap command with the given flags and dependency-injected Runner.
func Run(ctx context.Context, args []string, r Runner) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	stderr := r.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	goos := r.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	uid := r.UID
	if uid == 0 {
		uid = os.Getuid()
	}
	pid := r.PID
	if pid <= 0 {
		pid = os.Getpid()
	}
	var env []string
	if r.Env == nil {
		env = os.Environ()
	} else {
		env = append([]string(nil), r.Env...)
	}
	home := r.Home
	if home == "" {
		home = envLookup(env, "HOME")
	}
	dir := r.Dir
	if dir == "" {
		dir, _ = os.Getwd()
	}
	nowFn := r.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	execFn := r.Exec
	if execFn == nil {
		execFn = defaultExec
	}
	signalFn := r.Signal
	if signalFn == nil {
		signalFn = proc.SignalPID
	}
	sleepFn := r.Sleep
	if sleepFn == nil {
		sleepFn = time.Sleep
	}

	flags := ParseFlags(args)
	if flags.Auto {
		guarded := false
		if r.Guarded != nil {
			guarded = r.Guarded(ctx, dir, env)
		} else {
			guarded = defaultGuarded(ctx, goos, dir, env, execFn)
		}
		if guarded {
			return 0
		}
		flags.Quiet = true
		_, err := runReapCore(ctx, flags, goos, uid, pid, home, dir, env, nowFn, stderr, execFn, signalFn, sleepFn)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "reap: skipped (%v)\n", err)
		}
		return 0
	}

	code, err := runReapCore(ctx, flags, goos, uid, pid, home, dir, env, nowFn, stderr, execFn, signalFn, sleepFn)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "reap: %v\n", err)
		if code == 0 {
			return 1
		}
	}
	return code
}
