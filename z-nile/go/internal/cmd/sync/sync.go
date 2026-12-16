// Package sync brings origin/main into a checkout: `zn sync` fast-forwards the main checkout and renews what it shows, and merges into a
// worktree; `zn sync --fetch` only updates origin/main.
package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/reap"
	"znile/internal/cmd/stateutil"
)

// Options are what a caller replaces of the steps around the fetch and the merge; nil is the real one. When one of the four of the page
// and the facts is given, each of the four runs by itself; when none is, one read of the tracker serves them all.
type Options struct {
	ReapAuto         func(ctx context.Context, env guardutil.Env)
	SpawnBoard       func(ctx context.Context, env guardutil.Env, mainRoot string) error
	BoardHTML        func(ctx context.Context, env guardutil.Env, mainRoot string) error
	RefreshApprovals func(ctx context.Context, env guardutil.Env, mainRoot string) error
	RefreshThemes    func(ctx context.Context, env guardutil.Env, mainRoot, commit string) error
	RefreshUnits     func(ctx context.Context, env guardutil.Env, mainRoot, commit string) error
}

// Run executes `zn sync [--fetch | --sync-board]` in env and returns the exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	return RunWithOptions(ctx, env, args, Options{})
}

// RunWithOptions is Run with steps replaced.
func RunWithOptions(ctx context.Context, env guardutil.Env, args []string, opts Options) int {
	env = env.Normalized()
	if env.Environ == nil {
		env.Environ = os.Environ()
	}
	_, flags := cli.ParseFlags(args, nil)
	fetchOnly := len(flags["--fetch"]) > 0
	syncBoard := len(flags["--sync-board"]) > 0
	boardOnly := len(flags["--board-only"]) > 0
	if boardOnly && (fetchOnly || syncBoard) {
		return stateutil.WriteErr(env.Stderr, "sync", stateutil.CLIFail("--board-only cannot be combined with --fetch or --sync-board"))
	}
	if fetchOnly && syncBoard {
		return stateutil.WriteErr(env.Stderr, "sync", stateutil.CLIFail("--fetch cannot be combined with --sync-board"))
	}
	if err := run(ctx, env, fetchOnly, syncBoard, boardOnly, opts); err != nil {
		return stateutil.WriteErr(env.Stderr, "sync", err)
	}
	return 0
}

func run(ctx context.Context, env guardutil.Env, fetchOnly, syncBoard, boardOnly bool, opts Options) error {
	if boardOnly {
		return runBoardOnly(ctx, env, opts)
	}
	if opts.ReapAuto == nil {
		opts.ReapAuto = reapAuto
	}
	opts.ReapAuto(ctx, env)
	if _, err := stateutil.MustGit(ctx, env, "fetch", "--quiet", "origin", "main"); err != nil {
		return err
	}
	if !fetchOnly {
		if err := bring(ctx, env, syncBoard, opts); err != nil {
			return err
		}
	}
	short, err := stateutil.MustGit(ctx, env, "rev-parse", "--short", "origin/main")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(env.Stdout, "synced to %s\n", short)
	return err
}

func runBoardOnly(ctx context.Context, env guardutil.Env, opts Options) error {
	top, err := stateutil.MustGit(ctx, env, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	mainRoot, err := cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	if err != nil {
		return err
	}
	if top != mainRoot {
		return stateutil.CLIFail("--board-only only runs in the main checkout")
	}
	cacheDir := filepath.Join(mainRoot, ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}
	lockPath := filepath.Join(cacheDir, "sync-board.lock")
	f, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if ferr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); ferr != nil {
		if errors.Is(ferr, syscall.EWOULDBLOCK) || errors.Is(ferr, syscall.EAGAIN) {
			return nil
		}
		return ferr
	}
	refresh(ctx, env, mainRoot, opts)
	return nil
}

func cleanDetachEnv(environ []string, starterPID int) []string {
	cleanEnv := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if strings.HasPrefix(kv, "ZN_BOUNDED_DEADLINE=") ||
			strings.HasPrefix(kv, "_ZN_BOARD_STARTER_PID=") ||
			strings.HasPrefix(kv, "ZN_CWD=") {
			continue
		}
		cleanEnv = append(cleanEnv, kv)
	}
	if starterPID > 0 {
		cleanEnv = append(cleanEnv, fmt.Sprintf("_ZN_BOARD_STARTER_PID=%d", starterPID))
	}
	return cleanEnv
}

// RunDetach runs inside the short-lived intermediate process (`zn sync --board-detach <mainRoot>`): it starts the
// detached session-leader `zn-sync-board` process and exits immediately so the caller reaps it via Wait with zero
// zombies while the grandchild waits for reparenting to init before entering `zn run --time 300`.
func RunDetach(mainRoot string, environ []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if len(environ) == 0 {
		environ = os.Environ()
	}
	cmd := exec.Command(exe, "run", "--time", "300", "--", exe, "sync", "--board-only")
	cmd.Args = []string{"zn-sync-board", "run", "--time", "300", "--", exe, "sync", "--board-only"}
	cmd.Dir = mainRoot
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0); err == nil {
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
		defer func() { _ = devNull.Close() }()
	}
	cmd.Env = cleanDetachEnv(environ, os.Getpid())
	return cmd.Start()
}

func isShebangScript(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var buf [2]byte
	n, _ := f.Read(buf[:])
	return n == 2 && buf[0] == '#' && buf[1] == '!'
}

func spawnBoardDetach(_ context.Context, env guardutil.Env, mainRoot string) error {
	exe, err := os.Executable()
	if err == nil && !strings.HasSuffix(exe, ".test") {
		cmd := exec.Command(exe, "sync", "--board-detach", mainRoot)
		cmd.Dir = mainRoot
		cmd.Env = cleanDetachEnv(env.Environ, 0)
		return cmd.Run()
	}
	// Unit-test binaries (*.test) cannot exec themselves as `zn`; delegate to `<mainRoot>/zn` when present.
	znBin := filepath.Join(mainRoot, "zn")
	if info, serr := os.Stat(znBin); serr != nil || info.IsDir() {
		return nil
	}
	if !isShebangScript(znBin) {
		cmd := exec.Command(znBin, "sync", "--board-detach", mainRoot)
		cmd.Dir = mainRoot
		cmd.Env = cleanDetachEnv(env.Environ, 0)
		return cmd.Run()
	}
	if _, serr := os.Stat(filepath.Join(mainRoot, "z-nile", "lib", "bounded.pl")); serr != nil {
		return nil
	}
	perl, lerr := stateutil.LookPathInEnv("perl", mainRoot, env.Environ)
	if lerr != nil {
		return lerr
	}
	detach := `use POSIX qw(setsid _exit); my ($root, $zn) = @ARGV; chdir($root) or _exit(1); delete $ENV{ZN_BOUNDED_DEADLINE}; my $pid = fork(); die $! unless defined $pid; exit 0 if $pid > 0; setsid(); open(STDIN, "<", "/dev/null"); open(STDOUT, ">", "/dev/null"); open(STDERR, ">&STDOUT"); my $mid_pid = $$; my $mid = fork(); _exit(1) unless defined $mid; if ($mid > 0) { _exit(0); } my $t0 = 0; while (getppid() == $mid_pid && $t0 < 50) { select(undef, undef, undef, 0.02); $t0++; } _exit(1) if getppid() == $mid_pid; exec { "bash" } "bash", "-c", 'ulimit -St "$(ulimit -Ht)" 2>/dev/null; exec -a zn-sync-board perl z-nile/lib/bounded.pl --time 300 -- "$1" sync --board-only', "_", $zn; _exit(1);`
	cmd := exec.Command(perl, "-e", detach, mainRoot, znBin)
	cmd.Dir = mainRoot
	cmd.Env = cleanDetachEnv(env.Environ, 0)
	return cmd.Run()
}

// reapAuto stops what an earlier session left running. Its exit code is its own report's, never this command's.
func reapAuto(ctx context.Context, env guardutil.Env) {
	reap.Run(ctx, []string{"--auto"}, reap.Runner{Dir: env.RepoRoot, Env: env.Environ, Stdout: env.Stdout, Stderr: env.Stderr, UID: os.Getuid()})
}

// bring fast-forwards the main checkout, or merges into a worktree, where the records of both sides are united.
func bring(ctx context.Context, env guardutil.Env, syncBoard bool, opts Options) error {
	top, err := stateutil.MustGit(ctx, env, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	mainRoot, err := cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	if err != nil {
		return err
	}
	if top != mainRoot {
		return stateutil.MergeOrigin(ctx, env.RepoRoot, env.Environ)
	}
	before, err := stateutil.MustGit(ctx, env, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if _, err := stateutil.MustGit(ctx, env, "pull", "--quiet", "--ff-only"); err != nil {
		return err
	}
	after, err := stateutil.MustGit(ctx, env, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if err := stateutil.SweepStale(ctx, mainRoot, env.Environ, env.Stderr, before, after); err != nil {
		return err
	}
	if syncBoard {
		refresh(ctx, env, mainRoot, opts)
		return nil
	}
	spawn := opts.SpawnBoard
	if spawn == nil {
		spawn = spawnBoardDetach
	}
	if err := spawn(ctx, env, mainRoot); err != nil {
		board.Warn(env, board.WarnPage, err)
	}
	return nil
}

func boardHTML(ctx context.Context, env guardutil.Env, mainRoot string) error {
	page, _, _, err := board.BuildHTML(ctx, env, mainRoot, board.Deps{})
	if err != nil {
		return err
	}
	return board.WriteMainBoardHTML(mainRoot, page)
}

// refresh renews the main checkout's page and the app's facts. What fails is a warning: the checkout is in sync without it.
func refresh(ctx context.Context, env guardutil.Env, mainRoot string, opts Options) {
	warn := func(form string, err error) {
		if err != nil {
			board.Warn(env, form, err)
		}
	}
	if opts.BoardHTML == nil && opts.RefreshApprovals == nil && opts.RefreshThemes == nil && opts.RefreshUnits == nil {
		warn(board.WarnPage, board.RefreshMainCheckout(ctx, env, mainRoot, board.Deps{RefreshApprovals: approve.Refresh}))
		return
	}
	if opts.BoardHTML == nil {
		opts.BoardHTML = boardHTML
	}
	if opts.RefreshApprovals == nil {
		opts.RefreshApprovals = approve.Refresh
	}
	if opts.RefreshThemes == nil {
		opts.RefreshThemes = board.RefreshThemes
	}
	if opts.RefreshUnits == nil {
		opts.RefreshUnits = board.RefreshUnits
	}
	commit, _, ok := stateutil.TryGit(ctx, env, "rev-parse", "--short", "HEAD")
	if !ok {
		commit = "" // the facts name no commit
	}
	warn(board.WarnPage, opts.BoardHTML(ctx, env, mainRoot))
	warn(board.WarnApprovals, opts.RefreshApprovals(ctx, env, mainRoot))
	warn(board.WarnThemes, opts.RefreshThemes(ctx, env, mainRoot, commit))
	warn(board.WarnUnits, opts.RefreshUnits(ctx, env, mainRoot, commit))
}
