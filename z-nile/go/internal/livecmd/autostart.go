package livecmd

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/where"
	"znile/internal/wire"
)

const (
	startBudget  = 2 * time.Second
	logLimit     = 1 << 20 // daemon.log is moved to daemon.log.1 at this size
	writeOpsList = "register beat claim release gone stop emit app progress train-enqueue"
)

// writeOp reports whether op may start a daemon: the first write op does, a read op or a poke never does.
func writeOp(op string) bool {
	for _, w := range strings.Fields(writeOpsList) {
		if w == op {
			return true
		}
	}
	return false
}

// daemonEnv is the environment of a daemon an op starts, delegating to the single shared allowlist in where.DaemonEnv.
func daemonEnv(env []string) []string {
	return where.DaemonEnv(env)
}

// openLog opens <state>/daemon.log for appending, moving a log over logLimit to daemon.log.1 first.
func openLog(dir string) (*os.File, error) {
	p := filepath.Join(dir, "daemon.log")
	if st, err := os.Stat(p); err == nil && st.Size() > logLimit {
		os.Rename(p, p+".1")
	}
	return os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}

// drainWait is how long a client waits for a daemon that is exiting (it holds <state>/lock until it has finished) to let
// go: an upgrade drains for up to 6 s, so ten seconds cover it with room.
const drainWait = 10 * time.Second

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

func envLookup(env []string, key string) string {
	if env == nil {
		return os.Getenv(key)
	}
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):]
		}
	}
	return ""
}

func resolveAutostartTarget(self string, inTest bool, env []string, servePrefix []string) (bin string, prefix []string, err error) {
	if liveBin := envLookup(env, "ZN_LIVE_BIN"); liveBin != "" {
		if isTestBinary(liveBin) {
			return "", nil, fmt.Errorf("refusing live daemon autostart from .test ZN_LIVE_BIN %q", liveBin)
		}
		st, statErr := os.Stat(liveBin)
		if statErr != nil || !st.Mode().IsRegular() || st.Mode()&0o111 == 0 {
			return "", nil, fmt.Errorf("ZN_LIVE_BIN %q is not an executable regular file", liveBin)
		}
		return liveBin, nil, nil
	}
	if inTest || isTestBinary(self) {
		return "", nil, fmt.Errorf("refusing live daemon autostart from test binary %q without ZN_LIVE_BIN", self)
	}
	return self, servePrefix, nil
}

func autostartArgs(real, sockDir string, o *optsState, named bool, env []string, prefix []string) []string {
	args := append([]string{}, prefix...)
	args = append(args, "serve", "--dir", real, "--sock-dir", sockDir)
	if named {
		repoRoot := o.repoRoot
		if repoRoot == "" && o.owner {
			repoRoot = envLookup(env, "ZN_LIVE_ROOT")
		}
		for _, f := range [][2]string{{"lost-after", o.lostAfter}, {"idle-exit", o.idleExit}, {"tick-every", o.tickEvery},
			{"check-every", o.checkEvery}, {"pool-idle", o.poolIdle}, {"pool-scratch", o.poolScratch},
			{"bus-sync-every", o.busSyncEvery}, {"repo-root", repoRoot}} {
			if f[1] != "" {
				args = append(args, "--"+f[0], f[1])
			}
		}
		if o.poolMax > 0 {
			args = append(args, "--pool-max", strconv.Itoa(o.poolMax))
		}
		if o.poolPerKey > 0 {
			args = append(args, "--pool-per-key", strconv.Itoa(o.poolPerKey))
		}
	}
	return args
}

// autostartBudget returns how long autostart waits for a freshly started daemon to answer.
// It keeps startBudget (2s) as the floor and default: unset, empty, invalid, non-positive, or
// <= startBudget ZN_LIVE_CALL_BUDGET values all return startBudget. An explicit value > startBudget
// widens the wait (using last-entry-wins lookup when env is non-nil, matching os/exec.Cmd.Env).
func autostartBudget(env []string) time.Duration {
	var raw string
	if env == nil {
		raw = os.Getenv("ZN_LIVE_CALL_BUDGET")
	} else {
		raw = lookupEnvList(env, "ZN_LIVE_CALL_BUDGET")
	}
	if raw != "" {
		if d, err := time.ParseDuration(raw + "s"); err == nil && d > startBudget {
			return d
		}
	}
	return startBudget
}

// autostart returns a connection to this state directory's daemon, starting one when none answers. There is no start lock:
// the daemon's own instance lock (<state>/lock) lets exactly one `serve` live, and every loser exits at once. A client runs
// `serve` in a new session with stdin and stdout closed, stderr in daemon.log and the allowlisted environment, then
// dials every 10 ms for autostartBudget(env) (default 2s). When its serve exits while <state>/lock is still held (the winner of a race, still
// starting, or the old daemon draining), it keeps dialling for up to drainWait, and the moment the lock is free and nobody
// answers it starts one more. The daemon's flags come from the client's own only for a named state directory (tests).
func autostart(real string, o *optsState, named bool, opts Options) (net.Conn, error) {
	lock := filepath.Join(real, "lock")
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	env := opts.envList()
	bin, prefix, err := resolveAutostartTarget(self, testing.Testing(), env, opts.ServePrefix)
	if err != nil {
		return nil, err
	}
	sockDir, err := where.SocketDir(named, envLookup(env, "ZN_LIVE_SOCKDIR"))
	if err != nil {
		return nil, fmt.Errorf("no folder for the socket: %w", err)
	}
	args := autostartArgs(real, sockDir, o, named, env, prefix)
	logPath := filepath.Join(real, "daemon.log")
	budget := autostartBudget(env)
	for attempt := 0; attempt < 2; attempt++ {
		logf, err := openLog(real)
		if err != nil {
			return nil, fmt.Errorf("cannot open the daemon log: %w", err)
		}
		cmd := exec.Command(bin, args...)
		cmd.Env = daemonEnv(env)
		cmd.Stderr = logf
		cmd.Dir = "/"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		err = cmd.Start()
		logf.Close()
		if err != nil {
			return nil, err
		}
		exited := make(chan struct{})
		go func() { // owner: autostart; reaps the child so it never lingers as a zombie, and ends when it exits
			cmd.Wait()
			close(exited)
		}()
		deadline := time.Now().Add(budget)
		draining := false
		for {
			c, err := wire.Dial(where.ClientSocket(real), lock)
			if err == nil {
				return c, nil
			}
			if errors.Is(err, wire.ErrForeign) {
				return nil, err
			}
			if !draining {
				select {
				case <-exited:
					draining = true
					deadline = time.Now().Add(drainWait)
				default:
				}
			}
			if draining && !daemonAlive(lock) {
				break // nobody holds the lock and nobody answers: start one more
			}
			if time.Now().After(deadline) {
				if draining {
					return nil, fmt.Errorf("another daemon holds %s but does not answer (see %s)", lock, logPath)
				}
				return nil, fmt.Errorf("the daemon did not answer within %s (see %s)", budget, logPath)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if attempt == 1 {
			return nil, fmt.Errorf("the daemon exited at once (see %s)", logPath)
		}
	}
	return nil, errors.New("unreachable")
}

// daemonAlive reports whether some process holds the daemon's lock file (a shared, non-blocking flock that would block).
func daemonAlive(lock string) bool {
	f, err := os.Open(lock)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return true
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}
