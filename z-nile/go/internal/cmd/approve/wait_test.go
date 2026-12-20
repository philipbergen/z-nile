package approve

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseWaitBounds(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)

	// Valid boundaries: past deadline, exact +129600 horizon, default/min/max --time.
	for _, tc := range []struct {
		name     string
		opts     map[string][]string
		wantU    int64
		wantTime int
	}{
		{"past deadline", map[string][]string{"--until": {"1799999999"}}, 1_799_999_999, DefaultWaitArmTime},
		{"equal now", map[string][]string{"--until": {"1800000000"}}, 1_800_000_000, DefaultWaitArmTime},
		{"exact max horizon", map[string][]string{"--until": {"1800129600"}}, 1_800_129_600, DefaultWaitArmTime},
		{"min time", map[string][]string{"--until": {"1800003600"}, "--time": {"1"}}, 1_800_003_600, 1},
		{"max time", map[string][]string{"--until": {"1800003600"}, "--time": {"129600"}}, 1_800_003_600, MaxWaitSeconds},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			u, arm, err := ParseWaitBounds(now, tc.opts)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if u != tc.wantU || arm != tc.wantTime {
				t.Fatalf("got (%d, %d), want (%d, %d)", u, arm, tc.wantU, tc.wantTime)
			}
		})
	}

	// Refused bounds.
	for _, tc := range []struct {
		name string
		opts map[string][]string
	}{
		{"missing until", map[string][]string{}},
		{"duplicate until", map[string][]string{"--until": {"1800003600", "1800003600"}}},
		{"empty until", map[string][]string{"--until": {""}}},
		{"non-digit until", map[string][]string{"--until": {"1800s"}}},
		{"negative until", map[string][]string{"--until": {"-1"}}},
		{"plus until", map[string][]string{"--until": {"+1800003600"}}},
		{"zero until", map[string][]string{"--until": {"0"}}},
		{"overflow until", map[string][]string{"--until": {"99999999999999999999999"}}},
		{"horizon plus one", map[string][]string{"--until": {"1800129601"}}},
		{"duplicate time", map[string][]string{"--until": {"1800003600"}, "--time": {"10", "10"}}},
		{"zero time", map[string][]string{"--until": {"1800003600"}, "--time": {"0"}}},
		{"negative time", map[string][]string{"--until": {"1800003600"}, "--time": {"-1"}}},
		{"time above max", map[string][]string{"--until": {"1800003600"}, "--time": {"129601"}}},
		{"non-digit time", map[string][]string{"--until": {"1800003600"}, "--time": {"abc"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if u, arm, err := ParseWaitBounds(now, tc.opts); err == nil {
				t.Fatalf("expected error, got (%d, %d)", u, arm)
			}
		})
	}
}

func TestRunWaitLoop_RemoteIntervalAndBounds(t *testing.T) {
	t.Parallel()
	start := time.Unix(1_800_000_000, 0)

	t.Run("60s remote fallback over 185s", func(t *testing.T) {
		t.Parallel()
		now := start
		var fetchAt []time.Duration
		syncCalls := 0
		advance := false
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now: func() time.Time { return now },
			Sleep: func(_ context.Context, d time.Duration) error {
				now = now.Add(d)
				return nil
			},
			Check:    func() bool { return false },
			Snapshot: func() string { return "same" },
			Fetch: func(context.Context) {
				fetchAt = append(fetchAt, now.Sub(start))
				advance = len(fetchAt) == 3
			},
			IsMainWithAdvance: func(context.Context) bool { return advance },
			Sync:              func(context.Context) { syncCalls++ },
		}, start.Add(185*time.Second).Unix(), DefaultWaitArmTime, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 3 {
			t.Fatalf("code = %d, want 3", code)
		}
		want := []time.Duration{0, 60 * time.Second, 120 * time.Second, 180 * time.Second}
		if len(fetchAt) != len(want) {
			t.Fatalf("fetchAt = %v, want %v", fetchAt, want)
		}
		for i := range want {
			if fetchAt[i] != want[i] {
				t.Fatalf("fetchAt[%d] = %v, want %v", i, fetchAt[i], want[i])
			}
		}
		if syncCalls != 1 {
			t.Fatalf("syncCalls = %d, want 1", syncCalls)
		}
	})

	t.Run("expired deadline runs nothing", func(t *testing.T) {
		t.Parallel()
		checks, fetches, syncs := 0, 0, 0
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now:               func() time.Time { return start },
			Sleep:             func(context.Context, time.Duration) error { return nil },
			Check:             func() bool { checks++; return true },
			Snapshot:          func() string { return "s" },
			Fetch:             func(context.Context) { fetches++ },
			IsMainWithAdvance: func(context.Context) bool { syncs++; return true },
			Sync:              func(context.Context) { syncs++ },
		}, start.Unix(), 30, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 3 || checks != 0 || fetches != 0 || syncs != 0 {
			t.Fatalf("got code=%d checks=%d fetches=%d syncs=%d, want 3,0,0,0", code, checks, fetches, syncs)
		}
	})

	t.Run("immediate pass skips fetch", func(t *testing.T) {
		t.Parallel()
		fetches := 0
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now:               func() time.Time { return start },
			Sleep:             func(context.Context, time.Duration) error { return nil },
			Check:             func() bool { return true },
			Snapshot:          func() string { return "s" },
			Fetch:             func(context.Context) { fetches++ },
			IsMainWithAdvance: func(context.Context) bool { return false },
			Sync:              func(context.Context) {},
		}, start.Add(60*time.Second).Unix(), 60, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 0 || fetches != 0 {
			t.Fatalf("got code=%d fetches=%d, want 0,0", code, fetches)
		}
	})

	t.Run("tie favors exit 3 over 124", func(t *testing.T) {
		t.Parallel()
		now := start
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now: func() time.Time { return now },
			Sleep: func(_ context.Context, d time.Duration) error {
				now = now.Add(d)
				return nil
			},
			Check:             func() bool { return false },
			Snapshot:          func() string { return "s" },
			Fetch:             func(context.Context) {},
			IsMainWithAdvance: func(context.Context) bool { return false },
			Sync:              func(context.Context) {},
		}, start.Add(5*time.Second).Unix(), 5, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 3 {
			t.Fatalf("code = %d, want 3", code)
		}
	})

	t.Run("arm timeout before deadline returns 124", func(t *testing.T) {
		t.Parallel()
		now := start
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now: func() time.Time { return now },
			Sleep: func(_ context.Context, d time.Duration) error {
				now = now.Add(d)
				return nil
			},
			Check:             func() bool { return false },
			Snapshot:          func() string { return "s" },
			Fetch:             func(context.Context) {},
			IsMainWithAdvance: func(context.Context) bool { return false },
			Sync:              func(context.Context) {},
		}, start.Add(60*time.Second).Unix(), 5, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 124 {
			t.Fatalf("code = %d, want 124", code)
		}
	})

	t.Run("canceled context returns 130", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		code := RunWaitLoop(ctx, WaitDeps{
			Now:               func() time.Time { return start },
			Sleep:             func(context.Context, time.Duration) error { return nil },
			Check:             func() bool { return true },
			Snapshot:          func() string { return "s" },
			Fetch:             func(context.Context) {},
			IsMainWithAdvance: func(context.Context) bool { return false },
			Sync:              func(context.Context) {},
		}, start.Add(60*time.Second).Unix(), 30, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 130 {
			t.Fatalf("code = %d, want 130", code)
		}
	})

	t.Run("between-tick snapshot change syncs once without extra fetch", func(t *testing.T) {
		t.Parallel()
		now := start
		snap := "old"
		fetches, syncs := 0, 0
		synced := false
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now: func() time.Time { return now },
			Sleep: func(_ context.Context, d time.Duration) error {
				now = now.Add(d)
				snap = "new"
				return nil
			},
			Check:             func() bool { return synced },
			Snapshot:          func() string { return snap },
			Fetch:             func(context.Context) { fetches++ },
			IsMainWithAdvance: func(context.Context) bool { return snap == "new" && !synced },
			Sync:              func(context.Context) { synced = true; syncs++ },
		}, start.Add(30*time.Second).Unix(), 30, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 0 || fetches != 1 || syncs != 1 {
			t.Fatalf("got code=%d fetches=%d syncs=%d, want 0,1,1", code, fetches, syncs)
		}
	})

	t.Run("failing between-tick sync refreshes prevSnap to avoid spin", func(t *testing.T) {
		t.Parallel()
		now := start
		snap := "v1"
		ticks, syncs, checks := 0, 0, 0
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now: func() time.Time { return now },
			Sleep: func(_ context.Context, d time.Duration) error {
				now = now.Add(d)
				ticks++
				if ticks == 1 {
					snap = "v2"
				}
				return nil
			},
			Check:             func() bool { checks++; return false },
			Snapshot:          func() string { return snap },
			Fetch:             func(context.Context) {},
			IsMainWithAdvance: func(context.Context) bool { return true },
			Sync: func(context.Context) {
				syncs++
				snap = "v2-after-failed-sync"
			},
		}, start.Add(1*time.Second).Unix(), 1, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 3 {
			t.Fatalf("code = %d, want 3", code)
		}
		// One sync at t=0 remote fallback + one sync on the tick-1 snapshot change.
		if syncs != 2 {
			t.Fatalf("syncs = %d, want 2 (must not spin after refreshing prevSnap)", syncs)
		}
	})

	t.Run("mutation during t=0 post-fetch Check is caught on next local tick", func(t *testing.T) {
		t.Parallel()
		now := start
		snap := "initial"
		approved := false
		checks, fetches, sleeps := 0, 0, 0
		code := RunWaitLoop(context.Background(), WaitDeps{
			Now: func() time.Time { return now },
			Sleep: func(_ context.Context, d time.Duration) error {
				now = now.Add(d)
				sleeps++
				return nil
			},
			Check: func() bool {
				checks++
				if checks == 2 {
					// Simulate a local approval landing while t=0's post-fetch Check is executing.
					snap = "approved"
					approved = true
					return false
				}
				return approved
			},
			Snapshot:          func() string { return snap },
			Fetch:             func(context.Context) { fetches++ },
			IsMainWithAdvance: func(context.Context) bool { return false },
			Sync:              func(context.Context) {},
		}, start.Add(10*time.Second).Unix(), 10, DefaultWaitLocalInterval, DefaultWaitRemoteInterval)
		if code != 0 || fetches != 1 || sleeps != 1 || checks != 3 {
			t.Fatalf("got code=%d fetches=%d sleeps=%d checks=%d, want 0,1,1,3", code, fetches, sleeps, checks)
		}
	})
}

func TestLocalSnapshot_PromotedDirAndSameMtimeApproval(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(rel, body string) string {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: T\nslug: t\n---\n")
	write(".trackers/z-nile/issues/c0010/check.sh", "#!/usr/bin/env bash\n")
	appPath := write(".trackers/z-nile/issues/c0010/approval.md", "aaaa\n")
	info, err := os.Stat(appPath)
	if err != nil {
		t.Fatal(err)
	}
	origMod := info.ModTime()

	gitDir := filepath.Join(root, ".git")
	base := localSnapshot(root, gitDir, gitDir, []string{"c0010", "c0099"})

	// Same-length, same-mtime byte change in approval.md changes the snapshot.
	write(".trackers/z-nile/issues/c0010/approval.md", "bbbb\n")
	if err := os.Chtimes(appPath, origMod, origMod); err != nil {
		t.Fatal(err)
	}
	afterApp := localSnapshot(root, gitDir, gitDir, []string{"c0010", "c0099"})
	if afterApp == base {
		t.Fatalf("expected snapshot change after same-mtime approval.md rewrite")
	}

	// Adding a promoted spec under the project home's PromotedDir changes the snapshot.
	write("z-nile/tests/acceptance/c0010/a.spec.luau", "return true\n")
	afterProm := localSnapshot(root, gitDir, gitDir, []string{"c0010", "c0099"})
	if afterProm == afterApp {
		t.Fatalf("expected snapshot change after promoted spec added under PromotedDir")
	}
}
