package f0450_acceptance_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestF0450AC6_DoneChecksReviewReadLines(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.write("z-nile/go/pkg/first.go", "package pkg\nfunc First() int { return 1 }\n")
	c1 := f.commitAll("f0010: first slice")
	f.write("z-nile/go/pkg/second.go", "package pkg\nfunc Second() int { return 2 }\n")
	c2 := f.commitAll("f0010: second slice")
	f.pushMain()

	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Merged work", "R0010", "risky", "auto", "- Implements First and Second.", ""))
	f.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", c1[:12]+", "+c2[:12], ""))
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	f.commitAll("seed closing R0010")
	f.pushMain()

	if out, errOut, code := f.runZn(nil, "ready", "R0010"); code != 0 {
		t.Fatalf("ready R0010 failed (%d): %s %s", code, out, errOut)
	}

	f.mustGit(f.root, "checkout", "-b", "R0010/1/f0010", "origin/main")
	docPath := ".trackers/z-nile/issues/active/f0010/f0010.md"
	chkPath := ".trackers/z-nile/issues/active/f0010/check.sh"
	finishSHA := f.commitAll("f0010: Merged work")
	f.mustGit(f.root, "push", "-u", "origin", "R0010/1/f0010")

	docText := f.read(docPath)
	pLine := lineOf(docText, "f0010 problem statement.")
	sLine := lineOf(docText, "Implements First and Second.")
	aLine := lineOf(docText, "f0010 works.")
	traceText := fmt.Sprintf(`# Trace: R0010

Commit: %s

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0010:P1: f0010 problem statement. | %s:%d | %s:3 | z-nile/go/pkg/first.go:2 |
| f0010:S1: Implements First and Second. | %s:%d | %s:3 | z-nile/go/pkg/first.go:2, z-nile/go/pkg/second.go:2 |
| f0010:AC1: f0010 works. | %s:%d | %s:3 | z-nile/go/pkg/second.go:2 |

## Source files

| file | claims |
|---|---|
| z-nile/go/pkg/first.go | f0010:P1, f0010:S1 |
| z-nile/go/pkg/second.go | f0010:S1, f0010:AC1 |
`, finishSHA, docPath, pLine, chkPath, docPath, sLine, chkPath, docPath, aLine, chkPath)
	f.write(".trackers/z-nile/rafts/active/R0010/trace-001.md", traceText)

	// Subcase 1: final-review lists both commits, code-review omits c2 -> done must refuse.
	f.write(".trackers/z-nile/issues/active/f0010/review-001.md", fmt.Sprintf("# Review 001\nInputs: %s\nCommit: %s\nRead: %s\nVerdict: approve\n", finishSHA, finishSHA, c1[:12]))
	f.write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", fmt.Sprintf("# Final review 001\nInputs: %s\nRead: %s, %s\nVerdict: approve\n", finishSHA, c1[:12], c2[:12]))
	f.commitAll("code review omits c2")
	f.mustGit(f.root, "push", "origin", "R0010/1/f0010")
	if _, errOut, code := f.runZn(nil, "done", "R0010", "--direct"); code == 0 || !strings.Contains(errOut, c2[:12]) {
		t.Fatalf("expected done to refuse code-review omitting %s, got code=%d stderr=%q", c2[:12], code, errOut)
	}

	// Subcase 2: code-review lists both commits, final-review omits Read: -> done must refuse.
	f.write(".trackers/z-nile/issues/active/f0010/review-001.md", fmt.Sprintf("# Review 001\nInputs: %s\nCommit: %s\nRead: %s, %s\nVerdict: approve\n", finishSHA, finishSHA, c1[:12], c2[:12]))
	f.write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", fmt.Sprintf("# Final review 001\nInputs: %s\nVerdict: approve\n", finishSHA))
	f.commitAll("final review missing Read")
	f.mustGit(f.root, "push", "origin", "R0010/1/f0010")
	if _, errOut, code := f.runZn(nil, "done", "R0010", "--direct"); code == 0 || !strings.Contains(strings.ToLower(errOut), "read:") {
		t.Fatalf("expected done to refuse final-review missing Read:, got code=%d stderr=%q", code, errOut)
	}

	// Subcase 3: both latest reviews list all Closes: commits -> done must accept.
	f.write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", fmt.Sprintf("# Final review 001\nInputs: %s\nRead: %s, %s\nVerdict: approve\n", finishSHA, c1[:12], c2[:12]))
	f.commitAll("both reviews list c1 and c2")
	f.mustGit(f.root, "push", "origin", "R0010/1/f0010")
	if out, errOut, code := f.runZn(nil, "done", "R0010", "--direct"); code != 0 {
		t.Fatalf("expected done to accept when Read: covers all Closes: commits, got code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
