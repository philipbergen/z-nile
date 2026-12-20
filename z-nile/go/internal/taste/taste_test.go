package taste

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkCap(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			t.Fatalf("taste.md is missing at the checkout's top (z-nile/README.md, Owner taste)")
		}
		t.Fatalf("read %s: %v", path, err)
	}
	if prob := CapProblem(string(raw)); prob != "" {
		t.Fatal(prob)
	}
}

func TestRepositoryTasteWithinCap(t *testing.T) {
	t.Parallel()
	// affected: local (reads repo-root taste.md for its 60-line cap check)
	checkCap(t, filepath.Join("..", "..", "..", "..", File))
}

func TestLinesAndCapProblem(t *testing.T) {
	t.Parallel()
	if got := Lines(""); got != 0 {
		t.Fatalf("Lines(\"\") = %d, want 0", got)
	}
	sixty := strings.Repeat("x\n", 60)
	if got := Lines(sixty); got != 60 {
		t.Fatalf("Lines(60) = %d, want 60", got)
	}
	if prob := CapProblem(sixty); prob != "" {
		t.Fatalf("CapProblem(60) = %q, want empty", prob)
	}
	sixtyOne := strings.Repeat("x\n", 60) + "y"
	if got := Lines(sixtyOne); got != 61 {
		t.Fatalf("Lines(61 no trailing nl) = %d, want 61", got)
	}
	prob := CapProblem(sixtyOne)
	if !strings.Contains(prob, "61 lines") || !strings.Contains(prob, "cap is 60") {
		t.Fatalf("CapProblem(61) = %q", prob)
	}
}

func TestScanDocRulesT1ToT3(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"# f0100: test",
		"```md",
		"Ruled (user, 2026-12-01): inside fence",
		"```",
		"<!-- Ruled (user, 2026-12-02): inside comment -->",
		"<!-- multi",
		"Ruled (user, 2026-12-03): inside multiline comment",
		"-->",
		"Prose mentioning Ruled (user, 2026-12-04): mid-line quote",
		"Ruled (user, YYYY-MM-DD): placeholder",
		"Ruled (user, 2026-02-30): impossible date",
		"Ruled (user, 2026-12-05):",
		"- **G1:** Ruled (user, 2026-12-06): **accepted** as recommended.",
		"9. **G9** (Decided with the user (2026-12-07): Keep pasting skills)",
		`Scope decision (user, 2026-12-08): "Luau is retired"`,
		`Ruled (user, 2026-12-09, "Accept as written")`,
	}, "\n")
	got := ScanDoc("f0100", ".trackers/z-nile/issues/f0100/f0100.md", doc)
	if len(got) != 4 {
		t.Fatalf("got %d rulings, want 4: %#v", len(got), got)
	}
	if got[0].Date != "2026-12-06" || got[0].Kind != "Ruled" || got[0].Text != "accepted as recommended." {
		t.Fatalf("got[0] = %#v", got[0])
	}
	if got[1].Date != "2026-12-07" || got[1].Kind != "Decided" || got[1].Text != "Keep pasting skills" {
		t.Fatalf("got[1] = %#v", got[1])
	}
	if got[2].Date != "2026-12-08" || got[2].Kind != "Scope decision" || got[2].Text != `"Luau is retired"` {
		t.Fatalf("got[2] = %#v", got[2])
	}
	if got[3].Date != "2026-12-09" || got[3].Kind != "Ruled" || got[3].Text != `"Accept as written"` {
		t.Fatalf("got[3] = %#v", got[3])
	}
}

func TestLatestSortAndDedupe(t *testing.T) {
	t.Parallel()
	all := []Ruling{
		{Date: "2026-12-01", ID: "f0101", Kind: "Ruled", Line: 1, Path: "a", Text: "keep it small"},
		{Date: "2026-12-01", ID: "f0102", Kind: "Ruled", Line: 2, Path: "b", Text: "keep it small"},
		{Date: "2026-12-02", ID: "f0099", Kind: "Decided", Line: 5, Path: "c", Text: "newer"},
	}
	kept, total := Latest(all, 10)
	if total != 2 || len(kept) != 2 {
		t.Fatalf("kept=%d total=%d, want 2, 2", len(kept), total)
	}
	if kept[0].ID != "f0099" || kept[1].ID != "f0102" {
		t.Fatalf("unexpected order: %#v", kept)
	}
}

func TestCandidateAppendAndCheckPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	subdir := filepath.Join(dir, "adir")
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckCandidatesPath(subdir); err == nil {
		t.Fatal("expected error for directory")
	}
	p := CandidatesPath(dir)
	if err := CheckCandidatesPath(p); err != nil {
		t.Fatalf("missing path should pass: %v", err)
	}
	line1 := CandidateLine("2026-12-15", RulingRef("f0101", "G1", "run1"), "First rule")
	if err := AppendCandidate(p, line1); err != nil {
		t.Fatal(err)
	}
	// Strip trailing newline to test C4 restoring it.
	raw, _ := os.ReadFile(p)
	if err := os.WriteFile(p, raw[:len(raw)-1], 0o644); err != nil {
		t.Fatal(err)
	}
	line2 := CandidateLine("2026-12-16", RulingRef("f0102", "-", "run2"), "Second rule")
	if err := AppendCandidate(p, line2); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	want := CandidatesHead + "\n" + line1 + "\n" + line2 + "\n"
	if string(got) != want {
		t.Fatalf("got:\n%q\nwant:\n%q", string(got), want)
	}
}
