package watchcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/reap"
	"znile/internal/cmd/stateutil"
	"znile/internal/proc"
	"znile/internal/watchmap"
)

const (
	startSeconds       = 120 // how long a net may take to have its worktree
	startMarginSeconds = 30  // how much longer a kick waits to hear of it
	keepKicks          = 20
	pollInterval       = 200 * time.Millisecond
)

// KickOptions are the limits of a kick in seconds; 0 is the default of each.
type KickOptions struct {
	Start int // how long the net may take to have its worktree
	Wait  int // how long the kick waits to hear of it
	Limit int // how long the net's rounds may take
}

// mainDir is the main checkout, which git lists first in every worktree of it.
func mainDir(ctx context.Context, r repo) (string, error) {
	list, said, ok := r.try(ctx, "worktree", "list", "--porcelain")
	if ok {
		if dir := watchmap.MainCheckout(list); dir != "" {
			return dir, nil
		}
		said = ""
	}
	return "", stateutil.CLIFail("watch-net: cannot find the main checkout: " + oneLine(said))
}

// RunKick is `./zn watch-kick [--wait S] [--start S] [--limit S]`.
func RunKick(ctx context.Context, env guardutil.Env, args []string) int {
	_, opts := cli.ParseFlags(args, map[string]bool{"--wait": true, "--start": true, "--limit": true})
	if !Kick(ctx, env, KickOptions{Start: seconds(opts, "--start"), Wait: seconds(opts, "--wait"), Limit: seconds(opts, "--limit")}) {
		return 1
	}
	return 0
}

// seconds is the value of a flag, or 0, the default, for one that is not a positive whole number.
func seconds(opts map[string][]string, flag string) int {
	if len(opts[flag]) == 0 {
		return 0
	}
	n, ok := watchmap.WaitSeconds(opts[flag][0])
	if !ok {
		return 0
	}
	return n
}

// Kick starts the net after a landing and waits until it is known to have started: it has its worktree, or another net was already
// running. It is false, with the reason on stderr, when neither happened. The net runs in a process group of its own, under its own
// `./zn run`, and its files are in the main checkout, so it outlives the worktree and the command that kicked it. A kick that cannot
// end well starts nothing: one from a dispatched step, whose credential cannot push the net's records, and one under a CPU limit the
// net would inherit and cannot raise. PICKMAN_WATCH_NET=off, which the spec runner sets, makes every kick a no-op.
func Kick(ctx context.Context, env guardutil.Env, opts KickOptions) bool {
	e := env.Normalized()
	if cli.EnvLookup(e.Environ, "PICKMAN_WATCH_NET") == "off" {
		return true
	}
	started, err := kick(ctx, e, opts)
	if err != nil {
		fmt.Fprintln(e.Stderr, err)
	}
	if line := ReadNoPassLine(ctx, e.RepoRoot, e.Environ); line != "" {
		fmt.Fprintln(e.Stdout, line)
	}
	return started && err == nil
}

func kick(ctx context.Context, env guardutil.Env, opts KickOptions) (bool, error) {
	refusal := watchmap.StepKick(map[string]string{
		"ZN_DISPATCH":       cli.EnvLookup(env.Environ, "ZN_DISPATCH"),
		"ZN_PUBLISH_BROKER": cli.EnvLookup(env.Environ, "ZN_PUBLISH_BROKER"),
	})
	if refusal != "" {
		return false, errors.New(refusal)
	}
	if hard, limited, text := watchmap.ReadHardCPULimit(); !watchmap.HardCPULimitOK(hard, limited, watchmap.SpecDefaultCPU) {
		return false, errors.New(watchmap.CPULimitRefusal(text, watchmap.SpecDefaultCPU))
	}
	here := repo{dir: env.RepoRoot, env: env.Environ}
	root, err := here.must(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return false, err
	}
	main, err := mainDir(ctx, here)
	if err != nil {
		return false, err
	}
	dir := watchmap.FilesDir(main)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	files := watchmap.KickFilesFor(dir, time.Now().Unix(), os.Getpid())
	if err := pruneKicks(dir); err != nil {
		return false, err
	}
	start, wait, limit := opts.Start, opts.Wait, ""
	if start <= 0 {
		start = startSeconds
	}
	if wait <= 0 {
		wait = start + startMarginSeconds
	}
	if opts.Limit > 0 {
		limit = strconv.Itoa(opts.Limit)
	}
	shell, err := detach(ctx, env.Environ, root, files, strconv.Itoa(start), limit)
	if err != nil {
		return false, fmt.Errorf("watch-net: not started: %s", oneLine(err.Error()))
	}
	// the pid of the net's shell, for a person who looks into a kick that failed
	if err := os.WriteFile(filepath.Join(dir, files.ID+".pid"), []byte(strconv.Itoa(shell)+"\n"), 0o644); err != nil {
		return false, err
	}
	state, code := waitForStart(ctx, files, shell, time.Duration(wait)*time.Second)
	raw, err := os.ReadFile(files.Log)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	last := watchmap.ErrorLine(string(raw))
	switch {
	case state == "ready":
		fmt.Fprintf(env.Stdout, "watch-net: started, log at %s\n", files.Log)
		return true, nil
	case state == "exited" && code == 0 && strings.HasPrefix(last, watchmap.Already):
		fmt.Fprintln(env.Stdout, last)
		return true, nil
	case state == "exited":
		if last == "" {
			last = fmt.Sprintf("watch-net: the net exited (%d) before it had its worktree", code)
		}
		return false, fmt.Errorf("%s\nwatch-net: log at %s", last, files.Log)
	case state == "gone":
		return false, fmt.Errorf("watch-net: the net ended before it had its worktree, log at %s", files.Log)
	}
	return false, fmt.Errorf("watch-net: no word from the net after %d s, log at %s", wait, files.Log)
}

// pruneKicks removes the files of every kick but the newest.
func pruneKicks(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	for _, name := range watchmap.PruneKicks(names, keepKicks) {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err // another kick may have pruned it first
		}
	}
	return nil
}

// detach starts the net's shell in a process group of its own and gives its pid, which the script prints before it ends. The reaper
// knows the net by exactly this command.
func detach(ctx context.Context, environ []string, root string, files watchmap.KickFiles, start, limit string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, startMarginSeconds*time.Second)
	defer cancel()
	bash, err := stateutil.LookPathInEnv("bash", root, environ)
	if err != nil {
		return 0, err
	}
	cmd := exec.CommandContext(ctx, bash, "-c", reap.NetScript, reap.NetArgv0, root, files.Log, files.Ready, files.Exit, start, limit)
	cmd.Args[0] = "bash"
	cmd.Env = environ
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("%w %s", err, said.String())
	}
	pid, err := strconv.Atoi(strings.TrimSpace(out.String()))
	if err != nil || pid <= 1 {
		return 0, fmt.Errorf("its shell printed no pid: %q", out.String())
	}
	return pid, nil
}

// waitForStart polls the net's files until they or its shell say what became of it, or wait is over.
func waitForStart(ctx context.Context, files watchmap.KickFiles, shell int, wait time.Duration) (state string, code int) {
	deadline := time.Now().Add(wait)
	for {
		alive := proc.ProbePID(shell) == nil // before the files: a shell that ended has written its own
		var exited *int
		if raw, err := os.ReadFile(files.Exit); err == nil {
			if code, err = strconv.Atoi(strings.TrimSpace(string(raw))); err != nil {
				code = -1
			}
			exited = &code
		}
		state = watchmap.StartState(guardutil.IsFile(files.Ready), exited, alive)
		if state != "waiting" || !time.Now().Before(deadline) {
			return state, code
		}
		select {
		case <-ctx.Done():
			return state, code
		case <-time.After(pollInterval):
		}
	}
}
