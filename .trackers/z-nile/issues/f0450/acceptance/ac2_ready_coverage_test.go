package f0450_acceptance_test

import (
	"strings"
	"testing"
)

func TestF0450AC2_ReadyCoversMemberCommits(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// Source commit 1 (listed in Closes:).
	f.write("z-nile/go/pkg/sample.go", "package pkg\nfunc Value() int { return 10 }\n")
	c1 := f.commitAll("f0010: first slice")

	// Source commit 2 with space delimiter (omitted from Closes: — must cause refusal).
	f.write("z-nile/go/pkg/second.go", "package pkg\nfunc Second() int { return 20 }\n")
	c2 := f.commitAll("f0010 second slice")

	// Non-source commit (docs only) — must be ignored even when omitted from Closes:.
	f.write("docs/f0010-notes.md", "# Notes\n")
	f.commitAll("f0010: notes only")

	// Non-prefix / longer-id commits — must be ignored.
	f.write("z-nile/go/pkg/other.go", "package pkg\nfunc Other() int { return 30 }\n")
	f.commitAll("f00100: different ticket")
	f.write("z-nile/go/pkg/unrelated.go", "package pkg\nfunc Unrelated() int { return 40 }\n")
	f.commitAll("tracker: mentions f0010 in subject")
	f.pushMain()

	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Work", "R0010", "normal", "auto", "- Delivers work.", ""))
	f.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", c1[:12], ""))
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	f.commitAll("seed R0010 missing c2")
	f.pushMain()

	if _, errOut, code := f.runZn(nil, "ready", "R0010"); code == 0 || !strings.Contains(errOut, c2[:12]) {
		t.Fatalf("expected ready to refuse omitted source commit %s, got code=%d stderr=%q", c2[:12], code, errOut)
	}

	// Listing both c1 and c2 (leaving out docs-only, f00100, and tracker: commits) must pass.
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", c1[:12]+", "+c2[:12], ""))
	f.commitAll("update R0010 Closes to cover c1 and c2")
	f.pushMain()

	if out, errOut, code := f.runZn(nil, "ready", "R0010"); code != 0 {
		t.Fatalf("expected ready to pass when all member source commits are listed, got code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
