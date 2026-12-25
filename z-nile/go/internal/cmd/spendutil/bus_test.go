package spendutil

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUnionRowsDedupAndLifeCut(t *testing.T) {
	t.Parallel()
	tok1000 := int64(1000)
	tok250 := int64(250)
	tok400 := int64(400)
	tok999 := int64(999)
	w2 := 2.0
	c02 := 0.2

	committed := []Row{
		{When: "2026-12-10 10:00", Subject: "legacy build", Added: 40, Removed: 5, Minutes: 3.0, How: "focus", Phase: "build", Tokens: &tok1000, Model: "claude-opus-4-6"},
		{When: "2026-12-16 11:00", Subject: "dup-row", Added: 5, Removed: 0, How: "measured", Phase: "deliver", Tokens: &tok250, Model: "claude-opus-4-6", Wall: &w2, CPU: &c02, AI: &w2},
	}
	busRows := []Row{
		// Prior-life row before created: 2026-12-15 -> must be filtered out by lifeCut.
		{When: "2026-10-01 09:00", Subject: "prior-life", Added: 1, Removed: 0, How: "measured", Phase: "prep", Tokens: &tok999, Model: "old-model"},
		// Identical duplicate of committed[1] -> must not be double-counted.
		{When: "2026-12-16 11:00", Subject: "dup-row", Added: 5, Removed: 0, How: "measured", Phase: "deliver", Tokens: &tok250, Model: "claude-opus-4-6", Wall: &w2, CPU: &c02, AI: &w2},
		// New distinct current-life bus row -> must be included once.
		{When: "2026-12-17 12:00", Subject: "bus-only", Added: 10, Removed: 2, How: "measured", Phase: "deliver", Tokens: &tok400, Model: "gemini-4-neon-high"},
	}

	got := UnionRows(committed, busRows, "2026-12-15")
	if len(got) != 3 {
		t.Fatalf("expected 3 deduplicated/scoped rows, got %d: %+v", len(got), got)
	}
	totals := SumLedger(got)
	if totals.Tokens != 1650 {
		t.Fatalf("expected 1000+250+400=1650 tokens (no double-count, no prior-life leak), got %d", totals.Tokens)
	}
}

func TestWriteBusSpendAndRowsForItemOffMain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	env := cleanTestEnv(t)
	runGit(t, tmp, env, "init", "-q", "-b", "main")
	runGit(t, tmp, env, "config", "user.name", "Bus Tester")
	runGit(t, tmp, env, "config", "user.email", "bus@example.invalid")
	itemDir := filepath.Join(tmp, ".trackers", "z-nile", "issues", "c0010")
	if err := os.MkdirAll(itemDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(itemDir, "c0010.md"), []byte("---\nid: c0010\ncreated: 2026-12-15\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, tmp, env, "add", "-A")
	runGit(t, tmp, env, "commit", "-qm", "seed")
	headBefore := runGit(t, tmp, env, "rev-parse", "HEAD")

	tok := int64(321)
	sha, err := WriteBusSpend(ctx, tmp, env, map[string][]Row{
		"c0010": {{
			When:    "2026-12-18 10:00",
			Subject: "prep-bus",
			Added:   7,
			Removed: 1,
			How:     "measured",
			Phase:   "prep",
			Tokens:  &tok,
			Model:   "gemini-4-neon-high",
		}},
	}, "test bus spend")
	if err != nil || sha == "" {
		t.Fatalf("WriteBusSpend: sha=%q err=%v", sha, err)
	}
	if headAfter := runGit(t, tmp, env, "rev-parse", "HEAD"); headAfter != headBefore {
		t.Fatalf("HEAD moved: before=%s after=%s", headBefore, headAfter)
	}
	if _, err := os.Stat(filepath.Join(itemDir, "spend.d")); err == nil {
		t.Fatal("expected zero spend.d directory created on disk")
	}
	rows, err := RowsForItem(ctx, tmp, env, "c0010", itemDir, "2026-12-15", false)
	if err != nil || len(rows) != 1 || rows[0].Model != "gemini-4-neon-high" || rows[0].Tokens == nil || *rows[0].Tokens != 321 {
		t.Fatalf("RowsForItem: rows=%+v err=%v", rows, err)
	}
}
