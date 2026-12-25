package approve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/store"
)

const (
	// DefaultWaitArmTime is the default per-arm wall-clock bound in seconds (2 hours).
	DefaultWaitArmTime = 7200
	// MaxWaitSeconds is the maximum allowed arm duration or deadline horizon in seconds (36 hours).
	MaxWaitSeconds = 129600
	// DefaultWaitLocalInterval is the local file and git-ref watch cadence.
	DefaultWaitLocalInterval = 200 * time.Millisecond
	// DefaultWaitRemoteInterval is the remote git fetch fallback cadence.
	DefaultWaitRemoteInterval = 60 * time.Second
	// defaultWaitRemoteTimeout bounds each remote fetch/sync command.
	defaultWaitRemoteTimeout = 30 * time.Second
	// maxApprovalSnapshotBytes caps how many bytes of approval.md are hashed per local snapshot tick.
	maxApprovalSnapshotBytes = 1 << 20
	usageWait                = "usage: approve --wait --until <epoch> [--time <seconds>] <issue-id>..."
)

// WaitDeps injects clock, sleeping, local watching, approval checking, and remote fallback steps for RunWaitLoop.
type WaitDeps struct {
	Now               func() time.Time
	Sleep             func(ctx context.Context, d time.Duration) error
	Check             func() bool
	Snapshot          func() string
	Fetch             func(ctx context.Context)
	IsMainWithAdvance func(ctx context.Context) bool
	Sync              func(ctx context.Context)
}

// ParseWaitBounds validates --until and optional --time options against now and returns the deadline epoch and arm duration.
func ParseWaitBounds(now time.Time, opts map[string][]string) (int64, int, error) {
	untilVals := opts["--until"]
	if len(untilVals) != 1 {
		if len(untilVals) == 0 {
			return 0, 0, fmt.Errorf("--until is required")
		}
		return 0, 0, fmt.Errorf("--until must be provided exactly once")
	}
	untilEpoch, err := parseASCIIUint(untilVals[0])
	if err != nil || untilEpoch <= 0 {
		return 0, 0, fmt.Errorf("--until must be a positive Unix epoch integer, got %q", untilVals[0])
	}
	if untilEpoch > now.Unix()+MaxWaitSeconds {
		return 0, 0, fmt.Errorf("--until (%d) exceeds maximum horizon of %d seconds from now", untilEpoch, MaxWaitSeconds)
	}

	armSeconds := DefaultWaitArmTime
	if timeVals := opts["--time"]; len(timeVals) > 0 {
		if len(timeVals) != 1 {
			return 0, 0, fmt.Errorf("--time must be provided exactly once")
		}
		parsed, perr := parseASCIIUint(timeVals[0])
		if perr != nil || parsed < 1 || parsed > MaxWaitSeconds {
			return 0, 0, fmt.Errorf("--time must be an integer in 1..%d, got %q", MaxWaitSeconds, timeVals[0])
		}
		armSeconds = int(parsed)
	}
	return untilEpoch, armSeconds, nil
}

func parseASCIIUint(raw string) (int64, error) {
	if raw == "" {
		return 0, errors.New("empty")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, errors.New("non-digit")
		}
	}
	return strconv.ParseInt(raw, 10, 64)
}

func waitCtxExit(err error) int {
	if errors.Is(err, context.DeadlineExceeded) {
		return 124
	}
	return 130
}

// RunWaitLoop runs the bounded approval-wait loop and returns 0 (all approved), 3 (deadline expired), 124 (arm timeout or deadline context), or 130 (context canceled).
func RunWaitLoop(ctx context.Context, deps WaitDeps, untilEpoch int64, armSeconds int, localInterval, remoteInterval time.Duration) int {
	if ctx.Err() != nil {
		return waitCtxExit(ctx.Err())
	}
	startedAt := deps.Now()
	deadlineAt := time.Unix(untilEpoch, 0)
	if !startedAt.Before(deadlineAt) {
		return 3
	}
	armEnd := startedAt.Add(time.Duration(armSeconds) * time.Second)
	stopAt := armEnd
	if deadlineAt.Before(stopAt) {
		stopAt = deadlineAt
	}
	boundExit := func() int {
		if ctx.Err() != nil {
			return waitCtxExit(ctx.Err())
		}
		if !deps.Now().Before(deadlineAt) {
			return 3
		}
		return 124
	}
	remoteTimeout := func() (context.Context, context.CancelFunc) {
		now := deps.Now()
		rem := stopAt.Sub(now)
		if rem > defaultWaitRemoteTimeout {
			rem = defaultWaitRemoteTimeout
		}
		if rem < 0 {
			rem = 0
		}
		return context.WithTimeout(ctx, rem)
	}
	runSync := func() {
		if !deps.Now().Before(stopAt) {
			return
		}
		syncCtx, cancel := remoteTimeout()
		defer cancel()
		if deps.IsMainWithAdvance(syncCtx) {
			deps.Sync(syncCtx)
		}
	}
	runRemote := func() {
		if !deps.Now().Before(stopAt) {
			return
		}
		remoteCtx, cancel := remoteTimeout()
		defer cancel()
		deps.Fetch(remoteCtx)
		if remoteCtx.Err() == nil && deps.IsMainWithAdvance(remoteCtx) {
			deps.Sync(remoteCtx)
		}
	}

	if deps.Check() {
		return 0
	}
	if ctx.Err() != nil {
		return waitCtxExit(ctx.Err())
	}

	// Perform one remote fallback cycle at t=0 when the initial local check fails.
	runRemote()
	if ctx.Err() != nil {
		return waitCtxExit(ctx.Err())
	}
	nextRemoteAt := deps.Now().Add(remoteInterval)
	prevSnap := deps.Snapshot()
	if deps.Check() {
		return 0
	}

	for {
		now := deps.Now()
		if ctx.Err() != nil {
			return waitCtxExit(ctx.Err())
		}
		if !now.Before(stopAt) {
			return boundExit()
		}
		if !now.Before(nextRemoteAt) {
			runRemote()
			if ctx.Err() != nil {
				return waitCtxExit(ctx.Err())
			}
			nextRemoteAt = deps.Now().Add(remoteInterval)
			prevSnap = deps.Snapshot()
			if deps.Check() {
				return 0
			}
			continue
		}
		sleepFor := localInterval
		if rem := stopAt.Sub(now); rem < sleepFor {
			sleepFor = rem
		}
		if rem := nextRemoteAt.Sub(now); rem < sleepFor {
			sleepFor = rem
		}
		if sleepFor > 0 {
			if err := deps.Sleep(ctx, sleepFor); err != nil {
				if ctx.Err() != nil {
					return waitCtxExit(ctx.Err())
				}
				return waitCtxExit(err)
			}
		}
		if ctx.Err() != nil {
			return waitCtxExit(ctx.Err())
		}
		now = deps.Now()
		if !now.Before(stopAt) {
			return boundExit()
		}
		if !now.Before(nextRemoteAt) {
			continue
		}
		snap := deps.Snapshot()
		if snap != prevSnap {
			runSync()
			if ctx.Err() != nil {
				return waitCtxExit(ctx.Err())
			}
			prevSnap = deps.Snapshot()
			if deps.Check() {
				return 0
			}
		}
	}
}

func waitFail(w io.Writer, format string, args ...any) (int, error) {
	fmt.Fprintf(w, "approve: "+format+"\n"+usageWait+"\n", args...)
	return 2, nil
}

// wait validates arguments, prints the deadline header, installs signal handlers, and watches for approval.
func (c *command) wait(pos []string, opts map[string][]string) (int, error) {
	if cli.EnvLookup(c.env.Environ, "ZN_DISPATCH") != "" {
		return waitFail(c.env.Stderr, "approve --wait is refused while ZN_DISPATCH is set: headless runs wait through ./zn dispatch, not approve --wait.")
	}
	if k := unknown(opts, "--wait", "--until", "--time"); k != "" {
		return waitFail(c.env.Stderr, "approve --wait: unknown or incompatible option %s", k)
	}
	untilEpoch, armSeconds, err := ParseWaitBounds(time.Now(), opts)
	if err != nil {
		return waitFail(c.env.Stderr, "approve --wait: %s", err)
	}
	if len(pos) == 0 {
		return waitFail(c.env.Stderr, "approve --wait requires at least one issue id")
	}
	for _, arg := range pos {
		if !store.IsIssueID(arg) {
			return waitFail(c.env.Stderr, "approve --wait: %s is not an issue id", arg)
		}
	}
	ids := dedupeIDs(pos)

	var sigCode atomic.Int32
	waitCtx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	done := make(chan struct{})
	var sigWG sync.WaitGroup
	sigWG.Add(1)
	go func() {
		defer sigWG.Done()
		select {
		case sig := <-sigCh:
			if sig == syscall.SIGTERM {
				sigCode.Store(143)
			} else {
				sigCode.Store(130)
			}
			cancel()
		case <-done:
		}
	}()
	defer func() {
		close(done)
		sigWG.Wait()
	}()

	c.say("approval monitor: until %d", untilEpoch)

	gitDirRaw, _, _ := stateutil.TryGit(waitCtx, c.env, "rev-parse", "--git-dir")
	gitCommonRaw, _, _ := stateutil.TryGit(waitCtx, c.env, "rev-parse", "--git-common-dir")
	gitDir := resolveGitPath(c.env.RepoRoot, gitDirRaw)
	gitCommonDir := resolveGitPath(c.env.RepoRoot, gitCommonRaw)

	waitCmd := &command{ctx: waitCtx, env: c.env, opts: c.opts}
	deps := WaitDeps{
		Now: time.Now,
		Sleep: func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		},
		Check: func() bool {
			return waitCmd.allApproved(ids)
		},
		Snapshot: func() string {
			return localSnapshot(c.env.RepoRoot, gitDir, gitCommonDir, ids)
		},
		Fetch: func(ctx context.Context) {
			fetchOrigin(ctx, c.env)
		},
		IsMainWithAdvance: func(ctx context.Context) bool {
			return isMainWithAdvance(ctx, c.env)
		},
		Sync: func(ctx context.Context) {
			waitCmd.runSyncQuiet(ctx)
		},
	}

	code := RunWaitLoop(waitCtx, deps, untilEpoch, armSeconds, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
	if sc := sigCode.Load(); sc != 0 {
		return int(sc), nil
	}
	if code == 0 {
		c.say("approval monitor: approved %s", strings.Join(ids, " "))
	}
	return code, nil
}

// allApproved returns true only when every id in ids exists locally and passes checkOne.
func (c *command) allApproved(ids []string) bool {
	tracker, err := store.OpenTracker(c.env.RepoRoot)
	if err != nil {
		return false
	}
	for _, id := range ids {
		if _, _, err := c.checkOne(tracker, id); err != nil {
			return false
		}
	}
	return true
}

func resolveGitPath(repoRoot, p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(repoRoot, p))
}

func fetchOrigin(ctx context.Context, env guardutil.Env) {
	_, _, _ = stateutil.TryGit(ctx, env, "fetch", "-q", "origin")
}

func isMainWithAdvance(ctx context.Context, env guardutil.Env) bool {
	branch, _, ok := stateutil.TryGit(ctx, env, "symbolic-ref", "--short", "-q", "HEAD")
	if !ok || branch != "main" {
		return false
	}
	remoteSHA, _, ok := stateutil.TryGit(ctx, env, "rev-parse", "-q", "--verify", "refs/remotes/origin/main")
	if !ok || remoteSHA == "" {
		return false
	}
	headSHA, _, ok := stateutil.TryGit(ctx, env, "rev-parse", "-q", "--verify", "HEAD")
	if !ok || headSHA == "" {
		return false
	}
	return headSHA != remoteSHA
}

func (c *command) runSyncQuiet(ctx context.Context) {
	quietEnv := c.env
	quietEnv.Stdout = io.Discard
	quietEnv.Stderr = io.Discard
	var code int
	if c.opts.RunSync != nil {
		code = c.opts.RunSync(ctx, quietEnv)
	} else {
		code = runSyncFallback(ctx, quietEnv)
	}
	if code != 0 && isMainWithAdvance(ctx, quietEnv) {
		_, _, _ = stateutil.TryGit(ctx, quietEnv, "merge", "--ff-only", "--quiet", "refs/remotes/origin/main")
	}
}

func runSyncFallback(ctx context.Context, env guardutil.Env) int {
	bin := ""
	if exe, err := os.Executable(); err == nil && !strings.HasSuffix(exe, ".test") {
		bin = exe
	} else {
		znBin := filepath.Join(env.RepoRoot, "zn")
		if info, serr := os.Stat(znBin); serr != nil || info.IsDir() {
			return 1
		}
		bin = znBin
	}
	cmd := exec.CommandContext(ctx, bin, "sync", "--sync-board")
	cmd.Dir = env.RepoRoot
	cmd.Env = env.Environ
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return 1
	}
	return 0
}

// localSnapshot builds a deterministic digest of watched issue files, promoted specs, approval.md bytes, and git refs.
func localSnapshot(repoRoot, gitDir, gitCommonDir string, ids []string) string {
	var b strings.Builder
	tracker, err := store.OpenTracker(repoRoot)
	if err != nil {
		b.WriteString("tracker-err:")
		b.WriteString(err.Error())
		b.WriteByte('\n')
	} else {
		for _, p := range tracker.Registry.Projects {
			for _, sub := range []string{"issues", "issues/active", "issues/done"} {
				dir := filepath.Join(repoRoot, filepath.FromSlash(p.Root), filepath.FromSlash(sub))
				b.WriteString("dir:")
				b.WriteString(p.Root)
				b.WriteByte('/')
				b.WriteString(sub)
				b.WriteByte(':')
				writeStat(&b, dir)
				b.WriteByte('\n')
			}
		}
		for _, id := range ids {
			item, ierr := tracker.Get(id)
			if ierr != nil || item == nil {
				b.WriteString("issue:")
				b.WriteString(id)
				b.WriteString(":missing\n")
				continue
			}
			b.WriteString("issue:")
			b.WriteString(id)
			b.WriteByte(':')
			b.WriteString(item.Dir)
			b.WriteByte(':')
			b.WriteString(string(item.State))
			b.WriteByte('\n')
			itemAbs := filepath.Join(repoRoot, filepath.FromSlash(item.Dir))
			for _, path := range []string{
				filepath.Join(repoRoot, filepath.FromSlash(item.Doc)),
				filepath.Join(itemAbs, "check.sh"),
				filepath.Join(itemAbs, query.GuessesFile),
				filepath.Join(itemAbs, "rework.md"),
			} {
				b.WriteString("f:")
				b.WriteString(path)
				b.WriteByte(':')
				writeStat(&b, path)
				b.WriteByte('\n')
			}
			writeTreeStat(&b, "acc:"+id, filepath.Join(itemAbs, "acceptance"))
			promoted := filepath.Join(repoRoot, filepath.FromSlash(tracker.Registry.PromotedDir(item.Root, item.ID)))
			writeTreeStat(&b, "prom:"+id, promoted)
			writeApprovalDigest(&b, id, filepath.Join(itemAbs, query.ApprovalFile))
		}
	}
	if gitDir != "" {
		b.WriteString("git:HEAD:")
		writeStat(&b, filepath.Join(gitDir, "HEAD"))
		b.WriteByte('\n')
	}
	if gitCommonDir != "" {
		b.WriteString("git:packed-refs:")
		writeStat(&b, filepath.Join(gitCommonDir, "packed-refs"))
		b.WriteByte('\n')
		writeTreeStat(&b, "refs/heads", filepath.Join(gitCommonDir, "refs", "heads"))
		writeTreeStat(&b, "refs/remotes/origin", filepath.Join(gitCommonDir, "refs", "remotes", "origin"))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func writeStat(b *strings.Builder, path string) {
	info, err := os.Stat(path)
	if err != nil {
		b.WriteString("missing")
		return
	}
	if info.IsDir() {
		b.WriteString("d:")
	} else {
		b.WriteString("f:")
	}
	b.WriteString(strconv.FormatUint(uint64(info.Mode()), 8))
	b.WriteByte(':')
	b.WriteString(strconv.FormatInt(info.Size(), 10))
	b.WriteByte(':')
	b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
}

func writeTreeStat(b *strings.Builder, label, root string) {
	b.WriteString("tree:")
	b.WriteString(label)
	b.WriteByte(':')
	if _, err := os.Stat(root); err != nil {
		b.WriteString("missing\n")
		return
	}
	b.WriteByte('\n')
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			b.WriteString("err:")
			b.WriteString(path)
			b.WriteByte('\n')
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			rel = path
		}
		b.WriteString("e:")
		b.WriteString(filepath.ToSlash(rel))
		b.WriteByte(':')
		if info, ierr := os.Stat(path); ierr != nil {
			b.WriteString("missing")
		} else {
			if d.IsDir() {
				b.WriteString("d:")
			} else {
				b.WriteString("f:")
			}
			b.WriteString(strconv.FormatUint(uint64(info.Mode()), 8))
			b.WriteByte(':')
			b.WriteString(strconv.FormatInt(info.Size(), 10))
			b.WriteByte(':')
			b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
		}
		b.WriteByte('\n')
		return nil
	})
}

func writeApprovalDigest(b *strings.Builder, id, path string) {
	b.WriteString("approval:")
	b.WriteString(id)
	b.WriteByte(':')
	writeStat(b, path)
	f, err := os.Open(path)
	if err != nil {
		b.WriteByte('\n')
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		b.WriteByte('\n')
		return
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, maxApprovalSnapshotBytes)); err == nil {
		b.WriteByte(':')
		b.WriteString(hex.EncodeToString(h.Sum(nil)))
	}
	b.WriteByte('\n')
}
