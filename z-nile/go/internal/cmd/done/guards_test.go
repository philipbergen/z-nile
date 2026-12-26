package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
)

// F3 (final-review-001): each landing guard of done has a case that only it refuses, asserting its own message and an
// unchanged repository.

func doneOn(t *testing.T, r *deliverytest.Repo, env []string, args ...string) (int, string, string) {
	t.Helper()
	if env == nil {
		env = r.Env
	}
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: env, Stdout: &out, Stderr: &errBuf}, args)
	return code, out.String(), errBuf.String()
}

// layered is a fixture on its started layer with a final review whose verdict is verdict ("" for none).
func layered(t *testing.T, o deliverytest.Options, verdict string) *deliverytest.Repo {
	t.Helper()
	r := deliverytest.New(t, o)
	r.StartLayer()
	if verdict != "" {
		r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\n### F1 [high] something\nWhere: x\n\nVerdict: "+verdict+"\n")
		r.Write(deliverytest.RaftDir+"/harvest.md", "- final-review-001 F1 (erred zz-execute): one-off: fixture finding\n")
		r.Commit("R0001: final-review-001")
	}
	return r
}

func refused(t *testing.T, r *deliverytest.Repo, env []string, want string) {
	t.Helper()
	before := r.Snapshot()
	code, out, errOut := doneOn(t, r, env, "R0001")
	if code != 1 || !strings.Contains(errOut, want) {
		t.Fatalf("want exit 1 with %q\ncode=%d\nstdout=%s\nstderr=%s", want, code, out, errOut)
	}
	if after := r.Snapshot(); after != before {
		t.Fatalf("the refusal changed the repository:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestDoneRefusesADirtyTree(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "approve")
	r.Write("stray.txt", "x\n")
	refused(t, r, nil, "commit everything first (zn commit); done needs a clean tree")
}

func TestDoneRefusesWhenHEADIsNotTheTopLayer(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "approve")
	r.Git(r.Main, "switch", "-q", "--detach", "HEAD~1")
	refused(t, r, nil, ": done checks the commit it lands")
}

func TestDoneRefusesWithNoFinalReview(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "")
	refused(t, r, nil, "no final-review-NNN.md (no review-NNN.md may stand in for the final review): run the final review first")
}

// M1: a "Verdict: changes" review with no answer does not land.
func TestDoneRefusesAnUnansweredChangesVerdict(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "changes")
	refused(t, r, nil, "final-refute-001.md")
}

// F7/F10: a capitalised verdict is not an approval, so the review still needs its answer.
func TestDoneReadsOnlyLowercaseApproveAsApproval(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "Approve")
	refused(t, r, nil, "final-refute-001.md")
}

// M2: a raft readied with "Lands: approved" waits for its members' approval.
func TestDoneWaitsForApprovalWhenTheClaimSaysLandsApproved(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{Lands: true}, "approve")
	refused(t, r, nil, "R0001 waits for approval: c0001 (no approval). The person runs zn approve <id> in a terminal")
}

// F10: Luau's %s* crosses a newline, so a verdict word on the next line still approves and done goes past the review.
func TestDoneVerdictOnTheNextLineApproves(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{Lands: true}, "\napprove")
	refused(t, r, nil, "R0001 waits for approval")
}

func TestDoneRefusesAChangedApproval(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "approve")
	r.Write(deliverytest.IssueDir+"/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-01T00:00:00Z\tPat\t"+strings.Repeat("0", 64)+"\tdesign="+strings.Repeat("1", 64)+";check.sh="+strings.Repeat("2", 64)+";guesses="+strings.Repeat("3", 64)+";risk="+strings.Repeat("4", 64)+"\n")
	r.Commit("c0001: approval")
	refused(t, r, nil, "c0001's contract changed since approval")
}

func TestDoneRefusesAGuessTheLayerDropped(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{Guesses: "# guesses\n- G1 (build, 2026-12-01): a choice Chose: x Why: y\n"}, "approve")
	if err := os.Remove(filepath.Join(r.Main, deliverytest.IssueDir, "guesses.md")); err != nil {
		t.Fatal(err)
	}
	r.Commit("drop the guess")
	refused(t, r, nil, "G1")
}

// F2: an unknown id is the engine's error, with Luau's "tracker done: " prefix.
func TestDoneUnknownIDHasTheEnginePrefix(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "approve")
	code, _, errOut := doneOn(t, r, nil, "R9999")
	if code != 1 || errOut != "tracker done: no such tracker item: R9999\n" {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}

// c0545: a raft check that exits 75 is red like any other, and changes nothing.
func TestDoneReadsExit75AsARedCheck(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{RaftSh: "#!/usr/bin/env bash\nexit 75\n"}, "approve")
	before := r.Snapshot()
	code, _, errOut := doneOn(t, r, nil, "R0001")
	if code != 1 || !strings.Contains(errOut, "R0001 check.sh failed; not done") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if r.Snapshot() != before {
		t.Fatal("a red check changed the repository")
	}
}

// F5: a status git cannot give is never read as a clean tree.
func TestDoneStopsWhenGitStatusFails(t *testing.T) {
	t.Parallel()
	r := layered(t, deliverytest.Options{}, "approve")
	// Too short to be an index: git status stops with "index file smaller than expected" (exit 128).
	if err := os.WriteFile(filepath.Join(r.Main, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := doneOn(t, r, nil, "R0001")
	if code != 1 || !strings.HasPrefix(errOut, "tracker done: git status --porcelain failed (128):\n") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}
