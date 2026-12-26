package restack

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestRestackPlanPure(t *testing.T) {
	t.Parallel()
	if got := Decide(Facts{HasLocal: true, HasOrigin: true, LocalExtra: true, OriginExtra: true, Foreign: true}); got.Action != "foreign" {
		t.Fatalf("expected foreign, got %+v", got)
	}
	if got := Decide(Facts{HasRemote: true, HasLocal: true, HasOrigin: true, LocalExtra: true, OntoInTip: true}); got.Action != "publish" {
		t.Fatalf("expected publish, got %+v", got)
	}
	if got := Decide(Facts{HasRemote: true, HasLocal: true, HasOrigin: true, OntoInTip: true}); got.Action != "skip" {
		t.Fatalf("expected skip, got %+v", got)
	}
	if !Trusted("abc", "abc") || Trusted("abc", "def") || Trusted("abc", "") {
		t.Fatal("Trusted mismatch")
	}
	if !Emptied(2, 1) || Emptied(2, 2) || Emptied(0, 0) {
		t.Fatal("Emptied mismatch")
	}
	st := &State{
		Raft:    "R0001",
		Back:    "R0001/1/c0001",
		Start:   "aaaa",
		Orig:    []OrigBranch{{Name: "R0001/1/c0001", SHA: "1111"}},
		Judged:  map[string]string{"R0001/1/c0001": "1111"},
		Left:    map[string]string{"R0001/1/c0001": "2222"},
		Pushed:  map[string]string{},
		Pushing: map[string]string{},
		Files:   []string{"a.txt"},
	}
	st.Conflict = "R0001/1/c0001"
	st.Own = 1
	rendered := RenderState(st)
	parsed := ParseState(rendered)
	if parsed == nil || parsed.Raft != "R0001" || parsed.Conflict != "R0001/1/c0001" || len(parsed.Files) != 1 || parsed.Files[0] != "a.txt" {
		t.Fatalf("state roundtrip failed: %+v", parsed)
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = gittest.Env(t)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v failed: %v\nstdout=%s\nstderr=%s", args, err, string(out), stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// conflicted builds a raft whose one layer conflicts with main, in a worktree, and runs restack into the conflict.
func conflicted(t *testing.T) (mainRepo, wt string, env []string) {
	t.Helper()
	mainRepo = t.TempDir()
	gitRun(t, mainRepo, "init", "-b", "main")
	gitRun(t, mainRepo, "config", "user.name", "test")
	gitRun(t, mainRepo, "config", "user.email", gittest.Email)
	if err := os.MkdirAll(filepath.Join(mainRepo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raftDir := filepath.Join(mainRepo, ".trackers", "pickman", "rafts", "active", "R0001")
	issueDir := filepath.Join(mainRepo, ".trackers", "pickman", "issues", "active", "c0001")
	if err := os.MkdirAll(raftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "R0001.md"), []byte("---\nid: R0001\nslug: sample-raft\nstatus: active\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\ntitle: sample\n---\n# c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, "shared.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, mainRepo, "add", "-A")
	gitRun(t, mainRepo, "commit", "-m", "tracker: ready R0001")

	wt = filepath.Join(mainRepo, ".worktree", "R0001")
	gitRun(t, mainRepo, "worktree", "add", "-b", "R0001/1/c0001", wt)
	if err := os.WriteFile(filepath.Join(wt, "shared.txt"), []byte("layer change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, wt, "add", "shared.txt")
	gitRun(t, wt, "commit", "-m", "c0001: sample")

	// Advance main with a conflicting edit.
	if err := os.WriteFile(filepath.Join(mainRepo, "shared.txt"), []byte("main change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, mainRepo, "add", "shared.txt")
	gitRun(t, mainRepo, "commit", "-m", "main edit")

	ctx := context.Background()
	env = gittest.Env(t, "ZN_LIVE=off")

	// Restack must stop with exit 3 on conflict.
	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: wt, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0001"})
	if code != ConflictExit {
		t.Fatalf("expected conflict exit 3, got %d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "shared.txt") {
		t.Fatalf("expected conflict file in stderr, got %q", errBuf.String())
	}

	return mainRepo, wt, env
}

func TestRestackConflictContinueAndAbort(t *testing.T) {
	t.Parallel()
	_, wt, env := conflicted(t)
	ctx := context.Background()
	var out, errBuf bytes.Buffer
	// Abort restores branch cleanly.
	code := Run(ctx, guardutil.Env{RepoRoot: wt, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"R0001", "--abort"})
	if code != 0 {
		t.Fatalf("abort failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "restack of R0001 aborted") {
		t.Fatalf("unexpected abort output: %q", out.String())
	}
}

func restackOn(t *testing.T, dir string, env []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: dir, Environ: env, Stdout: &out, Stderr: &errBuf}, args)
	return code, out.String(), errBuf.String()
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// F3 (final-review-001, M5): --abort never resets a branch someone moved after the restack left it.
func TestRestackAbortRefusesABranchThatMoved(t *testing.T) {
	t.Parallel()
	mainRepo, wt, env := conflicted(t)
	gitRun(t, mainRepo, "update-ref", "refs/heads/R0001/1/c0001", "main")
	gd := strings.TrimSpace(gitRun(t, wt, "rev-parse", "--absolute-git-dir"))
	before := gitRun(t, mainRepo, "for-each-ref", "--format=%(refname) %(objectname)")
	code, out, errOut := restackOn(t, wt, env, "R0001", "--abort")
	if code != 1 || !strings.Contains(errOut, "restack of R0001 cannot be aborted: R0001/1/c0001 moved since the restack left it. Nothing was changed.") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	if after := gitRun(t, mainRepo, "for-each-ref", "--format=%(refname) %(objectname)"); after != before {
		t.Fatalf("the refusal moved refs:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if !exists(filepath.Join(gd, "zn-restack.state")) || !exists(filepath.Join(gd, "rebase-merge")) {
		t.Fatal("the refusal must keep the marker and the rebase in progress")
	}
}

// F5 (final-review-001): a step of --abort that fails stops it with the marker kept, so --abort can run again.
func TestRestackAbortKeepsItsMarkerWhenAStepFails(t *testing.T) {
	t.Parallel()
	_, wt, env := conflicted(t)
	gd := strings.TrimSpace(gitRun(t, wt, "rev-parse", "--absolute-git-dir"))
	lock := filepath.Join(gd, "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := restackOn(t, wt, env, "R0001", "--abort")
	if code != 1 || !strings.HasPrefix(errOut, "tracker restack: git ") || !strings.Contains(errOut, "failed (") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	if !exists(filepath.Join(gd, "zn-restack.state")) {
		t.Fatal("a failed abort removed the restack marker")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = restackOn(t, wt, env, "R0001", "--abort")
	if code != 0 || !strings.Contains(out, "restack of R0001 aborted") {
		t.Fatalf("second abort: code=%d out=%q err=%q", code, out, errOut)
	}
	if exists(filepath.Join(gd, "zn-restack.state")) {
		t.Fatal("a finished abort left its marker")
	}
}

// F2 (final-review-001): engine errors carry the "tracker restack: " prefix; a CLI refusal does not.
func TestRestackErrorPrefixes(t *testing.T) {
	t.Parallel()
	mainRepo, wt, env := conflicted(t)
	code, _, errOut := restackOn(t, wt, env, "R9999")
	if code != 1 || errOut != "tracker restack: no such tracker item: R9999\n" {
		t.Fatalf("unknown id: code=%d err=%q", code, errOut)
	}
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitRun(t, mainRepo, "init", "-q", "--bare", origin)
	gitRun(t, mainRepo, "remote", "add", "origin", origin)
	code, _, errOut = restackOn(t, mainRepo, env, "R0001")
	if code != 1 || errOut != "restack must run inside a worktree: cd \"$(zn worktree R0001)\" && zn restack R0001\n" {
		t.Fatalf("main checkout: code=%d err=%q", code, errOut)
	}
}

// F3 (final-review-001): a restack killed after its push leaves the push in its marker; the next restack reconciles
// it with origin (records it as pushed) and finishes instead of reading the moved branch as someone else's.
func TestRestackReconcilesAPushAKilledRunLeft(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.StartLayer()
	r.Git(r.Main, "push", "-q", "-u", "origin", deliverytest.Layer)
	r.Git(r.Main, "switch", "-q", "main")
	r.Write("other.txt", "other\n")
	r.Commit("another landing")
	r.Git(r.Main, "push", "-q", "origin", "main")
	wt := filepath.Join(filepath.Dir(r.Main), "wt")
	r.Git(r.Main, "worktree", "add", "-q", wt, deliverytest.Layer)
	gd := strings.TrimSpace(r.Git(wt, "rev-parse", "--absolute-git-dir"))
	marker := filepath.Join(gd, "zn-restack.state")

	killed := append(append([]string{}, r.Env...), "ZN_RESTACK_KILL=after-push")
	if code, out, errOut := restackOn(t, wt, killed, "R0001"); code != 137 {
		t.Fatalf("killed run: code=%d out=%q err=%q", code, out, errOut)
	}
	pushed := r.Git(r.Origin, "rev-parse", deliverytest.Layer)
	if pushed != r.Git(wt, "rev-parse", deliverytest.Layer) {
		t.Fatal("the killed run did not push the layer")
	}
	raw, err := os.ReadFile(marker)
	if err != nil || !strings.Contains(string(raw), "pushing "+deliverytest.Layer+" "+pushed) {
		t.Fatalf("the marker does not hold the unrecorded push: %q %v", raw, err)
	}

	code, out, errOut := restackOn(t, wt, r.Env, "R0001")
	if code != 0 || !strings.Contains(out, "R0001 is already stacked") {
		t.Fatalf("second run: code=%d out=%q err=%q", code, out, errOut)
	}
	if exists(marker) {
		t.Fatal("the finished restack left its marker")
	}
	if got := r.Git(r.Main, "rev-parse", "refs/zn/pushed/"+deliverytest.Layer); got != pushed {
		t.Fatalf("the reconciled push is not recorded: refs/zn/pushed=%s, pushed %s", got, pushed)
	}
}

func TestRestackCascadeRefusesUnhealthyBaseBeforeMutating(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.StartLayer()
	r.Git(r.Main, "push", "-q", "-u", "origin", deliverytest.Layer)
	origTip := r.Git(r.Main, "rev-parse", deliverytest.Layer)
	r.Git(r.Main, "switch", "-q", "main")
	r.Write("other.txt", "other\n")
	r.Commit("advance main")
	r.Git(r.Main, "push", "-q", "origin", "main")
	wt := filepath.Join(filepath.Dir(r.Main), "wt")
	r.Git(r.Main, "worktree", "add", "-q", wt, deliverytest.Layer)

	// R0001 layer is unfinished (not passed ./zn finish), so --cascade must refuse before rebasing/pushing R0001.
	code, out, errOut := restackOn(t, wt, r.Env, "R0001", "--cascade")
	if code == 0 || !strings.Contains(errOut, "is not finished yet") {
		t.Fatalf("expected unfinished base refusal, got code=%d out=%q err=%q", code, out, errOut)
	}
	if afterTip := r.Git(wt, "rev-parse", deliverytest.Layer); afterTip != origTip {
		t.Fatalf("refused --cascade mutated base tip: before=%s after=%s", origTip, afterTip)
	}
	if afterOrigin := r.Git(r.Origin, "rev-parse", deliverytest.Layer); afterOrigin != origTip {
		t.Fatalf("refused --cascade pushed base tip: before=%s after=%s", origTip, afterOrigin)
	}
}

func TestRestackCascadeFetchesOriginBeforeCheckingBaseHealth(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	r.StartLayer()
	// Make R0001 layer finished on r.Main and push it to origin.
	r.Write("feature.txt", "hello\n")
	r.Git(r.Main, "add", "-A")
	baseMain := r.Git(r.Main, "rev-parse", "origin/main")
	r.Git(r.Main, "reset", "-q", "--soft", baseMain)
	r.Git(r.Main, "commit", "-q", "-m", "c0001: "+deliverytest.Title)
	r.Git(r.Main, "push", "-q", "-u", "origin", deliverytest.Layer)
	origTip := r.Git(r.Main, "rev-parse", deliverytest.Layer)
	// Compute git patch-id --stable of the layer commit so rework W1 is open against it.
	showCmd := exec.Command(gittest.RealGit(t), "diff-tree", "-p", origTip)
	showCmd.Dir = r.Main
	showCmd.Env = r.Env
	diffBytes, err := showCmd.Output()
	if err != nil {
		t.Fatalf("git diff-tree %s: %v", origTip, err)
	}
	pidCmd := exec.Command(gittest.RealGit(t), "patch-id", "--stable")
	pidCmd.Env = r.Env
	pidCmd.Stdin = bytes.NewReader(diffBytes)
	pidOut, err := pidCmd.Output()
	if err != nil {
		t.Fatalf("git patch-id: %v", err)
	}
	patchID := strings.Fields(string(pidOut))[0]

	wt := filepath.Join(filepath.Dir(r.Main), "wt-fetch")
	r.Git(r.Main, "switch", "-q", "main")
	r.Git(r.Main, "worktree", "add", "-q", wt, deliverytest.Layer)

	// A second clone pushes an open rework.md on origin/main after wt was created.
	other := filepath.Join(filepath.Dir(r.Main), "other")
	r.Git(filepath.Dir(r.Main), "clone", "-q", r.Origin, other)
	r.Git(other, "config", "user.name", "test")
	r.Git(other, "config", "user.email", gittest.Email)
	rwPath := filepath.Join(other, filepath.FromSlash(deliverytest.IssueDir), "rework.md")
	if err := os.WriteFile(rwPath, []byte("# rework\n\n## W1 (code, 2026-12-20T05:00:00Z)\n- guess: none\n- rejected: patch "+patchID+"\n- owner: fix it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(other, "add", "-A")
	r.Git(other, "commit", "-q", "-m", "tracker: rework c0001 code W1")
	r.Git(other, "push", "-q", "origin", "main")

	// Also advance origin/main's file so restack would rebase if it failed to fetch rework.md first.
	if err := os.WriteFile(filepath.Join(other, "other.txt"), []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(other, "add", "-A")
	r.Git(other, "commit", "-q", "-m", "advance main")
	r.Git(other, "push", "-q", "origin", "main")

	// wt's local origin/main is stale (does not have rework.md). --cascade must fetch origin first and refuse.
	code, out, errOut := restackOn(t, wt, r.Env, "R0001", "--cascade")
	if code == 0 || !strings.Contains(errOut, "still has open rework") {
		t.Fatalf("expected open rework refusal after fetching origin, got code=%d out=%q err=%q", code, out, errOut)
	}
	if afterTip := r.Git(wt, "rev-parse", deliverytest.Layer); afterTip != origTip {
		t.Fatalf("refused --cascade mutated base tip: before=%s after=%s", origTip, afterTip)
	}
	if afterOrigin := r.Git(r.Origin, "rev-parse", deliverytest.Layer); afterOrigin != origTip {
		t.Fatalf("refused --cascade pushed base tip: before=%s after=%s", origTip, afterOrigin)
	}
}

func TestFinishParentOfRejectsExactTitleFollowedByCode(t *testing.T) {
	t.Parallel()
	r := deliverytest.New(t, deliverytest.Options{})
	baseMain := r.Git(r.Main, "rev-parse", "origin/main")
	ctx := context.Background()
	tr, err := store.OpenTracker(r.Main)
	if err != nil {
		t.Fatal(err)
	}
	rn := &runner{
		ctx:     ctx,
		e:       guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}},
		tracker: tr,
	}
	layer, ok := guardutil.ParseLayer(deliverytest.Layer)
	if !ok {
		t.Fatalf("failed to parse layer %q", deliverytest.Layer)
	}

	// Build an unfinished branch without "tracker: start R0001":
	// wip 1 -> exact finish title -> follow-up code commit.
	r.Git(r.Main, "reset", "-q", "--hard", baseMain)
	if err := os.WriteFile(filepath.Join(r.Main, "wip1.txt"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "add", "wip1.txt")
	r.Git(r.Main, "commit", "-q", "-m", "wip 1")

	if err := os.WriteFile(filepath.Join(r.Main, "exact.txt"), []byte("2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "add", "exact.txt")
	r.Git(r.Main, "commit", "-q", "-m", "c0001: "+deliverytest.Title)

	if err := os.WriteFile(filepath.Join(r.Main, "followup.txt"), []byte("3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "add", "followup.txt")
	r.Git(r.Main, "commit", "-q", "-m", "c0001: follow-up code")

	tip := r.Git(r.Main, "rev-parse", "HEAD")
	up, err := rn.upstreamOf(layer, "R0001", tip, baseMain)
	if err != nil {
		t.Fatalf("upstreamOf unfinished failed: %v", err)
	}
	if up != baseMain {
		t.Fatalf("unfinished branch with exact title followed by code: upstreamOf = %s, want forkSHA %s", up, baseMain)
	}

	// Now test finished branch sitting on an extra base commit, evaluated via origin/<layer> overrideTip.
	r.Git(r.Main, "reset", "-q", "--hard", baseMain)
	if err := os.WriteFile(filepath.Join(r.Main, "lower.txt"), []byte("lower\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "add", "lower.txt")
	r.Git(r.Main, "commit", "-q", "-m", "old lower commit")
	finishParent := r.Git(r.Main, "rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(r.Main, "work.txt"), []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "add", "work.txt")
	r.Git(r.Main, "commit", "-q", "-m", "c0001: "+deliverytest.Title)
	remoteTip := r.Git(r.Main, "rev-parse", "HEAD")
	r.Git(r.Main, "push", "-q", "-f", "origin", "HEAD:refs/heads/"+deliverytest.Layer)

	// Move local branch back to baseMain so only overrideTip (origin/<layer>) holds the finish commit.
	r.Git(r.Main, "reset", "-q", "--hard", baseMain)

	originRef := "refs/remotes/origin/" + deliverytest.Layer
	r.Git(r.Main, "fetch", "-q", "origin")
	upRemote, err := rn.upstreamOf(layer, "R0001", originRef, baseMain)
	if err != nil {
		t.Fatalf("upstreamOf finished remote tip failed: %v", err)
	}
	if upRemote != finishParent {
		t.Fatalf("finished origin/%s (tip %s): upstreamOf = %s, want finishParent %s", deliverytest.Layer, remoteTip, upRemote, finishParent)
	}
}

func TestLowerTipInMultiLayerAfterAmend(t *testing.T) {
	t.Parallel()
	mainRepo := t.TempDir()
	gitRun(t, mainRepo, "init", "-q", "-b", "main")
	gitRun(t, mainRepo, "config", "user.name", "test")
	gitRun(t, mainRepo, "config", "user.email", gittest.Email)
	if err := os.MkdirAll(filepath.Join(mainRepo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raftDir := filepath.Join(mainRepo, ".trackers", "z-nile", "rafts", "active", "R0001")
	if err := os.MkdirAll(raftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "R0001.md"), []byte("---\nid: R0001\nslug: multi-layer\nstatus: active\nissues: [c0001, c0002, c0003]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n3. c0003\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct{ id, title string }{
		{"c0001", "first"},
		{"c0002", "second"},
		{"c0003", "third"},
	} {
		dir := filepath.Join(mainRepo, ".trackers", "z-nile", "issues", "active", spec.id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		doc := "---\nid: " + spec.id + "\nslug: " + spec.title + "\nstatus: active\nraft: R0001\ntitle: " + spec.title + "\n---\n# " + spec.id + "\n"
		if err := os.WriteFile(filepath.Join(dir, spec.id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, mainRepo, "add", "-A")
	gitRun(t, mainRepo, "commit", "-q", "-m", "seed")
	forkSHA := gitRun(t, mainRepo, "rev-parse", "HEAD")

	tr, err := store.OpenTracker(mainRepo)
	if err != nil {
		t.Fatal(err)
	}
	l1, _ := guardutil.ParseLayer("R0001/1/c0001")
	l2, _ := guardutil.ParseLayer("R0001/2/c0002")
	l3, _ := guardutil.ParseLayer("R0001/3/c0003")
	allLayers := []guardutil.Layer{l1, l2, l3}

	newRunner := func(orig map[string]string) *runner {
		return &runner{
			ctx:         context.Background(),
			e:           guardutil.Env{RepoRoot: mainRepo, Environ: gittest.Env(t, "ZN_LIVE=off"), Stdin: bytes.NewReader(nil), Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}},
			tracker:     tr,
			layers:      allLayers,
			origByLayer: orig,
		}
	}
	newRunnerBoth := func(orig, judged map[string]string) *runner {
		rn := newRunner(orig)
		rn.judgedByLayer = judged
		return rn
	}

	commitFile := func(rel, body, msg string) string {
		full := filepath.Join(mainRepo, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, mainRepo, "add", rel)
		gitRun(t, mainRepo, "commit", "-q", "-m", msg)
		return gitRun(t, mainRepo, "rev-parse", "HEAD")
	}

	// (a) & (b): layer 2 with hand-amended post-finish commit above F1.
	f1 := commitFile("z-nile/f1.txt", "1\n", "c0001: first")
	commitFile("z-nile/f2.txt", "2\n", "c0002: second")
	a2Tip := commitFile("z-nile/f2.txt", "2 amended\n", "R0001: review")

	if got, err := newRunner(map[string]string{l1.Name: f1}).upstreamOf(l2, "R0001", a2Tip, forkSHA); err != nil || got != f1 {
		t.Fatalf("(a) same-run origByLayer: got=%q err=%v want=%q", got, err, f1)
	}
	if got, err := newRunner(map[string]string{l1.Name: "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef"}).upstreamOf(l2, "R0001", a2Tip, forkSHA); err != nil || got != f1 {
		t.Fatalf("(b) spine fallback with rebased F1': got=%q err=%v want=%q", got, err, f1)
	}
	// (f): layer 1 always returns "" from lowerTipIn.
	if got := newRunner(map[string]string{l1.Name: f1}).lowerTipIn(l1, forkSHA, []commitMeta{{sha: f1, subject: "c0001: first", parent: forkSHA}}); got != "" {
		t.Fatalf("(f) layer 1 lowerTipIn: got=%q want empty", got)
	}

	// (c): layer 2 with metadata-only post-finish commit on layer 1 returns meta1 via both paths.
	gitRun(t, mainRepo, "reset", "-q", "--hard", f1)
	meta1 := commitFile(".trackers/z-nile/rafts/active/R0001/final-review-001.md", "# review\n", "R0001: review")
	commitFile("z-nile/f2.txt", "2\n", "c0002: second")
	cTip := commitFile("z-nile/f2.txt", "2 amended\n", "R0001: review")
	if got, err := newRunner(map[string]string{l1.Name: meta1}).upstreamOf(l2, "R0001", cTip, forkSHA); err != nil || got != meta1 {
		t.Fatalf("(c) origByLayer meta1: got=%q err=%v want=%q", got, err, meta1)
	}
	if got, err := newRunner(map[string]string{}).upstreamOf(l2, "R0001", cTip, forkSHA); err != nil || got != meta1 {
		t.Fatalf("(c) spine fallback meta1: got=%q err=%v want=%q", got, err, meta1)
	}
	// F1: consider both Orig and Judged and choose the deeper tip in forkSHA..tip.
	if got, err := newRunnerBoth(map[string]string{l1.Name: f1}, map[string]string{l1.Name: meta1}).upstreamOf(l2, "R0001", cTip, forkSHA); err != nil || got != meta1 {
		t.Fatalf("(c) stale orig=F1 with newer judged=meta1: got=%q err=%v want=%q", got, err, meta1)
	}
	if got, err := newRunnerBoth(map[string]string{l1.Name: meta1}, map[string]string{l1.Name: f1}).upstreamOf(l2, "R0001", cTip, forkSHA); err != nil || got != meta1 {
		t.Fatalf("(c) ahead orig=meta1 with older judged=F1: got=%q err=%v want=%q", got, err, meta1)
	}
	if got, err := newRunnerBoth(map[string]string{}, map[string]string{l1.Name: meta1}).upstreamOf(l2, "R0001", cTip, forkSHA); err != nil || got != meta1 {
		t.Fatalf("(c) missing orig with remote-only judged=meta1: got=%q err=%v want=%q", got, err, meta1)
	}

	// (d): layer 2 with F1 -> wip1 -> F2 -> A2' returns F1, never wip1.
	gitRun(t, mainRepo, "reset", "-q", "--hard", f1)
	commitFile("z-nile/wip1.txt", "wip\n", "wip 1")
	commitFile("z-nile/f2.txt", "2\n", "c0002: second")
	dTip := commitFile("z-nile/f2.txt", "2 amended\n", "R0001: review")
	if got, err := newRunner(map[string]string{}).upstreamOf(l2, "R0001", dTip, forkSHA); err != nil || got != f1 {
		t.Fatalf("(d) F1 -> wip1 -> F2 -> A2': got=%q err=%v want=%q", got, err, f1)
	}

	// (e): 3-layer stack F1 -> F2 -> F3 -> A3' returns F2 for both same-run and fresh origByLayer.
	gitRun(t, mainRepo, "reset", "-q", "--hard", f1)
	f2 := commitFile("z-nile/f2.txt", "2\n", "c0002: second")
	commitFile("z-nile/f3.txt", "3\n", "c0003: third")
	eTip := commitFile("z-nile/f3.txt", "3 amended\n", "R0001: review")
	if got, err := newRunner(map[string]string{l1.Name: f1, l2.Name: f2}).upstreamOf(l3, "R0001", eTip, forkSHA); err != nil || got != f2 {
		t.Fatalf("(e) 3-layer same-run origByLayer: got=%q err=%v want=%q", got, err, f2)
	}
	if got, err := newRunner(map[string]string{l1.Name: "1111111111111111111111111111111111111111", l2.Name: "2222222222222222222222222222222222222222"}).upstreamOf(l3, "R0001", eTip, forkSHA); err != nil || got != f2 {
		t.Fatalf("(e) 3-layer spine fallback: got=%q err=%v want=%q", got, err, f2)
	}

	// (g): unrecognized lower commits with no FinishSubject match fall back to forkSHA.
	gitRun(t, mainRepo, "reset", "-q", "--hard", forkSHA)
	commitFile("z-nile/stray.txt", "s\n", "stray commit")
	commitFile("z-nile/f2.txt", "2\n", "c0002: second")
	gTip := commitFile("z-nile/f2.txt", "2 amended\n", "R0001: review")
	if got, err := newRunner(map[string]string{}).upstreamOf(l2, "R0001", gTip, forkSHA); err != nil || got != forkSHA {
		t.Fatalf("(g) unrecognized lower commits: got=%q err=%v want=%q", got, err, forkSHA)
	}
}

func TestRestackDetachedConflictContinueUpdatesBranch(t *testing.T) {
	t.Parallel()
	mainRepo, wt, env := conflicted(t)
	if cur := gitRun(t, wt, "branch", "--show-current"); cur != "" {
		t.Fatalf("expected detached HEAD during conflict, got branch %q", cur)
	}
	before := gitRun(t, mainRepo, "rev-parse", "refs/heads/R0001/1/c0001")
	mainTip := gitRun(t, mainRepo, "rev-parse", "main")
	if err := os.WriteFile(filepath.Join(wt, "shared.txt"), []byte("resolved both\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, wt, "add", "shared.txt")
	code, out, errOut := restackOn(t, wt, env, "R0001", "--continue")
	if code != 0 {
		t.Fatalf("continue failed: code=%d out=%q err=%q", code, out, errOut)
	}
	after := gitRun(t, mainRepo, "rev-parse", "refs/heads/R0001/1/c0001")
	if after == before {
		t.Fatalf("expected layer branch to advance after --continue, stayed at %s", before)
	}
	if got := gitRun(t, mainRepo, "merge-base", mainTip, after); got != mainTip {
		t.Fatalf("expected main %s to be ancestor of %s", mainTip, after)
	}
}

func TestRestackContinueRefusesEmptiedCommitWithoutMovingBranch(t *testing.T) {
	t.Parallel()
	mainRepo, wt, env := conflicted(t)
	before := gitRun(t, mainRepo, "rev-parse", "refs/heads/R0001/1/c0001")
	// Resolve conflict to exactly match main, emptying the commit.
	if err := os.WriteFile(filepath.Join(wt, "shared.txt"), []byte("main change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, wt, "add", "shared.txt")
	code, out, errOut := restackOn(t, wt, env, "R0001", "--continue")
	if code == 0 {
		t.Fatalf("expected --continue to refuse emptied commit, got success: out=%q err=%q", out, errOut)
	}
	combined := strings.ToLower(out + errOut)
	if !strings.Contains(combined, "emptied") || !strings.Contains(combined, "r0001/1/c0001") {
		t.Fatalf("unexpected refusal output: out=%q err=%q", out, errOut)
	}
	if after := gitRun(t, mainRepo, "rev-parse", "refs/heads/R0001/1/c0001"); after != before {
		t.Fatalf("emptied --continue moved branch: before=%s after=%s", before, after)
	}
}

func newSpendProvFixture(t *testing.T) (mainRepo, wt string, env []string) {
	t.Helper()
	mainRepo = t.TempDir()
	gitRun(t, mainRepo, "init", "-b", "main")
	gitRun(t, mainRepo, "config", "user.name", "test")
	gitRun(t, mainRepo, "config", "user.email", gittest.Email)
	if err := os.MkdirAll(filepath.Join(mainRepo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raftDir := filepath.Join(mainRepo, ".trackers", "pickman", "rafts", "active", "R0001")
	issueDir := filepath.Join(mainRepo, ".trackers", "pickman", "issues", "active", "c0001")
	if err := os.MkdirAll(raftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "R0001.md"), []byte("---\nid: R0001\nslug: sample-raft\nstatus: active\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "spend.md"), []byte("# spend\nbase\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\ntitle: sample\n---\n# c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "provenance.md"), []byte("# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:test | - |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, mainRepo, "add", "-A")
	gitRun(t, mainRepo, "commit", "-m", "tracker: ready R0001")

	wt = filepath.Join(mainRepo, ".worktree", "R0001")
	gitRun(t, mainRepo, "worktree", "add", "-b", "R0001/1/c0001", wt)
	env = gittest.Env(t, "ZN_LIVE=off")
	return mainRepo, wt, env
}

func TestRestackCleanAutoSettledProvenancePasses(t *testing.T) {
	t.Parallel()
	mainRepo, wt, env := newSpendProvFixture(t)
	provRel := ".trackers/pickman/issues/active/c0001/provenance.md"
	spendRel := ".trackers/pickman/rafts/active/R0001/spend.md"

	// Layer edits provenance.md, spend.md, and code.txt.
	if err := os.WriteFile(filepath.Join(wt, provRel), []byte("# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:test | - |\n| 2026-01-02 00:00 | rafted | agent:test effort high | raft=R0001 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, spendRel), []byte("# spend\nlayer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "code.txt"), []byte("layer code\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, wt, "add", "-A")
	gitRun(t, wt, "commit", "-m", "c0001: layer work")

	// Main edits provenance.md and spend.md differently so rebase hits auto-settled conflicts.
	if err := os.WriteFile(filepath.Join(mainRepo, provRel), []byte("# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:test | - |\n| 2026-01-03 00:00 | unblocked | human:test | - |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, spendRel), []byte("# spend\nmain\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, mainRepo, "add", "-A")
	gitRun(t, mainRepo, "commit", "-m", "main updates records")

	code, out, errOut := restackOn(t, wt, env, "R0001")
	if code != 0 {
		t.Fatalf("expected clean auto-settled provenance/spend restack to pass, got %d out=%q err=%q", code, out, errOut)
	}
}

func TestRestackAutoSettledProvenanceStillRefusesEmptiedCode(t *testing.T) {
	t.Parallel()
	mainRepo, wt, env := newSpendProvFixture(t)
	provRel := ".trackers/pickman/issues/active/c0001/provenance.md"
	spendRel := ".trackers/pickman/rafts/active/R0001/spend.md"

	// Layer edits provenance.md, spend.md, partial.txt (already on main), and keep.txt.
	if err := os.WriteFile(filepath.Join(wt, provRel), []byte("# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:test | - |\n| 2026-01-02 00:00 | rafted | agent:test effort high | raft=R0001 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, spendRel), []byte("# spend\nlayer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "partial.txt"), []byte("dup\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "keep.txt"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, wt, "add", "-A")
	gitRun(t, wt, "commit", "-m", "c0001: partial with records")
	before := gitRun(t, mainRepo, "rev-parse", "refs/heads/R0001/1/c0001")

	// Main updates provenance.md, spend.md, AND adds partial.txt with identical content.
	if err := os.WriteFile(filepath.Join(mainRepo, provRel), []byte("# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-01-01 00:00 | confirmed | human:test | - |\n| 2026-01-03 00:00 | unblocked | human:test | - |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, spendRel), []byte("# spend\nmain\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainRepo, "partial.txt"), []byte("dup\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, mainRepo, "add", "-A")
	gitRun(t, mainRepo, "commit", "-m", "main updates records and adds partial")

	code, out, errOut := restackOn(t, wt, env, "R0001")
	if code == 0 {
		t.Fatalf("expected refusal for partially emptied code commit alongside auto-settled records, got success: out=%q err=%q", out, errOut)
	}
	combined := strings.ToLower(out + errOut)
	if !strings.Contains(combined, "c0001: partial with records") || !strings.Contains(combined, "nothing was changed") {
		t.Fatalf("unexpected refusal output: out=%q err=%q", out, errOut)
	}
	if after := gitRun(t, mainRepo, "rev-parse", "refs/heads/R0001/1/c0001"); after != before {
		t.Fatalf("refusal moved branch: before=%s after=%s", before, after)
	}
}
