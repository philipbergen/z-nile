package livecmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/live"
	"znile/internal/mergetrain"
	"znile/internal/notify"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/testpool"
	"znile/internal/testsem"
	"znile/internal/trackerindex"
	"znile/internal/web"
	"znile/internal/where"
	"znile/internal/wire"
)

const (
	defaultLostAfter = 900 * time.Second
	defaultIdleExit  = 30 * time.Minute
	defaultTick      = 2 * time.Second
	defaultCheck     = 5 * time.Second
	startCheckEvery  = 60 * time.Second
	maxCheck         = 10 * time.Second
)

// durationOpt reads a duration flag, else the environment variable (when one is named), else the default.
func durationOpt(o *optsState, flagVal, env string, def time.Duration) (time.Duration, error) {
	v := flagVal
	if v == "" && env != "" {
		v = os.Getenv(env)
	}
	if v == "" {
		return def, nil
	}
	d, err := duration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("bad duration %q", v)
	}
	return d, nil
}

// resolveServeMaxWorkers determines the effective pool max-workers value for znlive serve.
func resolveServeMaxWorkers(o *optsState, envVal string) (int, error) {
	if o.visited["max-workers"] && o.visited["pool-max"] {
		return 0, errors.New("--max-workers and --pool-max cannot both be set")
	}
	if o.visited["max-workers"] {
		if o.maxWorkers <= 0 {
			return 0, fmt.Errorf("--max-workers must be a positive integer (got %d)", o.maxWorkers)
		}
		return o.maxWorkers, nil
	}
	if o.visited["pool-max"] && o.poolMax > 0 {
		return o.poolMax, nil
	}
	return testpool.ResolveMaxWorkers(envVal)
}

// resolveServeMaxVerifying determines the effective merge-train concurrent verification bound for znlive serve.
func resolveServeMaxVerifying(o *optsState, envVal string) (int, error) {
	if o.visited["train-max-verifying"] {
		if o.trainMaxVerifying <= 0 {
			return 0, fmt.Errorf("--train-max-verifying must be a positive integer (got %d)", o.trainMaxVerifying)
		}
		return o.trainMaxVerifying, nil
	}
	return testsem.ResolveLimit(envVal)
}

// serve runs the daemon until SIGTERM, shutdown, idle exit or a replaced binary, and writes the snapshot on the way out.
func serve(o *optsState, opts Options) int {
	stderr := opts.err()
	build := opts.version()
	fail := func(code int, f string, a ...any) int {
		fmt.Fprintf(stderr, "znlive serve: "+f+"\n", a...)
		return code
	}
	lostAfter, e1 := durationOpt(o, o.lostAfter, "ZN_LIVE_LOST_AFTER", defaultLostAfter)
	idleExit, e2 := durationOpt(o, o.idleExit, "ZN_LIVE_IDLE_EXIT", defaultIdleExit)
	tickEvery, e3 := durationOpt(o, o.tickEvery, "", defaultTick)
	checkEvery, e4 := durationOpt(o, o.checkEvery, "", defaultCheck)
	poolIdle, e5 := durationOpt(o, o.poolIdle, "", testpool.DefaultIdleTimeout)
	busSyncEvery, e6 := durationOpt(o, o.busSyncEvery, "", defaultBusSync)
	trainLand, e7 := durationOpt(o, o.trainLandTimeout, "", mergetrain.DefaultLandTimeout)
	trainVerify, e8 := durationOpt(o, o.trainVerifyTimeout, "", mergetrain.DefaultVerifyTimeout)
	if err := errors.Join(e1, e2, e3, e4, e5, e6, e7, e8); err != nil {
		return fail(ExitUsage, "%v", err)
	}
	maxWorkers, mwErr := resolveServeMaxWorkers(o, os.Getenv("ZN_POOL_MAX_WORKERS"))
	if mwErr != nil {
		return fail(ExitUsage, "%v", mwErr)
	}
	trainMaxVerifying, mvErr := resolveServeMaxVerifying(o, os.Getenv(testsem.EnvLimit))
	if mvErr != nil {
		return fail(ExitUsage, "%v", mvErr)
	}
	checkEvery = min(checkEvery, maxCheck)
	dir, named, err := resolveDir(o)
	if err != nil {
		return fail(ExitUnavailable, "cannot find the state directory (%v). Run it inside the repository, or pass --dir", err)
	}
	if !named {
		for _, f := range []string{"lost-after", "idle-exit", "tick-every", "check-every", "pool-max", "pool-per-key", "pool-idle", "pool-scratch", "bus-sync-every", "repo-root", "train-max-queue", "train-max-verifying", "train-land-timeout", "train-verify-timeout"} {
			if o.visited[f] {
				return fail(ExitUsage, "--%s configures the shared daemon and is for tests: use it only with a throwaway --dir", f)
			}
		}
	}
	envRoot := os.Getenv("ZN_LIVE_ROOT")
	absFlagPath := func(p string) string {
		if p == "" {
			return ""
		}
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}
	absSockDir := absFlagPath(o.sockDir)
	absRepoRoot := absFlagPath(o.repoRoot)
	absPoolScratch := absFlagPath(o.poolScratch)
	self, _ := os.Executable()
	// the daemon belongs to nobody who started it: it works from "/" (a deleted folder cannot hurt it), and its socket
	// folder is the one the starter named, else the default rule's
	if err := os.Chdir("/"); err != nil {
		return fail(ExitUnavailable, "cannot change to /: %v", err)
	}
	sockDir := absSockDir
	if sockDir == "" {
		if sockDir, err = where.SocketDir(named, os.Getenv("ZN_LIVE_SOCKDIR")); err != nil {
			return fail(ExitUnavailable, "no folder for the socket: %v", err)
		}
	}
	real, err := where.Prepare(dir)
	if err != nil {
		return fail(ExitUnavailable, "cannot prepare %s: %v", dir, err)
	}
	lk, inheritedLock := takeInheritedLock(filepath.Join(real, "lock"))
	if !inheritedLock {
		lk, err = os.OpenFile(filepath.Join(real, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return fail(ExitUnavailable, "%v", err)
		}
		if err := syscall.Flock(int(lk.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			lk.Close()
			return fail(ExitUnavailable, "another daemon already serves %s", real)
		}
	}
	defer lk.Close()
	inheritedHTTP := takeInheritedHTTP(o.port)
	if inheritedHTTP != nil {
		o.http = true
	}
	st, snap, events, err := store.Open(real)
	if err != nil {
		if inheritedHTTP != nil {
			_ = inheritedHTTP.Close()
			os.Remove(filepath.Join(real, "http"))
		}
		return fail(ExitUnavailable, "cannot read the event log: %v", err)
	}
	core := live.New(live.Config{Sink: st, Probe: where.OSProbe{}, LostAfter: lostAfter, TickEvery: tickEvery})
	core.Restore(snap, events)
	if paused, pausedUnits := loadPausedState(real); paused || len(pausedUnits) > 0 {
		core.RestorePaused(paused, pausedUnits)
	}
	sock := where.SocketPathIn(sockDir, real)
	os.Remove(sock) // stale from a crash: the flock proves no live daemon owns it
	if inheritedHTTP == nil {
		os.Remove(filepath.Join(real, "http"))
	}
	ln, err := listenPrivate(sock)
	if err != nil {
		if inheritedHTTP != nil {
			_ = inheritedHTTP.Close()
			os.Remove(filepath.Join(real, "http"))
		}
		st.Close()
		return fail(ExitUnavailable, "cannot listen on %s: %v", sock, err)
	}
	if err := writePointer(real, sock); err != nil {
		if inheritedHTTP != nil {
			_ = inheritedHTTP.Close()
			os.Remove(filepath.Join(real, "http"))
		}
		ln.Close()
		st.Close()
		return fail(ExitUnavailable, "cannot write the socket pointer: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	root := ""
	canonicalRepo := ""
	if !named {
		root = filepath.Dir(filepath.Dir(real)) // the default state folder is <root>/.cache/live
		canonicalRepo = root
	} else {
		// Named test daemons never attach to an implicitly inherited ZN_LIVE_ROOT; only an explicit --repo-root attaches Index and busSyncLoop.
		if absRepoRoot != "" {
			root = absRepoRoot
			canonicalRepo = absRepoRoot
		} else if opts.RepoRoot != "" {
			root = opts.RepoRoot
			canonicalRepo = opts.RepoRoot
		} else {
			canonicalRepo = envRoot
		}
	}
	setupRoot := canonicalRepo
	var idx *trackerindex.Index
	var bs *busSyncer
	var webIdx web.IndexProvider
	if root != "" {
		bus := &statebus.Bus{RepoRoot: root, Remote: "origin"}
		idx = trackerindex.New(trackerindex.Config{
			RepoRoot:       root,
			LiveCore:       core,
			Bus:            bus,
			LostAfter:      lostAfter,
			AsyncWithdrawn: true,
		})
		defer idx.Close()
		bs = newBusSyncer(core, bus, idx, lostAfter, stderr)
		webIdx = webIndexAdapter{idx: idx}
		// Pre-warm the hot tracker index before serving requests so the first client RPC/HTTP hit is already warm.
		warmCtx, warmCancel := context.WithTimeout(ctx, 10*time.Second)
		_, _, _ = idx.Get(warmCtx)
		warmCancel()
	}
	workerBin, _ := os.Executable()
	pool, err := testpool.New(testpool.Config{
		MainCheckout: root,
		StateDir:     real,
		SockPath:     sock,
		BuildID:      build,
		WorkerBin:    workerBin,
		ExecPrefix:   opts.ServePrefix,
		ScratchRoot:  absPoolScratch,
		MaxWorkers:   maxWorkers,
		MaxPerKey:    o.poolPerKey,
		IdleTimeout:  poolIdle,
	})
	if err != nil {
		if inheritedHTTP != nil {
			_ = inheritedHTTP.Close()
			os.Remove(filepath.Join(real, "http"))
		}
		ln.Close()
		st.Close()
		os.Remove(sock)
		return fail(ExitUnavailable, "cannot initialise test worker pool: %v", err)
	}
	// the pool's challenge folder sits beside the socket, where no spec jail may write (final-review-001 F2); without
	// one the daemon serves no pool-exec at all rather than run commands for callers it cannot tell apart
	chal, chalErr := poolChallengeDir(sock)
	if chalErr != nil {
		fmt.Fprintf(stderr, "znlive serve: no test worker pool: %v\n", chalErr)
	} else {
		defer os.RemoveAll(chal)
	}
	app := &appd{ctx: ctx, core: core, index: webIdx, queueExplicit: opts.QueueExplicit, dir: real, root: root, canonicalRepo: canonicalRepo, named: named, setupRoot: setupRoot, appRoot: opts.AppRoot, stderr: stderr, inheritedLn: inheritedHTTP, lnDupFD: -1}
	srv := &wire.Server{Core: core, Dir: real, Build: build, SockPath: sock, PID: os.Getpid(), Started: time.Now(),
		Repaired: st.Repaired, Skipped: st.Skipped, Shutdown: stop, App: app.ensure, AppReq: app.handleApp, OwnerToken: app.ownerToken,
		ExtraOpen:        func() int { return app.open() + pool.BusyCount() },
		PoolExec:         WirePoolExec(pool),
		PoolStatus:       WirePoolStatus(pool),
		PoolDrain:        WirePoolDrain(pool),
		PoolChallengeDir: chal,
	}
	if idx != nil && bs != nil {
		srv.IndexList = wireIndexList(idx, core)
		srv.IndexStatus = wireIndexStatus(idx, core)
		srv.IndexWork = wireIndexWork(idx, core)
		srv.IndexSnapshot = wireIndexSnapshot(idx, core)
		srv.BusSync = wireBusSync(bs, core)
		srv.IndexMeta = bs.meta
	}
	if chalErr != nil {
		srv.PoolExec, srv.PoolDrain = nil, nil
	}
	// the merge train serves the default daemon's own repository, and a named state folder's only an explicit --repo-root
	// (never ZN_LIVE_ROOT, never the folder the daemon was started from): with none there is no train
	trainRoot := root
	if named {
		trainRoot = absRepoRoot
	}
	var train *mergetrain.Train
	if trainRoot != "" {
		train, err = mergetrain.New(mergetrain.Config{Root: trainRoot, MaxQueue: o.trainMaxQueue, MaxVerifying: trainMaxVerifying, LandTimeout: trainLand,
			VerifyTimeout: trainVerify, Ops: mergetrain.GitOps{Dir: trainRoot}})
		if err != nil {
			fmt.Fprintf(stderr, "znlive serve: no merge train: %v\n", err)
			train = nil
		}
	}
	if train != nil {
		ops := trainOps{t: train, core: core}
		srv.TrainEnqueue, srv.TrainReport, srv.TrainStatus, srv.TrainCancel = ops.enqueue, ops.report, ops.status, ops.cancel
		extra := srv.ExtraOpen
		srv.ExtraOpen = func() int { return extra() + train.Active() }
	}
	if o.http {
		if _, err := app.ensure(o.port, o.page); err != nil {
			app.closeInherited()
			if inheritedHTTP != nil {
				os.Remove(filepath.Join(real, "http"))
			}
			if train != nil {
				_ = train.Close()
			}
			_ = pool.Close()
			ln.Close()
			st.Close()
			os.Remove(sock)
			return fail(ExitUnavailable, "%v", err)
		}
	}
	if err := core.Tick(true); err != nil {
		fmt.Fprintf(stderr, "znlive serve: first liveness check: %v\n", err)
	}
	var replaced atomic.Bool
	done := make(chan struct{})
	go func() { // owner: serve; ends when ctx ends
		defer close(done)
		watch(ctx, stop, core, srv, tickEvery, checkEvery, idleExit, stderr, sock, real, func() { replaced.Store(true) })
	}()
	notifySince := core.Seq()
	notifier := notify.New(real, stderr, nil)
	notifier.Index = webIdx
	notifyDone := make(chan struct{})
	go func() { // owner: serve; ends when ctx ends
		defer close(notifyDone)
		runNotifier(ctx, core, notifier, notifySince)
	}()
	trainDone := make(chan struct{})
	go func() { // owner: serve; ends when ctx ends and the train has stopped
		defer close(trainDone)
		<-ctx.Done()
		if train != nil {
			_ = train.Close() // every slot not landing ends canceled, so the streams' handlers return before the drain
		}
	}()
	busDone := make(chan struct{})
	if bs != nil {
		go func() { // owner: serve; ends when ctx ends
			defer close(busDone)
			bs.runLoop(ctx, busSyncEvery)
		}()
	} else {
		close(busDone)
	}
	fmt.Fprintf(stderr, "znlive serve: build %s pid %d serving %s on %s\n", build, os.Getpid(), real, sock)
	fmt.Fprintf(stderr, "znlive serve: environment names (%d): %s\n", len(os.Environ()), envNames())
	serr := srv.Serve(ctx, ln)
	stop()
	<-done
	<-notifyDone
	<-busDone
	<-trainDone
	doExec := replaced.Load()
	var hs appState
	httpDupFD := -1
	if doExec {
		hs, httpDupFD = app.snapshot()
	}
	app.closeKeep(doExec && hs.Serving)
	if idx != nil {
		idx.Close()
	}
	perr := pool.Close()
	snapErr := st.WriteSnapshot(core.Snapshot())
	closeErr := st.Close()
	if doExec && snapErr == nil && closeErr == nil && self != "" {
		if serr != nil {
			fmt.Fprintf(stderr, "znlive serve: %v\n", serr)
		}
		if perr != nil {
			fmt.Fprintf(stderr, "znlive serve: %v\n", perr)
		}
		if chalErr == nil {
			_ = os.RemoveAll(chal)
		}
		argv := reexecArgs(self, os.Args, opts.ServePrefix, real, sockDir, absRepoRoot, absPoolScratch, hs)
		sendHTTPFD := -1
		if hs.Serving && httpDupFD >= 3 {
			if err := clearCloexec(uintptr(httpDupFD)); err == nil {
				sendHTTPFD = httpDupFD
			} else {
				app.closeDupFD()
			}
		} else {
			app.closeDupFD()
		}
		sendLockFD := -1
		if err := clearCloexec(lk.Fd()); err == nil {
			sendLockFD = int(lk.Fd())
		}
		env := reexecEnv(os.Environ(), sendLockFD, sendHTTPFD)
		if err := execReplace(self, argv, env); err != nil {
			fmt.Fprintf(stderr, "znlive serve: exec %s failed: %v; exiting\n", self, err)
			app.closeDupFD()
			cleanupExitFiles(real, sock)
			return ExitUnavailable
		}
	}
	app.closeDupFD()
	code := ExitOK
	if err := errors.Join(serr, perr, snapErr, closeErr); err != nil {
		fmt.Fprintf(stderr, "znlive serve: %v\n", err)
		code = ExitUnavailable
	}
	cleanupExitFiles(real, sock)
	return code
}

// listenPrivate listens on a Unix socket created with mode 0600.
func listenPrivate(sock string) (net.Listener, error) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return nil, err
	}
	return ln, os.Chmod(sock, 0o600)
}

func writePointer(dir, sock string) error { return writeAtomic(dir, "socket", sock) }

// writeAtomic writes <dir>/<name> holding the line, all or nothing.
func writeAtomic(dir, name, line string) error {
	tmp, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return err
	}
	_, werr := tmp.WriteString(line + "\n")
	if err := errors.Join(werr, tmp.Close()); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// watch runs the periodic work until ctx ends: process checks every tickEvery (start times every minute), and every
// check interval whether the binary was replaced or the daemon has idled for idleExit. It calls stop to end the daemon.
func watch(ctx context.Context, stop func(), core *live.Core, srv *wire.Server, tickEvery, checkEvery, idleExit time.Duration, stderr io.Writer, sock, stateDir string, onReplace func()) {
	self, err := os.Executable()
	var first os.FileInfo
	if err == nil {
		first, _ = os.Stat(self)
	}
	// liveness has its own ticker, at exactly tickEvery: sharing one loop with the other checks and skipping a tick that
	// came a hair early made a dead worker wait two ticks half the time
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // owner: watch; ends when ctx ends, and watch waits for it
		defer wg.Done()
		tk := time.NewTicker(tickEvery)
		defer tk.Stop()
		lastStarts := time.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case at := <-tk.C:
				starts := at.Sub(lastStarts) >= startCheckEvery
				if starts {
					lastStarts = at
				}
				if err := core.Tick(starts); err != nil {
					fmt.Fprintf(stderr, "znlive serve: liveness check: %v\n", err)
				}
			}
		}
	}()
	defer wg.Wait()
	step := min(checkEvery, max(idleExit/4, 20*time.Millisecond))
	t := time.NewTicker(step)
	defer t.Stop()
	now := time.Now()
	lastCheck, idleSince := now, now
	for {
		select {
		case <-ctx.Done():
			return
		case now = <-t.C:
		}
		if w, _ := core.Counts(); w > 0 || srv.Open() > 0 {
			idleSince = now
		} else if now.Sub(idleSince) >= idleExit {
			fmt.Fprintf(stderr, "znlive serve: idle for %s, exiting\n", idleExit)
			stop()
			return
		}
		if now.Sub(lastCheck) >= checkEvery {
			lastCheck = now
			// a daemon nobody can reach (its socket file or its state directory was removed, as a temp cleaner or a
			// deleted folder does) exits, so the next write op starts one that can be reached
			if _, err := os.Lstat(sock); err != nil {
				fmt.Fprintf(stderr, "znlive serve: the socket %s is gone, exiting\n", sock)
				stop()
				return
			}
			if _, err := os.Stat(stateDir); err != nil {
				fmt.Fprintf(stderr, "znlive serve: the state directory %s is gone, exiting\n", stateDir)
				stop()
				return
			}
			if first != nil {
				cur, err := os.Stat(self)
				if replaced, execOK, _ := classifyBinaryChange(first, cur, err); replaced {
					if execOK {
						fmt.Fprintf(stderr, "znlive serve: the binary %s was replaced, draining and execing\n", self)
						if onReplace != nil {
							onReplace()
						}
					} else {
						fmt.Fprintf(stderr, "znlive serve: the binary %s was replaced, exiting\n", self)
					}
					stop()
					return
				}
			}
		}
	}
}

// envNames lists the names (never the values) of the variables the daemon holds, for the log.
func envNames() string {
	var names []string
	for _, kv := range os.Environ() {
		n, _, _ := strings.Cut(kv, "=")
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

// runNotifier listens for approvals/themes pokes and syncs webhook notifications off the request path.
func runNotifier(ctx context.Context, core *live.Core, n *notify.Notifier, since int64) {
	for {
		evs, err := core.Next(ctx, since, "poke")
		if err != nil {
			return
		}
		trigger := false
		for _, ev := range evs {
			if ev.Seq > since {
				since = ev.Seq
			}
			if ev.Reason == "approvals" || ev.Reason == "themes" || strings.HasPrefix(ev.Reason, "tracker: ") || strings.HasPrefix(ev.Reason, "bus:") {
				trigger = true
			}
		}
		if trigger {
			n.Sync(ctx)
		}
	}
}

// poolChallengeDir makes <socket without .sock>.chal, a folder of this user's own (0700) beside the daemon's socket:
// the user's temp folder for the shared daemon, which no spec jail opens (a jail opens its own .cache and its run's
// TMPDIR below the temp folder, never the folder itself).
func poolChallengeDir(sock string) (string, error) {
	d := strings.TrimSuffix(sock, ".sock") + ".chal"
	_ = os.RemoveAll(d) // stale from a crash: the flock proves no live daemon owns it
	if err := os.Mkdir(d, 0o700); err != nil {
		return "", err
	}
	st, err := os.Lstat(d)
	if err != nil {
		return "", err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || !ok || int(sys.Uid) != os.Getuid() || st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s is not a private folder of this user", d)
	}
	return d, nil
}
