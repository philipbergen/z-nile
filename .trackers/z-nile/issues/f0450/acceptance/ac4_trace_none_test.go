package f0450_acceptance_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestF0450AC4_TraceRejectsNoneOnClosing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.write("z-nile/go/pkg/merged.go", "package pkg\nfunc Merged() int { return 7 }\n")
	mergedSHA := f.commitAll("f0010: merged code")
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

	f.mustGit(f.root, "checkout", "-b", "R0010/1/f0010", "origin/main")
	docPath := ".trackers/z-nile/issues/active/f0010/f0010.md"
	chkPath := ".trackers/z-nile/issues/active/f0010/check.sh"
	finishSHA := f.commitAll("f0010: Merged work")
	f.mustGit(f.root, "push", "-u", "origin", "R0010/1/f0010")

	docText := f.read(docPath)
	pLine := lineOf(docText, "f0010 problem statement.")
	sLine := lineOf(docText, "Implements Merged.")
	aLine := lineOf(docText, "f0010 works.")
	// Every code cell is "none" and stack changed no source file:
	// today's trace --check accepts this (exit 0), but a closing raft must reject every "none" code cell.
	traceWithNone := fmt.Sprintf(`# Trace: R0010

Commit: %s

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0010:P1: f0010 problem statement. | %s:%d | %s:3 | none |
| f0010:S1: Implements Merged. | %s:%d | %s:3 | none |
| f0010:AC1: f0010 works. | %s:%d | %s:3 | none |

## Source files

| file | claims |
|---|---|
`, finishSHA, docPath, pLine, chkPath, docPath, sLine, chkPath, docPath, aLine, chkPath)
	f.write(".trackers/z-nile/rafts/active/R0010/trace-001.md", traceWithNone)
	f.commitAll("add trace with none code cells")

	if _, errOut, code := f.runZn(nil, "trace", "R0010", "--check"); code == 0 || !strings.Contains(errOut, "f0010:P1") || !strings.Contains(strings.ToLower(errOut), "none") {
		t.Fatalf("expected trace --check to reject 'none' on f0010:P1 in closing raft, got code=%d stderr=%q", code, errOut)
	}
}
