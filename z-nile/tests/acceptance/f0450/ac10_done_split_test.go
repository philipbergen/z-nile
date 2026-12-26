package f0450_acceptance_test

import (
	"fmt"
	"strings"
	"testing"
)

func seedSplitClosingRaft(t *testing.T, scopeDecision string) (*fixture, string) {
	t.Helper()
	f := newFixture(t)
	f.write("z-nile/go/pkg/part.go", "package pkg\nfunc Part() int { return 5 }\n")
	c1 := f.commitAll("f0010: merged part")
	f.pushMain()

	extra := "Split: f0011, f0012\n"
	if scopeDecision != "" {
		extra += scopeDecision + "\n"
	}
	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Part A", "R0010", "normal", "auto", "- Implements Part.", extra))
	f.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	f.write(".trackers/z-nile/issues/f0011/f0011.md", issueDoc("f0011", "feature", "Part B", "", "normal", "auto", "- Remainder B.", "Split: f0010, f0012\n"))
	f.write(".trackers/z-nile/issues/f0012/f0012.md", issueDoc("f0012", "feature", "Part C", "", "normal", "auto", "- Remainder C.", "Split: f0010, f0011\n"))
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", c1[:12], ""))
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	f.commitAll("seed closing R0010")
	f.pushMain()

	if out, errOut, code := f.runZn(nil, "ready", "R0010"); code != 0 {
		t.Fatalf("ready R0010 failed (%d): %s %s", code, out, errOut)
	}

	f.mustGit(f.root, "checkout", "-b", "R0010/1/f0010", "origin/main")
	docPath := ".trackers/z-nile/issues/active/f0010/f0010.md"
	chkPath := ".trackers/z-nile/issues/active/f0010/check.sh"
	finishSHA := f.commitAll("f0010: Part A")
	f.mustGit(f.root, "push", "-u", "origin", "R0010/1/f0010")

	docText := f.read(docPath)
	pLine := lineOf(docText, "f0010 problem statement.")
	sLine := lineOf(docText, "Implements Part.")
	aLine := lineOf(docText, "f0010 works.")
	traceText := fmt.Sprintf(`# Trace: R0010

Commit: %s

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0010:P1: f0010 problem statement. | %s:%d | %s:3 | z-nile/go/pkg/part.go:2 |
| f0010:S1: Implements Part. | %s:%d | %s:3 | z-nile/go/pkg/part.go:2 |
| f0010:AC1: f0010 works. | %s:%d | %s:3 | z-nile/go/pkg/part.go:2 |

## Source files

| file | claims |
|---|---|
| z-nile/go/pkg/part.go | f0010:P1, f0010:S1, f0010:AC1 |
`, finishSHA, docPath, pLine, chkPath, docPath, sLine, chkPath, docPath, aLine, chkPath)
	f.write(".trackers/z-nile/rafts/active/R0010/trace-001.md", traceText)
	f.write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", fmt.Sprintf("# Final review 001\nInputs: %s\nRead: %s\nVerdict: approve\n", finishSHA, c1[:12]))
	f.commitAll("add trace and final review")
	f.mustGit(f.root, "push", "origin", "R0010/1/f0010")
	return f, c1
}

func TestF0450AC10_DoneChecksSplitScopeDecision(t *testing.T) {
	t.Parallel()

	// Missing f0012 in Scope decision -> done must refuse.
	fBad, _ := seedSplitClosingRaft(t, `Scope decision (user, 2026-12-21): "Split remainder into f0011."`)
	if _, errOut, code := fBad.runZn(nil, "done", "R0010", "--direct"); code == 0 || !strings.Contains(errOut, "f0012") || !strings.Contains(strings.ToLower(errOut), "scope decision") {
		t.Fatalf("expected done to refuse split ticket missing f0012 in Scope decision, got code=%d stderr=%q", code, errOut)
	}

	// Scope decision names every peer ID (f0011 and f0012) -> done must accept.
	fOK, _ := seedSplitClosingRaft(t, `Scope decision (user, 2026-12-21): "Split remainder into f0011 and f0012."`)
	if out, errOut, code := fOK.runZn(nil, "done", "R0010", "--direct"); code != 0 {
		t.Fatalf("expected done to accept split ticket with complete Scope decision, got code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
