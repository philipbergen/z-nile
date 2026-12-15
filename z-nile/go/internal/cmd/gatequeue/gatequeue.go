// Package gatequeue implements the machine-wide exclusive gate queue CLI matching gatequeue.pl and ./zn gate-queue.
package gatequeue

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"znile/internal/proc"
)

// DefaultWait is the default wait timeout in seconds when ZN_GATE_WAIT is unset or invalid.
const DefaultWait = 1800

// MaxWait is the maximum wait timeout in seconds (one day).
const MaxWait = 86400

// DefaultStill is the default interval in seconds between "still waiting" lines.
const DefaultStill = 60

// ExitNotStarted is the exit code returned when another gate holds the lock and waiting gives up or is disabled.
const ExitNotStarted = proc.ExitLockHeld

// ExitStarterGone is the exit code returned when the starter process exits while waiting or holding the lock.
const ExitStarterGone = proc.ExitStarterGone

// ExitUsage is the exit code returned on invalid CLI flags or missing command arguments.
const ExitUsage = 2

// ParsedArgs holds validated flags and command arguments for gate-queue.
type ParsedArgs struct {
	Dir      string
	Mode     string
	Checkout string
	List     bool
	PrintDir bool
	Command  []string
}

// HolderInfo holds the parsed and validated description of a lock holder or waiter record.
type HolderInfo struct {
	Text  string
	PID   int
	Valid bool
}

// Options configures dependency-injected I/O, host metadata, and hooks for Run.
type Options struct {
	Dir          string
	Env          []string
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	GOOS         string
	UID          int
	PID          int
	Now          func() time.Time
	Location     *time.Location
	PIDAlive     func(int) bool
	IsAncestor   func(holderPID int) bool
	StarterGone  func() bool
	PollInterval time.Duration
	Signals      <-chan os.Signal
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

func isWord(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

// ParseArgs validates gate-queue arguments, defaulting bare invocation to --list.
func ParseArgs(args []string) (ParsedArgs, error) {
	p := ParsedArgs{Mode: "unknown"}
	if len(args) == 0 {
		p.List = true
		return p, nil
	}
	for i := 0; i < len(args); {
		a := args[i]
		i++
		switch a {
		case "--dir":
			if i >= len(args) {
				return ParsedArgs{}, errors.New("--dir needs a folder")
			}
			p.Dir = args[i]
			i++
		case "--mode":
			if i >= len(args) {
				return ParsedArgs{}, errors.New("--mode needs a value")
			}
			p.Mode = args[i]
			i++
		case "--checkout":
			if i >= len(args) {
				return ParsedArgs{}, errors.New("--checkout needs a path")
			}
			p.Checkout = args[i]
			i++
		case "--list":
			p.List = true
		case "--print-dir":
			p.PrintDir = true
		case "--":
			p.Command = append([]string(nil), args[i:]...)
			i = len(args)
		default:
			return ParsedArgs{}, fmt.Errorf("unknown argument %s", a)
		}
	}
	if !p.PrintDir && !p.List && len(p.Command) == 0 {
		return ParsedArgs{}, errors.New("no command (usage: gate-queue [--dir D] [--mode M] [--checkout C] -- command...)")
	}
	return p, nil
}

// DefaultDir returns the per-user default gate queue folder for the given OS and UID.
func DefaultDir(goos string, uid int) string {
	base := "/tmp"
	if goos == "darwin" {
		base = "/private/tmp"
	}
	return fmt.Sprintf("%s/pickman-gate-queue-%d", base, uid)
}

// FormatRecord formats a single tab-separated holder/waiter metadata line.
func FormatRecord(pid int, checkout, mode string, since int64) string {
	return fmt.Sprintf("pid=%d\tcheckout=%s\tmode=%s\tsince=%d\n", pid, checkout, mode, since)
}

func defaultPIDAlive(pid int) bool {
	return pid > 0 && proc.ProbePID(pid) == nil
}

// DescribeLine parses and validates one lock or waiter record line against live PID probing.
func DescribeLine(line string, pidAlive func(int) bool, loc *time.Location) HolderInfo {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return HolderInfo{}
	}
	fields := make(map[string]string, 4)
	for _, part := range strings.Split(line, "\t") {
		k, v, ok := strings.Cut(part, "=")
		if ok && isWord(k) {
			fields[k] = v
		}
	}
	pidRaw, ok := fields["pid"]
	if !ok || !isDigits(pidRaw) {
		return HolderInfo{}
	}
	pid, err := strconv.Atoi(pidRaw)
	if err != nil || pid <= 0 {
		return HolderInfo{}
	}
	alive := pidAlive
	if alive == nil {
		alive = defaultPIDAlive
	}
	if !alive(pid) {
		return HolderInfo{}
	}
	checkout, ok := fields["checkout"]
	if !ok {
		checkout = "?"
	}
	mode, ok := fields["mode"]
	if !ok {
		mode = "?"
	}
	var since int64
	if rawSince, ok := fields["since"]; ok {
		if n, err := strconv.ParseInt(rawSince, 10, 64); err == nil {
			since = n
		}
	}
	if loc == nil {
		loc = time.Local
	}
	when := time.Unix(since, 0).In(loc).Format("2006-01-02 15:04:05 MST")
	return HolderInfo{
		Text:  fmt.Sprintf("pid %d, checkout %s, mode %s, since %s", pid, checkout, mode, when),
		PID:   pid,
		Valid: true,
	}
}

// ParseWaitEnv parses ZN_GATE_WAIT seconds, clamping to [0, MaxWait] or falling back to DefaultWait.
func ParseWaitEnv(raw string) int {
	if !isDigits(raw) {
		return DefaultWait
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n > MaxWait {
		return MaxWait
	}
	return n
}

// ParseStillEnv parses ZN_GATE_STILL seconds, requiring a positive integer or falling back to DefaultStill.
func ParseStillEnv(raw string) int {
	if !isDigits(raw) || strings.HasPrefix(raw, "0") {
		return DefaultStill
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return DefaultStill
	}
	return n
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

func prepareDirs(dir string, uid int, stderr io.Writer) bool {
	for _, d := range []string{dir, filepath.Join(dir, "waiting")} {
		info, err := os.Lstat(d)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				_, _ = fmt.Fprintf(stderr, "gate: %s is not a plain folder; refusing to queue\n", d)
				return false
			}
		} else if errors.Is(err, os.ErrNotExist) {
			if mkErr := os.Mkdir(d, 0o700); mkErr != nil {
				info2, err2 := os.Lstat(d)
				if err2 != nil || info2.Mode()&os.ModeSymlink != 0 || !info2.IsDir() {
					_, _ = fmt.Fprintf(stderr, "gate: cannot make %s: %v\n", d, mkErr)
					return false
				}
				info = info2
			} else {
				info, err = os.Lstat(d)
				if err != nil {
					_, _ = fmt.Fprintf(stderr, "gate: cannot make %s: %v\n", d, err)
					return false
				}
			}
		} else {
			_, _ = fmt.Fprintf(stderr, "gate: cannot make %s: %v\n", d, err)
			return false
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != uint32(uid) {
			_, _ = fmt.Fprintf(stderr, "gate: %s belongs to another user; refusing to queue\n", d)
			return false
		}
		_ = os.Chmod(d, 0o700)
	}
	return true
}

func isWouldBlock(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
}

func readFirstLine(f *os.File) string {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	if n <= 0 {
		return ""
	}
	line, _, _ := strings.Cut(string(buf[:n]), "\n")
	return line
}

func readLockHolder(lockPath string, pidAlive func(int) bool, loc *time.Location) HolderInfo {
	f, err := os.OpenFile(lockPath, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return HolderInfo{}
	}
	defer f.Close()
	return DescribeLine(readFirstLine(f), pidAlive, loc)
}

func listWaiters(dir string, pidAlive func(int) bool, loc *time.Location) []string {
	waitDir := filepath.Join(dir, "waiting")
	entries, err := os.ReadDir(waitDir)
	if err != nil {
		return nil
	}
	var names []string
	for _, ent := range entries {
		if isDigits(ent.Name()) {
			names = append(names, ent.Name())
		}
	}
	sort.Strings(names)
	var out []string
	for _, name := range names {
		p := filepath.Join(waitDir, name)
		f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			continue
		}
		ferr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if ferr == nil {
			_ = os.Remove(p)
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			continue
		}
		if isWouldBlock(ferr) {
			info := DescribeLine(readFirstLine(f), pidAlive, loc)
			if info.Valid {
				out = append(out, info.Text)
			}
		}
		_ = f.Close()
	}
	return out
}

func defaultIsAncestor(want int, selfPID int, env []string) bool {
	if want <= 0 {
		return false
	}
	if envLookup(env, "ZN_GATE_HOLDER_PID") == strconv.Itoa(want) {
		return true
	}
	p := selfPID
	for i := 0; i < 64; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		out, err := exec.CommandContext(ctx, "ps", "-o", "ppid=", "-p", strconv.Itoa(p)).Output()
		cancel()
		if err != nil {
			return false
		}
		raw := strings.TrimSpace(string(out))
		if !isDigits(raw) {
			return false
		}
		up, err := strconv.Atoi(raw)
		if err != nil || up <= 1 {
			return false
		}
		if up == want {
			return true
		}
		p = up
	}
	return false
}

func openWaiterFile(wpath, record string) (*os.File, error) {
	var wf *os.File
	for attempt := 0; attempt < 3; attempt++ {
		f, err := os.OpenFile(wpath, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return nil, err
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			_ = f.Close()
			return nil, err
		}
		fi, err1 := f.Stat()
		pi, err2 := os.Stat(wpath)
		if err1 == nil && err2 == nil && os.SameFile(fi, pi) {
			wf = f
			break
		}
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
	if wf == nil {
		return nil, fmt.Errorf("cannot stabilize waiter file %s", wpath)
	}
	if _, err := wf.Seek(0, io.SeekStart); err != nil {
		_ = syscall.Flock(int(wf.Fd()), syscall.LOCK_UN)
		_ = wf.Close()
		return nil, err
	}
	if err := wf.Truncate(0); err != nil {
		_ = syscall.Flock(int(wf.Fd()), syscall.LOCK_UN)
		_ = wf.Close()
		return nil, err
	}
	if _, err := wf.WriteString(record); err != nil {
		_ = syscall.Flock(int(wf.Fd()), syscall.LOCK_UN)
		_ = wf.Close()
		return nil, err
	}
	return wf, nil
}

func exitCodeFromState(state *os.ProcessState) int {
	if state == nil {
		return 1
	}
	if ws, ok := state.Sys().(syscall.WaitStatus); ok {
		if ws.Signaled() {
			return 128 + int(ws.Signal())
		}
		return ws.ExitStatus()
	}
	return state.ExitCode()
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

// Run executes the gate-queue CLI command and returns the resulting exit status.
func Run(ctx context.Context, args []string, opts Options) int {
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
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	uid := opts.UID
	if uid == 0 {
		uid = os.Getuid()
	}
	pid := opts.PID
	if pid <= 0 {
		pid = os.Getpid()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	loc := opts.Location
	if loc == nil {
		loc = time.Local
	}
	var env []string
	if opts.Env == nil {
		env = os.Environ()
	} else {
		env = append([]string(nil), opts.Env...)
	}

	parsed, err := ParseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "gate: %v\n", err)
		return ExitUsage
	}

	dir := parsed.Dir
	if dir == "" {
		dir = envLookup(env, "ZN_GATE_QUEUE_DIR")
	}
	if dir == "" {
		dir = DefaultDir(goos, uid)
	}
	if parsed.PrintDir {
		_, _ = fmt.Fprintf(stdout, "%s\n", dir)
		return 0
	}

	checkout := parsed.Checkout
	if checkout == "" {
		baseDir := opts.Dir
		if baseDir == "" {
			baseDir, _ = os.Getwd()
		}
		if realDir, err := filepath.EvalSymlinks(baseDir); err == nil {
			checkout = realDir
		} else {
			checkout = baseDir
		}
	}

	if !prepareDirs(dir, uid, stderr) {
		return 1
	}

	lockPath := filepath.Join(dir, "lock")
	if parsed.List {
		lock, err := proc.AcquireLock(ctx, lockPath, proc.LockOptions{Wait: 0})
		if err == nil {
			_ = lock.Release()
			_, _ = io.WriteString(stdout, "no gate is running\n")
			return 0
		}
		var le *proc.LockError
		if errors.As(err, &le) && errors.Is(err, proc.ErrLockHeld) {
			info := DescribeLine(le.Holder, opts.PIDAlive, loc)
			desc := "holder unknown"
			if info.Valid {
				desc = info.Text
			}
			_, _ = fmt.Fprintf(stdout, "running: %s\n", desc)
			for _, w := range listWaiters(dir, opts.PIDAlive, loc) {
				_, _ = fmt.Fprintf(stdout, "waiting: %s\n", w)
			}
			return 0
		}
		_, _ = fmt.Fprintf(stderr, "gate: %v\n", err)
		return 1
	}

	if dir != DefaultDir(goos, uid) {
		_, _ = fmt.Fprintf(stderr, "gate: queue folder overridden: %s\n", dir)
	}

	waitSec := ParseWaitEnv(envLookup(env, "ZN_GATE_WAIT"))
	stillSec := ParseStillEnv(envLookup(env, "ZN_GATE_STILL"))
	recordLine := FormatRecord(pid, checkout, parsed.Mode, nowFn().Unix())
	holderMeta := strings.TrimSuffix(recordLine, "\n")

	origPPID := os.Getppid()
	starterGone := func() bool {
		return os.Getppid() != origPPID || (opts.StarterGone != nil && opts.StarterGone())
	}

	waitCtx, cancelWait := context.WithCancel(ctx)
	defer cancelWait()

	var sigCh <-chan os.Signal
	if opts.Signals != nil {
		sigCh = opts.Signals
	} else {
		ch := make(chan os.Signal, 4)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(ch)
		sigCh = ch
	}

	var (
		sigMu     sync.Mutex
		childPID  int
		signalled int
	)
	getSignalled := func() int {
		sigMu.Lock()
		s := signalled
		sigMu.Unlock()
		return s
	}
	stopSig := make(chan struct{})
	sigDone := make(chan struct{})
	go func() {
		defer close(sigDone)
		for {
			select {
			case s := <-sigCh:
				ss, ok := s.(syscall.Signal)
				if !ok {
					continue
				}
				sigMu.Lock()
				if childPID > 0 {
					_ = proc.SignalPID(childPID, ss)
					sigMu.Unlock()
					continue
				}
				if signalled == 0 {
					signalled = int(ss)
				}
				sigMu.Unlock()
				cancelWait()
			case <-stopSig:
				return
			}
		}
	}()
	defer func() {
		close(stopSig)
		<-sigDone
	}()

	lock, err := proc.AcquireLock(waitCtx, lockPath, proc.LockOptions{
		Wait:   0,
		Holder: holderMeta,
	})
	if err != nil {
		var le *proc.LockError
		if !errors.As(err, &le) || !errors.Is(err, proc.ErrLockHeld) {
			if sig := getSignalled(); sig > 0 {
				return 128 + sig
			}
			_, _ = fmt.Fprintf(stderr, "gate: %v\n", err)
			return 1
		}
		hInfo := DescribeLine(le.Holder, opts.PIDAlive, loc)
		who := "holder unknown (it has not written who it is yet)"
		holderPID := 0
		if hInfo.Valid {
			who = hInfo.Text
			holderPID = hInfo.PID
		}
		isAnc := opts.IsAncestor
		if isAnc == nil {
			isAnc = func(h int) bool { return defaultIsAncestor(h, pid, env) }
		}
		if holderPID > 0 && isAnc(holderPID) {
			_, _ = fmt.Fprintf(stderr, "gate: not started: the gate holding the machine (%s) is an ancestor of this one, so waiting would never end (a gate run by a gate must have ZN_MEASURED set)\n", who)
			return 1
		}
		if waitSec == 0 {
			_, _ = fmt.Fprintf(stderr, "gate: not started: another gate holds this machine (%s); ZN_GATE_WAIT=0 means do not wait; run it again when it ends (./zn gate-queue shows who runs and who waits)\n", who)
			return ExitNotStarted
		}
		_, _ = fmt.Fprintf(stderr, "gate: waiting for another gate on this machine: %s\n", who)

		wpath := filepath.Join(dir, "waiting", strconv.Itoa(pid))
		wf, werr := openWaiterFile(wpath, recordLine)
		if werr != nil {
			_, _ = fmt.Fprintf(stderr, "gate: cannot open %s: %v\n", wpath, werr)
			return 1
		}
		cleanupWaiter := func() {
			if wf == nil {
				return
			}
			_ = os.Remove(wpath)
			_ = syscall.Flock(int(wf.Fd()), syscall.LOCK_UN)
			_ = wf.Close()
			wf = nil
		}
		defer cleanupWaiter()

		poll := opts.PollInterval
		if poll <= 0 {
			poll = 100 * time.Millisecond
		}
		t0 := nowFn()
		lastStill := t0
		for {
			if sig := getSignalled(); sig > 0 {
				cleanupWaiter()
				return 128 + sig
			}
			if starterGone() {
				cleanupWaiter()
				_, _ = io.WriteString(stderr, "gate: not started: the process that started it is gone\n")
				return ExitStarterGone
			}
			left := time.Duration(waitSec)*time.Second - nowFn().Sub(t0)
			if left <= 0 {
				break
			}
			slice := time.Second
			if left < slice {
				slice = left
			}
			var aerr error
			lock, aerr = proc.AcquireLock(waitCtx, lockPath, proc.LockOptions{
				Wait:         slice,
				PollInterval: poll,
				Holder:       holderMeta,
				StarterGone:  starterGone,
			})
			if aerr == nil {
				break
			}
			if sig := getSignalled(); sig > 0 {
				cleanupWaiter()
				return 128 + sig
			}
			if errors.Is(aerr, proc.ErrStarterGone) {
				cleanupWaiter()
				_, _ = io.WriteString(stderr, "gate: not started: the process that started it is gone\n")
				return ExitStarterGone
			}
			var ale *proc.LockError
			if errors.As(aerr, &ale) && errors.Is(aerr, proc.ErrLockHeld) {
				if nowFn().Sub(lastStill) >= time.Duration(stillSec)*time.Second {
					lastStill = nowFn()
					wi := DescribeLine(ale.Holder, opts.PIDAlive, loc)
					wdesc := "holder unknown (it has not written who it is yet)"
					if wi.Valid {
						wdesc = wi.Text
					}
					_, _ = fmt.Fprintf(stderr, "gate: still waiting %d s (%s)\n", int(nowFn().Sub(t0).Seconds()), wdesc)
				}
				continue
			}
			cleanupWaiter()
			_, _ = fmt.Fprintf(stderr, "gate: %v\n", aerr)
			return 1
		}
		cleanupWaiter()
		if lock == nil {
			cur := readLockHolder(lockPath, opts.PIDAlive, loc)
			nowWho := "holder unknown (it has not written who it is yet)"
			if cur.Valid {
				nowWho = cur.Text
			}
			_, _ = fmt.Fprintf(stderr, "gate: not started: gave up after %d s waiting for another gate on this machine (%s); ZN_GATE_WAIT=%d; run it again when it ends (./zn gate-queue shows who runs and who waits)\n", int(nowFn().Sub(t0).Seconds()), nowWho, waitSec)
			return ExitNotStarted
		}
		_, _ = fmt.Fprintf(stderr, "gate: proceeding after waiting %d s\n", int(nowFn().Sub(t0).Seconds()))
	}
	defer lock.Release()

	if sig := getSignalled(); sig > 0 {
		return 128 + sig
	}

	childEnv := setEnv(env, "ZN_GATE_HOLDER_PID", strconv.Itoa(pid))
	baseDir := opts.Dir
	if baseDir == "" {
		baseDir, _ = os.Getwd()
	}
	resolvedPath, rerr := resolveCommand(parsed.Command[0], baseDir, envLookup(childEnv, "PATH"))
	if rerr != nil {
		if sig := getSignalled(); sig > 0 {
			return 128 + sig
		}
		_, _ = fmt.Fprintf(stderr, "gate: cannot run %s: %v\n", parsed.Command[0], rerr)
		return 127
	}
	cmd := exec.Command(resolvedPath, parsed.Command[1:]...)
	cmd.Args[0] = parsed.Command[0]
	cmd.Dir = opts.Dir
	cmd.Env = childEnv
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	sigMu.Lock()
	if signalled > 0 {
		sig := signalled
		sigMu.Unlock()
		return 128 + sig
	}
	startErr := cmd.Start()
	if startErr == nil {
		childPID = cmd.Process.Pid
	}
	sigMu.Unlock()
	if startErr != nil {
		_, _ = fmt.Fprintf(stderr, "gate: cannot run %s: %v\n", parsed.Command[0], startErr)
		return 127
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	holdPoll := 200 * time.Millisecond
	if opts.PollInterval > 0 && opts.PollInterval < holdPoll {
		holdPoll = opts.PollInterval
	}
	ticker := time.NewTicker(holdPoll)
	defer ticker.Stop()

	for {
		select {
		case <-waitCh:
			sigMu.Lock()
			childPID = 0
			sigMu.Unlock()
			return exitCodeFromState(cmd.ProcessState)
		case <-ticker.C:
			if starterGone() {
				_ = proc.SignalPID(cmd.Process.Pid, syscall.SIGTERM)
				graceTimer := time.NewTimer(10 * time.Second)
				select {
				case <-waitCh:
					graceTimer.Stop()
				case <-graceTimer.C:
					_ = proc.SignalPID(cmd.Process.Pid, syscall.SIGKILL)
					<-waitCh
				}
				sigMu.Lock()
				childPID = 0
				sigMu.Unlock()
				_, _ = io.WriteString(stderr, "gate: the process that started it is gone: the command was stopped\n")
				return ExitStarterGone
			}
		}
	}
}
