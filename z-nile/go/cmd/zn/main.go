// Command zn is z-nile's one program: it carries this platform's Lune and the Luau engine, extracts them once to a
// per-user cache folder and runs the engine's commands with them, so a machine needs no Lune. `zn version` runs in Go.
package main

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
	"strconv"
	"strings"
	"syscall"
	"time"

	cmdgatequeue "znile/internal/cmd/gatequeue"
	cmdquery "znile/internal/cmd/query"
	cmdreap "znile/internal/cmd/reap"
	cmdrun "znile/internal/cmd/run"
	"znile/internal/host"
	"znile/internal/livecmd"
	"znile/internal/payload"
)

// build is stamped by the build with -ldflags -X main.build=<id>.
var build = "dev"

// znileCommit is stamped by znbuild.sh with -ldflags -X main.znileCommit=<sha>.
var znileCommit = ""

// Exit codes: 0 is the engine's own (it replaces this process), the others are zn's.
const (
	exitRefused     = 4 // zn's own refusal: the engine uses 1 constantly and 3 means "no payload"
	exitUnavailable = 3
)

// deps are the things run touches outside itself, so a test can stand in for each.
type deps struct {
	embedded          func() (payload.Payload, bool)
	exec              func(path string, argv, env []string) error
	env               []string
	stdin             io.Reader
	stdout            io.Writer
	stderr            io.Writer
	cwd               func() (string, error)                                                       // the folder zn init is run in
	chdir             func(string) error                                                           // changes zn's own folder before the engine starts (a host's tracker worktree)
	lookup            host.Lookup                                                                  // what GitHub says about the host's remotes (zn init)
	child             func(path string, argv, env []string, stdout, stderr io.Writer) (int, error) // runs the engine as zn's child (a host): its exit code
	getuid            func() int
	executable        func() (string, error)
	sysBinPath        string
	stdinIsTTY        func() bool
	stdoutIsTTY       func() bool
	runApp            func(args []string, opts livecmd.Options) int
	lowerCPU          func(uint64)
	originZnileCommit func(top string) string
	statOwner         func(path string) (bool, int)
	binVersionCommit  func(path string) string
	rebuildZn         func(top, commit, out string) error
	onHostNative      func(dir string, env []string)
}

func main() {
	host.Prompts = terminalOf(os.Stdin) >= 0 // zn's own git may ask for a login only where the engine may
	os.Exit(run(os.Args[1:], deps{
		embedded:    payload.Embedded,
		exec:        syscall.Exec,
		env:         os.Environ(),
		stdin:       os.Stdin,
		stdout:      os.Stdout,
		stderr:      os.Stderr,
		cwd:         osCwd,
		chdir:       os.Chdir,
		lookup:      ghLookup(runGH),
		child:       runChild,
		getuid:      os.Getuid,
		executable:  os.Executable,
		stdinIsTTY:  func() bool { return terminalOf(os.Stdin) >= 0 },
		stdoutIsTTY: func() bool { return terminalOf(os.Stdout) >= 0 },
		lowerCPU:    lowerCPULimit,
	}))
}

func versionLabel() string {
	if len(znileCommit) >= 12 {
		return znileCommit[:12]
	}
	return build
}

// run is zn: `version`, `init`, `install`, `upgrade`, GitHub `release`, `run`, `gate-queue`, and `reap` run in Go,
// `live` and `app` use the embedded runtime, and every other command goes to the engine under the extracted Lune. It
// returns only when something failed or the (fake) exec returned.
func run(args []string, d deps) int {
	if len(args) > 0 && args[0] == "init" { // answered in Go: the engine is not needed and not started
		return runInit(args[1:], d)
	}
	if len(args) > 0 && args[0] == "install" {
		return runInstall(d, args[1:])
	}
	if len(args) > 0 && args[0] == "upgrade" {
		return runUpgrade(args[1:], d)
	}
	if len(args) > 0 && args[0] == "release" && isGitHubReleaseArgs(args[1:]) {
		return runRelease(args[1:], d)
	}
	if len(args) > 0 && args[0] == "run" {
		var dir string
		if d.cwd != nil {
			if c, err := d.cwd(); err == nil {
				dir = c
			}
		}
		return cmdrun.Run(context.Background(), args[1:], cmdrun.Options{
			Dir:    dir,
			Env:    d.env,
			Stdin:  d.stdin,
			Stdout: d.stdout,
			Stderr: d.stderr,
		})
	}
	p, ok := d.embedded()
	if len(args) == 1 && args[0] == "version" {
		ver := versionLabel()
		if !ok {
			fmt.Fprintf(d.stdout, "zn %s %s/%s payload none\n", ver, runtime.GOOS, runtime.GOARCH)
			return 0
		}
		id := p.ID
		if p.Dirty {
			id += "-dirty"
		}
		if znileCommit != "" {
			fmt.Fprintf(d.stdout, "zn %s %s/%s payload %s lune %s (%s pin) z-nile %s\n", ver, runtime.GOOS, runtime.GOARCH, id, p.LuneSum(), p.Kind, znileCommit)
		} else {
			fmt.Fprintf(d.stdout, "zn %s %s/%s payload %s lune %s (%s pin)\n", ver, runtime.GOOS, runtime.GOARCH, id, p.LuneSum(), p.Kind)
		}
		return 0
	}
	var tracker *host.Tracker
	if (ok || (len(args) > 0 && (args[0] == "gate-queue" || args[0] == "reap" || cmdquery.Handles(args[0]) || isWaveA3Cmd(args[0]) || isWaveBCmd(args) || isWaveB2Cmd(args) || isWaveCCmd(args[0])))) && wantsFrontDoor(args) {
		var err error
		if tracker, err = locate(d); err != nil { // refused before the engine, the cache or any git write
			fmt.Fprintf(d.stderr, "zn: %v\n", err)
			return exitRefused
		}
		if tracker != nil && !allowedInAHost(args) {
			what := args[0]
			switch {
			case what == "new" && len(args) > 1:
				what += " " + args[1]
			case what == "status": // P8(b): it edits the ticket in zn's worktree, which no tracker merge carries yet
				what = "status <id> prepared (it edits tracked files in zn's worktree, and the tracker merge that would carry them is not built yet)"
			}
			fmt.Fprintf(d.stderr, "zn: %s: not yet available in a host repository. Here zn runs new issue, list, audit, status, guesses and find (and help, version and init): use one of those, or run %s in a z-nile repository of its own\n", what, what)
			return exitRefused
		}
	}
	if tracker == nil && len(args) > 0 && args[0] == "gate-queue" {
		var dir string
		if d.cwd != nil {
			if c, err := d.cwd(); err == nil {
				dir = c
			}
		}
		uid := 0
		if d.getuid != nil {
			uid = d.getuid()
		}
		return cmdgatequeue.Run(context.Background(), args[1:], cmdgatequeue.Options{
			Dir:    dir,
			Env:    d.env,
			Stdin:  d.stdin,
			Stdout: d.stdout,
			Stderr: d.stderr,
			UID:    uid,
		})
	}
	if tracker == nil && len(args) > 0 && args[0] == "reap" {
		var dir string
		if d.cwd != nil {
			if c, err := d.cwd(); err == nil {
				dir = c
			}
		}
		uid := 0
		if d.getuid != nil {
			uid = d.getuid()
		}
		return cmdreap.Run(context.Background(), args[1:], cmdreap.Runner{
			Dir:    dir,
			Env:    d.env,
			Stdout: d.stdout,
			Stderr: d.stderr,
			UID:    uid,
		})
	}
	if tracker == nil && len(args) > 0 && cmdquery.Handles(args[0]) {
		lowerEngineCPU(d)
		var dir string
		env := d.env
		if d.cwd != nil {
			if cwd, err := d.cwd(); err == nil {
				dir = cwd
				if top, rel, ok := gitRepoTop(cwd, d.env); ok {
					dir = top
					env = withEnv(d.env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
				}
			}
		}
		code, _ := cmdquery.Run(context.Background(), args[0], args[1:], cmdquery.Options{
			Dir:    dir,
			Env:    env,
			Stdout: d.stdout,
			Stderr: d.stderr,
		})
		return code
	}
	if tracker == nil && len(args) > 0 && isWaveA3Cmd(args[0]) {
		lowerEngineCPU(d)
		var dir string
		env := appendRokitBin(d.env, d.env)
		if d.cwd != nil {
			if cwd, err := d.cwd(); err == nil {
				dir = cwd
				if top, rel, ok := gitRepoTop(cwd, env); ok {
					dir = top
					env = withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
				}
			}
		}
		return dispatchWaveA3(context.Background(), args[0], args[1:], cmdquery.Options{
			Dir:    dir,
			Env:    env,
			Stdout: d.stdout,
			Stderr: d.stderr,
		})
	}
	if tracker == nil && len(args) > 0 && isWaveBCmd(args) {
		if code, handled := dispatchWaveB(args, d, nil, ""); handled {
			return code
		}
	}
	if tracker == nil && len(args) > 0 && isWaveB2Cmd(args) {
		if code, handled := dispatchWaveB2(args, d); handled {
			return code
		}
	}
	if tracker == nil && len(args) > 0 && isWaveCCmd(args[0]) {
		if code, handled := dispatchWaveC(args, d, p, ok); handled {
			return code
		}
	}
	if !ok {
		fmt.Fprintln(d.stderr, "zn: this binary has no embedded Lune and engine (it was built with a plain go build). Build it with z-nile/lib/znbuild.sh.")
		return exitUnavailable
	}
	cache, err := payload.CacheFolder(d.env)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	dir, _, err := payload.ExtractNotify(cache, p, d.stderr)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	if len(args) > 0 && args[0] == "live" {
		return livecmd.RunLive(args[1:], liveOpts(d, p.AppRoot(dir)))
	}
	if len(args) > 0 && args[0] == "app" {
		return livecmd.RunApp(args[1:], liveOpts(d, p.AppRoot(dir)))
	}
	lune := filepath.Join(dir, "bin", "lune")
	argv := append([]string{lune, "run", filepath.Join(dir, "z-nile", "engine", "main"), "--"}, args...)
	if tracker != nil {
		if len(args) > 0 && cmdquery.Handles(args[0]) {
			return runNativeInTracker(args, d, tracker, dir)
		}
		if len(args) > 0 && isWaveA3Cmd(args[0]) {
			return runNativeAuditInTracker(args, d, tracker, dir)
		}
		if len(args) > 0 && isWaveBCmd(args) {
			if code, handled := dispatchWaveB(args, d, tracker, dir); handled {
				return code
			}
		}
		return runInTracker(d, tracker, dir, lune, argv)
	}
	return runLocalEngine(args, d, dir, p.AppRoot(dir), lune, argv)
}

func lowerEngineCPU(d deps) {
	if d.lowerCPU == nil {
		return
	}
	lim := uint64(1800)
	if v := envLookup(d.env, "ZN_ENGINE_CPU"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			lim = n
		}
	}
	d.lowerCPU(lim)
}

func runLocalEngine(args []string, d deps, dir, appRoot, lune string, argv []string) int {
	if len(args) > 0 && args[0] == "approve" && approveNeedsTerminal(args[1:]) {
		if code := checkApproveEnv(args[1:], d); code != 0 {
			return code
		}
	}
	if len(args) > 0 && args[0] == "rework" && reworkNeedsTerminal(args[1:]) {
		if code := checkReworkEnv(args[1:], d); code != 0 {
			return code
		}
	}
	lowerEngineCPU(d)
	env := appendRokitBin(withLuneFirst(d.env, filepath.Join(dir, "bin")), d.env)
	if len(args) > 0 && args[0] == "work" {
		if appArgs, wantUI, liveOff := workUIAppArgs(args[1:], d); wantUI {
			if liveOff {
				fmt.Fprintln(d.stderr, "zn work --ui: live UI disabled (ZN_LIVE=off)")
			} else {
				fn := d.runApp
				if fn == nil {
					fn = livecmd.RunApp
				}
				_ = fn(appArgs, liveOpts(d, appRoot))
			}
			env = withEnv(env, map[string]string{"ZN_WORK_UI_OPENED": "1"})
		}
	}
	var top string
	needsRepo := len(args) > 0 && args[0] != "--help" && args[0] != "-h" && args[0] != "help"
	if needsRepo && d.cwd != nil {
		if cwd, err := d.cwd(); err == nil {
			if t, rel, ok := gitRepoTop(cwd, d.env); ok {
				top = t
				if d.chdir != nil {
					if err := d.chdir(top); err != nil {
						fmt.Fprintf(d.stderr, "zn: %v\n", err)
						return exitRefused
					}
				}
				env = withEnv(env, map[string]string{"ZN_TOP": top, "ZN_CWD": rel})
			}
		}
	}
	if top != "" && len(args) > 0 && (args[0] == "done" || args[0] == "sync") && d.child != nil {
		code, err := d.child(lune, argv, env, d.stdout, d.stderr)
		if errors.Is(err, errNotStarted) {
			fmt.Fprintf(d.stderr, "zn: cannot run %s from the cache folder %s: %v (a noexec mount does this: set ZN_CACHE to a folder that allows running programs)\n", lune, dir, err)
			return exitRefused
		}
		if err != nil {
			fmt.Fprintf(d.stderr, "zn: the engine ended with an error: %s\n", host.TerminalSafe(err.Error()))
			if code == 0 {
				code = 1
			}
		}
		if code == 0 {
			if rc := refreshAfterExit0(d, top, args[0]); rc != 0 {
				return rc
			}
		}
		return code
	}
	if err := d.exec(lune, argv, env); err != nil {
		fmt.Fprintf(d.stderr, "zn: cannot run %s from the cache folder %s: %v (a noexec mount does this: set ZN_CACHE to a folder that allows running programs)\n", lune, dir, err)
		return exitRefused
	}
	return 0
}

func approveNeedsTerminal(args []string) bool {
	for _, a := range args {
		switch a {
		case "--check", "--queue", "--ruling", "--help":
			return false
		}
	}
	return true
}

func checkApproveEnv(args []string, d deps) int {
	lead := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		lead = args[0] + ": "
	}
	hint := strings.TrimSpace("./zn approve " + strings.Join(args, " "))
	if envLookup(d.env, "ZN_DISPATCH") != "" {
		fmt.Fprintf(d.stderr, "%sapprove is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.\n", lead, hint)
		return 1
	}
	if sess := envLookup(d.env, "ZN_APPROVE_SESSION"); sess != "" {
		fmt.Fprintf(d.stderr, "%sapprove is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records an approval. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply %s in a terminal.\n", lead, sess)
		return 1
	}
	if d.stdinIsTTY != nil && !d.stdinIsTTY() {
		fmt.Fprintf(d.stderr, "%sapprove is refused without a terminal on stdin. Run %s yourself, in a terminal.\n", lead, hint)
		return 1
	}
	return 0
}

func liveOpts(d deps, appRoot string) livecmd.Options {
	opts := livecmd.Options{
		Version:     versionLabel(),
		AppRoot:     appRoot,
		ServePrefix: []string{"live"},
		Stdout:      d.stdout,
		Stderr:      d.stderr,
		Env:         d.env,
	}
	if d.stdinIsTTY != nil {
		v := d.stdinIsTTY()
		opts.StdinTTY = &v
	}
	if d.stdoutIsTTY != nil {
		v := d.stdoutIsTTY()
		opts.StdoutTTY = &v
	}
	return opts
}

var workOwnerForbiddenEnv = []string{
	"CLAUDECODE",
	"AI_AGENT",
	"CLAUDE_CODE_SESSION_ID",
	"CURSOR_AGENT",
	"GROK_SESSION_ID",
	"KIMI_SESSION_ID",
	"KIMI_CODE_SESSION_ID",
	"ANTIGRAVITY_AGENT",
	"ANTIGRAVITY_CONVERSATION_ID",
	"ZN_DISPATCH",
	"ZN_APPROVE_SESSION",
	"ZN_WORKER",
}

func workUIAppArgs(rest []string, d deps) (appArgs []string, wantUI, liveOff bool) {
	var pos []string
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch a {
		case "--ui":
			wantUI = true
		default:
			if strings.HasPrefix(a, "-") {
				return nil, false, false
			}
			pos = append(pos, a)
		}
	}
	if !wantUI || len(pos) > 1 {
		return nil, false, false
	}
	if len(pos) == 1 {
		switch pos[0] {
		case "next", "queue", "status", "graph":
			return nil, false, false
		}
	}
	if envLookup(d.env, "ZN_LIVE") == "off" {
		return nil, true, true
	}
	appArgs = []string{"--open", "--url-stderr"}
	clean := d.stdinIsTTY != nil && d.stdinIsTTY() && d.stdoutIsTTY != nil && d.stdoutIsTTY()
	if clean {
		for _, k := range workOwnerForbiddenEnv {
			if envLookup(d.env, k) != "" {
				clean = false
				break
			}
		}
	}
	if clean {
		appArgs = append(appArgs, "--owner")
	}
	return appArgs, true, false
}

func reworkNeedsTerminal(args []string) bool {
	exempt := false
	for i := 0; i < len(args); {
		a := args[i]
		switch a {
		case "--lessons", "--help":
			exempt = true
			i++
		case "--stage", "--guess", "--note", "--lesson", "--ask", "--into":
			if i+1 >= len(args) {
				return true
			}
			i += 2
		default:
			if strings.HasPrefix(a, "-") {
				return true
			}
			i++
		}
	}
	return !exempt
}

func checkReworkEnv(args []string, d deps) int {
	lead := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		lead = args[0] + ": "
	}
	hint := strings.TrimSpace("./zn rework " + strings.Join(args, " "))
	if envLookup(d.env, "ZN_DISPATCH") != "" {
		fmt.Fprintf(d.stderr, "%srework is refused while ZN_DISPATCH is set. Run %s yourself, in a terminal.\n", lead, hint)
		return 1
	}
	if sess := envLookup(d.env, "ZN_APPROVE_SESSION"); sess != "" {
		fmt.Fprintf(d.stderr, "%srework is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a rework. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply %s in a terminal.\n", lead, sess)
		return 1
	}
	if d.stdinIsTTY != nil && !d.stdinIsTTY() {
		fmt.Fprintf(d.stderr, "%srework is refused without a terminal on stdin. Run %s yourself, in a terminal.\n", lead, hint)
		return 1
	}
	return 0
}

func lowerCPULimit(limit uint64) {
	var rl syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CPU, &rl); err != nil {
		return
	}
	if limit < rl.Cur {
		rl.Cur = limit
		_ = syscall.Setrlimit(syscall.RLIMIT_CPU, &rl)
	}
}

func cleanGitEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		out = append(out, e)
	}
	return out
}

func gitRepoTop(cwd string, env []string) (top string, rel string, ok bool) {
	if cwd == "" {
		return "", "", false
	}
	realCwd := cwd
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		realCwd = r
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", realCwd, "rev-parse", "--path-format=absolute", "--show-toplevel")
	cmd.Env = cleanGitEnv(env)
	out, err := cmd.Output()
	if err != nil {
		return "", "", false
	}
	rawTop := strings.TrimSpace(string(out))
	if rawTop == "" {
		return "", "", false
	}
	realTop := rawTop
	if r, err := filepath.EvalSymlinks(rawTop); err == nil {
		realTop = r
	}
	r, err := filepath.Rel(realTop, realCwd)
	if err != nil || strings.HasPrefix(r, "..") {
		return "", "", false
	}
	if r == "." {
		r = ""
	}
	return realTop, filepath.ToSlash(r), true
}

func appendRokitBin(env, srcEnv []string) []string {
	home := envLookup(srcEnv, "HOME")
	if home == "" || !filepath.IsAbs(home) {
		return env
	}
	rokit := filepath.Join(home, ".rokit", "bin")
	fi, err := os.Stat(rokit)
	if err != nil || !fi.IsDir() {
		return env
	}
	out := make([]string, len(env))
	copy(out, env)
	for i, e := range out {
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			for _, part := range strings.Split(v, ":") {
				if part == rokit {
					return out
				}
			}
			if v == "" {
				out[i] = "PATH=" + rokit
			} else {
				out[i] = "PATH=" + v + ":" + rokit
			}
			return out
		}
	}
	return append(out, "PATH="+rokit)
}

// runInTracker runs the engine in a host's tracker: zn takes the tracker's lock, prepares the worktree, then runs the
// engine as its child (not by exec), holding the lock itself until the engine has ended, so no program the engine
// starts ever holds it. What the engine prints passes through a filter that escapes control bytes, so text the tracker
// supplied (a title, a path) cannot drive the terminal. After the engine, Refresh judges the main it published to and
// only then moves the standing worktree there: the engine itself never checks out a commit zn did not judge.
func runInTracker(d deps, tracker *host.Tracker, dir, lune string, argv []string) int {
	if d.child == nil { // an exec would drop the lock, the filter and the refresh
		fmt.Fprintln(d.stderr, "zn: this zn cannot run the engine as its own child, which a host repository needs. Build zn with z-nile/lib/znbuild.sh, then run the command again")
		return exitRefused
	}
	lock, err := host.LockTracker(tracker.Dir, 30*time.Second)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	defer lock.Release()
	env, err := enterTracker(d, tracker, dir, d.env)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	out, errOut := newTerminalFilter(d.stdout), newTerminalFilter(d.stderr)
	code, err := d.child(lune, argv, withLuneFirst(env, filepath.Join(dir, "bin"), tracker.Host), out, errOut)
	out.Flush()
	errOut.Flush()
	switch {
	case errors.Is(err, errNotStarted):
		fmt.Fprintf(d.stderr, "zn: cannot run %s from the cache folder %s: %v (a noexec mount does this: set ZN_CACHE to a folder that allows running programs)\n", lune, dir, err)
		return exitRefused
	case err != nil: // it ran: what it published is refreshed all the same
		fmt.Fprintf(d.stderr, "zn: the engine ended with an error: %s\n", host.TerminalSafe(err.Error()))
		if code == 0 {
			code = 1
		}
	}
	steps, err := tracker.Refresh(dir)
	for _, s := range steps {
		fmt.Fprintln(d.stderr, "zn: "+s)
	}
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: the command ran, but the tracker's worktree stays where it was: %v\n", err)
	}
	return code
}

// runNativeInTracker runs a host-allowed Wave A2 query command natively in Go under the tracker lock,
// terminal output filter, sanitized environment, and post-run refresh without invoking Lune.
func runNativeInTracker(args []string, d deps, tracker *host.Tracker, dir string) int {
	lock, err := host.LockTracker(tracker.Dir, 30*time.Second)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	defer lock.Release()
	env, err := enterTrackerNative(d, tracker, dir, d.env)
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: %v\n", err)
		return exitRefused
	}
	if d.onHostNative != nil {
		d.onHostNative(tracker.Work, env)
	}
	out, errOut := newTerminalFilter(d.stdout), newTerminalFilter(d.stderr)
	code, _ := cmdquery.Run(context.Background(), args[0], args[1:], cmdquery.Options{
		Dir:    tracker.Work,
		Env:    env,
		Stdout: out,
		Stderr: errOut,
	})
	out.Flush()
	errOut.Flush()
	steps, err := tracker.Refresh(dir)
	for _, s := range steps {
		fmt.Fprintln(d.stderr, "zn: "+s)
	}
	if err != nil {
		fmt.Fprintf(d.stderr, "zn: the command ran, but the tracker's worktree stays where it was: %v\n", err)
	}
	return code
}

// childStdin is the engine's standard input: zn's own (a test gives another).
var childStdin io.Reader = os.Stdin

// engineShell runs the lifeline (a test names one that cannot start, or a probe).
var engineShell = "/bin/sh"

// stopGroup stops zn when the engine's group stopped; TestMain swaps in a guard, so no test stops its own process.
var stopGroup = stopOwnGroup

// stopOwnGroup stops zn's whole process group, as the terminal's Ctrl-Z would have: a pipeline or a script zn is part
// of sees its job stopped, and the shell continues the whole job (fg, bg).
func stopOwnGroup() { syscall.Kill(0, syscall.SIGSTOP) }

// errNotStarted marks a child that never ran (a noexec mount, a missing shell), unlike one that ran and failed.
var errNotStarted = errors.New("the engine could not be started")

// engineLifeline runs "$@" (the engine) in the shell's foreground, beside a watcher of fd 3 in the background: a pipe
// whose only write end zn holds. When zn ends, however it ends (SIGKILL, or SIGPIPE on its output), the pipe closes and
// the watcher kills the whole process group, the engine's git children included. The engine keeps zn's standard input
// and default signal dispositions (a background command of a non-interactive shell would ignore INT and QUIT). A
// watcher killed by itself leaves the engine without a lifeline (accepted, see the ticket).
const engineLifeline = `{ read -r _ <&3; kill -KILL 0; } </dev/null >/dev/null 2>&1 &
w=$!
exec 3<&-
"$@"
s=$?
kill "$w" 2>/dev/null
exit "$s"`

// noTerminal is the line the lifeline starts with when zn does not hand the engine a terminal (terminalOf): the
// engine's group is then never the terminal's foreground group, so a program of it that reads or sets /dev/tty (a
// login or passphrase prompt) fails at once, with its own words, instead of stopping the whole group. ssh's prompt
// catches both and prompts again, so the engine's environment also turns every login prompt off (host.NoPromptEnv).
const noTerminal = "trap '' TTIN TTOU\n"

// forwarded are the signals zn passes to the engine's process group when they are sent to zn itself (kill, a
// supervisor). With a terminal, the terminal sends Ctrl-C, Ctrl-\ and Ctrl-Z to the engine's group, its foreground
// group, and not to zn, so each arrives once. A signal ignored when zn started (nohup's HUP) is left ignored, and so it
// is for the engine.
var forwarded = []syscall.Signal{syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGTSTP}

// terminalOf is the terminal zn hands the engine, or -1: only when zn's standard input and output are both terminals
// and zn's own group is the terminal's foreground group. zn started in the background (zn list &, or bg after Ctrl-Z)
// never takes the terminal from the shell; with its output a pipe (zn list | less, | fzf) the pager keeps the keyboard;
// a terminal on zn's input that is not its controlling one (tcgetpgrp fails) is no terminal to zn.
func terminalOf(in io.Reader) int {
	f, ok := in.(*os.File)
	if !ok || !isTerminal(int(f.Fd())) || !isTerminal(int(os.Stdout.Fd())) {
		return -1
	}
	if pg, err := tcgetpgrp(int(f.Fd())); err != nil || pg != syscall.Getpgrp() {
		return -1
	}
	return int(f.Fd())
}

// handTerminal makes to the terminal's foreground group, only when from holds it now: a terminal the shell has since
// given to another job is never taken. zn ignores SIGTTOU while the engine runs (runChild), so a zn in the background
// is never stopped for it.
func handTerminal(tty, from, to int) {
	if pg, err := tcgetpgrp(tty); err == nil && pg == from {
		tcsetpgrp(tty, to)
	}
}

// runChild runs the engine as zn's child, in a process group of its own with a lifeline (engineLifeline), and returns
// its exit code (128+n for a signal n, as a shell reports it).
//
// When zn has a terminal to hand over (terminalOf), the engine's group is made the terminal's foreground group, so
// git's and ssh's prompts on /dev/tty work and Ctrl-C, Ctrl-\ and Ctrl-Z reach the engine; zn takes the terminal back
// when the engine ends, whatever way runChild returns. Ctrl-Z stops the engine's group; zn sees it stop, takes the
// terminal back and stops its own group, so the shell gets its job back; when zn is continued (fg), it gives the
// terminal to the engine's group again (when zn is in the foreground) and continues it. The tracker's lock stays held
// while they are stopped (a zn that waits for it says the holder is stopped). With no terminal, a prompt fails at once
// (noTerminal, host.NoPromptEnv) and a TSTP sent to zn stops them the same way.
//
// The engine starts with TTIN and TTOU at their defaults (the foreground group must be stoppable by them), even when
// zn was started with them ignored; zn alone ignores TTOU while the engine runs, so its own writes of the engine's
// output and its terminal hand-overs, made from the background, never stop it (a terminal set to tostop).
//
// A broken standard output (zn list | head -1) is not zn's death: zn catches SIGPIPE, stops reading the engine's
// output, and the engine meets the broken pipe on its next write and ends; an engine that had already ended well is
// reported as 141, as a shell reports a pipeline cut short.
func runChild(path string, argv, env []string, stdout, stderr io.Writer) (int, error) {
	life, lifeW, err := os.Pipe()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", errNotStarted, err)
	}
	defer lifeW.Close()
	outR, outW, err := os.Pipe()
	if err != nil {
		life.Close()
		return 0, fmt.Errorf("%w: %v", errNotStarted, err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		life.Close()
		outR.Close()
		outW.Close()
		return 0, fmt.Errorf("%w: %v", errNotStarted, err)
	}
	tty := terminalOf(childStdin)
	lifeline := engineLifeline
	if tty < 0 {
		lifeline = noTerminal + lifeline
		env = withEnv(env, noPrompts())
	}
	cmd := exec.Command(engineShell, append([]string{"-c", lifeline, "zn-engine", path}, argv[1:]...)...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, childStdin, outW, errW
	cmd.ExtraFiles = []*os.File{life} // fd 3: the lifeline
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if tty >= 0 {
		// for Foreground, Ctty is zn's own descriptor of the terminal (the parent's numbering, unlike Setctty's)
		cmd.SysProcAttr.Foreground, cmd.SysProcAttr.Ctty = true, tty
	}
	sigs := make(chan os.Signal, 8)
	for _, s := range forwarded {
		if !signal.Ignored(s) {
			signal.Notify(sigs, s)
		}
	}
	signal.Notify(sigs, syscall.SIGPIPE)
	defer signal.Stop(sigs)
	self := syscall.Getpgrp()
	if tty >= 0 {
		// a signal zn handles starts at its default in a child, an ignored one stays ignored: zn handles TTIN and TTOU
		// (and drops them) while the engine starts, so the engine, the terminal's foreground group, starts with both at
		// their defaults even when zn was started with them ignored
		signal.Notify(make(chan os.Signal, 1), syscall.SIGTTIN, syscall.SIGTTOU)
	}
	err = cmd.Start()
	if tty >= 0 {
		// then zn alone ignores TTOU while the engine runs: its writes of the engine's output and its hand-overs of the
		// terminal, made from the background, never stop it (a terminal set to tostop). After (deferred, so after the
		// terminal is back) zn handles it again, so its own later git starts with it at its default too
		signal.Ignore(syscall.SIGTTOU)
		defer signal.Notify(make(chan os.Signal, 1), syscall.SIGTTOU)
	}
	life.Close()
	outW.Close()
	errW.Close()
	if err != nil {
		outR.Close()
		errR.Close()
		if tty >= 0 { // the child may have made its group the foreground one before it failed: its empty group holds it
			takeBackFromFailedStart(tty, self)
		}
		return 0, fmt.Errorf("%w: %v", errNotStarted, err)
	}
	group := cmd.Process.Pid
	if tty >= 0 {
		defer handTerminal(tty, group, self) // whatever way runChild returns, a panic included
	}
	copied := make(chan error, 2)
	copyOut := func(w io.Writer, r *os.File) { // ends when the engine's side closes, or the destination breaks
		_, err := io.Copy(w, r)
		r.Close() // a broken destination: the engine meets the broken pipe on its next write
		copied <- err
	}
	go copyOut(stdout, outR)
	go copyOut(stderr, errR)
	done := make(chan struct{})
	go func() { // passes signals on until zn stops reading the engine's output (done): after the engine ended, to what
		// it left running. A TSTP then stops nothing: no process left in the group has a parent in zn's session outside
		// it, so the group is orphaned, and a stop signal other than SIGSTOP never stops an orphaned group (POSIX).
		for {
			select {
			case s := <-sigs:
				if sig := s.(syscall.Signal); sig != syscall.SIGPIPE { // zn's output broke: the copier has closed
					syscall.Kill(-group, sig)
				}
			case <-done:
				return
			}
		}
	}()
	defer close(done)
	ws, err := waitFollowingStops(group, tty)
	if tty >= 0 {
		handTerminal(tty, group, self)
	}
	var copyErr error
	for i := 0; i < 2; i++ {
		select {
		case e := <-copied:
			if e != nil && copyErr == nil {
				copyErr = e
			}
		case <-time.After(2 * time.Second): // a program the engine left running holds its output: stop reading
			outR.Close()
			errR.Close()
			i = 2
		}
	}
	if err != nil {
		return 0, err
	}
	code := ws.ExitStatus()
	if ws.Signaled() {
		code = 128 + int(ws.Signal())
	}
	if code == 0 && errors.Is(copyErr, syscall.EPIPE) {
		return 141, nil
	}
	return code, nil
}

// takeBackFromFailedStart takes the terminal back after a start that failed once the child had made its own group
// the foreground one: that group has no process left, and the terminal is taken from no other. The group can take a
// moment to go once its process is reaped (seen on a loaded macOS): zn waits for it, at most a second.
func takeBackFromFailedStart(tty, self int) {
	for i := 0; i < 100; i++ {
		pg, err := tcgetpgrp(tty)
		if err != nil || pg == self {
			return
		}
		if syscall.Kill(-pg, 0) == syscall.ESRCH {
			tcsetpgrp(tty, self)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// noPrompts are the engine's variables when zn has no terminal to hand it: host.NoPromptEnv's (git's prompts off,
// ssh's askpass a program that fails, forced) and ZN_NO_TERMINAL, so the engine's words for a refused login say what
// to do.
func noPrompts() map[string]string {
	set := map[string]string{"ZN_NO_TERMINAL": "1"}
	for _, kv := range host.NoPromptEnv() {
		k, v, _ := strings.Cut(kv, "=")
		set[k] = v
	}
	return set
}

// waitFollowingStops waits for the engine's runner to end, following its stops: when its group stops (Ctrl-Z, or a
// TSTP forwarded), zn takes the terminal back (when it has one and the engine's group holds it), stops its own group,
// and once continued gives the terminal to the engine's group again (when zn's group was brought to the foreground)
// and continues it. A stop zn sends itself can land after kill returns (Linux): zn waits for its CONT instead.
func waitFollowingStops(pid, tty int) (syscall.WaitStatus, error) {
	self := syscall.Getpgrp()
	for {
		var ws syscall.WaitStatus
		_, err := syscall.Wait4(pid, &ws, syscall.WUNTRACED, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return ws, err
		}
		if !ws.Stopped() {
			return ws, nil
		}
		if tty >= 0 {
			handTerminal(tty, pid, self)
		}
		cont := make(chan os.Signal, 1)
		signal.Notify(cont, syscall.SIGCONT)
		stopGroup()
		<-cont
		signal.Stop(cont)
		if tty >= 0 {
			handTerminal(tty, self, pid)
		}
		syscall.Kill(-pid, syscall.SIGCONT)
	}
}

// withLuneFirst puts the extracted Lune's folder first on PATH, so the engine's own `lune` spawns find it. An unset or
// empty PATH becomes the system default, and every entry that is not an absolute path (an empty one, which means the
// current folder, or ./bin) or lies inside one of roots (a host's folders, its tracker's included) is dropped
// (host.CleanPath, the one PATH cleaner): zn changes folder before the engine starts, into a tracker someone else writes.
func withLuneFirst(env []string, bin string, roots ...string) []string {
	out := make([]string, 0, len(env)+1)
	var entries []string
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "PATH="); ok {
			if c := host.CleanPath(v, roots...); c != "" {
				entries = strings.Split(c, ":")
			}
			continue
		}
		out = append(out, e)
	}
	if len(entries) == 0 {
		entries = []string{"/usr/bin", "/bin"}
	}
	return append(out, "PATH="+bin+":"+strings.Join(entries, ":"))
}
