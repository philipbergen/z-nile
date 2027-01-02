package check

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/proofcache"
	"znile/internal/store"
)

type signalInterruptedError struct {
	sig syscall.Signal
}

func (e *signalInterruptedError) Error() string {
	return fmt.Sprintf("interrupted by signal %s", e.sig)
}

func interruptedErr(sig int32, ctxErr error) error {
	if s := syscall.Signal(sig); s != 0 {
		return &signalInterruptedError{sig: s}
	}
	return ctxErr
}

// RunPromoteCheck executes `./zn promote-check <R-id|issue-id>` and returns its exit code. A staged item's runs in a
// throwaway clone with its stage laid over it (f0618).
func RunPromoteCheck(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if len(pos) > 0 && pos[0] != "" {
		if st, item, found, err := stagedItem(ctx, e, pos[0]); err != nil {
			return stateutil.WriteErr(e.Stderr, "promote-check", err)
		} else if found {
			if err := promoteStaged(ctx, e, st, item); err != nil {
				var sigErr *signalInterruptedError
				if errors.As(err, &sigErr) {
					fmt.Fprintf(e.Stderr, "promote-check: %s\n", sigErr)
					return 128 + int(sigErr.sig)
				}
				return stateutil.WriteErr(e.Stderr, "promote-check", err)
			}
			return 0
		}
	}
	if err := runPromoteCheck(ctx, e, pos); err != nil {
		var sigErr *signalInterruptedError
		if errors.As(err, &sigErr) {
			fmt.Fprintf(e.Stderr, "promote-check: %s\n", sigErr)
			return 128 + int(sigErr.sig)
		}
		return stateutil.WriteErr(e.Stderr, "promote-check", err)
	}
	return 0
}

func runPromoteCheck(ctx context.Context, e guardutil.Env, pos []string) error {
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: promote-check <R-id|issue-id>")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}
	var lintMembers []deliveryutil.CheckLintTarget
	var members []store.Item
	includeRaft := false
	if raft.Kind == store.KindRaft {
		ms, merr := tracker.Members(raft.ID)
		if merr != nil {
			return stateutil.EngineErr(merr)
		}
		allNonDone := make(map[string]bool)
		for _, m := range ms {
			if m.State != store.StateDone {
				allNonDone[m.ID] = true
			}
		}
		earlySet := strings.TrimSpace(cli.EnvLookup(e.Environ, "ZN_BIND_EARLY")) != ""
		if raw := strings.TrimSpace(cli.EnvLookup(e.Environ, "ZN_BIND_MEMBERS")); raw != "" {
			byID := make(map[string]store.Item, len(ms))
			for _, m := range ms {
				byID[m.ID] = m
			}
			filtered := make([]store.Item, 0)
			included := make(map[string]bool)
			for _, part := range strings.Split(raw, ",") {
				id := strings.TrimSpace(part)
				if id == "" {
					continue
				}
				m, ok := byID[id]
				if !ok {
					return stateutil.CLIFailf("ZN_BIND_MEMBERS: %s is not a member of %s", id, raft.ID)
				}
				filtered = append(filtered, m)
				included[id] = true
			}
			ms = filtered
			if !earlySet {
				includeRaft = true
				for id := range allNonDone {
					if !included[id] {
						includeRaft = false
						break
					}
				}
			}
		} else {
			includeRaft = !earlySet
		}
		members = ms
		lintMembers = make([]deliveryutil.CheckLintTarget, 0, len(ms))
		for _, m := range ms {
			lintMembers = append(lintMembers, deliveryutil.CheckLintTarget{Dir: m.Dir, ID: m.ID, Kind: m.Kind, State: m.State})
		}
	}
	lintProblems, err := deliveryutil.LintCheckItem(e.RepoRoot, deliveryutil.CheckLintTarget{Dir: raft.Dir, ID: raft.ID, Kind: raft.Kind, State: raft.State}, lintMembers)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if len(lintProblems) > 0 {
		for _, p := range lintProblems {
			fmt.Fprintf(e.Stderr, "check.sh lint: %s\n", p)
		}
		return stateutil.CLIFail("check.sh static lint failed (see above)")
	}
	pDir := proofcache.ProofDir(e.Environ)
	hasPDir := pDir != ""
	canCache := hasPDir && (deliveryutil.DoneGate(e.Environ) != "promoted" || cli.EnvLookup(e.Environ, "ZN_PROOF_CACHE_DIR") != "")
	if raft.Kind == store.KindRaft && !includeRaft {
		canCache = false
	}
	recKey := ""
	recHead := ""
	recBlast := ""
	if canCache && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		var mDirs, mIDs []string
		if raft.Kind == store.KindRaft {
			mDirs = make([]string, 0, len(members))
			mIDs = make([]string, 0, len(members))
			for _, m := range members {
				mDirs = append(mDirs, m.Dir)
				mIDs = append(mIDs, m.ID)
			}
		}
		if inp, okIn := proofcache.ComputePromoteInput(ctx, e.RepoRoot, e.Environ, raft.ID, string(raft.Kind), raft.Dir, mDirs, mIDs); okIn {
			if key, okK := proofcache.PromoteCheckKey(inp); okK {
				res, acqErr := proofcache.AcquireOrWait(ctx, pDir, key, proofcache.KindPromoteCheck, proofcache.LeaseOptions{
					OnWait: func(owner proofcache.LeaseRecord) {
						msg := fmt.Sprintf("proof-cache: waiting on in-flight promote-check %s (%s, pid %d)", raft.ID, key[:12], owner.PID)
						if tp := e.TermProfile(); tp.Layout {
							fmt.Fprintln(e.Stdout, tp.Dim(tp.Teal(msg)))
						} else {
							fmt.Fprintln(e.Stdout, msg)
						}
					},
				})
				if acqErr == nil {
					if res.Hit {
						tp := e.TermProfile()
						if tp.Layout {
							fmt.Fprintln(e.Stdout, tp.Dim(tp.Teal(fmt.Sprintf("proof-cache: hit promote-check %s (%s)", raft.ID, key[:12]))))
							fmt.Fprintln(e.Stdout, tp.Bold(tp.Green("promote-check OK")))
						} else {
							fmt.Fprintf(e.Stdout, "proof-cache: hit promote-check %s (%s)\n", raft.ID, key[:12])
							fmt.Fprintln(e.Stdout, "promote-check OK")
						}
						return nil
					}
					if res.Lease != nil {
						defer res.Lease.Release()
					}
					if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 {
						recKey = key
						recHead = strings.TrimSpace(hOut)
						recBlast = inp.BlastDigest
					}
				} else if ctx.Err() != nil {
					return ctx.Err()
				}
			}
		}
	}
	tp := e.TermProfile()
	head := fmt.Sprintf("=== %s: dry-run promotion of acceptance specs (type check + meta + spec-isolation)", raft.ID)
	if tp.Layout {
		fmt.Fprintln(e.Stdout, tp.Accent(head))
	} else {
		fmt.Fprintln(e.Stdout, head)
	}
	items := members
	if raft.Kind == store.KindRaft && includeRaft {
		items = make([]store.Item, 0, len(members)+1)
		items = append(items, members...)
		items = append(items, *raft)
	} else if raft.Kind != store.KindRaft {
		items, err = deliveryutil.PromotedItems(tracker, *raft)
		if err != nil {
			return stateutil.EngineErr(err)
		}
	}
	copied, ok, checkErr := withPromotedCopies(ctx, e, tracker, *raft, items, func(runCtx context.Context, specs []string) (bool, error) {
		msg := fmt.Sprintf("copied %d acceptance specs", len(specs))
		if tp.Layout {
			fmt.Fprintln(e.Stdout, tp.Dim(tp.Teal(msg)))
		} else {
			fmt.Fprintln(e.Stdout, msg)
		}
		resOK, _, cerr := deliveryutil.PromotedChecksAll(runCtx, e, tracker, *raft, specs, false)
		return resOK, cerr
	})
	_ = copied
	if checkErr != nil {
		return stateutil.EngineErr(checkErr)
	}
	if !ok {
		return stateutil.CLIFail("promoted acceptance specs would break tests/ (see above)")
	}
	if recKey != "" && recHead != "" && recBlast != "" && hasPDir && proofcache.IsCleanTree(ctx, e.RepoRoot, e.Environ) {
		if hOut, _, hCode, hErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--verify", "-q", "HEAD"); hErr == nil && hCode == 0 && strings.TrimSpace(hOut) == recHead {
			proofcache.WriteReceipt(pDir, proofcache.Receipt{
				Version:  proofcache.Version,
				Key:      recKey,
				Kind:     proofcache.KindPromoteCheck,
				OK:       true,
				Head:     recHead,
				BlastSHA: recBlast,
			})
		}
	}
	if tp := e.TermProfile(); tp.Layout {
		fmt.Fprintln(e.Stdout, tp.Bold(tp.Green("promote-check OK")))
	} else {
		fmt.Fprintln(e.Stdout, "promote-check OK")
	}
	return nil
}

func withPromotedCopies(ctx context.Context, e guardutil.Env, tracker *store.Tracker, item store.Item, items []store.Item, fn func(context.Context, []string) (bool, error)) ([]string, bool, error) {
	ch := make(chan os.Signal, 4)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(ch)
	return withPromotedCopiesSig(ctx, e, tracker, item, items, ch, fn)
}

func withPromotedCopiesSig(ctx context.Context, e guardutil.Env, tracker *store.Tracker, _ store.Item, items []store.Item, sigCh <-chan os.Signal, fn func(context.Context, []string) (bool, error)) ([]string, bool, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var signalled atomic.Int32
	if sigCh != nil {
		stopSig := make(chan struct{})
		sigDone := make(chan struct{})
		go func() {
			defer close(sigDone)
			select {
			case s, ok := <-sigCh:
				if ok {
					if sig, isSig := s.(syscall.Signal); isSig {
						signalled.Store(int32(sig))
					}
					cancel()
				}
			case <-stopSig:
			}
		}()
		defer func() {
			close(stopSig)
			<-sigDone
		}()
	}

	var created []string
	// Registered after watcher shutdown so LIFO runs cleanup while signal.Notify is still active.
	defer func() {
		for _, d := range created {
			_ = os.RemoveAll(d)
		}
	}()

	copied := make([]string, 0)
	for _, m := range items {
		if runCtx.Err() != nil {
			return copied, false, interruptedErr(signalled.Load(), runCtx.Err())
		}
		acc := filepath.Join(e.RepoRoot, filepath.FromSlash(m.Dir), "acceptance")
		destRel := deliveryutil.PromotedDir(tracker.Registry, m)
		dest := filepath.Join(e.RepoRoot, filepath.FromSlash(destRel))
		if guardutil.IsDir(acc) && !guardutil.IsDir(dest) {
			if _, statErr := os.Lstat(dest); !os.IsNotExist(statErr) {
				continue
			}
			created = append(created, dest)
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return nil, false, err
			}
			entries, rerr := os.ReadDir(acc)
			if rerr != nil {
				return nil, false, rerr
			}
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				if runCtx.Err() != nil {
					return copied, false, interruptedErr(signalled.Load(), runCtx.Err())
				}
				raw, ferr := os.ReadFile(filepath.Join(acc, ent.Name()))
				if ferr != nil {
					return nil, false, ferr
				}
				if runCtx.Err() != nil {
					return copied, false, interruptedErr(signalled.Load(), runCtx.Err())
				}
				if werr := os.WriteFile(filepath.Join(dest, ent.Name()), raw, 0o644); werr != nil {
					return nil, false, werr
				}
				if strings.HasSuffix(ent.Name(), ".spec.luau") {
					copied = append(copied, destRel+"/"+ent.Name())
				}
			}
		}
	}
	ok, err := fn(runCtx, copied)
	if sig := syscall.Signal(signalled.Load()); sig != 0 {
		return copied, false, &signalInterruptedError{sig: sig}
	}
	if err == nil && runCtx.Err() != nil {
		return copied, false, runCtx.Err()
	}
	return copied, ok, err
}
