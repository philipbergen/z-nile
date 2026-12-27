package trace

import (
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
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

func TestApprovalFileAllowsExplainer(t *testing.T) {
	t.Parallel()
	if !approvalFileRe.MatchString(".trackers/z-nile/issues/active/f0339/explainer.html") {
		t.Errorf("expected approvalFileRe to match explainer.html")
	}
	if approvalFileRe.MatchString(".trackers/z-nile/issues/active/f0339/notes.md") {
		t.Errorf("expected approvalFileRe to reject notes.md")
	}
}

func TestResolveCapturedText(t *testing.T) {
	t.Parallel()

	doc := func(problem string) string {
		if problem == "" {
			return "---\nid: c0010\n---\n# c0010\n"
		}
		return "---\nid: c0010\n---\n## Problem\n" + problem + "\n"
	}

	makeCommit := func(sha, status, path string) guardutil.Commit {
		return guardutil.Commit{SHA: sha, Status: status, Path: path}
	}

	t.Run("non-empty capture returns immediately without extra reads", func(t *testing.T) {
		t.Parallel()
		commits := []guardutil.Commit{
			makeCommit("c3", "M", "p"),
			makeCommit("c2", "M", "p"),
			makeCommit("c1", "A", "p"),
		}
		texts := map[string]string{
			"c3:p": doc("Prep problem."),
			"c2:p": doc("Recaptured problem."),
			"c1:p": doc("Old problem."),
		}
		var reads []string
		read := func(sha, path string) (string, bool) {
			key := sha + ":" + path
			reads = append(reads, key)
			txt, ok := texts[key]
			return txt, ok
		}
		got := ResolveCapturedText(commits, &commits[1], read, "FALLBACK")
		if got != texts["c2:p"] {
			t.Fatalf("got %q, want %q", got, texts["c2:p"])
		}
		if len(reads) != 1 || reads[0] != "c2:p" {
			t.Fatalf("reads = %v, want [c2:p]", reads)
		}
	})

	t.Run("empty stub variants scan post-capture oldest-first", func(t *testing.T) {
		t.Parallel()
		variants := []struct {
			name string
			body string
		}{
			{"missing heading", ""},
			{"comment only", "<!-- template -->"},
			{"whitespace only", "   \n\t  "},
			{"bare dash", "-"},
			{"fenced only", "```\nfenced\n```"},
		}
		for _, v := range variants {
			t.Run(v.name, func(t *testing.T) {
				t.Parallel()
				commits := []guardutil.Commit{
					makeCommit("c4", "M", "p"),
					makeCommit("c3", "M", "p"),
					makeCommit("c2", "M", "p"),
					makeCommit("c1", "A", "p"),
				}
				texts := map[string]string{
					"c4:p": doc("Later prep problem."),
					"c3:p": doc("Post-stub capture problem."),
					"c2:p": doc(v.body),
					"c1:p": doc("Older pre-stub problem."),
				}
				read := func(sha, path string) (string, bool) {
					txt, ok := texts[sha+":"+path]
					return txt, ok
				}
				got := ResolveCapturedText(commits, &commits[2], read, "FALLBACK")
				if got != texts["c3:p"] {
					t.Fatalf("variant %s: got %q, want %q", v.name, got, texts["c3:p"])
				}
			})
		}
	})

	t.Run("pass 2 falls back to older non-empty commit when no post-stub fill exists", func(t *testing.T) {
		t.Parallel()
		commits := []guardutil.Commit{
			makeCommit("c3", "M", "p"),
			makeCommit("c2", "M", "p"),
			makeCommit("c1", "A", "p"),
		}
		texts := map[string]string{
			"c3:p": doc("<!-- still empty -->"),
			"c2:p": doc("Second older problem."),
			"c1:p": doc("Earliest older problem."),
		}
		read := func(sha, path string) (string, bool) {
			txt, ok := texts[sha+":"+path]
			return txt, ok
		}
		got := ResolveCapturedText(commits, &commits[0], read, "FALLBACK")
		if got != texts["c1:p"] {
			t.Fatalf("got %q, want %q", got, texts["c1:p"])
		}
	})

	t.Run("nil capture scans all commits oldest-first", func(t *testing.T) {
		t.Parallel()
		commits := []guardutil.Commit{
			makeCommit("c3", "M", "p"),
			makeCommit("c2", "M", "p"),
			makeCommit("c1", "A", "p"),
		}
		texts := map[string]string{
			"c3:p": doc("Prep problem."),
			"c2:p": doc("First non-empty problem."),
			"c1:p": doc("<!-- empty -->"),
		}
		read := func(sha, path string) (string, bool) {
			txt, ok := texts[sha+":"+path]
			return txt, ok
		}
		got := ResolveCapturedText(commits, nil, read, "FALLBACK")
		if got != texts["c2:p"] {
			t.Fatalf("got %q, want %q", got, texts["c2:p"])
		}
	})

	t.Run("skips deletions and deduplicates reads by sha and path", func(t *testing.T) {
		t.Parallel()
		commits := []guardutil.Commit{
			makeCommit("c4", "A", "active/p"),
			makeCommit("c3", "D", "p"),
			makeCommit("c2", "M", "p"),
			makeCommit("c2", "M", "p"),
			makeCommit("c1", "A", "p"),
		}
		texts := map[string]string{
			"c4:active/p": doc("Active problem."),
			"c3:p":        doc("Should never be read."),
			"c2:p":        doc("-"),
			"c1:p":        doc("<!-- empty -->"),
		}
		counts := map[string]int{}
		read := func(sha, path string) (string, bool) {
			key := sha + ":" + path
			counts[key]++
			txt, ok := texts[key]
			return txt, ok
		}
		got := ResolveCapturedText(commits, &commits[4], read, "FALLBACK")
		if got != texts["c4:active/p"] {
			t.Fatalf("got %q, want %q", got, texts["c4:active/p"])
		}
		if counts["c3:p"] != 0 {
			t.Fatalf("deletion commit c3:p was read %d times, want 0", counts["c3:p"])
		}
		for key, n := range counts {
			if n > 1 {
				t.Fatalf("key %s read %d times, want at most 1", key, n)
			}
		}
	})

	t.Run("all empty with readable capture returns capture text not fallback", func(t *testing.T) {
		t.Parallel()
		commits := []guardutil.Commit{
			makeCommit("c2", "M", "p"),
			makeCommit("c1", "A", "p"),
		}
		capText := doc("<!-- empty stub -->")
		texts := map[string]string{
			"c2:p": doc("<!-- still empty -->"),
			"c1:p": capText,
		}
		read := func(sha, path string) (string, bool) {
			txt, ok := texts[sha+":"+path]
			return txt, ok
		}
		got := ResolveCapturedText(commits, &commits[1], read, "FALLBACK")
		if got != capText {
			t.Fatalf("got %q, want capText %q (must fail closed)", got, capText)
		}
	})

	t.Run("unreadable capture with no non-empty commits returns fallback", func(t *testing.T) {
		t.Parallel()
		commits := []guardutil.Commit{
			makeCommit("c2", "M", "p"),
			makeCommit("c1", "A", "p"),
		}
		read := func(sha, path string) (string, bool) {
			return "", false
		}
		got := ResolveCapturedText(commits, &commits[1], read, "FALLBACK")
		if got != "FALLBACK" {
			t.Fatalf("got %q, want FALLBACK", got)
		}
	})
}

func TestApprovalFileAllowsDecisions(t *testing.T) {
	t.Parallel()
	if !approvalFileRe.MatchString(".trackers/z-nile/issues/active/f0744/decisions.md") {
		t.Errorf("expected decisions.md to match approvalFileRe")
	}
}

func TestIsLedgerFileAllowsLateHarvest(t *testing.T) {
	t.Parallel()
	raftDir := ".trackers/z-nile/rafts/active/R0022"
	if !isAllowedAfterTrace(raftDir+"/harvest.md", "R0022", raftDir) {
		t.Errorf("raft harvest.md should be allowed after trace")
	}
	if !isAllowedAfterTrace("z-nile/skills/zz-execute/lessons/late-harvest-lesson.md", "R0022", raftDir) {
		t.Errorf("skill lesson file should be allowed after trace")
	}
	if isAllowedAfterTrace("z-nile/go/internal/cmd/trace/trace.go", "R0022", raftDir) {
		t.Errorf("source file must not be allowed after trace")
	}
	if !isTrackerFileOf(raftDir+"/harvest.md", "R0022", raftDir, nil) {
		t.Errorf("raft harvest.md should count as tracker file of raft")
	}
	if !isTrackerFileOf("z-nile/skills/zz-execute/lessons/late-harvest-lesson.md", "R0022", raftDir, nil) {
		t.Errorf("skill lesson file should count as tracker file")
	}
}
