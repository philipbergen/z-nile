package testpool

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"znile/internal/proc"
)

// CanAutostartDefault reports whether a cold client may autostart the default shared daemon without creating a sandbox-crippled daemon.
func CanAutostartDefault(outerConfined func() bool, probeSandbox func() bool) bool {
	if outerConfined != nil && outerConfined() {
		return false
	}
	if probeSandbox == nil {
		return false
	}
	return probeSandbox()
}

// SweepSandbox enforces the parent-EPERM interlock and stops then kills every signalable in-sandbox process except selfPID.
func SweepSandbox(anchorPID, selfPID int, listPIDs func() ([]int, error), sigFn proc.SignalFunc) (int, error) {
	if anchorPID <= 1 || selfPID <= 1 || anchorPID == selfPID {
		return 0, fmt.Errorf("testpool: invalid sweep anchor=%d self=%d", anchorPID, selfPID)
	}
	if err := proc.ProbePIDWith(sigFn, anchorPID); !errors.Is(err, syscall.EPERM) {
		return 0, fmt.Errorf("testpool: sweep interlock refused (anchor %d probe returned %v, want EPERM)", anchorPID, err)
	}
	if listPIDs == nil {
		return 0, errors.New("testpool: sweep listPIDs is nil")
	}
	gone := map[int]bool{}
	for pass := 0; pass < 50; pass++ {
		if sigFn == nil {
			reapChildren()
		}
		pids, err := listPIDs()
		if err != nil {
			return len(gone), err
		}
		var found []int
		for _, pid := range pids {
			if pid <= 1 || pid == selfPID || pid == anchorPID {
				continue
			}
			if proc.ProbePIDWith(sigFn, pid) == nil {
				found = append(found, pid)
			}
		}
		if len(found) == 0 {
			return len(gone), nil
		}
		if sigFn == nil {
			time.Sleep(25 * time.Millisecond)
			reapChildren()
			var live []int
			for _, pid := range found {
				if proc.ProbePIDWith(nil, pid) == nil {
					live = append(live, pid)
				}
			}
			found = live
			if len(found) == 0 {
				return len(gone), nil
			}
		}
		for _, pid := range found {
			_ = proc.SignalPIDWith(sigFn, pid, syscall.SIGSTOP)
		}
		for _, pid := range found {
			_ = proc.SignalPIDWith(sigFn, pid, syscall.SIGKILL)
			gone[pid] = true
		}
		if sigFn == nil {
			time.Sleep(25 * time.Millisecond)
		}
	}
	return len(gone), errors.New("testpool: processes keep appearing during sandbox sweep")
}

// SelectEPERMAnchor chooses a live outside-sandbox EPERM anchor for pipe-EOF cleanup (handling SIGKILL reparenting of znlive).
func SelectEPERMAnchor(parentPID, selfPID int, listPIDs func() ([]int, error), sigFn proc.SignalFunc) (int, bool, error) {
	if parentPID > 1 && parentPID != selfPID && errors.Is(proc.ProbePIDWith(sigFn, parentPID), syscall.EPERM) {
		return parentPID, true, nil
	}
	if listPIDs == nil {
		return 0, false, errors.New("testpool: SelectEPERMAnchor listPIDs is nil")
	}
	pids, err := listPIDs()
	if err != nil {
		return 0, false, err
	}
	others := 0
	for _, pid := range pids {
		if pid <= 1 || pid == selfPID || pid == parentPID {
			continue
		}
		others++
		if errors.Is(proc.ProbePIDWith(sigFn, pid), syscall.EPERM) {
			return pid, true, nil
		}
	}
	if others == 0 {
		return 0, false, nil
	}
	return 0, false, errors.New("testpool: no EPERM anchor found among same-UID processes")
}

type workerRequest struct {
	ReqID    string   `json:"req_id"`
	Cwd      string   `json:"cwd,omitempty"`
	Command  []string `json:"command,omitempty"`
	Env      []string `json:"env,omitempty"`
	CPULimit int      `json:"cpu_limit,omitempty"`
	Cancel   bool     `json:"cancel,omitempty"`
}

type workerMessage struct {
	ReqID      string `json:"req_id"`
	Stream     string `json:"stream,omitempty"`
	DataB64    string `json:"data_b64,omitempty"`
	Done       bool   `json:"done,omitempty"`
	ExitCode   int    `json:"exit_code,omitempty"`
	Swept      int    `json:"swept,omitempty"`
	SweepError string `json:"sweep_error,omitempty"`
}

type stringListFlag []string

func (s *stringListFlag) String() string { return strings.Join(*s, ",") }
func (s *stringListFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// RunExec lowers RLIMIT_CPU (never raising an existing lower limit) and execs the requested command.
func RunExec(args []string, stderr io.Writer) int {
	if stderr == nil {
		stderr = io.Discard
	}
	fs := flag.NewFlagSet("test-exec", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var cpu int
	fs.IntVar(&cpu, "cpu", 0, "CPU time limit in seconds")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cmdArgs := fs.Args()
	if len(cmdArgs) == 0 {
		fmt.Fprintln(stderr, "usage: znlive test-exec [--cpu N] -- <command> [args...]")
		return 2
	}
	if cpu > 0 {
		var rl syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil {
			fmt.Fprintf(stderr, "test-exec: getrlimit RLIMIT_CPU: %v\n", err)
			return 1
		}
		want := uint64(cpu)
		if rl.Cur >= math.MaxInt64 || rl.Cur > want { // RLIM_INFINITY is the largest signed value on Darwin, the largest unsigned on Linux
			rl.Cur = want
		}
		if rl.Max >= math.MaxInt64 || rl.Max > want {
			rl.Max = want
		}
		if err := syscall.Setrlimit(syscall.RLIMIT_CPU, &rl); err != nil {
			fmt.Fprintf(stderr, "test-exec: setrlimit RLIMIT_CPU: %v\n", err)
			return 1
		}
	}
	bin := cmdArgs[0]
	if !strings.Contains(bin, "/") {
		found, err := exec.LookPath(bin)
		if err != nil {
			fmt.Fprintf(stderr, "test-exec: %v\n", err)
			return 127
		}
		bin = found
	}
	if err := syscall.Exec(bin, cmdArgs, os.Environ()); err != nil {
		fmt.Fprintf(stderr, "test-exec: exec %s: %v\n", bin, err)
		return 126
	}
	return 0
}

// RunWorker is the production test-worker entry point; it enforces the parent-EPERM sandbox interlock at startup before reading stdin.
func RunWorker(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runWorkerEntry(args, stdin, stdout, stderr, workerOS{getppid: os.Getppid, probe: proc.ProbePID})
}

// workerOS is what the worker's start reads from the system: its parent, and the probe of the parent. A test passes
// fakes and a recording sweep, so no test of the startup refusals sends a real signal (final-review-001 F9).
type workerOS struct {
	getppid func() int
	probe   func(pid int) error
	sweep   func(parentPID, selfPID int) (int, error)
}

func runWorkerEntry(args []string, stdin io.Reader, stdout, stderr io.Writer, sys workerOS) int {
	if stderr == nil {
		stderr = io.Discard
	}
	fs := flag.NewFlagSet("test-worker", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var kind, scratchRoot, execBin string
	var parentPID int
	var execPrefix stringListFlag
	fs.StringVar(&kind, "kind", "", "pool kind (spec|signal)")
	fs.StringVar(&scratchRoot, "scratch", "", "worker scratch directory")
	fs.IntVar(&parentPID, "parent-pid", 0, "daemon parent pid outside sandbox")
	fs.StringVar(&execBin, "exec-bin", "", "binary path for test-exec")
	fs.Var(&execPrefix, "exec-prefix", "subcommand prefix before test-exec (repeatable)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if (kind != KindSpec && kind != KindSignal) || scratchRoot == "" || parentPID <= 1 {
		fmt.Fprintln(stderr, "test-worker: requires --kind spec|signal, --scratch <dir>, and --parent-pid > 1")
		return 70
	}
	if ppid := sys.getppid(); ppid != parentPID {
		fmt.Fprintf(stderr, "test-worker: parent pid mismatch (ppid=%d want=%d); refusing unjailed start\n", ppid, parentPID)
		return 70
	}
	probeErr := sys.probe(parentPID)
	confined := errors.Is(probeErr, syscall.EPERM)
	if !confined {
		fmt.Fprintf(stderr, "test-worker: parent pid %d is not EPERM-confined (%v); refusing unjailed start\n", parentPID, probeErr)
		return 70
	}
	sweep := sys.sweep
	if sweep == nil {
		sweep = confinedSweep(confined)
	}
	return RunWorkerWith(WorkerConfig{
		Kind:        kind,
		ScratchRoot: scratchRoot,
		ParentPID:   parentPID,
		ExecBin:     execBin,
		ExecPrefix:  execPrefix,
		Stdin:       stdin,
		Stdout:      stdout,
		Stderr:      stderr,
		Sweep:       sweep,
	})
}

// confinedSweep is the worker's real sweep, built only by the start that probed its parent: it signals nothing unless
// that probe found the parent EPERM-confined, and it looks for another anchor only once the parent is gone (the worker
// was reparented), never while the parent answers. A worker run outside a jail keeps its parent signalable, so its
// sweep refuses at SweepSandbox's interlock even when a check before it is broken (final-review-001 F9).
func confinedSweep(confined bool) func(parentPID, selfPID int) (int, error) {
	return func(parentPID, selfPID int) (int, error) {
		if !confined {
			return 0, errors.New("testpool: sweep refused: the worker's start did not find its parent EPERM-confined")
		}
		if os.Getppid() == parentPID {
			return SweepSandbox(parentPID, selfPID, listUIDPIDs, nil)
		}
		anchor, needSweep, err := SelectEPERMAnchor(parentPID, selfPID, listUIDPIDs, nil)
		if err != nil || !needSweep {
			return 0, err
		}
		return SweepSandbox(anchor, selfPID, listUIDPIDs, nil)
	}
}

// RunWorkerWith runs the persistent JSON request loop for a pre-jailed worker using cfg.
func RunWorkerWith(cfg WorkerConfig) int {
	if cfg.Stdin == nil {
		cfg.Stdin = os.Stdin
	}
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = io.Discard
	}
	var writeMu sync.Mutex
	sendMsg := func(msg workerMessage) error {
		b, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err = cfg.Stdout.Write(append(b, '\n'))
		return err
	}

	var activeMu sync.Mutex
	activeReqID := ""
	var activeCancel func()
	stdinClosed := false

	reqCh := make(chan workerRequest, 4)
	readerDone := make(chan struct{})
	go func() { // owner: RunWorkerWith; ends when stdin reaches EOF
		defer close(readerDone)
		defer close(reqCh)
		br := bufio.NewReaderSize(cfg.Stdin, 1<<16)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 {
				var req workerRequest
				if json.Unmarshal(line, &req) == nil {
					if req.Cancel {
						activeMu.Lock()
						if activeCancel != nil && (req.ReqID == "" || req.ReqID == activeReqID) {
							activeCancel()
						}
						activeMu.Unlock()
					} else {
						reqCh <- req
					}
				}
			}
			if err != nil {
				activeMu.Lock()
				stdinClosed = true
				if activeCancel != nil {
					activeCancel()
				}
				activeMu.Unlock()
				return
			}
		}
	}()

	for req := range reqCh {
		res := runOneWorkerRequest(cfg, req, sendMsg, &activeMu, &activeReqID, &activeCancel)
		activeMu.Lock()
		closed := stdinClosed
		activeMu.Unlock()
		if closed {
			break
		}
		if err := sendMsg(res); err != nil {
			break
		}
	}
	<-readerDone

	// Pipe-EOF lifeline cleanup (covers SIGKILL of znlive where test-worker is reparented to PID 1).
	// A nil Sweep sends no signal: only RunWorker's start, after its probe, builds the real one (confinedSweep).
	if cfg.Sweep != nil {
		_, _ = cfg.Sweep(cfg.ParentPID, os.Getpid())
	}
	return 0
}

func runOneWorkerRequest(
	cfg WorkerConfig,
	req workerRequest,
	sendMsg func(workerMessage) error,
	activeMu *sync.Mutex,
	activeReqID *string,
	activeCancel *func(),
) workerMessage {
	if len(req.Command) == 0 {
		return workerMessage{ReqID: req.ReqID, Done: true, ExitCode: 2}
	}
	var cmd *exec.Cmd
	if req.CPULimit > 0 && cfg.ExecBin != "" {
		argv := append([]string{}, cfg.ExecPrefix...)
		argv = append(argv, "test-exec", "--cpu", strconv.Itoa(req.CPULimit), "--")
		argv = append(argv, req.Command...)
		cmd = exec.Command(cfg.ExecBin, argv...)
	} else {
		cmd = exec.Command(req.Command[0], req.Command[1:]...)
	}
	cmd.Dir = req.Cwd
	cmd.Env = req.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	outR, outW, err := os.Pipe()
	if err != nil {
		return workerMessage{ReqID: req.ReqID, Done: true, ExitCode: 1, SweepError: err.Error()}
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		return workerMessage{ReqID: req.ReqID, Done: true, ExitCode: 1, SweepError: err.Error()}
	}
	cmd.Stdout = outW
	cmd.Stderr = errW
	if err := cmd.Start(); err != nil {
		_ = outR.Close()
		_ = outW.Close()
		_ = errR.Close()
		_ = errW.Close()
		_ = sendMsg(workerMessage{
			ReqID:   req.ReqID,
			Stream:  "stderr",
			DataB64: base64.StdEncoding.EncodeToString([]byte(err.Error() + "\n")),
		})
		return workerMessage{ReqID: req.ReqID, Done: true, ExitCode: 127}
	}
	_ = outW.Close()
	_ = errW.Close()
	childPID := cmd.Process.Pid

	var killOnce sync.Once
	killChild := func() {
		killOnce.Do(func() {
			if childPID > 1 {
				_ = proc.KillGroup(childPID, 100*time.Millisecond)
			}
		})
	}

	activeMu.Lock()
	*activeReqID = req.ReqID
	*activeCancel = killChild
	activeMu.Unlock()

	var pipeWG sync.WaitGroup
	streamPipe := func(streamName string, r *os.File) {
		defer pipeWG.Done()
		buf := make([]byte, 16384)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				_ = sendMsg(workerMessage{
					ReqID:   req.ReqID,
					Stream:  streamName,
					DataB64: base64.StdEncoding.EncodeToString(buf[:n]),
				})
			}
			if rerr != nil {
				return
			}
		}
	}
	pipeWG.Add(2)
	go streamPipe("stdout", outR) // owner: runOneWorkerRequest; ends when child and swept descendants close stdout or outR is closed
	go streamPipe("stderr", errR) // owner: runOneWorkerRequest; ends when child and swept descendants close stderr or errR is closed

	waitErr := cmd.Wait()

	activeMu.Lock()
	*activeReqID = ""
	*activeCancel = nil
	activeMu.Unlock()

	exitCode := 0
	if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
				exitCode = 128 + int(ws.Signal())
			} else {
				exitCode = ee.ExitCode()
			}
		} else {
			exitCode = 1
		}
	}

	if childPID > 1 {
		_ = proc.KillGroup(childPID, 50*time.Millisecond)
	}

	var swept int
	var sweepErr error
	if cfg.Sweep != nil {
		swept, sweepErr = cfg.Sweep(cfg.ParentPID, os.Getpid())
	} else {
		sweepErr = errors.New("testpool: no sweep configured; the worker is recycled")
	}

	pipesDone := make(chan struct{})
	go func() { // owner: runOneWorkerRequest; ends when stdout/stderr reader goroutines finish
		pipeWG.Wait()
		close(pipesDone)
	}()
	select {
	case <-pipesDone:
	case <-time.After(250 * time.Millisecond):
		_ = outR.Close()
		_ = errR.Close()
		<-pipesDone
	}
	_ = outR.Close()
	_ = errR.Close()
	errStr := ""
	if sweepErr != nil {
		errStr = sweepErr.Error()
	}
	return workerMessage{
		ReqID:      req.ReqID,
		Done:       true,
		ExitCode:   exitCode,
		Swept:      swept,
		SweepError: errStr,
	}
}
