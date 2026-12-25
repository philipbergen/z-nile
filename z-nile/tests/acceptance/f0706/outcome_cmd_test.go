package main

// f0706 AC3 (sequestered): ./zn outcome is wired through cmd/zn (sorted in nativeGoCommands, dispatched by run),
// records and lists outcome rows, refuses recording in the main checkout of a repo with an origin, enforces all
// record invariants with rule-identifying errors while leaving outcomes.md unchanged, and exits 0 on --help.

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

func f0706CmdPut(t *testing.T, repo, rel, text string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func f0706CmdExec(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	f := newFake(t, false)
	f.d.cwd = func() (string, error) { return dir, nil }
	f.d.env = append(f.d.env, "ZN_LIVE=off")
	code := run(args, f.d)
	if len(f.execs) != 0 {
		t.Fatalf("%v replaced zn with %v", args, f.execs)
	}
	return code, f.out.String(), f.errOut.String()
}

func TestF0706AC3_OutcomeCommand(t *testing.T) {
	t.Parallel()
	if !sort.StringsAreSorted(nativeGoCommands) || !slices.Contains(nativeGoCommands, "outcome") || !dispatches("outcome") {
		t.Fatalf("outcome must be sorted in nativeGoCommands and dispatched by cmd/zn")
	}

	// --help exits 0 outside any repo via cmd/zn dispatch.
	code, stdout, stderr := f0706CmdExec(t, resolved(t), "outcome", "--help")
	if code != 0 || !strings.Contains(stdout, "outcome record") || !strings.Contains(stdout, "outcome list") {
		t.Fatalf("outcome --help: code=%d out=%q err=%q", code, stdout, stderr)
	}

	// Build bare origin + main + linked worktree; push all fixture commits including noFindSHA to origin/main.
	tmp := resolved(t)
	origin := filepath.Join(tmp, "origin.git")
	main := filepath.Join(tmp, "main")
	wt := filepath.Join(tmp, "wt")
	gitOut(t, tmp, "init", "--bare", "-q", "-b", "main", origin)
	gitOut(t, tmp, "init", "-q", "-b", "main", main)
	gitOut(t, main, "remote", "add", "origin", origin)

	f0706CmdPut(t, main, "z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f0706CmdPut(t, main, ".trackers/next", "issue 300 a-b-c\nraft 200 d-e-f\n")
	gitOut(t, main, "add", "-A")
	gitOut(t, main, "commit", "-qm", "init")
	f0706CmdPut(t, main, ".trackers/z-nile/issues/done/f0101/f0101.md", "---\nid: f0101\ntype: feature\ntitle: F\nslug: f\nraft: R0101\nrisk: normal\nstatus: done-a-b-c\n---\n")
	f0706CmdPut(t, main, ".trackers/z-nile/rafts/done/R0101/R0101.md", "---\nid: R0101\ntype: feature\ntitle: R\nslug: r\nissues: [f0101]\nstatus: done-a-b-c\n---\n")
	f0706CmdPut(t, main, ".trackers/z-nile/rafts/done/R0101/final-review-001.md", "# Review 001\n\n### F1 [high] Missed nil\n\nVerdict: approve\n")
	f0706CmdPut(t, main, "z-nile/go/internal/sample/sample.go", "package sample\n")
	gitOut(t, main, "add", "-A")
	gitOut(t, main, "commit", "-qm", "R0101: bind f0101")
	qualSHA := strings.TrimSpace(gitOut(t, main, "rev-parse", "HEAD"))
	mergedTS, err := time.Parse(time.RFC3339, strings.TrimSpace(gitOut(t, main, "log", "-1", "--format=%cI", qualSHA)))
	if err != nil {
		t.Fatal(err)
	}
	f0706CmdPut(t, main, "z-nile/go/internal/nofind/nf.go", "package nofind\n")
	gitOut(t, main, "add", "-A")
	gitOut(t, main, "commit", "-qm", "no review (#10)")
	noFindSHA := strings.TrimSpace(gitOut(t, main, "rev-parse", "HEAD"))
	nfTS, err := time.Parse(time.RFC3339, strings.TrimSpace(gitOut(t, main, "log", "-1", "--format=%cI", noFindSHA)))
	if err != nil {
		t.Fatal(err)
	}
	f0706CmdPut(t, main, ".trackers/z-nile/issues/c0201/c0201.md", "---\nid: c0201\ntype: chore\ntitle: C\nslug: c\nstatus: new-a-b-c\n---\n")
	gitOut(t, main, "add", "-A")
	gitOut(t, main, "commit", "-qm", "tracker: new c0201 C")
	trackerSHA := strings.TrimSpace(gitOut(t, main, "rev-parse", "HEAD"))
	gitOut(t, main, "push", "-q", "-u", "origin", "main")
	gitOut(t, main, "worktree", "add", "-q", "-b", "file-outcome", wt, "main")

	outFile := filepath.Join(wt, ".trackers/z-nile/outcomes.md")
	filedOK := mergedTS.UTC().Add(48 * time.Hour).Format(time.RFC3339)
	filedLate := mergedTS.UTC().Add(31 * 24 * time.Hour).Format(time.RFC3339)

	// Refused in main checkout with origin via cli.RefuseInMainCheckout.
	if code, _, errS := f0706CmdExec(t, main, "outcome", "record", "--merged", qualSHA, "--kind", "revert", "--ref", "d0301", "--summary", "oops", "--filed-at", filedOK); code == 0 || !strings.Contains(strings.ToLower(errS), "worktree") {
		t.Fatalf("expected main-checkout worktree refusal: code=%d err=%q", code, errS)
	}
	// Refused for tracker-only commit.
	if code, _, errS := f0706CmdExec(t, wt, "outcome", "record", "--merged", trackerSHA, "--kind", "revert", "--ref", "d0301", "--summary", "tracker", "--filed-at", filedOK); code == 0 || !strings.Contains(strings.ToLower(errS), "qualify") {
		t.Fatalf("expected qualifying refusal: code=%d err=%q", code, errS)
	}
	// Refused outside 30-day window.
	if code, _, errS := f0706CmdExec(t, wt, "outcome", "record", "--merged", qualSHA, "--kind", "revert", "--ref", "d0301", "--summary", "late", "--filed-at", filedLate); code == 0 || !strings.Contains(strings.ToLower(errS), "window") {
		t.Fatalf("expected window refusal: code=%d err=%q", code, errS)
	}
	// Refused for unknown --match-finding.
	if code, _, errS := f0706CmdExec(t, wt, "outcome", "record", "--merged", qualSHA, "--kind", "revert", "--ref", "d0301", "--summary", "bad ref", "--filed-at", filedOK, "--match-finding", "R0101/final-review-001:F9[low]"); code == 0 || !strings.Contains(strings.ToLower(errS), "finding") {
		t.Fatalf("expected finding refusal: code=%d err=%q", code, errS)
	}
	if _, err := os.Stat(outFile); !os.IsNotExist(err) {
		t.Fatalf("refusals must not create %s", outFile)
	}
	// Accepted with matched item-qualified finding.
	if code, _, errS := f0706CmdExec(t, wt, "outcome", "record", "--merged", qualSHA, "--kind", "revert", "--ref", "d0301", "--summary", "reverted nil", "--filed-at", filedOK, "--match-finding", "R0101/final-review-001:F1[high]"); code != 0 {
		t.Fatalf("record revert failed: code=%d err=%q", code, errS)
	}
	beforeBytes, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	// Duplicate refused without altering outcomes.md.
	if code, _, errS := f0706CmdExec(t, wt, "outcome", "record", "--merged", qualSHA, "--kind", "revert", "--ref", "d0301", "--summary", "dup", "--filed-at", filedOK); code == 0 || !strings.Contains(strings.ToLower(errS), "duplicate") {
		t.Fatalf("expected duplicate refusal: code=%d err=%q", code, errS)
	}
	// Flagged=yes refused when change (already on origin/main) has no findings, without altering outcomes.md.
	if code, _, errS := f0706CmdExec(t, wt, "outcome", "record", "--merged", noFindSHA, "--kind", "incident", "--ref", "d0302", "--summary", "bad flag", "--filed-at", nfTS.UTC().Add(time.Hour).Format(time.RFC3339), "--flagged", "yes"); code == 0 || !strings.Contains(strings.ToLower(errS), "flagged") {
		t.Fatalf("expected flagged refusal: code=%d err=%q", code, errS)
	}
	afterBytes, err := os.ReadFile(outFile)
	if err != nil || string(afterBytes) != string(beforeBytes) {
		t.Fatalf("refusals altered outcomes.md: err=%v", err)
	}
	// List shows recorded row.
	code, outS, errS := f0706CmdExec(t, wt, "outcome", "list")
	if code != 0 || !strings.Contains(outS, "d0301") || !strings.Contains(outS, "revert") || !strings.Contains(outS, "yes") {
		t.Fatalf("outcome list failed: code=%d out=%q err=%q", code, outS, errS)
	}
}
