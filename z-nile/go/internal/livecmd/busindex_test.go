package livecmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/gittest"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

func setupBusTwoClones(t *testing.T) (origin, c1, c2 string, env []string) {
	t.Helper()
	env = gittest.Env(t)
	tmp := t.TempDir()
	origin = filepath.Join(tmp, "origin.git")
	c1 = filepath.Join(tmp, "c1")
	c2 = filepath.Join(tmp, "c2")

	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, c1)
	if err := os.MkdirAll(filepath.Join(c1, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1, "z-nile/projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	itemDir := filepath.Join(c1, ".trackers/z-nile/issues/c0010")
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: new\n---\n\n# c0010: One\n"
	if err := os.WriteFile(filepath.Join(itemDir, "c0010.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, c1, env, "add", "-A")
	gittest.Run(t, c1, env, "commit", "-qm", "seed")
	gittest.Run(t, c1, env, "push", "-q", "-u", "origin", "main")
	gittest.Run(t, tmp, env, "clone", "-q", origin, c2)
	return origin, c1, c2, env
}

// TestBusSyncerBeatOnlyLivenessPropagation verifies that a worker sending only
// beat ops has its refreshed Heard timestamp pushed to refs/zn/state/heartbeats
// so remote hosts do not falsely mark it lost past LostAfter.
func TestBusSyncerBeatOnlyLivenessPropagation(t *testing.T) {
	t.Parallel()
	_, c1, c2, env := setupBusTwoClones(t)
	lostAfter := 800 * time.Millisecond

	core1 := live.New(live.Config{Host: "host-a", LostAfter: lostAfter})
	bus1 := &statebus.Bus{RepoRoot: c1, Remote: "origin", Env: env}
	idx1 := trackerindex.New(trackerindex.Config{RepoRoot: c1, LiveCore: core1, Bus: bus1, LostAfter: lostAfter, Env: env})
	var stderr bytes.Buffer
	bs1 := newBusSyncer(core1, bus1, idx1, lostAfter, &stderr)
	bs1.host = "host-a"
	bs1.remoteSyncOff = false

	// Register and claim a unit on host-a.
	reg := core1.Do(live.Request{Op: "register", Worker: "w1", CLI: "claude", PID: os.Getpid()})
	if ok, _ := reg["ok"].(bool); !ok {
		t.Fatalf("register failed: %+v", reg)
	}
	clm := core1.Do(live.Request{Op: "claim", Worker: "w1", Unit: "c0010", Activity: "design"})
	if ok, _ := clm["ok"].(bool); !ok {
		t.Fatalf("claim failed: %+v", clm)
	}

	ctx, cancel := context.WithCancel(context.Background())

	// Initial sync before starting loop should push registered+claimed worker.
	if _, errs := bs1.syncNow(ctx, "", false); len(errs) > 0 {
		cancel()
		t.Fatalf("initial syncNow errs: %+v", errs)
	}
	hbs1, _, err := bus1.ReadHeartbeatsAll(ctx)
	if err != nil {
		cancel()
		t.Fatalf("ReadHeartbeatsAll: %v", err)
	}
	if len(hbs1["host-a"].Workers) != 1 {
		cancel()
		t.Fatalf("expected 1 worker on host-a, got %+v", hbs1)
	}
	initialHeard := hbs1["host-a"].Workers[0].Heard

	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		bs1.runLoop(ctx, 100*time.Millisecond)
	}()

	// Send ONLY beat ops across > LostAfter until origin receives a refreshed Heard > initialHeard+LostAfter+0.1s.
	bus2 := &statebus.Bus{RepoRoot: c2, Remote: "origin", Env: env}
	deadline := time.Now().Add(20 * time.Second)
	var gotHeard float64
	for time.Now().Before(deadline) {
		rep := core1.Do(live.Request{Op: "beat", Worker: "w1"})
		if ok, _ := rep["ok"].(bool); !ok {
			cancel()
			<-loopDone
			t.Fatalf("beat failed: %+v", rep)
		}
		time.Sleep(80 * time.Millisecond)
		if time.Since(time.UnixMilli(int64(initialHeard*1000))) >= lostAfter+150*time.Millisecond {
			_ = bus2.FetchRemoteChannels(context.Background())
			if hbs2, _, err := bus2.ReadHeartbeatsAll(context.Background()); err == nil && len(hbs2["host-a"].Workers) == 1 {
				gotHeard = hbs2["host-a"].Workers[0].Heard
				if gotHeard >= initialHeard+lostAfter.Seconds()+0.1 {
					break
				}
			}
		}
	}

	cancel()
	<-loopDone
	if stderr.Len() > 0 {
		t.Logf("busSyncer stderr:\n%s", stderr.String())
	}

	// Host B checks at a deterministic time strictly past initialHeard+LostAfter (where stale beats would be lost)
	// and shortly after gotHeard that w1 is still alive (not lost).
	if gotHeard < initialHeard+lostAfter.Seconds()+0.1 {
		t.Fatalf("beat-only worker Heard did not propagate to origin past LostAfter: initial=%.3f got=%.3f", initialHeard, gotHeard)
	}

	checkNow := time.UnixMilli(int64((gotHeard + 0.1) * 1000))
	idx2 := trackerindex.New(trackerindex.Config{
		RepoRoot:  c2,
		Bus:       bus2,
		LostAfter: lostAfter,
		Env:       env,
		Clock:     func() time.Time { return checkNow },
	})
	workers := idx2.BusWorkers(context.Background())

	foundLive := false
	for _, w := range workers {
		if w.ID == "w1" {
			if w.State == "lost" {
				t.Fatalf("remote worker w1 falsely aged to lost despite continuous beats: %+v", w)
			}
			foundLive = true
		}
	}
	if !foundLive {
		t.Fatalf("remote worker w1 missing from host-b BusWorkers: %+v", workers)
	}
}

// TestBusSyncerIdleRemoteFetchPickup verifies that an idle busSyncer with no
// local dirty channels fetches remote refs/zn/state/* updates and invalidates
// the hot tracker index.
func TestBusSyncerIdleRemoteFetchPickup(t *testing.T) {
	t.Parallel()
	_, c1, c2, env := setupBusTwoClones(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	core1 := live.New(live.Config{Host: "host-a"})
	bus1 := &statebus.Bus{RepoRoot: c1, Remote: "origin", Env: env}
	idx1 := trackerindex.New(trackerindex.Config{RepoRoot: c1, LiveCore: core1, Bus: bus1, Env: env})
	var stderr bytes.Buffer
	bs1 := newBusSyncer(core1, bus1, idx1, 15*time.Minute, &stderr)
	bs1.host = "host-a"
	bs1.remoteSyncOff = false

	// Warm host-a index before host-b writes anything.
	snap0, _, err := idx1.Get(ctx)
	if err != nil {
		t.Fatalf("initial idx1.Get: %v", err)
	}
	st0, err := trackerindex.QueryStatus(snap0, "c0010")
	if err != nil || st0.Status != "new" {
		t.Fatalf("expected initial status=new, got %+v err=%v", st0, err)
	}

	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		bs1.runLoop(ctx, 100*time.Millisecond)
	}()

	// Host B pushes a status overlay for c0010 to origin while Host A is idle.
	bus2 := &statebus.Bus{RepoRoot: c2, Remote: "origin", Env: env}
	blob := strings.TrimSpace(gittest.Run(t, c2, env, "rev-parse", "HEAD:.trackers/z-nile/issues/c0010/c0010.md"))
	if _, err := bus2.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["c0010"] = statebus.StatusRecord{
			Version: 1, ID: "c0010", State: "preparing", Stamp: "preparing-amber-otter-lynx",
			BaseDocBlob: blob, UpdatedAt: float64(time.Now().Unix()), Actor: "host-b", Via: "status",
		}
		return cur, "remote preparing", nil
	}); err != nil {
		t.Fatalf("host-b MutateStatusCAS: %v", err)
	}

	// Poll host-a's index until idle fetch picks up the remote status change.
	deadline := time.Now().Add(15 * time.Second)
	picked := false
	for time.Now().Before(deadline) {
		snap, _, err := idx1.Get(ctx)
		if err == nil {
			if st, err := trackerindex.QueryStatus(snap, "c0010"); err == nil && st.Status == "preparing" {
				picked = true
				break
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
	cancel()
	<-loopDone
	if !picked {
		t.Fatal("idle busSyncer did not fetch remote refs/zn/state/status update within timeout")
	}
}

// TestBusSyncerRetriesAfterTransientSyncError verifies that a failed syncNow
// retains the channel's dirty generation so a subsequent sync retries and
// succeeds once the remote is reachable again.
func TestBusSyncerRetriesAfterTransientSyncError(t *testing.T) {
	t.Parallel()
	origin, c1, _, env := setupBusTwoClones(t)
	ctx := context.Background()

	core1 := live.New(live.Config{Host: "host-a"})
	bus1 := &statebus.Bus{RepoRoot: c1, Remote: "origin", Env: env}
	idx1 := trackerindex.New(trackerindex.Config{RepoRoot: c1, LiveCore: core1, Bus: bus1, Env: env})
	var stderr bytes.Buffer
	bs1 := newBusSyncer(core1, bus1, idx1, 15*time.Minute, &stderr)
	bs1.host = "host-a"
	bs1.remoteSyncOff = false

	// Write a local spend row and mark ChannelSpend dirty.
	row := statebus.SpendHeader + "\n2026-12-18 10:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := bus1.AppendLocalSpend(ctx, map[string]map[string]string{"c0010": {"host-a": row}}, "local spend"); err != nil {
		t.Fatalf("AppendLocalSpend: %v", err)
	}
	bs1.markDirty(statebus.ChannelSpend)

	// Point origin at a nonexistent path to simulate a transient network failure.
	badOrigin := filepath.Join(t.TempDir(), "does-not-exist.git")
	gittest.Run(t, c1, env, "remote", "set-url", "origin", badOrigin)

	_, errs := bs1.syncNow(ctx, "", true)
	if errs["spend"] == "" {
		t.Fatalf("expected spend sync error against bad origin, got errs=%+v", errs)
	}
	if !bs1.hasDirty() {
		t.Fatal("channel dirty flag was dropped after transient sync error")
	}

	// Restore origin and retry; spend must now sync cleanly and clear dirty state.
	gittest.Run(t, c1, env, "remote", "set-url", "origin", origin)
	synced, errs2 := bs1.syncNow(ctx, "", true)
	if len(errs2) > 0 {
		t.Fatalf("retry syncNow failed: %+v", errs2)
	}
	if len(synced) != 1 || synced[0] != "spend" {
		t.Fatalf("expected spend to retry and sync, got synced=%+v", synced)
	}
	if bs1.hasDirty() {
		t.Fatal("dirty state not cleared after successful retry")
	}
	ref := strings.TrimSpace(gittest.Run(t, origin, env, "rev-parse", "refs/zn/state/spend"))
	if ref == "" {
		t.Fatal("origin refs/zn/state/spend missing after retry")
	}
}

// TestBusSyncerPostMergeCompactionRemapIdempotent verifies that znlive's busSyncer
// applies origin/main:.trackers/compaction.txt to refs/zn/state/{status,spend} once
// after the compaction PR lands on origin/main, without remapping before merge or twice.
func TestBusSyncerPostMergeCompactionRemapIdempotent(t *testing.T) {
	t.Parallel()
	origin, c1, c2, env := setupBusTwoClones(t)
	ctx := context.Background()

	bus1 := &statebus.Bus{RepoRoot: c1, Remote: "origin", Env: env}
	blob10 := strings.TrimSpace(gittest.Run(t, c1, env, "rev-parse", "HEAD:.trackers/z-nile/issues/c0010/c0010.md"))
	if _, err := bus1.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["c0010"] = statebus.StatusRecord{
			Version: 1, ID: "c0010", State: "prepared", Stamp: "prepared-quiet-lucky-otter",
			BaseDocBlob: blob10, UpdatedAt: 100, Actor: "host-a", Via: "status",
		}
		return cur, "seed status", nil
	}); err != nil {
		t.Fatal(err)
	}
	row10 := statebus.SpendHeader + "\n2026-12-18 10:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := bus1.AppendLocalSpend(ctx, map[string]map[string]string{"c0010": {"host-a": row10}}, "seed spend"); err != nil {
		t.Fatal(err)
	}
	if _, err := bus1.SyncChannel(ctx, statebus.ChannelSpend); err != nil {
		t.Fatal(err)
	}

	core1 := live.New(live.Config{Host: "host-a"})
	idx1 := trackerindex.New(trackerindex.Config{RepoRoot: c1, LiveCore: core1, Bus: bus1, Env: env})
	var stderr bytes.Buffer
	bs1 := newBusSyncer(core1, bus1, idx1, 15*time.Minute, &stderr)
	bs1.host = "host-a"
	bs1.remoteSyncOff = false

	// Before compaction lands on origin/main, fetchRemoteIdle leaves c0010 untouched.
	bs1.fetchRemoteIdle(ctx)
	stBefore, _, err := bus1.ReadStatusAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stBefore["c0010"].ID != "c0010" {
		t.Fatalf("expected c0010 before compaction merge, got %+v", stBefore)
	}

	// Land compaction.txt on origin/main from c2, then fetch origin/main into c1.
	if err := os.WriteFile(filepath.Join(c2, ".trackers", "compaction.txt"), []byte("# compact\nc0010 c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, c2, env, "add", ".trackers/compaction.txt")
	gittest.Run(t, c2, env, "commit", "-qm", "tracker: compact ids")
	gittest.Run(t, c2, env, "push", "-q", "origin", "main")
	gittest.Run(t, c1, env, "fetch", "-q", "origin", "main")

	// Next idle tick detects origin/main moved and remaps refs/zn/state/{status,spend} on origin once.
	bs1.fetchRemoteIdle(ctx)
	stAfter, _, err := bus1.ReadStatusAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stAfter["c0001"].ID != "c0001" || stAfter["c0010"].ID != "" {
		t.Fatalf("expected post-merge remap c0010->c0001, got %+v", stAfter)
	}
	spAfter, _, err := bus1.ReadSpendAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(spAfter["c0001"]) == 0 || len(spAfter["c0010"]) != 0 {
		t.Fatalf("expected post-merge spend remap c0010->c0001, got %+v", spAfter)
	}
	statusTip := strings.TrimSpace(gittest.Run(t, origin, env, "rev-parse", "refs/zn/state/status"))
	spendTip := strings.TrimSpace(gittest.Run(t, origin, env, "rev-parse", "refs/zn/state/spend"))

	// Repeating fetchRemoteIdle (even after clearing in-memory cache) must be a no-op!
	bs1.lastCompactionMainSHA = ""
	bs1.fetchRemoteIdle(ctx)
	if got := strings.TrimSpace(gittest.Run(t, origin, env, "rev-parse", "refs/zn/state/status")); got != statusTip {
		t.Fatalf("status ref moved on idempotent repeat: %s -> %s", statusTip, got)
	}
	if got := strings.TrimSpace(gittest.Run(t, origin, env, "rev-parse", "refs/zn/state/spend")); got != spendTip {
		t.Fatalf("spend ref moved on idempotent repeat: %s -> %s", spendTip, got)
	}
}

func setupBusSingleRepo(t *testing.T) (string, []string) {
	t.Helper()
	env := gittest.Env(t)
	repo := t.TempDir()
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile/projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	itemDir := filepath.Join(repo, ".trackers/z-nile/issues/c0010")
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-18\nidea: challenged\nrisk: normal\nsize: 20\nstatus: new\n---\n\n# c0010: One\n"
	if err := os.WriteFile(filepath.Join(itemDir, "c0010.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	return repo, env
}

func TestWebIndexAdapter_FastIndexProviderAndMetaCounters(t *testing.T) {
	t.Parallel()
	repo, env := setupBusSingleRepo(t)
	core := live.New(live.Config{Host: "host-a"})
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, LiveCore: core, Bus: bus, Env: env})
	defer idx.Close()

	adapter := NewWebIndexAdapter(idx)
	fast, ok := adapter.(web.FastIndexProvider)
	if !ok {
		t.Fatalf("NewWebIndexAdapter does not implement web.FastIndexProvider")
	}

	// Cold call returns absent and triggers background rebuild.
	_, _, st, _ := fast.UnitsJSONFast()
	if st != "absent" {
		t.Fatalf("cold UnitsJSONFast state = %q, want absent", st)
	}

	var stderr bytes.Buffer
	bs := newBusSyncer(core, bus, idx, 15*time.Minute, &stderr)
	idxMeta, _ := bs.meta()
	for _, key := range []string{"stale_serves", "absent_serves", "background_rebuilds", "rebuild_errors"} {
		if _, exists := idxMeta[key]; !exists {
			t.Errorf("busSyncer.meta() missing %q: %+v", key, idxMeta)
		}
	}
}

func TestBusSyncer_SkipsInvalidateOnIndexReadyPoke(t *testing.T) {
	t.Parallel()
	repo, env := setupBusSingleRepo(t)
	core := live.New(live.Config{Host: "host-a"})
	bus := &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo, LiveCore: core, Bus: bus, Env: env})
	defer idx.Close()

	if _, _, err := idx.Get(context.Background()); err != nil {
		t.Fatalf("warm Get: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var stderr bytes.Buffer
	bs := newBusSyncer(core, bus, idx, 15*time.Minute, &stderr)
	bs.remoteSyncOff = true
	done := make(chan struct{})
	go func() {
		bs.runLoop(ctx, 10*time.Second)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()

	// Emit index:ready poke; busSyncer must NOT invalidate idx.
	core.Do(live.Request{Op: "poke", Proto: live.Proto, Reason: "index:ready"})
	time.Sleep(60 * time.Millisecond)
	if _, st := idx.SnapshotFast(); st != trackerindex.IndexFresh {
		t.Fatalf("after index:ready poke, SnapshotFast state = %q, want fresh", st)
	}
}

func TestBusSyncerRefreshesStatsOnMainSHAAdvance(t *testing.T) {
	t.Parallel()
	_, c1, c2, env := setupBusTwoClones(t)
	core := live.New(live.Config{Host: "host-a"})
	bus := &statebus.Bus{RepoRoot: c2, Remote: "origin", Env: env}
	idx := trackerindex.New(trackerindex.Config{RepoRoot: c2, LiveCore: core, Bus: bus, Env: env})
	defer idx.Close()

	var stderr bytes.Buffer
	bs := newBusSyncer(core, bus, idx, 15*time.Minute, &stderr)
	bs.remoteSyncOff = true
	bs.stateDir = t.TempDir()

	calls := 0
	failNext := true
	bs.refreshStats = func(_ context.Context, repoRoot string, env []string) error {
		calls++
		if repoRoot != c2 {
			t.Errorf("repoRoot = %q, want %q", repoRoot, c2)
		}
		if failNext {
			failNext = false
			return os.ErrPermission
		}
		return nil
	}

	ctx := context.Background()
	// First sync fails: lastStatsMainSHA must NOT advance so next sync retries.
	bs.syncNow(ctx, "", false)
	if calls != 1 {
		t.Fatalf("calls after failing sync = %d, want 1", calls)
	}
	// Second sync retries and succeeds.
	bs.syncNow(ctx, "", false)
	if calls != 2 {
		t.Fatalf("calls after retry sync = %d, want 2", calls)
	}
	// Third sync with unchanged mainSHA must skip refresh.
	bs.syncNow(ctx, "", false)
	if calls != 2 {
		t.Fatalf("calls with unchanged mainSHA = %d, want 2", calls)
	}

	// Advance origin/main; fetch first (HEAD lags), then pull (HEAD catches up).
	itemDir := filepath.Join(c1, ".trackers/z-nile/issues/c0011")
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(itemDir, "c0011.md"), []byte("---\nid: c0011\ntype: chore\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, c1, env, "add", "-A")
	gittest.Run(t, c1, env, "commit", "-qm", "add c0011")
	gittest.Run(t, c1, env, "push", "-q", "origin", "main")
	gittest.Run(t, c2, env, "fetch", "-q", "origin", "main")

	// Sync after fetch (mainSHA advanced while HEAD still lags) must refresh.
	bs.syncNow(ctx, "", false)
	if calls != 3 {
		t.Fatalf("calls after fetch mainSHA advance = %d, want 3", calls)
	}
	// Sync again while both refs unchanged must skip.
	bs.syncNow(ctx, "", false)
	if calls != 3 {
		t.Fatalf("calls with unchanged (mainSHA, HEAD) = %d, want 3", calls)
	}

	// Pull so HEAD catches up to mainSHA: must refresh again so stats.json commit matches origin/main.
	gittest.Run(t, c2, env, "pull", "-q", "--ff-only", "origin", "main")
	bs.syncNow(ctx, "", false)
	if calls != 4 {
		t.Fatalf("calls after HEAD catches up to mainSHA = %d, want 4", calls)
	}
	// Subsequent sync with unchanged (mainSHA, HEAD) must skip.
	bs.syncNow(ctx, "", false)
	if calls != 4 {
		t.Fatalf("calls after HEAD caught up and unchanged = %d, want 4", calls)
	}
}

func TestRealZnliveBinaryRefreshesStatsOnMainSHAAdvance(t *testing.T) {
	t.Parallel()
	_, c1, c2, env := setupBusTwoClones(t)
	if err := os.WriteFile(filepath.Join(c1, "z-nile", "settings.toml"), []byte("[tracker]\nmode = \"in-repo\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1, ".trackers", "next"), []byte("issue 1 start\nraft 1 start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, c1, env, "add", "z-nile/settings.toml", ".trackers/next")
	gittest.Run(t, c1, env, "commit", "-qm", "enable in-repo tracker mode")
	gittest.Run(t, c1, env, "push", "-q", "origin", "main")
	gittest.Run(t, c2, env, "pull", "-q", "--ff-only", "origin", "main")
	goRoot, err := filepath.Abs("../..") // affected: local (locates z-nile/go module root to build cmd/zn and cmd/znlive)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "zn")
	znliveBin := filepath.Join(tmp, "znlive")
	for _, target := range []struct {
		out string
		pkg string
	}{
		{znBin, "./cmd/zn"},
		{znliveBin, "./cmd/znlive"},
	} {
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", target.out, target.pkg)
		cmd.Dir = goRoot
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", target.pkg, err, out)
		}
	}

	stateDir := filepath.Join(tmp, "live-state")
	sockDir := filepath.Join(tmp, "sock")
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	runEnv := append(append([]string(nil), env...),
		"ZN_LIVE_DIR="+stateDir,
		"ZN_LIVE_SOCKDIR="+sockDir,
		"ZN_LIVE_BUS_SYNC=off",
		"ZN_GO_BIN="+znBin,
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveCmd := exec.CommandContext(ctx, znliveBin, "serve",
		"--dir", stateDir, "--sock-dir", sockDir, "--repo-root", c2, "--bus-sync-every", "5s")
	serveCmd.Dir = tmp
	serveCmd.Env = runEnv
	var serveErr bytes.Buffer
	serveCmd.Stderr = &serveErr
	if err := serveCmd.Start(); err != nil {
		t.Fatalf("start znlive serve: %v", err)
	}
	t.Cleanup(func() {
		shut := exec.Command(znliveBin, "shutdown", "--dir", stateDir, "--sock-dir", sockDir)
		shut.Dir = tmp
		shut.Env = runEnv
		_ = shut.Run()
		cancel()
		_ = serveCmd.Wait()
	})

	ready := false
	for i := 0; i < 50; i++ {
		st := exec.Command(znliveBin, "status", "--dir", stateDir, "--sock-dir", sockDir)
		st.Dir = tmp
		st.Env = runEnv
		if st.Run() == nil {
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("znlive serve did not become ready; stderr:\n%s", serveErr.String())
	}

	busSync := func() {
		cmd := exec.Command(znliveBin, "bus-sync", "--dir", stateDir, "--sock-dir", sockDir)
		cmd.Dir = tmp
		cmd.Env = runEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("znlive bus-sync failed: %v\n%s", err, out)
		}
	}
	type snap struct {
		At     float64 `json:"at"`
		Commit string  `json:"commit"`
	}
	readSnap := func() snap {
		raw, err := os.ReadFile(filepath.Join(stateDir, "stats.json"))
		if err != nil {
			t.Fatalf("read stats.json: %v (stderr: %s)", err, serveErr.String())
		}
		var s snap
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatalf("unmarshal stats.json: %v", err)
		}
		return s
	}

	busSync()
	first := readSnap()
	if first.Commit == "" {
		t.Fatalf("initial stats.json missing commit: %+v", first)
	}
	time.Sleep(1100 * time.Millisecond)
	busSync()
	second := readSnap()
	if second.At != first.At {
		t.Fatalf("unchanged mainSHA rewrote stats.json: first.At=%v second.At=%v", first.At, second.At)
	}

	// Advance origin/main and pull into c2; real znlive must refresh stats.json via zn fallback.
	itemDir := filepath.Join(c1, ".trackers/z-nile/issues/c0012")
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(itemDir, "c0012.md"), []byte("---\nid: c0012\ntype: chore\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, c1, env, "add", "-A")
	gittest.Run(t, c1, env, "commit", "-qm", "add c0012")
	gittest.Run(t, c1, env, "push", "-q", "origin", "main")
	gittest.Run(t, c2, env, "pull", "-q", "--ff-only", "origin", "main")

	busSync()
	third := readSnap()
	if third.Commit == first.Commit {
		t.Fatalf("real znlive did not refresh stats.json after mainSHA advance: commit stayed %q", first.Commit)
	}
}
