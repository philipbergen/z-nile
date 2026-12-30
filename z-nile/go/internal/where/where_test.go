package where_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"znile/internal/live"
	"znile/internal/where"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMainCheckoutFromWorktreeAndSentinel(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	main := filepath.Join(root, "main")
	if err := os.MkdirAll(filepath.Join(main, ".git", "worktrees", "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(main, ".git", "worktrees", "w", "commondir"), "../..\n")
	wt := filepath.Join(main, ".worktree", "w")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(main, ".git", "worktrees", "w")+"\n")
	if err := os.MkdirAll(filepath.Join(wt, "z-nile", "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{main, wt, filepath.Join(wt, "z-nile", "go")} {
		got, err := where.StateDir("", "", from)
		if err != nil || got != filepath.Join(main, ".cache", "live") {
			t.Fatalf("from %s: %q, %v", from, got, err)
		}
	}
	fenced := filepath.Join(root, "fenced")
	write(t, filepath.Join(fenced, ".git"), "gitdir: /nonexistent/pickman-fence\n")
	if _, err := where.StateDir("", "", fenced); err == nil {
		t.Fatal("the fence's sentinel led to a checkout")
	}
	if got, _ := where.StateDir("", "/x/state", fenced); got != "/x/state" {
		t.Fatalf("env: %q", got)
	}
	if got, _ := where.StateDir("/y/state", "/x/state", fenced); got != "/y/state" {
		t.Fatalf("flag: %q", got)
	}
}

// AC12 (path part): the socket stays within sun_path for any state directory.
func TestSocketPathShort(t *testing.T) {
	t.Parallel()
	long := "/" + strings.Repeat("d", 200)
	if p := where.SocketPath(long); len(p) > 103 || filepath.Dir(p) != "/tmp" && len(p) > 100 {
		t.Fatalf("%d bytes: %s", len(p), p)
	}
	if a, b := where.SocketPath("/a"), where.SocketPath("/b"); a == b {
		t.Fatal("two directories share a socket")
	}
}

// F9 (AC4): permission denied is not death; pid 1 belongs to another user (or to us, as root) and lives.
func TestEPERMCountsAsAlive(t *testing.T) {
	t.Parallel()
	if !(where.OSProbe{}).Alive(1) {
		t.Fatal("pid 1 counted as dead")
	}
	if !(where.OSProbe{}).Alive(os.Getpid()) {
		t.Fatal("our own pid counted as dead")
	}
}

func TestProcsStartAndUnknown(t *testing.T) {
	t.Parallel()
	free := 0
	for pid := 99000; pid > 2 && free == 0; pid-- {
		if !(where.OSProbe{}).Alive(pid) {
			free = pid
		}
	}
	m, err := (where.OSProbe{}).Procs([]int{os.Getpid(), free})
	if err != nil {
		t.Fatal(err)
	}
	if p := m[os.Getpid()]; p.Start == "" || p.Zombie {
		t.Fatalf("own process: %+v", p)
	}
	if _, ok := m[free]; ok {
		t.Fatal("an unknown pid was reported")
	}
}

// F9 (AC12): an existing state directory with a looser mode is chmodded to 0700.
func TestPrepareChmodsLooseDir(t *testing.T) {
	t.Parallel()
	d := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := where.Prepare(d); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(d); st.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
}

// F9 (AC12): the /tmp fallback is for a long TMPDIR, not a long state directory.
// serial: changes the process's environment (t.Setenv)
func TestSocketFallsBackToTmpForLongTMPDIR(t *testing.T) {
	t.Setenv("TMPDIR", "/"+strings.Repeat("t", 110))
	if p := where.SocketPath("/some/state"); filepath.Dir(p) != "/tmp" {
		t.Fatalf("%s", p)
	}
	t.Setenv("TMPDIR", "/short")
	if p := where.SocketPath("/" + strings.Repeat("d", 300)); filepath.Dir(p) != "/short" {
		t.Fatalf("a long state directory moved the socket: %s", p)
	}
}

// The macOS kernel table agrees with ps about a live process and a zombie.
func TestProcsKernelTableAgreesWithPs(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	me := os.Getpid()
	got, err := where.OSProbe{}.Procs([]int{me, 1999999})
	if err != nil {
		t.Fatal(err)
	}
	p, ok := got[me]
	if !ok || p.Zombie {
		t.Fatalf("own process: %+v %v", p, ok)
	}
	if _, ok := got[1999999]; ok {
		t.Fatal("a pid that does not exist was found")
	}
	out, err := exec.Command("ps", "-o", "lstart=", "-p", fmt.Sprint(me)).Output()
	if err != nil {
		t.Skipf("ps: %v", err)
	}
	psStart, err := time.ParseInLocation("Mon Jan _2 15:04:05 2006", strings.TrimSpace(string(out)), time.Local)
	if err != nil {
		t.Fatal(err)
	}
	sec, _, _ := strings.Cut(p.Start, ".")
	var s int64
	fmt.Sscan(sec, &s)
	if d := s - psStart.Unix(); d < -1 || d > 1 {
		t.Fatalf("start %s vs ps %s", p.Start, psStart)
	}
	// a child that ended and was not reaped is a zombie
	c := exec.Command("true")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Wait()
	var z bool
	for i := 0; i < 100 && !z; i++ {
		time.Sleep(10 * time.Millisecond)
		m, err := where.OSProbe{}.Procs([]int{c.Process.Pid})
		z = err == nil && m[c.Process.Pid].Zombie
	}
	if !z {
		t.Fatal("an ended, unreaped child is not a zombie")
	}
}

// F2: the kernel reader and the ps fallback give the same start moment for the same process (within a second), which
// live.StartSecs reads from either spelling.
func TestKernelAndPsReadersAgree(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	me := os.Getpid()
	k, err := where.SysctlProcs([]int{me})
	if err != nil {
		t.Fatal(err)
	}
	p, err := where.PsProcs([]int{me})
	if err != nil {
		t.Skipf("ps cannot run here: %v", err)
	}
	ks, ok1 := live.StartSecs(k[me].Start)
	ps, ok2 := live.StartSecs(p[me].Start)
	if !ok1 || !ok2 || ks-ps > 1 || ps-ks > 1 {
		t.Fatalf("kernel %q (%v) and ps %q (%v) disagree", k[me].Start, ks, p[me].Start, ps)
	}
}

// F1b: the default state directory's socket folder does not depend on TMPDIR, is the user's own, and keeps any state
// directory's socket within the length limit; a named state directory (a test's) keeps it in the current TMPDIR.
// serial: changes the process's environment (t.Setenv)
func TestStableSocketDirIgnoresTMPDIR(t *testing.T) {
	t.Setenv("TMPDIR", "/private/starters/deleted/tmp")
	d, err := where.SocketDir(false, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(d, "starters") || !filepath.IsAbs(d) {
		t.Fatalf("the default rule followed TMPDIR: %s", d)
	}
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		t.Fatalf("%s: %v", d, err)
	}
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("getconf", "DARWIN_USER_TEMP_DIR").Output()
		if err != nil || filepath.Clean(strings.TrimSpace(string(out))) != d {
			t.Fatalf("not the user temp folder: %s vs %q (%v)", d, out, err)
		}
	}
	long := "/" + strings.Repeat("d", 200)
	p := where.SocketPathIn(d, long)
	if len(p) > 103 {
		t.Fatalf("%d bytes: %s", len(p), p)
	}
	t.Logf("default socket folder on this machine: %s (a socket path is %d bytes)", d, len(where.SocketPathIn(d, "/x")))
	if got, _ := where.SocketDir(true, ""); got != os.TempDir() {
		t.Fatalf("a named state directory: %s, want the current TMPDIR", got)
	}
	if got, _ := where.SocketDir(true, "stable"); got != d {
		t.Fatalf("the test switch 'stable': %s", got)
	}
	if got, _ := where.SocketDir(false, "/some/dir"); got != "/some/dir" {
		t.Fatalf("the test switch folder: %s", got)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestIsDefaultDirFromSlash(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	liveDir := filepath.Join(repo, ".cache", "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// cwd == "/" is outside any checkout; IsDefaultDir must fall back to MainCheckout(filepath.Dir(dir)).
	if !where.IsDefaultDir(liveDir, "/") {
		t.Fatalf("IsDefaultDir(%q, %q) = false, want true", liveDir, "/")
	}
	namedDir := filepath.Join(t.TempDir(), "custom-live")
	if err := os.MkdirAll(namedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if where.IsDefaultDir(namedDir, "/") {
		t.Fatalf("IsDefaultDir(%q, %q) = true, want false", namedDir, "/")
	}
}

// serial: changes the process's environment (t.Setenv)
func TestIsDefaultDirCacheSentinelEdgeCases(t *testing.T) {
	t.Setenv("ZN_LIVE_ROOT", "")
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Main repo with .cache/.git fence sentinel and .cache/live.
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git", "worktrees", "w"), 0o755); err != nil {
		t.Fatal(err)
	}
	liveDir := filepath.Join(repo, ".cache", "live")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n")

	// Symlink to repo/.cache/live.
	symLive := filepath.Join(base, "sym-live")
	if err := os.Symlink(liveDir, symLive); err != nil {
		t.Fatal(err)
	}

	// Linked worktree with its own .cache/live and sentinel.
	wt := filepath.Join(repo, ".worktree", "w")
	write(t, filepath.Join(repo, ".git", "worktrees", "w", "commondir"), "../..\n")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(repo, ".git", "worktrees", "w")+"\n")
	wtLive := filepath.Join(wt, ".cache", "live")
	if err := os.MkdirAll(wtLive, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n")

	// Non-default paths.
	customInCache := filepath.Join(repo, ".cache", "custom-live")
	otherLive := filepath.Join(repo, "other", "live")
	for _, d := range []string{customInCache, otherLive} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(repo, "other", ".git"), "gitdir: /nonexistent/pickman-fence\n")

	// Fenced root whose own .git is a sentinel.
	fenced := filepath.Join(base, "fenced")
	fencedLive := filepath.Join(fenced, ".cache", "live")
	if err := os.MkdirAll(fencedLive, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(fenced, ".git"), "gitdir: /nonexistent/pickman-fence\n")
	write(t, filepath.Join(fenced, ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n")

	// Outer repo subdirectory with its own .cache/.git sentinel.
	subLive := filepath.Join(repo, "sub", ".cache", "live")
	if err := os.MkdirAll(subLive, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, "sub", ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n")

	// Real nested git repo at outer/.cache (must NOT be bypassed).
	nestedOuter := filepath.Join(base, "nested-outer")
	if err := os.MkdirAll(filepath.Join(nestedOuter, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	nestedLive := filepath.Join(nestedOuter, ".cache", "live")
	if err := os.MkdirAll(nestedLive, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(nestedOuter, ".cache", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := where.MainCheckout(filepath.Dir(liveDir)); err != where.ErrNoRepo {
		t.Fatalf("MainCheckout(.cache) = %v, want ErrNoRepo", err)
	}

	checks := []struct {
		name string
		dir  string
		want bool
	}{
		{"default with sentinel", liveDir, true},
		{"symlink to default with sentinel", symLive, true},
		{"linked worktree .cache/live", wtLive, false},
		{"repo/.cache/custom-live", customInCache, false},
		{"repo/other/live with sentinel", otherLive, false},
		{"fenced root .cache/live", fencedLive, false},
		{"outer repo sub/.cache/live", subLive, false},
		{"real nested repo at .cache", nestedLive, false},
	}
	for _, c := range checks {
		if got := where.IsDefaultDir(c.dir, "/"); got != c.want {
			t.Errorf("%s: IsDefaultDir(%q, \"/\") = %v, want %v", c.name, c.dir, got, c.want)
		}
	}
}

func TestDaemonEnv(t *testing.T) {
	t.Parallel()
	in := []string{
		"PATH=/usr/bin",
		"HOME=/tmp/h",
		"LC_ALL=C",
		"ZN_DISPATCH=1",
		"ZN_POOL_MAX_WORKERS=24",
		"TMPDIR=/tmp/x",
		"PICKMAN_FENCE_SPECS=1",
		"GIT_CEILING_DIRECTORIES=/tmp",
		"GIT_CONFIG_KEY_0=protocol.allow",
		"GIT_CONFIG_VALUE_0=never",
	}
	got := where.DaemonEnv(in)
	joined := "\n" + strings.Join(got, "\n") + "\n"
	for _, want := range []string{"PATH=/usr/bin", "HOME=/tmp/h", "LC_ALL=C", "ZN_POOL_MAX_WORKERS=24", "PICKMAN_FENCE_SPECS=1", "GIT_CEILING_DIRECTORIES=/tmp", "GIT_CONFIG_KEY_0=protocol.allow", "GIT_CONFIG_VALUE_0=never", "ZN_LIVE_BUS_SYNC=off"} {
		if !strings.Contains(joined, "\n"+want+"\n") {
			t.Fatalf("DaemonEnv missing %q in %v", want, got)
		}
	}
	for _, drop := range []string{"ZN_DISPATCH=1", "TMPDIR=/tmp/x"} {
		if strings.Contains(joined, "\n"+drop+"\n") {
			t.Fatalf("DaemonEnv leaked %q in %v", drop, got)
		}
	}
	explicit := where.DaemonEnv([]string{"PICKMAN_FENCE_SPECS=1", "ZN_LIVE_BUS_SYNC=on"})
	if strings.Contains(strings.Join(explicit, "\n"), "ZN_LIVE_BUS_SYNC=off") {
		t.Fatalf("DaemonEnv overwrote explicit ZN_LIVE_BUS_SYNC: %v", explicit)
	}
}
