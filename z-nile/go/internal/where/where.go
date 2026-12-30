// Package where finds the state directory, the socket and the processes the live layer talks about.
package where

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"znile/internal/live"
	"znile/internal/proc"
)

// ErrNoRepo is returned when no main checkout can be found from the folder.
var ErrNoRepo = errors.New("not inside a repository's main or linked checkout")

// StateDir returns the state directory: flag, else env, else <main checkout>/.cache/live found by walking up from cwd.
func StateDir(flag, env, cwd string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	if env != "" {
		return filepath.Abs(env)
	}
	main, err := MainCheckout(cwd)
	if err != nil {
		return "", err
	}
	return filepath.Join(main, ".cache", "live"), nil
}

// MainCheckout walks up from cwd to the first .git. A folder is the main checkout's. A gitdir: file leads through
// that folder's commondir file to the main checkout. Anything else is ErrNoRepo. No git process is started.
func MainCheckout(cwd string) (string, error) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	for {
		g := filepath.Join(dir, ".git")
		st, err := os.Lstat(g)
		switch {
		case err == nil && st.IsDir():
			return dir, nil
		case err == nil && st.Mode().IsRegular():
			return mainFromFile(g)
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", ErrNoRepo
		}
		dir = up
	}
}

func mainFromFile(g string) (string, error) {
	b, err := os.ReadFile(g)
	if err != nil {
		return "", err
	}
	gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return "", ErrNoRepo
	}
	gd = strings.TrimSpace(gd)
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(filepath.Dir(g), gd)
	}
	cb, err := os.ReadFile(filepath.Join(gd, "commondir"))
	if err != nil {
		return "", ErrNoRepo
	}
	common := strings.TrimSpace(string(cb))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gd, common)
	}
	return filepath.Dir(filepath.Clean(common)), nil
}

// Prepare creates the state directory (mode 0700) and returns its real path.
func Prepare(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

// SocketPath is <tmp>/zl-<uid>-<h>.sock in the current TMPDIR (SocketPathIn), h being 12 hex of the sha256 of the state
// directory's real path; /tmp when the first is over 100 bytes.
func SocketPath(realDir string) string { return SocketPathIn(os.TempDir(), realDir) }

// SocketFitsIn reports whether a daemon's socket can live in the folder dir, that is whether SocketPathIn keeps it there
// instead of falling back to /tmp.
func SocketFitsIn(dir string) bool {
	return filepath.Dir(SocketPathIn(dir, "")) == filepath.Clean(dir)
}

// SocketPathIn is the socket's path in the folder dir (the same /tmp fallback for a path over 100 bytes).
func SocketPathIn(dir, realDir string) string {
	sum := sha256.Sum256([]byte(realDir))
	name := fmt.Sprintf("zl-%d-%s.sock", os.Getuid(), hex.EncodeToString(sum[:])[:12])
	p := filepath.Join(dir, name)
	if len(p) > 100 {
		p = filepath.Join("/tmp", name)
	}
	return p
}

var (
	stableOnce sync.Once
	stableDir  string
	stableErr  error
)

// StableDir is the folder of the default state directory's socket, which does not depend on the process that asks: on
// macOS the user's temp folder (confstr _CS_DARWIN_USER_TEMP_DIR, which `getconf DARWIN_USER_TEMP_DIR` prints; asked
// once, from a process that sets no TMPDIR), elsewhere /tmp/zl-<uid>, made 0700 and refused when it belongs to another
// user or is open to others.
func StableDir() (string, error) {
	stableOnce.Do(func() { stableDir, stableErr = stableDirNow() })
	return stableDir, stableErr
}

func stableDirNow() (string, error) {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("getconf", "DARWIN_USER_TEMP_DIR")
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		out, err := cmd.Output()
		d := filepath.Clean(strings.TrimSpace(string(out)))
		if err == nil && filepath.IsAbs(d) && d != "/" {
			return d, nil
		}
	}
	d := filepath.Join("/tmp", fmt.Sprintf("zl-%d", os.Getuid()))
	if err := os.Mkdir(d, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	st, err := os.Lstat(d)
	if err != nil {
		return "", err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || !ok || int(sys.Uid) != os.Getuid() || st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s is not a private folder of this user (mode %v): remove it", d, st.Mode())
	}
	return d, nil
}

// SocketDir is the folder the socket goes in. A test names it with override (a folder, or "stable" to force the default
// rule; ZN_LIVE_SOCKDIR is for tests only). A named state directory (not the default one: see IsDefaultDir; specs and tests
// use their own) keeps its socket in the current TMPDIR, where a spec jail can create it; the default state directory, the
// main checkout's, uses StableDir whoever starts the daemon and however the directory was spelled.
func SocketDir(named bool, override string) (string, error) {
	switch {
	case override == "stable":
		return StableDir()
	case override != "":
		return override, nil
	case named:
		return os.TempDir(), nil
	}
	return StableDir()
}

// ClientSocket is the path in <state>/socket, which a client with another TMPDIR still finds, else the default rule's.
func ClientSocket(realDir string) string {
	if b, err := os.ReadFile(filepath.Join(realDir, "socket")); err == nil && len(b) > 0 {
		return strings.TrimSpace(string(b))
	}
	d, err := SocketDir(false, os.Getenv("ZN_LIVE_SOCKDIR"))
	if err != nil {
		d = os.TempDir()
	}
	return SocketPathIn(d, realDir)
}

// OSProbe looks at real processes: signal 0 for liveness, ps for start times.
type OSProbe struct{}

// Alive reports whether the pid exists; permission denied counts as alive.
func (OSProbe) Alive(pid int) bool {
	err := proc.ProbePID(pid)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Procs asks the kernel (macOS) or ps about the pids in one call: the start time and whether the process is a zombie. A pid ps does not
// know is absent. An error means ps itself could not run.
func (OSProbe) Procs(pids []int) (map[int]live.Proc, error) {
	if len(pids) == 0 {
		return nil, nil
	}
	if res, err := sysctlProcs(pids); err == nil { // macOS: no process to start, and it works inside a sandbox
		return res, nil
	}
	return psProcs(pids)
}

// psProcs asks ps about the pids in one call.
func psProcs(pids []int) (map[int]live.Proc, error) {
	list := make([]string, len(pids))
	for i, p := range pids {
		list[i] = strconv.Itoa(p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "pid=,stat=,lstart=", "-p", strings.Join(list, ",")).Output()
	var ee *exec.ExitError
	if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1) { // ps exits 1 when some pid is unknown
		return nil, fmt.Errorf("ps: %w", err)
	}
	res := map[int]live.Proc{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		if p, err := strconv.Atoi(f[0]); err == nil {
			res[p] = live.Proc{Start: strings.Join(f[2:], " "), Zombie: strings.HasPrefix(f[1], "Z")}
		}
	}
	return res, nil
}

// RealPath is p made absolute with its symlinks resolved, also when p does not exist yet: the nearest existing parent is
// resolved and the rest appended.
func RealPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rest := ""
	for cur := abs; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest), nil
		}
		up := filepath.Dir(cur)
		if up == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = up
	}
}

// DaemonEnv filters env to the allowlist a newly autostarted znlive daemon inherits:
// PATH, HOME, USER, LOGNAME, LANG, TZ, LC_*, ZN_LIVE_BUS_SYNC, ZN_POOL_MAX_WORKERS, and active spec/git fence variables.
// When any spec-fence variable is present and ZN_LIVE_BUS_SYNC is unset, it injects ZN_LIVE_BUS_SYNC=off.
func DaemonEnv(env []string) []string {
	out := make([]string, 0, len(env))
	hasFence := false
	hasBusSync := false
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "PATH", "HOME", "USER", "LOGNAME", "LANG", "TZ", "ZN_POOL_MAX_WORKERS",
			"GIT_CEILING_DIRECTORIES", "GIT_ALLOW_PROTOCOL",
			"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_COUNT":
			out = append(out, kv)
		case "ZN_LIVE_BUS_SYNC":
			hasBusSync = true
			out = append(out, kv)
		case "ZN_SPEC_FENCE":
			hasFence = true
			out = append(out, kv)
		default:
			if strings.HasPrefix(name, "LC_") ||
				strings.HasPrefix(name, "GIT_CONFIG_KEY_") ||
				strings.HasPrefix(name, "GIT_CONFIG_VALUE_") {
				out = append(out, kv)
			} else if strings.HasPrefix(name, "PICKMAN_FENCE_") {
				hasFence = true
				out = append(out, kv)
			}
		}
	}
	if hasFence && !hasBusSync {
		out = append(out, "ZN_LIVE_BUS_SYNC=off")
	}
	return out
}

// IsDefaultDir reports whether dir (symlinks resolved) is the default state directory: <root>/.cache/live, where root is
// ZN_LIVE_ROOT when that is set (`./zn live` sets it to its own checkout's main checkout), else the main checkout of the
// repository around cwd, falling back to the main checkout around dir's parent when cwd is outside any checkout (e.g., "/"
// in an autostarted daemon). Everything else is a named state directory (a test's). Client and daemon decide the same way.
func IsDefaultDir(dir, cwd string) bool {
	a, err1 := RealPath(dir)
	if err1 != nil {
		return false
	}
	root := os.Getenv("ZN_LIVE_ROOT")
	if root == "" {
		var err error
		if root, err = MainCheckout(cwd); err != nil {
			parent := filepath.Dir(a)
			if root, err = MainCheckout(parent); err != nil {
				if root, err = MainCheckout(filepath.Dir(parent)); err != nil {
					return false
				}
			}
		}
	}
	b, err2 := RealPath(filepath.Join(root, ".cache", "live"))
	return err2 == nil && a == b
}
