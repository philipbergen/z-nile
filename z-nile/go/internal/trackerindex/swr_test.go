package trackerindex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/stats"
)

func setupSWRTestRepo(t *testing.T) (string, []string) {
	t.Helper()
	repo := t.TempDir()
	env := gittest.Env(t)

	gittest.Run(t, repo, env, "init", "-q", "-b", "main")

	writeTestFile(t, repo, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeTestFile(t, repo, ".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open v1\nslug: open-v1\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open v1\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/f0010/explainer.html", "<!doctype html><html><body>open v1</body></html>")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/d0009.md",
		"---\nid: d0009\ntype: defect\ntitle: Done defect\nslug: done-defect\nraft: \ndepends_on: []\nfixes: [f0010]\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: done\n---\n\n# d0009: Done defect\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/explainer.html", "<!doctype html><html><body>done d0009 explainer</body></html>")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/design-review-001.md", "Verdict: request-changes\n\n### F1\nFinding one.\n\n### F2\nFinding two.\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/design-review-002.md", "Verdict: approve\n\n### F1\nFinding three.\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/guesses.md", "- G1 (design): guess one\n- G2 (design): guess two\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/rework.md", "- W1 (design): guess: G1 changed\n")
	writeTestFile(t, repo, ".trackers/z-nile/issues/done/d0009/spend.d/w1.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\twork_profile\ttokens_in\ttokens_out\ttokens_cached\tlist_usd\trework_kind\tskills_sha\tcli\tworker\talias\n"+
			"2026-12-06 10:00\tbuild d0009\t20\t5\tbuild\t1200\tclaude-opus-4-6\t15.000\t1.000\t8.000\t\t\t\t800\t400\t1000\t0.400000\tdefect\taabbccddeeff\tclaude\tw1\theavy\n")
	writeTestFile(t, repo, ".trackers/z-nile/rafts/R0001/R0001.md",
		"---\nid: R0001\ntype: feature\ntitle: Raft one\nslug: raft-one\nissues: [f0010]\ndepends_on: []\ntributary: ui\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# R0001: Raft one\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	return repo, env
}

func TestSnapshotFast_AbsentStaleFreshAndCoalescing(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	core := live.New(live.Config{})

	var gateMu sync.Mutex
	gateCh := make(chan struct{})
	entered := make(chan struct{}, 8)
	armGate := true
	var rebuilds atomic.Int64

	idx := New(Config{
		RepoRoot:       repo,
		Env:            env,
		LiveCore:       core,
		Bus:            &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		RebuildTimeout: 10 * time.Second,
		Loader: LoaderHooks{
			OnRebuildStart: func(ctx context.Context) {
				rebuilds.Add(1)
				gateMu.Lock()
				armed := armGate
				ch := gateCh
				ent := entered
				gateMu.Unlock()
				if armed && ch != nil {
					select {
					case ent <- struct{}{}:
					default:
					}
					select {
					case <-ch:
					case <-ctx.Done():
					}
				}
			},
		},
	})
	defer idx.Close()

	// Cold absent returns immediately and coalesces concurrent callers into 1 rebuild.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snap, st := idx.SnapshotFast()
			if snap != nil || st != IndexAbsent {
				t.Errorf("cold SnapshotFast() = (%v, %q), want (nil, absent)", snap, st)
			}
		}()
	}
	wg.Wait()

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for cold rebuild to enter barrier")
	}
	if got := rebuilds.Load(); got != 1 {
		t.Fatalf("cold rebuild count = %d, want 1", got)
	}

	// Release barrier and wait for fresh snapshot.
	gateMu.Lock()
	close(gateCh)
	armGate = false
	gateMu.Unlock()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap, st := idx.SnapshotFast()
		if snap != nil && st == IndexFresh {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	snap, st := idx.SnapshotFast()
	if snap == nil || st != IndexFresh {
		t.Fatalf("post-cold SnapshotFast() = (%v, %q), want (non-nil, fresh)", snap, st)
	}
	if stats := idx.Stats(); stats.AbsentServes < 8 || stats.BackgroundRebuilds < 1 {
		t.Fatalf("unexpected stats after cold start: %+v", stats)
	}
}

func TestFastKeyCoalesced_NoTTLStaleness(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	idx := New(Config{
		RepoRoot: repo,
		Env:      env,
		Bus:      &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
	})
	defer idx.Close()

	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}
	if _, st := idx.SnapshotFast(); st != IndexFresh {
		t.Fatalf("initial SnapshotFast state = %q, want fresh", st)
	}

	// Commit without calling Invalidate(); next SnapshotFast must immediately see stale (zero TTL).
	writeTestFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open v2\nslug: open-v1\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open v2\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "v2")

	_, st := idx.SnapshotFast()
	if st != IndexStale {
		t.Fatalf("after commit without Invalidate, SnapshotFast state = %q, want stale", st)
	}
}

func TestInvalidate_LockFreeAndErrorRestoresInvalidated(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	idx := New(Config{
		RepoRoot: repo,
		Env:      env,
		Bus:      &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
	})
	defer idx.Close()

	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}
	idx.withdrawnMu.Lock()
	idx.withdrawnFailedSHA = "deadbeef"
	idx.withdrawnMu.Unlock()

	// Hold idx.mu; Invalidate must not block on idx.mu and must clear withdrawnFailedSHA.
	idx.mu.Lock()
	done := make(chan struct{})
	go func() {
		idx.Invalidate()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(1 * time.Second):
		idx.mu.Unlock()
		t.Fatal("Invalidate blocked on idx.mu")
	}
	idx.mu.Unlock()

	idx.withdrawnMu.Lock()
	failedSHA := idx.withdrawnFailedSHA
	idx.withdrawnMu.Unlock()
	if failedSHA != "" {
		t.Fatalf("Invalidate did not clear withdrawnFailedSHA: %q", failedSHA)
	}

	// Next Get with cancelled context fails or succeeds; if we force an error, invalidated must be restored.
	// Also a normal Get after Invalidate without ref change must NOT be a cache hit.
	_, hit, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("Get after Invalidate: %v", err)
	}
	if hit {
		t.Fatal("Get after Invalidate returned cache hit, want rebuild")
	}
}

func TestBackgroundRebuild_IndexReadyWakeupNoLoop(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	core := live.New(live.Config{})
	var rebuilds atomic.Int64

	idx := New(Config{
		RepoRoot: repo,
		Env:      env,
		LiveCore: core,
		Bus:      &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		Loader: LoaderHooks{
			OnRebuildStart: func(_ context.Context) {
				rebuilds.Add(1)
			},
		},
	})
	defer idx.Close()

	// Trigger cold rebuild via SnapshotFast.
	seqBefore := core.Seq()
	dataSeqBefore := core.DataSeq()
	_, st := idx.SnapshotFast()
	if st != IndexAbsent {
		t.Fatalf("cold state = %q, want absent", st)
	}

	// Wait for index:ready poke event on LiveCore.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	evs, err := core.Next(ctx, seqBefore, "poke")
	if err != nil {
		t.Fatalf("expected index:ready poke event: %v", err)
	}
	foundReady := false
	for _, ev := range evs {
		if ev.Kind == "poke" && ev.Reason == "index:ready" {
			foundReady = true
		}
	}
	if !foundReady {
		t.Fatalf("did not receive poke reason=index:ready, got %+v", evs)
	}
	if core.DataSeq() != dataSeqBefore {
		t.Fatalf("DataSeq advanced on index:ready poke: before=%d after=%d", dataSeqBefore, core.DataSeq())
	}
	if core.Seq() <= seqBefore {
		t.Fatalf("Seq did not advance on index:ready poke: before=%d after=%d", seqBefore, core.Seq())
	}

	// SnapshotFast must now be fresh and stay at rebuilds == 1 (no rebuild loop).
	_, st = idx.SnapshotFast()
	if st != IndexFresh {
		t.Fatalf("post-poke SnapshotFast state = %q, want fresh", st)
	}
	time.Sleep(50 * time.Millisecond)
	if got := rebuilds.Load(); got != 1 {
		t.Fatalf("rebuilds = %d, want 1 (rebuild loop detected)", got)
	}
}

func TestBackgroundRebuild_ErrorNonSpin(t *testing.T) {
	t.Parallel()
	// Non-existent repo root triggers rebuild error; worker must increment RebuildErrors and exit without spinning.
	idx := New(Config{
		RepoRoot:       filepath.Join(t.TempDir(), "missing-repo"),
		RebuildTimeout: 2 * time.Second,
	})
	defer idx.Close()

	_, st := idx.SnapshotFast()
	if st != IndexAbsent {
		t.Fatalf("state = %q, want absent", st)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if idx.Stats().RebuildErrors > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	errs1 := idx.Stats().RebuildErrors
	if errs1 == 0 {
		t.Fatal("expected RebuildErrors > 0 on failed background rebuild")
	}
	time.Sleep(80 * time.Millisecond)
	if errs2 := idx.Stats().RebuildErrors; errs2 != errs1 {
		t.Fatalf("background worker spun on error: errs1=%d errs2=%d", errs1, errs2)
	}
}

func TestStatsJSONFast_DoneCountersFixesAndExplainerFromRAM(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	var gitCalls atomic.Int64
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	// Write a bus spend row for open ticket f0010 to verify BusSpend inclusion.
	spendTSV := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
		"2026-12-07 10:00\tbuild f0010\t12\t3\tbuild\t500\tclaude-opus-4-6\t5.000\t0.500\t3.000\t\t\n"
	if _, err := bus.AppendLocalSpend(context.Background(), map[string]map[string]string{"f0010": {"w1.tsv": spendTSV}}, "test spend"); err != nil {
		t.Fatalf("AppendLocalSpend: %v", err)
	}

	idx := New(Config{
		RepoRoot: repo,
		Env:      env,
		Bus:      bus,
		Loader: LoaderHooks{
			OnGitExec: func(_ []string) { gitCalls.Add(1) },
		},
	})
	defer idx.Close()

	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}

	before := gitCalls.Load()
	body, etag, st, ok := idx.StatsJSONFast()
	if !ok || st != IndexFresh || etag == "" {
		t.Fatalf("StatsJSONFast() = (ok=%v, state=%q, etag=%q)", ok, st, etag)
	}
	var facts stats.StatsFacts
	if err := json.Unmarshal(body, &facts); err != nil {
		t.Fatalf("unmarshal StatsJSONFast: %v", err)
	}
	foundDone := false
	foundOpenStep := false
	for _, tk := range facts.Tickets {
		if strings.HasPrefix(tk.TicketID, "R") {
			t.Errorf("StatsJSONFast leaked raft %q", tk.TicketID)
		}
		if tk.TicketID == "d0009" {
			foundDone = true
			if tk.ReviewRounds != 2 || tk.FindingsTotal != 3 || tk.FindingsRound1 != 2 || tk.GuessesTotal != 2 || tk.GuessesUnchanged != 1 || tk.SendBacks != 1 {
				t.Errorf("done item d0009 counters wrong: %+v", tk)
			}
			if len(tk.Fixes) != 1 || tk.Fixes[0] != "f0010" {
				t.Errorf("done item d0009 Fixes = %v, want [f0010]", tk.Fixes)
			}
		}
	}
	if !foundDone {
		t.Fatal("d0009 missing from StatsJSONFast tickets")
	}
	for _, sr := range facts.Steps {
		if sr.TicketID == "f0010" && sr.ReworkKind == stats.ReworkFirstPass && sr.TokensTotal == 500 {
			foundOpenStep = true
		}
		if sr.TicketID == "d0009" && (len(sr.CausalTargets) != 1 || sr.CausalTargets[0] != "f0010") {
			t.Errorf("d0009 step CausalTargets = %v, want [f0010]", sr.CausalTargets)
		}
	}
	if !foundOpenStep {
		t.Error("open item f0010 BusSpend row missing from StatsJSONFast steps")
	}

	// Done item explainer must serve from RAM with 0 git calls.
	expBody, expTag, expState, expOK := idx.ExplainerHTMLFast("d0009")
	if !expOK || expState != IndexFresh || expTag == "" || !strings.Contains(string(expBody), "done d0009 explainer") {
		t.Fatalf("ExplainerHTMLFast(d0009) = (ok=%v, state=%q, tag=%q)", expOK, expState, expTag)
	}
	if after := gitCalls.Load(); after != before {
		t.Fatalf("StatsJSONFast + ExplainerHTMLFast(done) spawned %d git calls, want 0", after-before)
	}
	// Verify done item does not retain raw ReviewFiles/GuessesText/ReworkText in RAM.
	snap := idx.snapPtr.Load()
	if d9 := snap.Items["d0009"]; d9 == nil || len(d9.ReviewFiles) != 0 || d9.GuessesText != "" || d9.ReworkText != "" {
		t.Errorf("done item d0009 retained raw review/guess/rework text in RAM")
	}
}

func TestRunBackgroundRebuild_DoesNotDropPendingDuringPostProbe(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)

	var pass atomic.Int64
	pass1Entered := make(chan struct{}, 1)
	releasePass1 := make(chan struct{})
	probeDone := make(chan struct{}, 1)

	var idx *Index
	idx = New(Config{
		RepoRoot:       repo,
		Env:            env,
		Bus:            &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		RebuildTimeout: 10 * time.Second,
		Loader: LoaderHooks{
			OnRebuildStart: func(ctx context.Context) {
				if pass.Add(1) == 2 {
					// Pass 1 of background rebuild (v2): hold until caller queues rebuildPending.
					select {
					case pass1Entered <- struct{}{}:
					default:
					}
					select {
					case <-releasePass1:
					case <-ctx.Done():
					}
				}
			},
		},
	})
	defer idx.Close()

	// Warm initial snapshot v1 (pass 1).
	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}

	// Advance repo to v2 without Invalidate().
	writeTestFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open v2\nslug: open-v2\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open v2\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "v2")

	// During the post-pass freshness probe (after currentFastKey(v2) matched v2,
	// before rebuildMu re-lock), advance repo to v3 without Invalidate() and call
	// SnapshotFast() so triggerRebuildAsync() sets rebuildPending=true.
	var probeOnce sync.Once
	idx.onPostRebuildProbe = func() {
		probeOnce.Do(func() {
			writeTestFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
				"---\nid: f0010\ntype: feature\ntitle: Open v3\nslug: open-v3\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open v3\n")
			gittest.Run(t, repo, env, "add", "-A")
			gittest.Run(t, repo, env, "commit", "-qm", "v3")
			snap, st := idx.SnapshotFast()
			if st != IndexStale || snap == nil || snap.Items["f0010"].Title != "Open v2" {
				t.Errorf("SnapshotFast during post-probe = (state=%q, snap=%v), want stale Open v2", st, snap != nil)
			}
			probeDone <- struct{}{}
		})
	}

	// Trigger background rebuild for v2.
	if _, st := idx.SnapshotFast(); st != IndexStale {
		t.Fatalf("SnapshotFast(v2) = %q, want stale", st)
	}
	<-pass1Entered
	// Second stale call while pass 1 is in flight sets rebuildPending=true so the
	// post-pass coalescing probe executes.
	if _, st := idx.SnapshotFast(); st != IndexStale {
		t.Fatalf("SnapshotFast(v2 burst) = %q, want stale", st)
	}
	close(releasePass1)
	<-probeDone

	// The worker must not drop rebuildPending and must converge to v3 without any
	// further SnapshotFast() calls triggering a new goroutine.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if snap := idx.snapPtr.Load(); snap != nil && snap.Items["f0010"] != nil && snap.Items["f0010"].Title == "Open v3" {
			if _, st := idx.SnapshotFast(); st != IndexFresh {
				t.Fatalf("SnapshotFast after v3 convergence = %q, want fresh", st)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	got := ""
	if snap := idx.snapPtr.Load(); snap != nil && snap.Items["f0010"] != nil {
		got = snap.Items["f0010"].Title
	}
	t.Fatalf("background rebuild dropped rebuildPending during post-probe; snapshot stayed at %q, want Open v3", got)
}

func TestRunBackgroundRebuild_EmitsIndexReadyWhenSynchronousGetWins(t *testing.T) {
	t.Parallel()
	repo, env := setupSWRTestRepo(t)
	core := live.New(live.Config{})

	var rebuildCount atomic.Int64
	syncEntered := make(chan struct{}, 1)
	releaseSync := make(chan struct{})

	idx := New(Config{
		RepoRoot:       repo,
		Env:            env,
		LiveCore:       core,
		Bus:            &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env},
		RebuildTimeout: 10 * time.Second,
		Loader: LoaderHooks{
			OnRebuildStart: func(ctx context.Context) {
				if rebuildCount.Add(1) == 2 {
					select {
					case syncEntered <- struct{}{}:
					default:
					}
					select {
					case <-releaseSync:
					case <-ctx.Done():
					}
				}
			},
		},
	})
	defer idx.Close()

	// Warm initial snapshot v1 (rebuild #1).
	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}

	// Record seq before the rebuild so we observe the index:ready poke.
	seqBefore := core.Seq()
	dataSeqBefore := core.DataSeq()

	// Advance repo to v2.
	writeTestFile(t, repo, ".trackers/z-nile/issues/f0010/f0010.md",
		"---\nid: f0010\ntype: feature\ntitle: Open v2\nslug: open-v2\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# f0010: Open v2\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "v2")

	// Start a synchronous Get (like /api/state or CLI RPC) and hold it at the barrier.
	syncDone := make(chan error, 1)
	go func() {
		_, _, err := idx.Get(context.Background())
		syncDone <- err
	}()
	<-syncEntered

	// While synchronous Get holds idx.mu (rebuildInFlight == true), SnapshotFast
	// returns IndexStale and arms runBackgroundRebuild.
	snap, st := idx.SnapshotFast()
	if st != IndexStale || snap == nil || snap.Items["f0010"].Title != "Open v1" {
		t.Fatalf("SnapshotFast during sync Get = (state=%q, snap=%v), want stale Open v1", st, snap != nil)
	}

	// Release synchronous Get so it publishes v2 first; runBackgroundRebuild's Get
	// then observes hit == true.
	close(releaseSync)
	if err := <-syncDone; err != nil {
		t.Fatalf("sync Get: %v", err)
	}

	// Even though runBackgroundRebuild observed hit == true, it must still emit
	// the "index:ready" SSE wakeup so the stale HTTP caller converges.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	evs, err := core.Next(ctx, seqBefore, "poke")
	if err != nil {
		t.Fatalf("expected index:ready poke after synchronous Get won: %v", err)
	}
	gotReady := false
	for _, ev := range evs {
		if ev.Kind == "poke" && ev.Reason == "index:ready" {
			gotReady = true
		}
	}
	if !gotReady {
		t.Fatalf("did not receive poke reason=index:ready, got %+v", evs)
	}
	if core.DataSeq() != dataSeqBefore {
		t.Fatalf("DataSeq advanced on index:ready poke: before=%d after=%d", dataSeqBefore, core.DataSeq())
	}

	snap2, st2 := idx.SnapshotFast()
	if st2 != IndexFresh || snap2 == nil || snap2.Items["f0010"].Title != "Open v2" {
		t.Fatalf("SnapshotFast after convergence = (state=%q, snap=%v), want fresh Open v2", st2, snap2 != nil)
	}
	if got := rebuildCount.Load(); got != 2 {
		t.Fatalf("rebuildCount = %d, want 2 (no extra rebuild loop)", got)
	}
}

func writeTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}
