package statebus

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
)

func gitRun(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	return gittest.Run(t, dir, env, args...)
}

func TestCodecsAndEffectiveOverlay(t *testing.T) {
	t.Parallel()
	blob := strings.Repeat("a", 40)
	rec := StatusRecord{
		Version:     1,
		ID:          "f0617",
		State:       "preparing",
		Stamp:       "preparing-amber-otter-lynx",
		BaseDocBlob: blob,
		UpdatedAt:   1797400000.5,
		Actor:       "agent:test",
		Via:         "status",
		Unblocked:   []UnblockedEvent{{When: "2026-12-15 20:00", Actor: "human:philip"}},
	}
	raw, err := EncodeStatusRecord(rec)
	if err != nil {
		t.Fatalf("EncodeStatusRecord: %v", err)
	}
	got, err := ParseStatusRecord("f0617", raw)
	if err != nil || got.Stamp != rec.Stamp || len(got.Unblocked) != 1 {
		t.Fatalf("ParseStatusRecord: %+v err=%v", got, err)
	}
	if _, err := ParseStatusRecord("c0001", raw); err == nil {
		t.Fatal("expected ID mismatch error")
	}

	eff, st, applied := EffectiveStatusOverlay(&got, blob, "backlog", "new-a-b-c", false)
	if !applied || eff != "preparing" || st != rec.Stamp {
		t.Fatalf("overlay matching blob: eff=%q st=%q applied=%v", eff, st, applied)
	}
	eff2, _, applied2 := EffectiveStatusOverlay(&got, strings.Repeat("b", 40), "backlog", "prepared", false)
	if applied2 || eff2 != "prepared" {
		t.Fatalf("overlay stale blob: eff=%q applied=%v", eff2, applied2)
	}
	eff3, _, applied3 := EffectiveStatusOverlay(&got, blob, "active", "active", false)
	if applied3 || eff3 != "active" {
		t.Fatalf("overlay active item: eff=%q applied=%v", eff3, applied3)
	}
	eff4, _, applied4 := EffectiveStatusOverlay(&got, blob, "backlog", "new", true)
	if applied4 || eff4 != "closed" {
		t.Fatalf("overlay closed item: eff=%q applied=%v", eff4, applied4)
	}

	if k, err := CanonicalWriterKey("host-1.tsv"); err != nil || k != "host-1" {
		t.Fatalf("CanonicalWriterKey(host-1.tsv) = %q, %v", k, err)
	}
	if _, err := CanonicalWriterKey("host-1.tsv.tsv"); err == nil {
		t.Fatal("expected double .tsv rejection")
	}
}

func TestMergeSpendTSVAndValidation(t *testing.T) {
	t.Parallel()
	r1 := "2026-12-15 20:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	r2 := "2026-12-15 20:05\tbuild\t20\t2\tbuild\t800\tm1\t2.000\t0.200\t2.000\t\t\n"
	merged, err := MergeSpendTSV(SpendHeader+"\n"+r1, SpendHeader+"\n"+r1+r2)
	if err != nil {
		t.Fatalf("MergeSpendTSV: %v", err)
	}
	if strings.Count(merged, "2026-12-15 20:00") != 1 || strings.Count(merged, "2026-12-15 20:05") != 1 {
		t.Fatalf("unexpected merged TSV:\n%s", merged)
	}
	if _, err := MergeSpendTSV("bad-header\n"+r1, ""); err == nil {
		t.Fatal("expected bad header refusal")
	}
	if _, err := MergeSpendTSV(SpendHeader+"\nshort\trow\n", ""); err == nil {
		t.Fatal("expected short row refusal")
	}
	if err := ValidateChannelTree(ChannelSpend, map[string][]byte{
		"items/f0617/w1.tsv.tsv": []byte(SpendHeader + "\n" + r1),
	}); err == nil {
		t.Fatal("expected .tsv.tsv refusal")
	}
	if err := ValidateChannelTree(ChannelStatus, map[string][]byte{
		"items/../f0617.json": []byte("{}"),
	}); err == nil {
		t.Fatal("expected path traversal refusal")
	}
}

func TestBusEndToEndAndRemap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	c1 := filepath.Join(tmp, "c1")
	c2 := filepath.Join(tmp, "c2")

	gitRun(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gitRun(t, tmp, env, "clone", "-q", origin, c1)
	if err := os.WriteFile(filepath.Join(c1, "doc.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, c1, env, "add", "doc.md")
	gitRun(t, c1, env, "commit", "-qm", "seed")
	gitRun(t, c1, env, "push", "-q", "-u", "origin", "main")
	gitRun(t, tmp, env, "clone", "-q", origin, c2)

	mainBefore := gitRun(t, origin, env, "rev-parse", "refs/heads/main")
	blob := gitRun(t, c1, env, "rev-parse", "HEAD:doc.md")

	b1 := &Bus{RepoRoot: c1, Remote: "origin", Env: env}
	b2 := &Bus{RepoRoot: c2, Remote: "origin", Env: env}

	sha1, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
		cur["c0010"] = StatusRecord{
			Version: 1, ID: "c0010", State: "preparing", Stamp: "preparing-amber-otter-lynx",
			BaseDocBlob: blob, UpdatedAt: 100, Actor: "t1", Via: "status",
		}
		return cur, "claim c0010", nil
	})
	if err != nil || sha1 == "" {
		t.Fatalf("MutateStatusCAS: %q, %v", sha1, err)
	}

	r1 := "2026-12-15 20:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := b1.AppendLocalSpend(ctx, map[string]map[string]string{
		"c0010": {"w1.tsv": SpendHeader + "\n" + r1},
	}, "spend c0010"); err != nil {
		t.Fatalf("AppendLocalSpend: %v", err)
	}
	if _, err := b1.SyncChannel(ctx, ChannelSpend); err != nil {
		t.Fatalf("SyncChannel spend: %v", err)
	}

	// Remap c0010 -> c0042 across both status and spend
	if err := b1.RemapItemIDs(ctx, map[string]string{"c0010": "c0042"}, true, "remap"); err != nil {
		t.Fatalf("RemapItemIDs: %v", err)
	}
	if err := b2.FetchRemoteChannels(ctx); err != nil {
		t.Fatalf("FetchRemoteChannels: %v", err)
	}
	stAll, _, err := b2.ReadStatusAll(ctx)
	if err != nil || stAll["c0042"].ID != "c0042" || stAll["c0010"].ID != "" {
		t.Fatalf("remapped status mismatch: %+v err=%v", stAll, err)
	}
	spAll, _, err := b2.ReadSpendAll(ctx)
	if err != nil || spAll["c0042"]["w1"] == "" || len(spAll["c0010"]) != 0 {
		t.Fatalf("remapped spend mismatch: %+v err=%v", spAll, err)
	}
	if got := gitRun(t, origin, env, "rev-parse", "refs/heads/main"); got != mainBefore {
		t.Fatalf("main moved: %s -> %s", mainBefore, got)
	}
}

func setupTwoClones(t *testing.T) (origin, c1, c2 string, env []string) {
	t.Helper()
	env = gittest.Env(t)
	tmp := t.TempDir()
	origin = filepath.Join(tmp, "origin.git")
	c1 = filepath.Join(tmp, "c1")
	c2 = filepath.Join(tmp, "c2")
	gitRun(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gitRun(t, tmp, env, "clone", "-q", origin, c1)
	if err := os.WriteFile(filepath.Join(c1, "doc.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, c1, env, "add", "doc.md")
	gitRun(t, c1, env, "commit", "-qm", "seed")
	gitRun(t, c1, env, "push", "-q", "-u", "origin", "main")
	gitRun(t, tmp, env, "clone", "-q", origin, c2)
	return origin, c1, c2, env
}

func TestRemapThreeWayMergeDoesNotResurrectOldID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	origin, c1, c2, env := setupTwoClones(t)
	b1 := &Bus{RepoRoot: c1, Remote: "origin", Env: env}
	b2 := &Bus{RepoRoot: c2, Remote: "origin", Env: env}

	// 1. Seed c0010 on both status and spend and sync to both clones.
	if _, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
		cur["c0010"] = StatusRecord{Version: 1, ID: "c0010", State: "preparing", Stamp: "preparing-a-b-c", BaseDocBlob: strings.Repeat("a", 40), UpdatedAt: 100}
		return cur, "seed status", nil
	}); err != nil {
		t.Fatal(err)
	}
	row10 := SpendHeader + "\n2026-12-18 10:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := b1.AppendLocalSpend(ctx, map[string]map[string]string{"c0010": {"w1": row10}}, "seed spend"); err != nil {
		t.Fatal(err)
	}
	if _, err := b1.SyncChannel(ctx, ChannelSpend); err != nil {
		t.Fatal(err)
	}
	if err := b2.FetchRemoteChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := b2.SyncChannel(ctx, ChannelSpend); err != nil {
		t.Fatal(err)
	}
	if _, err := b2.SyncChannel(ctx, ChannelStatus); err != nil {
		t.Fatal(err)
	}

	// 2. Local-only RemapItemIDs (pushRemote=false) on c2 must not resurrect c0010 from remote tracking ref, and must not touch origin.
	originSpendBefore := gitRun(t, origin, env, "rev-parse", "refs/zn/state/spend")
	if err := b2.RemapItemIDs(ctx, map[string]string{"c0010": "c0001"}, false, "local compact"); err != nil {
		t.Fatalf("local RemapItemIDs: %v", err)
	}
	if got := gitRun(t, origin, env, "rev-parse", "refs/zn/state/spend"); got != originSpendBefore {
		t.Fatalf("pushRemote=false mutated origin spend ref: before=%s after=%s", originSpendBefore, got)
	}
	sp2, _, err := b2.ReadSpendAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sp2["c0010"]) != 0 || sp2["c0001"]["w1"] == "" {
		t.Fatalf("local RemapItemIDs resurrected c0010 or missed c0001: %+v", sp2)
	}
	st2, _, err := b2.ReadStatusAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st2["c0010"].ID != "" || st2["c0001"].ID != "c0001" {
		t.Fatalf("local status remap resurrected c0010 or missed c0001: %+v", st2)
	}

	// 3. Diverged clones: c1 remaps c0010 -> c0042 on origin, while a third clone c3 had c0010 locally and appends spend to c0020 before syncing.
	c3 := filepath.Join(filepath.Dir(c1), "c3")
	gitRun(t, filepath.Dir(c1), env, "clone", "-q", origin, c3)
	gitRun(t, c3, env, "config", "user.name", "C3")
	gitRun(t, c3, env, "config", "user.email", "c3@example.invalid")
	b3 := &Bus{RepoRoot: c3, Remote: "origin", Env: env}
	if _, err := b3.SyncChannel(ctx, ChannelSpend); err != nil {
		t.Fatal(err)
	}
	// c1 remaps c0010 -> c0042 and pushes to origin
	if err := b1.RemapItemIDs(ctx, map[string]string{"c0010": "c0042"}, true, "renumber c0010->c0042"); err != nil {
		t.Fatalf("remote RemapItemIDs: %v", err)
	}
	// c3 diverges by appending spend to c0020 on top of the pre-remap ancestor, then syncs ChannelSpend
	row20 := SpendHeader + "\n2026-12-18 11:00\tbuild\t5\t0\tbuild\t200\tm2\t0.500\t0.050\t0.500\t\t\n"
	if _, err := b3.AppendLocalSpend(ctx, map[string]map[string]string{"c0020": {"w3": row20}}, "c0020 spend"); err != nil {
		t.Fatal(err)
	}
	if _, err := b3.SyncChannel(ctx, ChannelSpend); err != nil {
		t.Fatalf("diverged SyncChannel: %v", err)
	}
	// Verify origin has c0042 and c0020, and did NOT resurrect c0010!
	sp3, _, err := b3.ReadSpendAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sp3["c0010"]) != 0 || sp3["c0042"]["w1"] == "" || sp3["c0020"]["w3"] == "" {
		t.Fatalf("diverged 3-way spend merge resurrected c0010 or dropped c0042/c0020: %+v", sp3)
	}
}

// TestRemapThreeWayCollisionBothDirections verifies that colliding compaction remaps
// (c0005 -> c0001, c0010 -> c0005) never resurrect pre-compaction c0005 spend rows or
// overwrite remapped c0005 status records/unblocked events during diverged 3-way merges
// in either direction (remote-remapped or local-remapped).
func TestRemapThreeWayCollisionBothDirections(t *testing.T) {
	t.Parallel()
	runDir := func(t *testing.T, remapperIsRemote bool) {
		t.Helper()
		ctx := context.Background()
		_, c1, c2, env := setupTwoClones(t)
		b1 := &Bus{RepoRoot: c1, Remote: "origin", Env: env}
		b2 := &Bus{RepoRoot: c2, Remote: "origin", Env: env}

		// Seed base with c0005 (higher UpdatedAt=200) and c0010 (lower UpdatedAt=100).
		if _, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
			cur["c0005"] = StatusRecord{
				Version: 1, ID: "c0005", State: "new", Stamp: "new-quiet-amber-fox",
				BaseDocBlob: strings.Repeat("5", 40), UpdatedAt: 200, Actor: "a5",
				Unblocked: []UnblockedEvent{{When: "2026-12-18T09:00:00Z", Actor: "old-c0005-actor"}},
			}
			cur["c0010"] = StatusRecord{
				Version: 1, ID: "c0010", State: "prepared", Stamp: "prepared-amber-otter-lynx",
				BaseDocBlob: strings.Repeat("a", 40), UpdatedAt: 100, Actor: "a10",
				Unblocked: []UnblockedEvent{{When: "2026-12-18T10:00:00Z", Actor: "old-c0010-actor"}},
			}
			return cur, "seed base status", nil
		}); err != nil {
			t.Fatal(err)
		}
		row5 := SpendHeader + "\n2026-12-18 09:00\tprep\t5\t0\tprep-old-c0005\t100\tm1\t0.500\t0.050\t0.500\t\t\n"
		row10 := SpendHeader + "\n2026-12-18 10:00\tbuild\t10\t0\tbuild-old-c0010\t200\tm1\t1.000\t0.100\t1.000\t\t\n"
		if _, err := b1.AppendLocalSpend(ctx, map[string]map[string]string{
			"c0005": {"w1": row5},
			"c0010": {"w1": row10},
		}, "seed base spend"); err != nil {
			t.Fatal(err)
		}
		if _, err := b1.SyncChannel(ctx, ChannelSpend); err != nil {
			t.Fatal(err)
		}
		if err := b2.FetchRemoteChannels(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := b2.SyncChannel(ctx, ChannelStatus); err != nil {
			t.Fatal(err)
		}
		if _, err := b2.SyncChannel(ctx, ChannelSpend); err != nil {
			t.Fatal(err)
		}

		// Diverge: remapper runs colliding remap {c0005->c0001, c0010->c0005}, diverger appends unrelated c0020.
		remapper, diverger := b1, b2
		if !remapperIsRemote {
			// Push diverger to origin first, keep remapper local before syncing.
			row20 := SpendHeader + "\n2026-12-18 11:00\tbuild\t2\t0\tbuild-c0020\t50\tm2\t0.200\t0.020\t0.200\t\t\n"
			if _, err := diverger.AppendLocalSpend(ctx, map[string]map[string]string{"c0020": {"w2": row20}}, "c0020 spend"); err != nil {
				t.Fatal(err)
			}
			if _, err := diverger.SyncChannel(ctx, ChannelSpend); err != nil {
				t.Fatal(err)
			}
			if _, err := diverger.MutateStatusCAS(ctx, true, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
				cur["c0020"] = StatusRecord{Version: 1, ID: "c0020", State: "preparing", Stamp: "preparing-brisk-heron-jade", BaseDocBlob: strings.Repeat("2", 40), UpdatedAt: 300}
				return cur, "c0020 status", nil
			}); err != nil {
				t.Fatal(err)
			}
			// Remapper remaps locally without fetching c0020 first, then syncs both channels.
			if err := remapper.RemapItemIDs(ctx, map[string]string{"c0005": "c0001", "c0010": "c0005"}, false, "local colliding compact"); err != nil {
				t.Fatal(err)
			}
			if _, err := remapper.SyncChannel(ctx, ChannelStatus); err != nil {
				t.Fatal(err)
			}
			if _, err := remapper.SyncChannel(ctx, ChannelSpend); err != nil {
				t.Fatal(err)
			}
		} else {
			// Remapper pushes colliding remap to origin first, diverger modifies c0020 locally then syncs.
			if err := remapper.RemapItemIDs(ctx, map[string]string{"c0005": "c0001", "c0010": "c0005"}, true, "remote colliding compact"); err != nil {
				t.Fatal(err)
			}
			row20 := SpendHeader + "\n2026-12-18 11:00\tbuild\t2\t0\tbuild-c0020\t50\tm2\t0.200\t0.020\t0.200\t\t\n"
			if _, err := diverger.AppendLocalSpend(ctx, map[string]map[string]string{"c0020": {"w2": row20}}, "c0020 spend"); err != nil {
				t.Fatal(err)
			}
			if _, err := diverger.MutateStatusCAS(ctx, false, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
				cur["c0020"] = StatusRecord{Version: 1, ID: "c0020", State: "preparing", Stamp: "preparing-brisk-heron-jade", BaseDocBlob: strings.Repeat("2", 40), UpdatedAt: 300}
				return cur, "c0020 local status", nil
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := diverger.SyncChannel(ctx, ChannelStatus); err != nil {
				t.Fatal(err)
			}
			if _, err := diverger.SyncChannel(ctx, ChannelSpend); err != nil {
				t.Fatal(err)
			}
		}

		// Verify merged state on both clones: c0005 must hold ONLY old c0010's spend & status (never old c0005's)!
		if err := b1.FetchRemoteChannels(ctx); err != nil {
			t.Fatal(err)
		}
		sp, _, err := b1.ReadSpendAll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(sp["c0005"]["w1"], "prep-old-c0005") || !strings.Contains(sp["c0005"]["w1"], "build-old-c0010") {
			t.Fatalf("colliding 3-way spend on c0005 wrong: %q", sp["c0005"]["w1"])
		}
		if !strings.Contains(sp["c0001"]["w1"], "prep-old-c0005") {
			t.Fatalf("remapped c0001 spend missing: %q", sp["c0001"]["w1"])
		}
		if len(sp["c0010"]) != 0 || sp["c0020"]["w2"] == "" {
			t.Fatalf("unexpected c0010 or missing c0020 spend: %+v", sp)
		}

		st, _, err := b1.ReadStatusAll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got5 := st["c0005"]
		if got5.Stamp != "prepared-amber-otter-lynx" || got5.State != "prepared" {
			t.Fatalf("colliding 3-way status on c0005 overwritten by old c0005: %+v", got5)
		}
		if len(got5.Unblocked) != 1 || got5.Unblocked[0].Actor != "old-c0010-actor" {
			t.Fatalf("colliding 3-way unblocked on c0005 resurrected old c0005 actor: %+v", got5.Unblocked)
		}
		if st["c0001"].Stamp != "new-quiet-amber-fox" || st["c0010"].ID != "" || st["c0020"].ID != "c0020" {
			t.Fatalf("unexpected status map after colliding merge: %+v", st)
		}
	}
	t.Run("remote-remapped", func(t *testing.T) { t.Parallel(); runDir(t, true) })
	t.Run("local-remapped", func(t *testing.T) { t.Parallel(); runDir(t, false) })
}

// TestApplyOriginCompactionIdempotent verifies post-merge compaction.txt remaps refs/zn/state/{status,spend}
// exactly once (keyed by Compaction-Map trailer) so a later reused ID is never remapped again.
func TestApplyOriginCompactionIdempotent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, c1, c2, env := setupTwoClones(t)
	b1 := &Bus{RepoRoot: c1, Remote: "origin", Env: env}
	b2 := &Bus{RepoRoot: c2, Remote: "origin", Env: env}

	// Seed pre-compaction c0010 status & spend on origin.
	if _, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
		cur["c0010"] = StatusRecord{Version: 1, ID: "c0010", State: "prepared", Stamp: "prepared-quiet-lucky-otter", BaseDocBlob: strings.Repeat("a", 40), UpdatedAt: 100}
		return cur, "seed status", nil
	}); err != nil {
		t.Fatal(err)
	}
	row10 := SpendHeader + "\n2026-12-18 10:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := b1.AppendLocalSpend(ctx, map[string]map[string]string{"c0010": {"w1": row10}}, "seed spend"); err != nil {
		t.Fatal(err)
	}
	if _, err := b1.SyncChannel(ctx, ChannelSpend); err != nil {
		t.Fatal(err)
	}

	// Land .trackers/compaction.txt on origin/main.
	if err := os.MkdirAll(filepath.Join(c1, ".trackers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c1, ".trackers", "compaction.txt"), []byte("# compact\nc0010 c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, c1, env, "add", ".trackers/compaction.txt")
	gitRun(t, c1, env, "commit", "-qm", "tracker: compact ids")
	gitRun(t, c1, env, "push", "-q", "origin", "main")
	gitRun(t, c2, env, "fetch", "-q", "origin", "main")

	// First application remaps c0010 -> c0001 and stamps Compaction-Map trailer.
	applied, err := b1.ApplyOriginCompaction(ctx, true)
	if err != nil || !applied {
		t.Fatalf("first ApplyOriginCompaction: applied=%v err=%v", applied, err)
	}
	st1, _, err := b1.ReadStatusAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st1["c0001"].ID != "c0001" || st1["c0010"].ID != "" {
		t.Fatalf("expected c0010 remapped to c0001, got %+v", st1)
	}

	// A new ticket later reuses ID c0010. Second clone running ApplyOriginCompaction must be a no-op!
	if _, err := b1.MutateStatusCAS(ctx, true, func(cur map[string]StatusRecord) (map[string]StatusRecord, string, error) {
		cur["c0010"] = StatusRecord{Version: 1, ID: "c0010", State: "preparing", Stamp: "preparing-vivid-falcon-moss", BaseDocBlob: strings.Repeat("b", 40), UpdatedAt: 200}
		return cur, "new ticket reuses c0010", nil
	}); err != nil {
		t.Fatal(err)
	}
	applied2, err := b2.ApplyOriginCompaction(ctx, true)
	if err != nil || applied2 {
		t.Fatalf("second ApplyOriginCompaction on c2 should be no-op: applied=%v err=%v", applied2, err)
	}
	st2, _, err := b2.ReadStatusAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st2["c0010"].Stamp != "preparing-vivid-falcon-moss" {
		t.Fatalf("reused c0010 was spuriously re-remapped: %+v", st2)
	}
}

func TestBudgetChannelValidationAndTwoCloneSync(t *testing.T) {
	t.Parallel()
	if !ValidChannel(ChannelBudget) {
		t.Fatalf("ChannelBudget should be valid")
	}
	// Reject bad paths, double extension, mismatched tributary, bad period, negative cost.
	bad := []struct {
		name    string
		entries map[string][]byte
	}{
		{"wrong prefix", map[string][]byte{"items/pipeline/host-a.tsv": []byte(BudgetHeader + "\n")}},
		{"double tsv", map[string][]byte{"tributaries/pipeline/host-a.tsv.tsv": []byte(BudgetHeader + "\n")}},
		{"bad tributary", map[string][]byte{"tributaries/Bad_Name/host-a.tsv": []byte(BudgetHeader + "\n")}},
		{"mismatched tributary", map[string][]byte{"tributaries/pipeline/host-a.tsv": []byte(BudgetHeader + "\n2026-12-19T12:00:00Z\tgate\t2026-W51\tr1\tf0001\tdesign\tm\t1.0000\t10\tok\n")}},
		{"bad period", map[string][]byte{"tributaries/pipeline/host-a.tsv": []byte(BudgetHeader + "\n2026-12-19T12:00:00Z\tpipeline\t2026-99\tr1\tf0001\tdesign\tm\t1.0000\t10\tok\n")}},
		{"negative cost", map[string][]byte{"tributaries/pipeline/host-a.tsv": []byte(BudgetHeader + "\n2026-12-19T12:00:00Z\tpipeline\t2026-W51\tr1\tf0001\tdesign\tm\t-1.0000\t10\tok\n")}},
		{"wrong col count", map[string][]byte{"tributaries/pipeline/host-a.tsv": []byte(BudgetHeader + "\n2026-12-19T12:00:00Z\tpipeline\n")}},
	}
	for _, tc := range bad {
		if err := ValidateChannelTree(ChannelBudget, tc.entries); err == nil {
			t.Errorf("%s: expected validation error, got nil", tc.name)
		}
	}

	// Two-clone sync merges append-only rows without advancing refs/heads/main.
	ctx := context.Background()
	origin, c1, c2, env := setupTwoClones(t)
	mainBefore := gitRun(t, origin, env, "rev-parse", "refs/heads/main")
	b1 := &Bus{RepoRoot: c1, Remote: "origin", Env: env}
	b2 := &Bus{RepoRoot: c2, Remote: "origin", Env: env}

	row1 := "2026-12-19T12:00:00Z\tpipeline\t2026-W51\tr1\tf0001\tdesign\tclaude-heavy\t1.2500\t1000\tok"
	row2 := "2026-12-19T13:00:00Z\tpipeline\t2026-W51\tr2\tf0002\tbuild\tclaude-heavy\t2.5000\t2000\tbudget-cap"
	if _, err := b1.AppendLocalBudget(ctx, "host-a", map[string][]string{"pipeline": {row1}}, "b1"); err != nil {
		t.Fatal(err)
	}
	if _, err := b2.AppendLocalBudget(ctx, "host-a", map[string][]string{"pipeline": {row2}}, "b2"); err != nil {
		t.Fatal(err)
	}
	if _, err := b1.SyncChannel(ctx, ChannelBudget); err != nil {
		t.Fatal(err)
	}
	if _, err := b2.SyncChannel(ctx, ChannelBudget); err != nil {
		t.Fatal(err)
	}
	if _, err := b1.SyncChannel(ctx, ChannelBudget); err != nil {
		t.Fatal(err)
	}
	all, _, err := b1.ReadBudgetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := all["pipeline"]["host-a"]
	if !strings.Contains(got, row1) || !strings.Contains(got, row2) {
		t.Fatalf("expected merged budget rows from both clones, got:\n%s", got)
	}
	if after := gitRun(t, origin, env, "rev-parse", "refs/heads/main"); after != mainBefore {
		t.Fatalf("refs/heads/main moved during ChannelBudget sync: %s -> %s", mainBefore, after)
	}
}
