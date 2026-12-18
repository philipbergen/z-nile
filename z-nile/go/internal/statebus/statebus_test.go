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
