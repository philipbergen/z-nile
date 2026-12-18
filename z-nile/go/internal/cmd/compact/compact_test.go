package compact

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/statebus"
)

const items, rafts = ".trackers/z-nile/issues/", ".trackers/z-nile/rafts/"

func issue(id, raft string) string {
	return fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: One\nslug: one\nraft: %s\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-01-02\nidea: challenged\nrisk: normal\nsize: 40\nstatus: prepared-quiet-lucky-otter\n---\n\n# %s: One\n", id, raft, id)
}

func seed() map[string]string {
	return map[string]string{
		"z-nile/projects.toml":   "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":         "issue 30 amber-walrus-copper\nraft 30 brisk-otter-quiet\n",
		items + "c0010/c0010.md": issue("c0010", "R0005"), items + "c0010/check.sh": "true\n",
		rafts + "R0005/R0005.md": "---\nid: R0005\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0010]\ndesign: ready\ncreated: 2026-01-03\nstatus: prepared-sunny-heron-crimson\n---\n\n# R0005\n\n## Order & dependencies\n1. c0010\n",
		rafts + "R0005/check.sh": "true\n",
	}
}

func compactIn(c *gittest.Checkouts, args ...string) (code int, out, said string) {
	var stdout, stderr bytes.Buffer
	code = Run(context.Background(), guardutil.Env{RepoRoot: c.Work, Environ: c.Env, Stdout: &stdout, Stderr: &stderr}, args, Deps{})
	return code, stdout.String(), stderr.String()
}

// With no branch in flight it needs no --force. Issues and rafts are counted apart, and a counter still live at an old place becomes the mark
// of its move.
func TestCompact(t *testing.T) {
	t.Parallel()
	files := seed()
	files["z-nile/next"] = files[".trackers/next"]
	delete(files, ".trackers/next")
	c := gittest.NewCheckouts(t, files)
	code, out, said := compactIn(c)
	if code != 0 || !strings.Contains(out, "compacted 1 issues and 1 rafts") || strings.Contains(out, "in flight") {
		t.Fatalf("exit %d, %q, %q", code, out, said)
	}
	for rel, want := range map[string]string{".trackers/next": "issue 2 ", "z-nile/next": guardutil.Tombstone, guardutil.MapFile: "R0005 R0001\nc0010 c0001\n"} {
		raw, err := os.ReadFile(filepath.Join(c.Work, rel))
		if err != nil || !strings.Contains(string(raw), want) {
			t.Errorf("%s holds %q, %v; want %q", rel, raw, err, want)
		}
	}
}

// A tree the audit refuses is not renumbered, and only the audit's errors are named, not its warnings.
func TestRefusesATreeWithProblems(t *testing.T) {
	t.Parallel()
	files := seed()
	files[items+"c0010/c0010.md"] = issue("c0010", "R0099")
	c := gittest.NewCheckouts(t, files)
	head := c.Git(c.Work, "rev-parse", "HEAD")
	code, _, said := compactIn(c)
	if code != 1 || !strings.Contains(said, "the tracker tree has problems; fix them first") || !strings.Contains(said, "R0099") || strings.Contains(strings.ToLower(said), "warn") {
		t.Errorf("exit %d, %q", code, said)
	}
	if c.Git(c.Work, "rev-parse", "HEAD") != head || c.Git(c.Work, "status", "--porcelain") != "" {
		t.Error("the refusal changed the tree")
	}
}

// It runs in a worktree with nothing uncommitted, and nowhere else.
func TestRefusesWhereItStands(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, seed())
	var said bytes.Buffer
	if code := Run(context.Background(), guardutil.Env{RepoRoot: c.Main, Environ: c.Env, Stdout: &said, Stderr: &said}, nil, Deps{}); code != 1 || !strings.Contains(said.String(), "compact must run inside a worktree") {
		t.Errorf("in the main checkout: exit %d, %q", code, said.String())
	}
	c.Write(c.Work, map[string]string{items + "c0010/notes.md": "x\n"})
	if code, _, said := compactIn(c); code != 1 || !strings.Contains(said, "compact: the working tree is not clean") || c.Git(c.Work, "rev-parse", "HEAD") != c.Git(c.Main, "rev-parse", "HEAD") {
		t.Errorf("with a change not committed: exit %d, %q", code, said)
	}
	c.Git(c.Work, "add", "-A")
	c.Git(c.Work, "commit", "-q", "-m", "ahead of main")
	if code, _, said := compactIn(c); code != 1 || !strings.Contains(said, "HEAD is not origin/main") {
		t.Errorf("ahead of origin/main: exit %d, %q", code, said)
	}
}

// TestCompactLeavesMainAndOriginStateBusUntouched verifies that unmerged worktree
// compaction leaves both shared local commonDir and origin refs/zn/state/* untouched
// until the compaction PR merges onto origin/main, after which ApplyOriginCompaction
// remaps them once and idempotently.
func TestCompactLeavesOriginStateBusUntouched(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, seed())
	ctx := context.Background()
	bus := &statebus.Bus{RepoRoot: c.Work, Remote: "origin", Env: c.Env}
	blob := strings.TrimSpace(c.Git(c.Work, "rev-parse", "HEAD:"+items+"c0010/c0010.md"))
	if _, err := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		cur["c0010"] = statebus.StatusRecord{
			Version: 1, ID: "c0010", State: "prepared", Stamp: "prepared-quiet-lucky-otter",
			BaseDocBlob: blob, UpdatedAt: 100, Actor: "host-a", Via: "status",
		}
		return cur, "seed status", nil
	}); err != nil {
		t.Fatalf("MutateStatusCAS: %v", err)
	}
	row := statebus.SpendHeader + "\n2026-12-18 10:00\tprep\t10\t0\tprep\t500\tm1\t1.000\t0.100\t1.000\t\t\n"
	if _, err := bus.AppendLocalSpend(ctx, map[string]map[string]string{"c0010": {"host-a": row}}, "seed spend"); err != nil {
		t.Fatalf("AppendLocalSpend: %v", err)
	}
	if _, err := bus.SyncChannel(ctx, statebus.ChannelSpend); err != nil {
		t.Fatalf("SyncChannel spend: %v", err)
	}
	statusRef, err := statebus.LocalRef(statebus.ChannelStatus)
	if err != nil {
		t.Fatal(err)
	}
	spendRef, err := statebus.LocalRef(statebus.ChannelSpend)
	if err != nil {
		t.Fatal(err)
	}
	origStatusRef := strings.TrimSpace(c.Git(c.Origin, "rev-parse", statusRef))
	origSpendRef := strings.TrimSpace(c.Git(c.Origin, "rev-parse", spendRef))
	localStatusBefore := strings.TrimSpace(c.Git(c.Main, "rev-parse", statusRef))
	localSpendBefore := strings.TrimSpace(c.Git(c.Main, "rev-parse", spendRef))

	code, out, said := compactIn(c)
	if code != 0 {
		t.Fatalf("compact failed: exit=%d out=%q err=%q", code, out, said)
	}
	// Both origin and shared commonDir local refs/zn/state/* must remain untouched before PR merge.
	if got := strings.TrimSpace(c.Git(c.Origin, "rev-parse", statusRef)); got != origStatusRef {
		t.Errorf("origin status ref changed from %s to %s during unmerged worktree compact", origStatusRef, got)
	}
	if got := strings.TrimSpace(c.Git(c.Origin, "rev-parse", spendRef)); got != origSpendRef {
		t.Errorf("origin spend ref changed from %s to %s during unmerged worktree compact", origSpendRef, got)
	}
	if got := strings.TrimSpace(c.Git(c.Main, "rev-parse", statusRef)); got != localStatusBefore {
		t.Errorf("shared local status ref changed from %s to %s during unmerged worktree compact", localStatusBefore, got)
	}
	if got := strings.TrimSpace(c.Git(c.Main, "rev-parse", spendRef)); got != localSpendBefore {
		t.Errorf("shared local spend ref changed from %s to %s during unmerged worktree compact", localSpendBefore, got)
	}

	// Simulate merging the compaction PR onto origin/main, then running post-merge ApplyOriginCompaction.
	c.Git(c.Work, "push", "-q", "origin", "HEAD:main")
	c.Git(c.Main, "fetch", "-q", "origin", "main")
	mainBus := &statebus.Bus{RepoRoot: c.Main, Remote: "origin", Env: c.Env}
	applied, err := mainBus.ApplyOriginCompaction(ctx, true)
	if err != nil || !applied {
		t.Fatalf("post-merge ApplyOriginCompaction: applied=%v err=%v", applied, err)
	}
	st, _, err := mainBus.ReadStatusAll(ctx)
	if err != nil {
		t.Fatalf("ReadStatusAll: %v", err)
	}
	if _, ok := st["c0001"]; !ok {
		t.Errorf("expected remapped status for c0001 after merge, got %+v", st)
	}
	if _, ok := st["c0010"]; ok {
		t.Errorf("old c0010 status persisted after post-merge compaction: %+v", st)
	}
	sp, _, err := mainBus.ReadSpendAll(ctx)
	if err != nil {
		t.Fatalf("ReadSpendAll: %v", err)
	}
	if len(sp["c0001"]) == 0 || len(sp["c0010"]) != 0 {
		t.Errorf("expected remapped spend for c0001 only after merge, got %+v", sp)
	}
	// Repeating ApplyOriginCompaction must be a no-op.
	if again, err := mainBus.ApplyOriginCompaction(ctx, true); err != nil || again {
		t.Errorf("second ApplyOriginCompaction should be no-op: applied=%v err=%v", again, err)
	}
}
