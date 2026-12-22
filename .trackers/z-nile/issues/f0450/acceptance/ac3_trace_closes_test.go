package f0450_acceptance_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestF0450AC3_TraceIncludesClosesSources(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.write("z-nile/go/pkg/merged.go", "package pkg\n\nfunc Merged() int {\n\treturn 99\n}\n")
	mergedSHA := f.commitAll("f0010: merged implementation")
	f.pushMain()

	f.write(".trackers/z-nile/issues/f0010/f0010.md", issueDoc("f0010", "feature", "Merged work", "R0010", "normal", "auto", "- Implements Merged.", ""))
	f.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	f.write(".trackers/z-nile/rafts/R0010/R0010.md", raftDoc("R0010", "feature", "Close f0010", "f0010", "prepared-one-two-three", mergedSHA[:12], ""))
	f.writeExec(".trackers/z-nile/rafts/R0010/check.sh", raftChkTmpl)
	f.commitAll("seed R0010")
	f.pushMain()

	if out, errOut, code := f.runZn(nil, "ready", "R0010"); code != 0 {
		t.Fatalf("ready R0010 failed (%d): %s %s", code, out, errOut)
	}

	// Open layer branch with NO source edits of its own, only finishing commit.
	f.mustGit(f.root, "checkout", "-b", "R0010/1/f0010", "origin/main")
	docPath := ".trackers/z-nile/issues/active/f0010/f0010.md"
	chkPath := ".trackers/z-nile/issues/active/f0010/check.sh"
	finishSHA := f.commitAll("f0010: Merged work")
	f.mustGit(f.root, "push", "-u", "origin", "R0010/1/f0010")

	skel, errOut, code := f.runZn(nil, "trace", "R0010")
	if code != 0 {
		t.Fatalf("trace R0010 failed (%d): %s", code, errOut)
	}
	if !strings.Contains(skel, "z-nile/go/pkg/merged.go") {
		t.Fatalf("expected trace skeleton to list merged.go from Closes:, got:\n%s", skel)
	}

	docText := f.read(docPath)
	pLine := lineOf(docText, "f0010 problem statement.")
	sLine := lineOf(docText, "Implements Merged.")
	aLine := lineOf(docText, "f0010 works.")
	validTrace := fmt.Sprintf(`# Trace: R0010

Commit: %s

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0010:P1: f0010 problem statement. | %s:%d | %s:3 | z-nile/go/pkg/merged.go:3 |
| f0010:S1: Implements Merged. | %s:%d | %s:3 | z-nile/go/pkg/merged.go:3 |
| f0010:AC1: f0010 works. | %s:%d | %s:3 | z-nile/go/pkg/merged.go:3 |

## Source files

| file | claims |
|---|---|
| z-nile/go/pkg/merged.go | f0010:P1, f0010:S1, f0010:AC1 |
`, finishSHA, docPath, pLine, chkPath, docPath, sLine, chkPath, docPath, aLine, chkPath)
	f.write(".trackers/z-nile/rafts/active/R0010/trace-001.md", validTrace)
	f.commitAll("add trace-001.md")

	if out, errOut, code := f.runZn(nil, "trace", "R0010", "--check"); code != 0 {
		t.Fatalf("expected trace --check to accept merged.go at stack head, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Out-of-range line at head must fail.
	badLine := strings.Replace(validTrace, "z-nile/go/pkg/merged.go:3", "z-nile/go/pkg/merged.go:999", 1)
	f.write(".trackers/z-nile/rafts/active/R0010/trace-001.md", badLine)
	if _, errOut, code := f.runZn(nil, "trace", "R0010", "--check"); code == 0 || !strings.Contains(errOut, "merged.go:999") {
		t.Fatalf("expected trace --check to reject out-of-range line, got code=%d err=%q", code, errOut)
	}

	// Untouched file (not in stack diff or Closes:) must fail.
	badFile := strings.Replace(validTrace, "z-nile/go/pkg/merged.go:3", "z-nile/go/pkg/sample.go:3", 1)
	f.write(".trackers/z-nile/rafts/active/R0010/trace-001.md", badFile)
	if _, errOut, code := f.runZn(nil, "trace", "R0010", "--check"); code == 0 || !strings.Contains(errOut, "sample.go") {
		t.Fatalf("expected trace --check to reject untouched file sample.go, got code=%d err=%q", code, errOut)
	}
}
