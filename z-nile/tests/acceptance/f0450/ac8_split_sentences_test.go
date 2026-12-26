package f0450_acceptance_test

import (
	"strings"
	"testing"
)

func TestF0450AC8_AuditSplitSolutionSentences(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	s1 := "First outcome is delivered in audit-C.md style."
	s2 := "Second outcome is delivered separately."
	s3 := "Third outcome is shared across two tickets."
	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Original", "", "normal", "auto", "- "+s1+"\n- "+s2+"\n- "+s3+"\n", ""))
	f.commitAll("seed original ticket before split")

	// Case 1: dropped sentence s2 must fail audit.
	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Original", "", "normal", "auto", "- "+s1+"\n- "+s3+"\n", "Split: f0011, f0012\nScope decision (user, 2026-12-21): \""+s3+"\"\n"))
	f.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- "+s3+"\n", "Split: f0010, f0012\nScope decision (user, 2026-12-21): \""+s3+"\"\n"))
	f.write(".trackers/z-nile/issues/f0012/f0012.md", issueDoc("f0012", "feature", "Part C", "", "normal", "auto", "- Unrelated.\n", "Split: f0010, f0011\n"))
	f.commitAll("split drops s2")
	if out, errOut, code := f.runZn(nil, "audit"); code == 0 || !strings.Contains(out+errOut, s2) {
		t.Fatalf("expected audit to report dropped sentence %q, got code=%d out=%q err=%q", s2, code, out, errOut)
	}

	// Case 2: duplicated sentence s3 missing Scope decision on f0011 must fail audit.
	f.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- "+s3+"\n", "Split: f0010, f0012\n"))
	f.write(".trackers/z-nile/issues/f0012/f0012.md", issueDoc("f0012", "feature", "Part C", "", "normal", "auto", "- "+s2+"\n", "Split: f0010, f0011\n"))
	f.commitAll("split duplicates s3 without scope decision on f0011")
	if out, errOut, code := f.runZn(nil, "audit"); code == 0 || !strings.Contains(out+errOut, "f0011") {
		t.Fatalf("expected audit to flag duplicate sentence missing Scope decision on f0011, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Case 3: s1 on f0010, s2 on f0012, s3 on both f0010 and f0011 with Scope decision quoting s3 on each -> audit passes.
	f.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- "+s3+"\n", "Split: f0010, f0012\nScope decision (user, 2026-12-21): \""+s3+"\"\n"))
	f.commitAll("valid 3-way split preserving all sentences")
	if out, errOut, code := f.runZn(nil, "audit"); code != 0 {
		t.Fatalf("expected audit to pass valid 3-way split, got code=%d out=%q err=%q", code, out, errOut)
	}
}
