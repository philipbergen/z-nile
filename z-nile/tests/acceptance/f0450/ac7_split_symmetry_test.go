package f0450_acceptance_test

import (
	"strings"
	"testing"
)

func TestF0450AC7_AuditSplitSymmetry(t *testing.T) {
	t.Parallel()

	// Valid 3-way split passes audit.
	fOK := newFixture(t)
	fOK.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Part A", "", "normal", "auto", "- Part A.", "Split: f0011, f0012\n"))
	fOK.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- Part B.", "Split: f0010, f0012\n"))
	fOK.write(".trackers/z-nile/issues/f0012/f0012.md", issueDoc("f0012", "feature", "Part C", "", "normal", "auto", "- Part C.", "Split: f0010, f0011\n"))
	fOK.commitAll("seed 3-way split")
	if out, errOut, code := fOK.runZn(nil, "audit"); code != 0 {
		t.Fatalf("expected audit to accept symmetric 3-way split, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Asymmetric split (f0012 omits f0011) must fail audit.
	fAsym := newFixture(t)
	fAsym.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Part A", "", "normal", "auto", "- Part A.", "Split: f0011, f0012\n"))
	fAsym.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- Part B.", "Split: f0010, f0012\n"))
	fAsym.write(".trackers/z-nile/issues/f0012/f0012.md", issueDoc("f0012", "feature", "Part C", "", "normal", "auto", "- Part C.", "Split: f0010\n"))
	fAsym.commitAll("seed asymmetric split")
	if out, errOut, code := fAsym.runZn(nil, "audit"); code == 0 || !strings.Contains(strings.ToLower(out+errOut), "split") {
		t.Fatalf("expected audit to reject asymmetric split, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Self-reference / duplicate ID / missing target must fail audit.
	for name, line := range map[string]string{
		"self":    "Split: f0010\n",
		"dup":     "Split: f0011, f0011\n",
		"missing": "Split: f0999\n",
	} {
		fb := newFixture(t)
		fb.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Part A", "", "normal", "auto", "- Part A.", line))
		if name == "dup" {
			fb.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- Part B.", "Split: f0010\n"))
		}
		fb.commitAll("seed bad split " + name)
		if out, errOut, code := fb.runZn(nil, "audit"); code == 0 || !strings.Contains(strings.ToLower(out+errOut), "split") {
			t.Fatalf("%s: expected audit to reject bad split, got code=%d out=%q err=%q", name, code, out, errOut)
		}
	}
}
