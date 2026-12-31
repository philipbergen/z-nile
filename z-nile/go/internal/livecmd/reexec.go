package livecmd

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	envInheritLockFD = "ZN_LIVE_INHERIT_LOCK_FD"
	envInheritHTTPFD = "ZN_LIVE_INHERIT_HTTP_FD"
)

// appState is the minimal HTTP server state carried across syscall.Exec; it never holds owner tokens or owner env.
type appState struct {
	Serving bool
	Port    int
	Page    string
}

// classifyBinaryChange reports whether the serving binary changed on disk and whether it is safe to exec into it.
func classifyBinaryChange(first, cur os.FileInfo, statErr error) (replaced, execOK bool, reason string) {
	if statErr == nil && cur != nil && os.SameFile(first, cur) && cur.ModTime().Equal(first.ModTime()) && cur.Size() == first.Size() {
		return false, false, ""
	}
	if statErr != nil {
		return true, false, statErr.Error()
	}
	if cur == nil {
		return true, false, "missing file info"
	}
	if !cur.Mode().IsRegular() {
		return true, false, "not a regular file"
	}
	if cur.Mode()&0o111 == 0 {
		return true, false, "not executable"
	}
	if cur.Size() <= 0 {
		return true, false, "empty file"
	}
	return true, true, ""
}

// reexecArgs builds the argv for in-place exec, preserving the serve prefix and flags, normalizing path flags, and
// replacing HTTP flags with the current appState.
func reexecArgs(self string, origArgs, servePrefix []string, stateDir, sockDir, repoRoot, poolScratch string, hs appState) []string {
	argv := make([]string, 0, len(origArgs)+len(servePrefix)+6)
	argv = append(argv, self)
	argv = append(argv, servePrefix...)
	argv = append(argv, "serve")

	rest := []string{}
	if len(origArgs) > 1 {
		rest = origArgs[1:]
		for i, a := range rest {
			if a == "serve" {
				rest = rest[i+1:]
				break
			}
		}
	}

	absMap := map[string]string{
		"dir":          stateDir,
		"sock-dir":     sockDir,
		"repo-root":    repoRoot,
		"pool-scratch": poolScratch,
	}

	seenDir := false
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if arg == "--" {
			continue
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			argv = append(argv, arg)
			continue
		}
		trimmed := strings.TrimPrefix(arg, "--")
		prefix := "--"
		if trimmed == arg {
			trimmed = strings.TrimPrefix(arg, "-")
			prefix = "-"
		}
		name, _, hasEq := strings.Cut(trimmed, "=")
		switch name {
		case "http":
			continue
		case "port", "page":
			if !hasEq && i+1 < len(rest) {
				i++
			}
			continue
		case "dir":
			seenDir = true
		}
		if norm, ok := absMap[name]; ok && norm != "" {
			if hasEq {
				argv = append(argv, prefix+name+"="+norm)
			} else if i+1 < len(rest) {
				argv = append(argv, arg, norm)
				i++
			} else {
				argv = append(argv, arg)
			}
			continue
		}
		argv = append(argv, arg)
	}

	if !seenDir && stateDir != "" {
		argv = append(argv, "--dir", stateDir)
	}

	if hs.Serving {
		argv = append(argv, "--http")
		if hs.Port > 0 {
			argv = append(argv, "--port", strconv.Itoa(hs.Port))
		}
		if hs.Page != "" {
			argv = append(argv, "--page", hs.Page)
		}
	}
	return argv
}

// reexecEnv returns a copy of env without stale ZN_LIVE_INHERIT_* entries, appending valid lock/HTTP FDs (>= 3).
func reexecEnv(env []string, lockFD, httpFD int) []string {
	out := make([]string, 0, len(env)+2)
	lockPrefix := envInheritLockFD + "="
	httpPrefix := envInheritHTTPFD + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, lockPrefix) || strings.HasPrefix(kv, httpPrefix) {
			continue
		}
		out = append(out, kv)
	}
	if lockFD >= 3 {
		out = append(out, lockPrefix+strconv.Itoa(lockFD))
	}
	if httpFD >= 3 {
		out = append(out, httpPrefix+strconv.Itoa(httpFD))
	}
	return out
}

func clearCloexec(fd uintptr) error {
	_, _, e := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_SETFD, 0)
	if e != 0 {
		return e
	}
	return nil
}

func setCloexec(fd uintptr) error {
	_, _, e := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_SETFD, syscall.FD_CLOEXEC)
	if e != 0 {
		return e
	}
	return nil
}

func dupListenerFD(ln net.Listener) (int, error) {
	tcpLn, ok := ln.(*net.TCPListener)
	if !ok {
		return -1, errors.New("listener is not *net.TCPListener")
	}
	raw, err := tcpLn.SyscallConn()
	if err != nil {
		return -1, err
	}
	dupFD := -1
	var fcntlErr error
	if err := raw.Control(func(fd uintptr) {
		r, _, e := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_DUPFD_CLOEXEC, 3)
		if e != 0 {
			fcntlErr = e
			return
		}
		dupFD = int(r)
	}); err != nil {
		return -1, err
	}
	if fcntlErr != nil {
		return -1, fcntlErr
	}
	return dupFD, nil
}

func takeInheritedLock(lockPath string) (*os.File, bool) {
	raw := os.Getenv(envInheritLockFD)
	_ = os.Unsetenv(envInheritLockFD)
	if raw == "" {
		return nil, false
	}
	fd, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || fd < 3 {
		return nil, false
	}
	_ = setCloexec(uintptr(fd))
	var fdSt syscall.Stat_t
	if err := syscall.Fstat(fd, &fdSt); err != nil {
		return nil, false
	}
	if fdSt.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil, false
	}
	pathSt, err := os.Stat(lockPath)
	if err != nil {
		return nil, false
	}
	pathSys, ok := pathSt.Sys().(*syscall.Stat_t)
	if !ok || uint64(fdSt.Dev) != uint64(pathSys.Dev) || uint64(fdSt.Ino) != uint64(pathSys.Ino) {
		return nil, false
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, false
	}
	return os.NewFile(uintptr(fd), lockPath), true
}

func takeInheritedHTTP(wantPort int) net.Listener {
	raw := os.Getenv(envInheritHTTPFD)
	_ = os.Unsetenv(envInheritHTTPFD)
	if raw == "" {
		return nil
	}
	fd, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || fd < 3 {
		return nil
	}
	_ = setCloexec(uintptr(fd))
	f := os.NewFile(uintptr(fd), "inherited-http")
	if f == nil {
		return nil
	}
	ln, err := net.FileListener(f)
	_ = f.Close()
	if err != nil {
		return nil
	}
	tcpLn, ok := ln.(*net.TCPListener)
	if !ok {
		_ = ln.Close()
		return nil
	}
	addr, ok := tcpLn.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) || addr.Port <= 0 || (wantPort > 0 && addr.Port != wantPort) {
		_ = ln.Close()
		return nil
	}
	return tcpLn
}

func cleanupExitFiles(stateDir, sock string) {
	if stateDir != "" {
		_ = os.Remove(filepath.Join(stateDir, "http"))
	}
	if sock != "" {
		_ = os.Remove(sock)
	}
}

func execReplace(bin string, argv, env []string) error {
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		err = syscall.Exec(bin, argv, env)
		if !errors.Is(err, syscall.ETXTBSY) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
	return err
}
