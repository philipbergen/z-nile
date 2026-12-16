package guardutil

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/live"
	"znile/internal/where"
	"znile/internal/wire"
)

var (
	workerLabelRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	assignedWorkerRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@:/-]*$`)
	wrapperProcs     = map[string]bool{
		"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true,
		"ksh": true, "lune": true, "zn": true, "env": true, "perl": true,
		"timeout": true, "script": true, "python": true, "python3": true, "ps": true,
	}
	sharedProcs = []string{
		"tmux", "screen", "login", "sshd", "terminal", "iterm", "zellij",
		"ghostty", "kitty", "alacritty", "wezterm", "konsole", "xterm",
		"gnome-terminal", "launchd", "systemd", "init",
	}
)

// BeatWorkerLive sends a best-effort silent worker heartbeat to the live daemon when ZN_LIVE is not "off".
func BeatWorkerLive(ctx context.Context, env Env) {
	if env.SkipBeat {
		return
	}
	if cli.EnvLookup(env.Environ, "ZN_LIVE") == "off" {
		return
	}
	if ctx != nil && ctx.Err() != nil {
		return
	}
	req, ok := buildBeatRequest(env.Environ)
	if !ok {
		return
	}
	stateDir, err := where.StateDir("", cli.EnvLookup(env.Environ, "ZN_LIVE_DIR"), env.RepoRoot)
	if err != nil {
		return
	}
	realDir, err := where.RealPath(stateDir)
	if err != nil {
		return
	}
	sock := liveSocketPath(realDir, env.Environ)
	lock := filepath.Join(realDir, "lock")
	conn, err := wire.Dial(sock, lock)
	if err != nil {
		return
	}
	_, _ = wire.Call(conn, req, 2*time.Second, nil)
}

func liveSocketPath(realDir string, environ []string) string {
	if b, err := os.ReadFile(filepath.Join(realDir, "socket")); err == nil && len(b) > 0 {
		return strings.TrimSpace(string(b))
	}
	d, err := where.SocketDir(false, cli.EnvLookup(environ, "ZN_LIVE_SOCKDIR"))
	if err != nil {
		d = os.TempDir()
	}
	return where.SocketPathIn(d, realDir)
}

func buildBeatRequest(environ []string) (live.Request, bool) {
	if assigned := AssignedWorker(environ); assigned != "" {
		return live.Request{Op: "beat", Worker: assigned}, true
	}
	cliName, pid, _ := WorkerIdentity(environ)
	if pid == 0 {
		return live.Request{}, false
	}
	return live.Request{Op: "beat", CLI: cliName, PID: pid}, true
}

// WorkerIdentity returns the CLI this session is and the pid of its process: the nearest ancestor that is the CLI, or ZN_WORKER_PID, the
// owner's word for one terminal. pid is 0 when the session is not a worker (a step of ./zn dispatch, no CLI named, no process to watch);
// shared then names the process several terminals share, when that is why.
func WorkerIdentity(environ []string) (cliName string, pid int, shared string) {
	if cli.EnvLookup(environ, "ZN_DISPATCH") != "" {
		return "", 0, ""
	}
	cliName, problem := CLIOf("", EnvMap(environ))
	if problem != "" || !workerLabelRe.MatchString(cliName) {
		return "", 0, ""
	}
	if raw := cli.EnvLookup(environ, "ZN_WORKER_PID"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 2 {
			return cliName, 0, ""
		}
		return cliName, n, ""
	}
	pid, shared = pickWorkerPID(ancestorChain(), cliName)
	if shared != "" || pid < 2 {
		return cliName, 0, shared
	}
	return cliName, pid, ""
}

// AssignedWorker returns the worker id a dispatching worker handed this session (ZN_WORKER), "" when it is none or not a plain id.
func AssignedWorker(environ []string) string {
	id := cli.EnvLookup(environ, "ZN_WORKER")
	if len(id) > 128 || !assignedWorkerRe.MatchString(id) {
		return ""
	}
	return id
}

type procEntry struct {
	pid  int
	name string
}

func ancestorChain() []procEntry {
	out := make([]procEntry, 0, 12)
	pid := os.Getppid()
	for i := 0; i < 12 && pid > 1; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, "ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid))
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		b, err := cmd.Output()
		cancel()
		if err != nil {
			break
		}
		line := strings.TrimSpace(string(b))
		sp := strings.IndexAny(line, " \t")
		if sp <= 0 {
			break
		}
		parentStr := strings.TrimSpace(line[:sp])
		name := strings.TrimSpace(line[sp:])
		parent, err := strconv.Atoi(parentStr)
		if err != nil || name == "" {
			break
		}
		out = append(out, procEntry{pid: pid, name: name})
		pid = parent
	}
	return out
}

func procBase(name string) string {
	if idx := strings.LastIndexByte(name, '/'); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.TrimPrefix(strings.ToLower(name), "-")
}

func pickWorkerPID(chain []procEntry, cliName string) (int, string) {
	for _, p := range chain {
		base := procBase(p.name)
		if base == cliName || strings.Contains(base, cliName) {
			return p.pid, ""
		}
	}
	for _, p := range chain {
		base := procBase(p.name)
		if !wrapperProcs[base] {
			for _, shared := range sharedProcs {
				if strings.HasPrefix(base, shared) {
					return 0, p.name
				}
			}
			return p.pid, ""
		}
	}
	return 0, ""
}
