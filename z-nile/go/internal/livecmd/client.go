package livecmd

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"znile/internal/agentenv"
	"znile/internal/live"
	"znile/internal/testpool"
	"znile/internal/web"
	"znile/internal/where"
	"znile/internal/wire"
)

// autostartGuard is the cold default-dir autostart check client uses; tests swap it to cover both
// sandboxed and unsandboxed branches deterministically (matching pool.go's defaultAutostartRefusal).
var autostartGuard = func() error {
	return defaultAutostartRefusal(testpool.ClientOuterConfined, testpool.ProbeSandboxExec, testpool.OwnHardCPULimit)
}

// resolveDir finds the state directory, and says whether it is a named one (a test's) or the default: the main checkout's
// <root>/.cache/live, whichever way it was spelled (found from the folder, ZN_LIVE_DIR, --dir or through a symlink: where.IsDefaultDir
// compares the real paths). Only a named directory may be shortened with the timing flags or keep its socket in TMPDIR.
func resolveDir(o *optsState) (dir string, named bool, err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", false, err
	}
	return resolveDirFrom(o, cwd)
}

// resolveDirFrom is resolveDir for a folder the caller names (term takes it from the CLI's payload).
func resolveDirFrom(o *optsState, cwd string) (dir string, named bool, err error) {
	return resolveDirFromForOp(o, cwd, "", nil)
}

func resolveDirForOp(o *optsState, op string, env []string) (dir string, named bool, err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", false, err
	}
	return resolveDirFromForOp(o, cwd, op, env)
}

// resolveDirFromForOp resolves the live state directory for op, allowing pool ops against the default dir under ZN_BOUNDED_DEADLINE.
func resolveDirFromForOp(o *optsState, cwd, op string, env []string) (dir string, named bool, err error) {
	// a relative ZN_LIVE_DIR would mean a different directory in every folder a command runs from
	liveDirEnv := envLookup(env, "ZN_LIVE_DIR")
	if o.dir == "" && liveDirEnv != "" && !filepath.IsAbs(liveDirEnv) {
		return "", false, fmt.Errorf("ZN_LIVE_DIR=%q is not absolute: name the state directory by its full path", liveDirEnv)
	}
	dir, err = where.StateDir(o.dir, liveDirEnv, cwd)
	if err != nil {
		return "", false, err
	}
	isDefault := where.IsDefaultDir(dir, cwd)
	// a check (the spec fence, a probe under ./zn run) never reaches the real repository's live state;
	// pool ops allow ZN_BOUNDED_DEADLINE while still refusing PICKMAN_FENCE_SPECS and PICKMAN_TEST_FENCE.
	if isDefault && envLookup(env, "ZN_LIVE_ALLOW_DEFAULT") != "1" {
		markers := []string{"PICKMAN_FENCE_SPECS", "PICKMAN_TEST_FENCE", "ZN_BOUNDED_DEADLINE"}
		if op == "pool-exec" || op == "pool-status" || op == "pool-drain" {
			markers = []string{"PICKMAN_FENCE_SPECS", "PICKMAN_TEST_FENCE"}
		}
		for _, marker := range markers {
			if envLookup(env, marker) != "" {
				return "", false, fmt.Errorf("refusing the repository's own state directory %s: %s is set, so this is a check or a probe. Name a throwaway directory with ZN_LIVE_DIR (or ZN_LIVE_ALLOW_DEFAULT=1 to mean it)", dir, marker)
			}
		}
	}
	return dir, !isDefault, nil
}

// callBudget is the hard limit of a one-shot op (every op but wait and a follow): the call ends with exit 3 when it has not
// finished by then. Go ignores SIGALRM and a stopped daemon accepts a connection and never answers, so the limit is the
// client's own. ZN_LIVE_CALL_BUDGET (seconds) sets it; the default is 2.
func callBudget() time.Duration {
	if v := os.Getenv("ZN_LIVE_CALL_BUDGET"); v != "" {
		if d, err := time.ParseDuration(v + "s"); err == nil && d > 0 {
			return d
		}
	}
	return 2 * time.Second
}

// timingFlags are the daemon's own limits. They configure the one daemon everyone shares, so only a named state directory
// (a test's) may use them.
func timingFlags(o *optsState) []string {
	var named []string
	for _, f := range []string{"lost-after", "idle-exit", "tick-every", "check-every", "sock-dir", "pool-max", "pool-per-key", "pool-idle", "pool-scratch", "bus-sync-every", "repo-root", "train-max-queue", "train-land-timeout", "train-verify-timeout"} {
		if o.visited[f] {
			named = append(named, "--"+f)
		}
	}
	return named
}

// client runs one op against the daemon and maps the answer to stdout and an exit code.
func client(op, kind string, o *optsState, opts Options) int {
	stdout, stderr := opts.out(), opts.err()
	if op == "app" && o.owner {
		if msg := checkOwnerEnv(opts); msg != "" {
			fmt.Fprintf(stderr, "znlive app: %s\n", msg)
			return ExitUsage
		}
		if o.visited["page"] {
			cwd, _ := os.Getwd()
			if err := checkOwnerCanonicalPage(o.page, true, cwd, opts.AppRoot); err != nil {
				return appRequestErr(stderr, err)
			}
		}
	}
	var timer *time.Timer
	var callDone chan struct{}
	var closeCallDone func()
	// a train stream lasts until its slot ends; the train's own limits bound it
	if op != "wait" && !o.follow && op != "train-enqueue" {
		budget := callBudget()
		callDone = make(chan struct{})
		var once sync.Once
		closeCallDone = func() { once.Do(func() { close(callDone) }) }
		timer = time.AfterFunc(budget, func() {
			select {
			case <-callDone:
				return
			default:
			}
			fmt.Fprintf(stderr, "znlive %s: no answer in %v: the live layer is unavailable (a stopped or stuck daemon)\n", op, budget)
			os.Exit(ExitUnavailable)
		})
		defer closeCallDone()
		defer timer.Stop()
	}
	dir, named, err := resolveDir(o)
	if err != nil {
		fmt.Fprintf(stderr, "znlive %s: cannot find the state directory (%v). Run it inside the repository, or pass --dir\n", op, err)
		return ExitUnavailable
	}
	flagged := timingFlags(o)
	if op == "train-enqueue" {
		// train-enqueue's --repo-root names the repository the raft lands in (the request's root), not the daemon's
		flagged = slices.DeleteFunc(flagged, func(f string) bool { return f == "--repo-root" })
	}
	if len(flagged) > 0 && !named {
		fmt.Fprintf(stderr, "znlive %s: %s configure the shared daemon and are for tests: use them only with --dir or ZN_LIVE_DIR naming a throwaway state directory\n", op, strings.Join(flagged, ", "))
		return ExitUsage
	}
	var real string
	var r live.Request
	var reqReady bool
	var conn net.Conn
	// ZN_LIVE_NO_START=1 (set by the Luau caller inside an agent's sandbox): a write op is told to a daemon that runs and
	// never starts one, so it makes no state directory either
	mayStart := writeOp(op) && envLookup(opts.envList(), "ZN_LIVE_NO_START") != "1"
	// Warm read-only dial first: zero filesystem writes and zero sandbox-exec probes on warm calls.
	real, err = filepath.EvalSymlinks(dir)
	if err == nil {
		r = o.request(op, kind, real)
		if msg := checkUsage(r); msg != "" {
			fmt.Fprintf(stderr, "znlive %s: %s\n", op, msg)
			return ExitUsage
		}
		if op == "app" {
			if err := populateAppRequest(&r, o, named, opts); err != nil {
				return appRequestErr(stderr, err)
			}
		}
		reqReady = true
		conn, err = wire.Dial(where.ClientSocket(real), filepath.Join(real, "lock"))
	}
	if conn == nil {
		if errors.Is(err, wire.ErrForeign) {
			fmt.Fprintf(stderr, "znlive %s: %v. Refusing to talk to it\n", op, err)
			return ExitUnavailable
		}
		if !mayStart {
			fmt.Fprintf(stderr, "znlive %s: live daemon not running (no %s). The first write (register, claim, emit, ...) starts it\n", op, dir)
			return ExitUnavailable
		}
		if !reqReady {
			r = o.request(op, kind, dir)
			if msg := checkUsage(r); msg != "" {
				fmt.Fprintf(stderr, "znlive %s: %s\n", op, msg)
				return ExitUsage
			}
			if op == "app" {
				if err := populateAppRequest(&r, o, named, opts); err != nil {
					return appRequestErr(stderr, err)
				}
			}
		}
		// Cold default-dir autostart guard: refuse before creating <main>/.cache/live if inside an outer sandbox.
		if !named {
			if refErr := autostartGuard(); refErr != nil {
				fmt.Fprintf(stderr, "znlive %s: cannot start the live daemon for %s: %v. Try znlive serve by hand\n", op, dir, refErr)
				return ExitUnavailable
			}
		}
		real, err = where.Prepare(dir)
		if err != nil {
			fmt.Fprintf(stderr, "znlive %s: cannot start the live daemon for %s: %v. Try znlive serve by hand\n", op, dir, err)
			return ExitUnavailable
		}
		if !reqReady {
			r.Dir = real
		}
		conn, err = autostart(real, o, named, opts)
		if err != nil {
			if errors.Is(err, wire.ErrForeign) {
				fmt.Fprintf(stderr, "znlive %s: %v. Refusing to talk to it\n", op, err)
			} else {
				fmt.Fprintf(stderr, "znlive %s: cannot start the live daemon for %s: %v. Try znlive serve by hand\n", op, real, err)
			}
			return ExitUnavailable
		}
	}
	// event lines are written as they arrive, so a follow prints while it runs
	res, err := wire.Call(conn, r, wire.Patience(r), func(line []byte) error {
		_, err := stdout.Write(line)
		return err
	})
	if timer != nil {
		timer.Stop()
	}
	if closeCallDone != nil {
		closeCallDone()
	}
	if op == "train-enqueue" {
		return trainEnd(res, err, real, stdout, stderr)
	}
	if err != nil {
		fmt.Fprintf(stderr, "znlive %s: %v. Repeat the op; every op can be repeated\n", op, err)
		return ExitUnavailable
	}
	if res.End == "timeout" {
		return ExitTimeout
	}
	if res.Reply != nil && !res.Reply.OK() {
		return refusal(op, real, res, stdout, stderr)
	}
	if op == "app" {
		url, _ := res.Reply["url"].(string)
		if o.owner && !hasOwnerTokenReply(res.Reply, url) {
			fmt.Fprintln(stderr, "znlive app: the running daemon did not return an owner token (run zn live shutdown to restart with this build)")
			return ExitUnavailable
		}
		if o.board && url != "" {
			if base, frag, hasFrag := strings.Cut(url, "#"); hasFrag {
				url = strings.TrimSuffix(base, "/") + "/board#" + frag
			} else {
				url = strings.TrimSuffix(url, "/") + "/board"
			}
		}
		dest := stdout
		if o.urlStderr {
			dest = stderr
		}
		fmt.Fprintln(dest, url)
		if o.open && url != "" {
			if err := openURL(url, stderr, opts.envList()); err != nil && o.owner {
				return ExitUnavailable
			}
		}
		return ExitOK
	}
	for _, l := range res.Lines {
		stdout.Write(l)
	}
	return ExitOK
}

const ownerCanonicalPageRefusal = "owner mode requires the canonical checkout app page, not a worktree or custom --page"

func appRequestErr(stderr io.Writer, err error) int {
	var pe *web.ErrPage
	if errors.As(err, &pe) {
		fmt.Fprintf(stderr, "znlive app: refused the page: %s\n", pe.Why)
		return ExitUsage
	}
	fmt.Fprintf(stderr, "znlive app: %v\n", err)
	return ExitUnavailable
}

func checkOwnerCanonicalPage(page string, explicit bool, cwd, appRoot string) error {
	if !explicit {
		return nil
	}
	rp, err := filepath.EvalSymlinks(page)
	if err != nil {
		return &web.ErrPage{Why: ownerCanonicalPageRefusal}
	}
	root := os.Getenv("ZN_LIVE_ROOT")
	if root == "" && cwd != "" {
		root, _ = where.MainCheckout(cwd)
	}
	hasRepoPage := false
	if root != "" {
		repoPage := filepath.Join(root, "z-nile", "app", "index.html")
		if st, err := os.Stat(repoPage); err == nil && st.Mode().IsRegular() {
			hasRepoPage = true
			if cr, err := filepath.EvalSymlinks(repoPage); err == nil && cr == rp {
				return nil
			}
		}
	}
	if !hasRepoPage && appRoot != "" {
		if ar, err := filepath.EvalSymlinks(filepath.Join(appRoot, "z-nile", "app", "index.html")); err == nil && ar == rp {
			return nil
		}
	}
	return &web.ErrPage{Why: ownerCanonicalPageRefusal}
}

func populateAppRequest(r *live.Request, o *optsState, named bool, opts Options) error {
	page, err := appPage(o.page, opts.AppRoot)
	if err != nil {
		return err
	}
	explicit := o.visited["page"]
	if o.owner {
		cwd, _ := os.Getwd()
		if err := checkOwnerCanonicalPage(page, explicit, cwd, opts.AppRoot); err != nil {
			return err
		}
	}
	r.Page = page
	r.ExplicitPage = explicit
	if o.owner {
		env := opts.envList()
		r.OwnerHome = lookupEnvList(env, "HOME")
		r.OwnerPath = sanitizeOwnerPath(lookupEnvList(env, "PATH"))
		if named {
			r.OwnerEnv = collectFenceEnv(env)
		}
	}
	return nil
}

// appPage is the absolute path of the app page: the flag, else z-nile/app/index.html of the main checkout
// (ZN_LIVE_ROOT, else the repository the command runs in) when it exists, else appRoot/z-nile/app/index.html (for host
// repositories using the embedded zn payload).
func appPage(flagVal, appRoot string) (string, error) {
	p := flagVal
	if p == "" {
		root := os.Getenv("ZN_LIVE_ROOT")
		if root == "" {
			if cwd, err := os.Getwd(); err == nil {
				root, _ = where.MainCheckout(cwd)
			}
		}
		if root != "" {
			cand := filepath.Join(root, "z-nile", "app", "index.html")
			if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() {
				p = cand
			}
		}
		if p == "" && appRoot != "" {
			cand := filepath.Join(appRoot, "z-nile", "app", "index.html")
			if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() {
				p = cand
			}
		}
		if p == "" {
			if root != "" {
				p = filepath.Join(root, "z-nile", "app", "index.html")
			} else {
				return "", fmt.Errorf("cannot find the app page (%v). Run it inside the repository, or pass --page", where.ErrNoRepo)
			}
		}
	}
	p, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("the app page %s is not a file. Pass --page, or run it where z-nile/app/index.html exists", p)
	}
	return p, nil
}

func refusal(op, dir string, res wire.Result, stdout, stderr io.Writer) int {
	word, _ := res.Reply["refused"].(string)
	why, _ := res.Reply["why"].(string)
	switch word {
	case "timeout":
		return ExitTimeout
	case "usage":
		if strings.HasPrefix(why, "unknown op ") {
			fmt.Fprintf(stderr, "znlive %s: the running daemon is an older build that does not know %s. It restarts within 10 s of a rebuild: repeat the command (zn live build rebuilds)\n", op, op)
			return ExitUnavailable
		}
		fmt.Fprintf(stderr, "znlive %s: %s\n", op, why)
		return ExitUsage
	case "page":
		fmt.Fprintf(stderr, "znlive %s: refused the page: %s\n", op, why)
		return ExitUsage
	case "dir":
		fmt.Fprintf(stderr, "znlive %s: %s. The pointer %s/socket leads to another repository's daemon: delete that file and start this repository's daemon\n", op, why, dir)
		return ExitUnavailable
	case "proto":
		fmt.Fprintf(stderr, "znlive %s: %s. The daemon is from another build: it restarts within 10 s of its binary being replaced, or send it SIGTERM\n", op, why)
		return ExitUnavailable
	case "storage", "probe":
		fmt.Fprintf(stderr, "znlive %s: the live daemon cannot do that: %s. Fix the disk or permissions it names and repeat the op\n", op, why)
		return ExitUnavailable
	case "http", "unavailable":
		fmt.Fprintf(stderr, "znlive %s: %s\n", op, why)
		return ExitUnavailable
	case "closed":
		fmt.Fprintf(stderr, "znlive %s: the live daemon is stopping. Repeat the op\n", op)
		return ExitUnavailable
	}
	for _, l := range res.Lines {
		stdout.Write(l)
	}
	fmt.Fprintf(stderr, "znlive %s: refused %s: %s\n", op, word, why)
	return ExitRefused
}

// trainEnd is train-enqueue's exit: 0 for a stream that ended landed, 1 for any other end or a refusal, 3 for a daemon
// that went away or has no train for the repository.
func trainEnd(res wire.Result, err error, dir string, stdout, stderr io.Writer) int {
	if err != nil {
		fmt.Fprintf(stderr, "znlive train-enqueue: %v\n", err)
		return ExitUnavailable
	}
	if res.Reply != nil && !res.Reply.OK() {
		return refusal("train-enqueue", dir, res, stdout, stderr)
	}
	if res.End == "landed" {
		return ExitOK
	}
	return ExitRefused
}

// checkUsage catches a request that cannot work, before any connection is made.
func checkUsage(r live.Request) string {
	need := func(ok bool, what string) string {
		if ok {
			return ""
		}
		return what
	}
	switch r.Op {
	case "register":
		return need(r.CLI != "" && r.PID > 0, "register needs --cli and --pid")
	case "beat":
		return need(r.Worker != "" || (r.CLI != "" && r.PID > 0), "beat needs --worker (or ZN_WORKER), or --cli and --pid")
	case "gone", "stop", "release", "wait":
		return need(r.Worker != "", r.Op+" needs --worker (or ZN_WORKER)")
	case "claim":
		return need(r.Worker != "" && r.Unit != "" && r.Activity != "", "claim needs --worker, --unit and --activity")
	case "emit":
		return need(r.Kind != "", "emit needs a kind: znlive emit <kind> [flags]")
	case "progress", "session":
		return need(r.Session != "", r.Op+" needs --session")
	case "app":
		return need(r.Port >= 0 && r.Port <= 65535, "app needs --port between 0 and 65535")
	case "train-enqueue":
		t := r.Train
		return need(t != nil && t.Root != "" && t.Raft != "" && t.Bind != "" && t.Tip != "" && t.ForkBase != "",
			"train-enqueue needs --repo-root, --raft, --bind, --tip and --fork-base")
	case "train-report":
		t := r.Train
		return need(t != nil && t.Slot != "" && t.Gen > 0 && t.Result != "", "train-report needs --slot, --gen and --result")
	case "train-cancel":
		return need(r.Train != nil && r.Train.Raft != "", "train-cancel needs --raft")
	}
	return ""
}

func lookupEnvList(env []string, name string) string {
	val := ""
	for _, entry := range env {
		k, v, ok := strings.Cut(entry, "=")
		if ok && k == name {
			val = v
		}
	}
	return val
}

func sanitizeOwnerPath(pathList string) string {
	if pathList == "" {
		return ""
	}
	var kept []string
	for _, entry := range filepath.SplitList(pathList) {
		clean := filepath.ToSlash(strings.TrimRight(entry, "/"))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func collectFenceEnv(env []string) []string {
	var out []string
	for _, entry := range env {
		k, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if k == "GIT_CEILING_DIRECTORIES" || k == "GIT_ALLOW_PROTOCOL" || k == "GH_CONFIG_DIR" ||
			k == "GIT_TERMINAL_PROMPT" || k == "GIT_SSH_COMMAND" ||
			k == "ZN_GO_BIN" || k == "ZN_PREBUILT_ZN" ||
			strings.HasPrefix(k, "PICKMAN_FENCE_") || strings.HasPrefix(k, "PICKMAN_TEST_") ||
			strings.HasPrefix(k, "GIT_CONFIG_") {
			out = append(out, entry)
		}
	}
	return out
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func hasOwnerTokenReply(rep live.Reply, url string) bool {
	if tok, _ := rep["token"].(string); isHex64(tok) {
		return true
	}
	if _, after, ok := strings.Cut(url, "#t="); ok && isHex64(after) {
		return true
	}
	return false
}

func checkOwnerEnv(opts Options) string {
	if !opts.isStdinTTY() || !opts.isStdoutTTY() {
		return "--owner requires an interactive terminal on stdin and stdout"
	}
	env := opts.envList()
	lookup := func(name string) string { return lookupEnvList(env, name) }
	names := append(agentenv.All(), "ZN_WORKER")
	if bad := agentenv.FirstSet(lookup, names); bad != "" {
		return "--owner refused inside an agent or dispatched session (" + bad + " is set)"
	}
	return ""
}
