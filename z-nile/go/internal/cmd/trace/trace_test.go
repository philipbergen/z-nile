package trace

import (
	"strings"
	"testing"
)

func TestTraceDeriveSkeletonAndCheck(t *testing.T) {
	t.Parallel()
	issue := IssueDoc{
		ID:        "c0010",
		DocPath:   ".trackers/z-nile/issues/active/c0010/c0010.md",
		CheckPath: ".trackers/z-nile/issues/active/c0010/check.sh",
		DirPath:   ".trackers/z-nile/issues/active/c0010",
		Home:      "z-nile",
		CapturedText: `---
id: c0010
slug: demo
---
## Problem
Something is broken.

## Solution
Fix it cleanly.
`,
		DocText: `---
id: c0010
slug: demo
---
## Problem
Something is broken.

## Acceptance criteria
- **AC1**: works cleanly
`,
		CheckText:   "check \"AC1\" true\n",
		HasCheck:    true,
		ResultsPath: ".trackers/z-nile/issues/active/c0010/results.txt",
		ResultsText: "z-nile/tests/demo.spec.luau\n\tworks cleanly\n",
		HasResults:  true,
	}
	claims, errs := DeriveClaims([]IssueDoc{issue})
	if len(errs) != 0 || len(claims) != 3 {
		t.Fatalf("DeriveClaims got claims=%d errs=%v", len(claims), errs)
	}
	skel := Skeleton("R0010", "abcdef123456", claims, []string{"z-nile/foo.luau"})
	if !strings.Contains(skel, "# Trace: R0010") || !strings.Contains(skel, "| c0010:AC1: works cleanly |") {
		t.Fatalf("unexpected skeleton:\n%s", skel)
	}
}

func TestStagedFileAllowedInTrackerAndAfterTrace(t *testing.T) {
	t.Parallel()
	raftDir := ".trackers/z-nile/rafts/active/R0010"
	stagedPath := raftDir + "/staged.md"
	if !isTrackerFileOf(stagedPath, "R0010", raftDir, nil) {
		t.Fatalf("isTrackerFileOf(%q) = false, want true", stagedPath)
	}
	if !isAllowedAfterTrace(stagedPath, "R0010", raftDir) {
		t.Fatalf("isAllowedAfterTrace(%q) = false, want true", stagedPath)
	}
	for _, bad := range []string{raftDir + "/notes.md", raftDir + "/sub/staged.md", ".trackers/z-nile/rafts/active/R0020/staged.md"} {
		if isTrackerFileOf(bad, "R0010", raftDir, nil) {
			t.Errorf("isTrackerFileOf(%q) = true, want false", bad)
		}
		if isAllowedAfterTrace(bad, "R0010", raftDir) {
			t.Errorf("isAllowedAfterTrace(%q) = true, want false", bad)
		}
	}
}
