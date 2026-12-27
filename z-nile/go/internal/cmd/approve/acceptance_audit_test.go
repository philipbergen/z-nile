package approve

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestCopyHoldsAndChooseWithPostApprovalEdits(t *testing.T) {
	t.Parallel()
	base := Copy{
		Ready:   true,
		HasHash: true,
		Hash:    "abc",
		State:   "holds",
		Active:  true,
		Raft:    "R0001",
	}
	if !base.holds() {
		t.Fatalf("expected base Copy to hold")
	}
	edited := base
	edited.PostApprovalEdits = []string{"acceptance/a_test.go"}
	if edited.holds() {
		t.Fatalf("expected Copy with PostApprovalEdits not to hold")
	}
	ch, why := Choose("c0001", &edited, []Seen{{Name: ".worktree/R0001", Path: "/r", Raft: true, Pushed: true, Copy: edited}}, false)
	if ch == nil || !ch.Record {
		t.Fatalf("expected Choose to return Record=true for PostApprovalEdits, got ch=%+v why=%q", ch, why)
	}
}

func TestCheckBatchDeterministicExtraLinesAndLandChecks(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_FENCE_SPECS=1")
	runGit := func(dir string, args ...string) string {
		t.Helper()
		out, errOut, code, err := cli.GitRun(context.Background(), dir, env, args...)
		if err != nil || code != 0 {
			t.Fatalf("git %v failed (%d, %v): %s %s", args, code, err, out, errOut)
		}
		return strings.TrimSpace(out)
	}
	write := func(rel, body string, mode os.FileMode) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(base, "init", "-q", "--bare", "-b", "main", origin)
	runGit(root, "init", "-q", "-b", "main")
	runGit(root, "config", "user.name", gittest.Name)
	runGit(root, "config", "user.email", gittest.Email)
	runGit(root, "remote", "add", "origin", origin)

	write("z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	write(".trackers/pickman/rafts/active/R0001/R0001.md", "---\nid: R0001\nslug: r\ntitle: r\nstatus: active\nissues: [c0001, c0002]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n", 0o644)
	doc := func(id string) string {
		return "---\nid: " + id + "\nslug: s\ntitle: s\nstatus: active\nraft: R0001\nrisk: normal\ndesign: ready\n---\n## Problem\n- p\n\n## Solution\n- s\n\n## Design\n- d\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
	}
	write(".trackers/pickman/issues/active/c0001/c0001.md", doc("c0001"), 0o644)
	write(".trackers/pickman/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write(".trackers/pickman/issues/active/c0001/acceptance/a_test.go", "package a\n// orig\n", 0o644)
	write(".trackers/pickman/issues/active/c0002/c0002.md", doc("c0002"), 0o644)
	write(".trackers/pickman/issues/active/c0002/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "base")
	runGit(root, "push", "-q", "-u", "origin", "main")

	runGit(root, "switch", "-q", "-c", "R0001/1/c0001")
	write(".trackers/pickman/issues/active/c0001/acceptance/a_test.go", "package a\n// adapted\n", 0o644)
	write(".trackers/pickman/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
	write(".trackers/pickman/rafts/active/R0001/final-review-001.md", "# Review 001\n\nAcceptance audit: c0001 pass — acceptance/a_test.go: ok\n\nVerdict: approve\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "c0001 adapts")

	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	raft, err := tr.Get("R0001")
	if err != nil {
		t.Fatal(err)
	}

	// checkBatch emits c0001's extra line before its error and stays silent for unadapted c0002.
	var out, errBuf bytes.Buffer
	cmd := &command{ctx: context.Background(), env: guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}}
	code, cerr := cmd.checkBatch([]string{"c0001", "c0002"})
	if cerr != nil || code != 1 {
		t.Fatalf("expected checkBatch code=1 (both unapproved), got code=%d err=%v", code, cerr)
	}
	if !strings.Contains(out.String(), "acceptance/a_test.go") || !strings.Contains(out.String(), "G1") || !strings.Contains(out.String(), "final-review-001.md") {
		t.Fatalf("expected checkBatch stdout to surface c0001 adaptation, got:\n%s", out.String())
	}
	if strings.Count(out.String(), "acceptance adaptation:") != 1 {
		t.Fatalf("expected exactly 1 adaptation line (c0002 silent), got:\n%s", out.String())
	}

	// CollectLandFact sees ApprovalProblems (no approval.md after adapted *_test.go) -> AllApproved == false.
	fact := CollectLandFact(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, root, "R0001", false)
	if fact.AllApproved {
		t.Fatalf("expected AllApproved=false when adapted *_test.go is unapproved")
	}

	// Now break final-review-001.md with a fail audit -> landReviewOK returns false.
	write(".trackers/pickman/rafts/active/R0001/final-review-001.md", "# Review 001\n\nAcceptance audit: c0001 fail — acceptance/a_test.go: weakened\n\nVerdict: approve\n", 0o644)
	runGit(root, "add", "-A")
	runGit(root, "commit", "-q", "-m", "fail audit")
	if landReviewOK(context.Background(), guardutil.Env{RepoRoot: root, Environ: env}, tr, *raft) {
		t.Fatalf("expected landReviewOK=false when Acceptance audit fails")
	}

	// Verify query.CollectAcceptanceSummary via originRef is silent for c0002 too.
	c2, err := tr.Get("c0002")
	if err != nil {
		t.Fatal(err)
	}
	if sum, _, serr := query.CollectAcceptanceSummary(context.Background(), root, env, tr, *c2, "", "HEAD", 1); serr != nil || len(sum.Reports) != 0 || len(sum.Audits) != 0 {
		t.Fatalf("expected c0002 clean, got sum=%+v err=%v", sum, serr)
	}
}

func TestApproveReview001Regressions(t *testing.T) {
	t.Parallel()

	t.Run("F1 record prints summary before confirmation and aborts on mid-prompt acceptance edit", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		s.push()
		wt := filepath.Join(s.root, ".worktree", "R0001")
		if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
			t.Fatal(err)
		}
		s.git(s.root, "worktree", "add", "-q", "-b", "R0001/1/c0001", wt, "main")
		// Move c0001/R0001 to active on main and push.
		write := func(dir, rel, body string, mode os.FileMode) {
			t.Helper()
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), mode); err != nil {
				t.Fatal(err)
			}
		}
		activeDoc := "---\nid: c0001\nslug: one\ntitle: one\nstatus: active\nraft: R0001\nrisk: normal\ndesign: ready\n---\n## Problem\nA.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
		raftDoc := "---\nid: R0001\nslug: r\ntitle: r\nstatus: active\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n"
		_ = os.RemoveAll(filepath.Join(s.root, issueDir("c0001")))
		write(s.root, ".trackers/z-nile/issues/active/c0001/c0001.md", activeDoc, 0o644)
		write(s.root, ".trackers/z-nile/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(s.root, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		write(s.root, ".trackers/z-nile/rafts/active/R0001/R0001.md", raftDoc, 0o644)
		s.git(s.root, "add", "-A")
		s.git(s.root, "commit", "-q", "-m", "tracker: ready R0001")
		s.git(s.root, "push", "-q", "origin", "main")

		// Sync worktree onto main and adapt acceptance/a_test.go with build guess + audit.
		s.git(wt, "merge", "-q", "--no-edit", "origin/main")
		write(wt, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// adapted\n", 0o644)
		write(wt, ".trackers/z-nile/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
		write(wt, ".trackers/z-nile/rafts/active/R0001/final-review-001.md", "# Review 001\n\nAcceptance audit: c0001 pass — acceptance/a_test.go: ok\n\nVerdict: approve\n", 0o644)
		writeTestExplainer(t, wt, filepath.Join(wt, ".trackers/z-nile/issues/active/c0001"), "c0001")
		s.git(wt, "add", "-A")
		s.git(wt, "commit", "-q", "-m", "c0001: adapt")
		s.git(wt, "push", "-q", "-u", "origin", "R0001/1/c0001")

		// 1) Declining 'n' still shows adaptation summary before prompt.
		var said bytes.Buffer
		env := guardutil.Env{RepoRoot: wt, Environ: s.env, Stdout: &said, Stderr: &said}
		code := RunWithOptions(context.Background(), env, []string{"c0001"}, Options{
			StdinIsTTY:   func() bool { return true },
			ReadTerminal: func() string { return "n" },
			OpenPage:     func(string) error { return nil },
		})
		if code == 0 || !strings.Contains(said.String(), "acceptance/a_test.go") || !strings.Contains(said.String(), "final-review-001.md") {
			t.Fatalf("expected adaptation summary printed before declining n, code=%d out=%q", code, said.String())
		}

		// 2) Editing acceptance/a_test.go mid-prompt aborts recording.
		said.Reset()
		code = RunWithOptions(context.Background(), env, []string{"c0001"}, Options{
			StdinIsTTY: func() bool { return true },
			ReadTerminal: func() string {
				write(wt, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// mid-prompt edit\n", 0o644)
				return "y"
			},
			OpenPage: func(string) error { return nil },
		})
		if code == 0 || !strings.Contains(said.String(), "changed while the page was open") {
			t.Fatalf("expected mid-prompt acceptance edit to abort recording, code=%d out=%q", code, said.String())
		}
	})

	t.Run("F3 acceptanceLinesForStanding stays silent on backlog prep edit", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		p := filepath.Join(s.root, issueDir("c0001"), "acceptance", "p_test.go")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package p\n// orig\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s.push()
		s.git(s.root, "switch", "-q", "-c", "prep-one")
		if err := os.WriteFile(p, []byte("package p\n// prep edit\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s.git(s.root, "add", "-A")
		s.git(s.root, "commit", "-q", "-m", "edit acceptance in prep")
		tr, err := store.OpenTracker(s.root)
		if err != nil {
			t.Fatal(err)
		}
		c1, _ := tr.Get("c0001")
		sub := &subject{
			item: *c1,
			now:  &standing{where: s.root, copy: Copy{Active: false}},
		}
		if lines := acceptanceLinesForStanding(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env}, sub); len(lines) != 0 {
			t.Fatalf("expected backlog prep edit silent, got %v", lines)
		}
	})

	t.Run("F4 unsynced local checkout detects post-approval edit on origin layer", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		write := func(dir, rel, body string, mode os.FileMode) {
			t.Helper()
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), mode); err != nil {
				t.Fatal(err)
			}
		}
		write(s.root, issueDir("c0001")+"/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		s.push()

		// Separate clone readies R0001/c0001, pushes approval, then pushes post-approval edit to a_test.go.
		originURL := s.git(s.root, "remote", "get-url", "origin")
		other := filepath.Join(t.TempDir(), "other")
		s.git(filepath.Dir(other), "clone", "-q", originURL, other)
		s.git(other, "config", "user.name", gittest.Name)
		s.git(other, "config", "user.email", gittest.Email)
		activeDoc := "---\nid: c0001\nslug: one\ntitle: one\nstatus: active\nraft: R0001\nrisk: normal\ndesign: ready\n---\n## Problem\nA.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
		raftDoc := "---\nid: R0001\nslug: r\ntitle: r\nstatus: active\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n"
		_ = os.RemoveAll(filepath.Join(other, issueDir("c0001")))
		write(other, ".trackers/z-nile/issues/active/c0001/c0001.md", activeDoc, 0o644)
		write(other, ".trackers/z-nile/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(other, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		write(other, ".trackers/z-nile/rafts/active/R0001/R0001.md", raftDoc, 0o644)
		s.git(other, "add", "-A")
		s.git(other, "commit", "-q", "-m", "tracker: ready R0001")
		s.git(other, "push", "-q", "origin", "main")

		s.git(other, "switch", "-q", "-c", "R0001/1/c0001")
		write(other, ".trackers/z-nile/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
		write(other, ".trackers/z-nile/rafts/active/R0001/final-review-001.md", "# Review 001\n\nAcceptance audit: c0001 pass — acceptance/a_test.go: ok\n\nVerdict: approve\n", 0o644)
		trOther, err := store.OpenTracker(other)
		if err != nil {
			t.Fatal(err)
		}
		cOther, _ := trOther.Get("c0001")
		parts, _, err := query.CollectContract(other, trOther.Registry, *cOther)
		if err != nil {
			t.Fatal(err)
		}
		_, appText, err := nextApproval("c0001", nil, "tester", parts, "")
		if err != nil {
			t.Fatal(err)
		}
		write(other, ".trackers/z-nile/issues/active/c0001/approval.md", appText, 0o644)
		s.git(other, "add", "-A")
		s.git(other, "commit", "-q", "-m", "tracker: approve c0001")
		write(other, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// post-approval edit\n", 0o644)
		s.git(other, "add", "-A")
		s.git(other, "commit", "-q", "-m", "post-approval edit")
		s.git(other, "push", "-q", "origin", "R0001/1/c0001")

		// Fetch only (do NOT pull main) in s.root so local tracker.Find("c0001") is still backlog.
		s.git(s.root, "fetch", "-q", "origin")
		r, err := newReader(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env})
		if err != nil {
			t.Fatal(err)
		}
		_, seen, err := r.load("c0001")
		if err != nil {
			t.Fatal(err)
		}
		var origSeen *Seen
		for i := range seen {
			if seen[i].OriginLayer {
				origSeen = &seen[i]
				break
			}
		}
		if origSeen == nil {
			t.Fatalf("expected OriginLayer copy for c0001, got %+v", seen)
		}
		if len(origSeen.Copy.PostApprovalEdits) == 0 || origSeen.Copy.holds() {
			t.Fatalf("expected PostApprovalEdits populated and holds=false on unsynced local checkout, got %+v", origSeen.Copy.PostApprovalEdits)
		}
	})

	t.Run("final-review F1 originLayerWork sets Root so unsynced approve finds final-review", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		s.issue("c0002", "two", "B.")
		write := func(dir, rel, body string, mode os.FileMode) {
			t.Helper()
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), mode); err != nil {
				t.Fatal(err)
			}
		}
		write(s.root, issueDir("c0001")+"/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		s.push()

		originURL := s.git(s.root, "remote", "get-url", "origin")
		other := filepath.Join(t.TempDir(), "other")
		s.git(filepath.Dir(other), "clone", "-q", originURL, other)
		s.git(other, "config", "user.name", gittest.Name)
		s.git(other, "config", "user.email", gittest.Email)
		mkDoc := func(id, slug string) string {
			return "---\nid: " + id + "\nslug: " + slug + "\ntitle: " + slug + "\nstatus: active\nraft: R0009\nrisk: normal\ndesign: ready\n---\n## Problem\nA.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
		}
		raftDoc := "---\nid: R0009\nslug: r9\ntitle: r9\nstatus: active\nissues: [c0001, c0002]\n---\n# R0009\n\n## Order & dependencies\n1. c0001\n2. c0002\n"
		_ = os.RemoveAll(filepath.Join(other, issueDir("c0001")))
		_ = os.RemoveAll(filepath.Join(other, issueDir("c0002")))
		write(other, ".trackers/z-nile/issues/active/c0001/c0001.md", mkDoc("c0001", "one"), 0o644)
		write(other, ".trackers/z-nile/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(other, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		write(other, ".trackers/z-nile/issues/active/c0002/c0002.md", mkDoc("c0002", "two"), 0o644)
		write(other, ".trackers/z-nile/issues/active/c0002/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(other, ".trackers/z-nile/rafts/active/R0009/R0009.md", raftDoc, 0o644)
		s.git(other, "add", "-A")
		s.git(other, "commit", "-q", "-m", "tracker: ready R0009")
		s.git(other, "push", "-q", "origin", "main")

		s.git(other, "switch", "-q", "-c", "R0009/2/c0002")
		write(other, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// adapted\n", 0o644)
		write(other, ".trackers/z-nile/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
		write(other, ".trackers/z-nile/rafts/active/R0009/final-review-001.md", "# Review 001\n\nAcceptance audit: c0001 pass — acceptance/a_test.go: ok\n\nVerdict: approve\n", 0o644)
		s.git(other, "add", "-A")
		s.git(other, "commit", "-q", "-m", "adapt and review")
		s.git(other, "push", "-q", "origin", "R0009/2/c0002")

		// Fetch only so R0009 is absent locally.
		s.git(s.root, "fetch", "-q", "origin")
		// Verify originLayerWork sets Root and approveOriginLayer prints final-review-001.md before declining.
		var said bytes.Buffer
		env := guardutil.Env{RepoRoot: s.root, Environ: s.env, Stdout: &said, Stderr: &said}
		r, err := newReader(context.Background(), env)
		if err != nil {
			t.Fatal(err)
		}
		cmd := &command{
			ctx: context.Background(),
			env: env,
			opts: Options{
				StdinIsTTY:   func() bool { return true },
				ReadTerminal: func() string { return "n" },
				OpenPage:     func(string) error { return nil },
			},
		}
		err = cmd.approveOriginLayer("c0001", r, "R0009/2/c0002")
		if err == nil || !strings.Contains(said.String(), "audit pass in final-review-001.md") {
			t.Fatalf("expected approveOriginLayer to print audit pass in final-review-001.md before declining, err=%v out=%q", err, said.String())
		}
		// Batch path also reads final-review-001.md from unsynced main.
		said.Reset()
		cmdBatch := &command{
			ctx: context.Background(),
			env: env,
			opts: Options{
				StdinIsTTY:   func() bool { return true },
				ReadTerminal: func() string { return "y" },
				OpenPage:     func(string) error { return nil },
			},
		}
		errs := make(map[string]error)
		plans := []approvePlan{{id: "c0001", layerTo: "R0009/2/c0002"}, {id: "c0002", layerTo: "R0009/2/c0002"}}
		cmdBatch.approveOriginLayerBatch(plans, r, "R0009/2/c0002", "tester", errs)
		if len(errs) != 0 || !strings.Contains(said.String(), "audit pass in final-review-001.md") {
			t.Fatalf("expected approveOriginLayerBatch to succeed and print audit pass in final-review-001.md, errs=%v out=%q", errs, said.String())
		}
	})

	t.Run("final-review F2 committed acceptance edit mid-prompt and retry diff fail closed", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		write := func(dir, rel, body string, mode os.FileMode) {
			t.Helper()
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), mode); err != nil {
				t.Fatal(err)
			}
		}
		write(s.root, issueDir("c0001")+"/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		s.push()
		wt := filepath.Join(s.root, ".worktree", "R0002")
		s.git(s.root, "worktree", "add", "-q", "-b", "R0002/1/c0001", wt, "HEAD")
		activeDoc := "---\nid: c0001\nslug: one\ntitle: one\nstatus: active\nraft: R0002\nrisk: normal\ndesign: ready\n---\n## Problem\nA.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
		raftDoc := "---\nid: R0002\nslug: r2\ntitle: r2\nstatus: active\nissues: [c0001]\n---\n# R0002\n"
		_ = os.RemoveAll(filepath.Join(wt, issueDir("c0001")))
		write(wt, ".trackers/z-nile/issues/active/c0001/c0001.md", activeDoc, 0o644)
		write(wt, ".trackers/z-nile/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(wt, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// adapted\n", 0o644)
		write(wt, ".trackers/z-nile/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
		write(wt, ".trackers/z-nile/rafts/active/R0002/R0002.md", raftDoc, 0o644)
		writeTestExplainer(t, wt, filepath.Join(wt, ".trackers/z-nile/issues/active/c0001"), "c0001")
		s.git(wt, "add", "-A")
		s.git(wt, "commit", "-q", "-m", "active R0002")
		baseSHA := strings.TrimSpace(s.git(wt, "rev-parse", "HEAD"))

		// Committed edit to acceptance/a_test.go during w.record() confirmation aborts recording.
		var said bytes.Buffer
		env := guardutil.Env{RepoRoot: wt, Environ: s.env, Stdout: &said, Stderr: &said}
		code := RunWithOptions(context.Background(), env, []string{"c0001"}, Options{
			StdinIsTTY: func() bool { return true },
			ReadTerminal: func() string {
				write(wt, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// committed mid-prompt\n", 0o644)
				s.git(wt, "add", "-A")
				s.git(wt, "commit", "-q", "-m", "sneaky mid-prompt commit")
				return "y"
			},
			OpenPage: func(string) error { return nil },
		})
		if code == 0 || !strings.Contains(said.String(), "HEAD changed while the page was open") {
			t.Fatalf("expected committed mid-prompt edit to abort w.record, code=%d out=%q", code, said.String())
		}
		newSHA := strings.TrimSpace(s.git(wt, "rev-parse", "HEAD"))
		// checkSequesteredUnchanged detects the same change between baseSHA and newSHA on retry.
		if err := checkSequesteredUnchanged(context.Background(), env, "c0001", baseSHA, newSHA, "on retry"); err == nil || !strings.Contains(err.Error(), "changed on retry") {
			t.Fatalf("expected checkSequesteredUnchanged to reject acceptance edit on retry, got %v", err)
		}
	})

	t.Run("final-review F3 landReviewOK fails closed when tracker cannot read members", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		s.push()
		tr, err := store.OpenTracker(s.root)
		if err != nil {
			t.Fatal(err)
		}
		raft := store.Item{ID: "R9999", Kind: store.KindRaft, State: store.StateActive, Root: ".trackers/z-nile", Dir: ".trackers/z-nile/rafts/active/R9999", Doc: ".trackers/z-nile/rafts/active/R9999/R9999.md"}
		p := filepath.Join(s.root, filepath.FromSlash(raft.Dir), "final-review-001.md")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("# Review 001\n\nVerdict: approve\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Replacing c0001.md with a directory causes tracker.Members("R9999") to return a read error; landReviewOK must return false.
		c1Doc := filepath.Join(s.root, issueDir("c0001"), "c0001.md")
		if err := os.Remove(c1Doc); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(c1Doc, 0o755); err != nil {
			t.Fatal(err)
		}
		if landReviewOK(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env}, tr, raft) {
			t.Fatal("expected landReviewOK to return false when tracker.Members errors")
		}
	})

	t.Run("final-review F4 standingOfMode preserves bad approval and merges Changed with PostApprovalEdits", func(t *testing.T) {
		t.Parallel()
		s := newSite(t)
		s.issue("c0001", "one", "A.")
		s.issue("c0002", "two", "B.")
		write := func(dir, rel, body string, mode os.FileMode) {
			t.Helper()
			p := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), mode); err != nil {
				t.Fatal(err)
			}
		}
		write(s.root, issueDir("c0001")+"/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		write(s.root, issueDir("c0002")+"/acceptance/b_test.go", "package b\n// orig\n", 0o644)
		s.push()

		// Move both rafts and issues to active on origin/main first so r.load treats wt1/wt2 as active raft worktrees.
		activeDoc1 := "---\nid: c0001\nslug: one\ntitle: one\nstatus: active\nraft: R0011\nrisk: normal\ndesign: ready\n---\n## Problem\nA.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
		activeDoc2 := "---\nid: c0002\nslug: two\ntitle: two\nstatus: active\nraft: R0012\nrisk: normal\ndesign: ready\n---\n## Problem\nB.\n\n## Solution\nS.\n\n## Design\nD1.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
		_ = os.RemoveAll(filepath.Join(s.root, issueDir("c0001")))
		_ = os.RemoveAll(filepath.Join(s.root, issueDir("c0002")))
		write(s.root, ".trackers/z-nile/issues/active/c0001/c0001.md", activeDoc1, 0o644)
		write(s.root, ".trackers/z-nile/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(s.root, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// orig\n", 0o644)
		write(s.root, ".trackers/z-nile/rafts/active/R0011/R0011.md", "---\nid: R0011\nslug: r11\ntitle: r11\nstatus: active\nissues: [c0001]\n---\n# R0011\n", 0o644)
		write(s.root, ".trackers/z-nile/issues/active/c0002/c0002.md", activeDoc2, 0o644)
		write(s.root, ".trackers/z-nile/issues/active/c0002/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		write(s.root, ".trackers/z-nile/issues/active/c0002/acceptance/b_test.go", "package b\n// orig\n", 0o644)
		write(s.root, ".trackers/z-nile/rafts/active/R0012/R0012.md", "---\nid: R0012\nslug: r12\ntitle: r12\nstatus: active\nissues: [c0002]\n---\n# R0012\n", 0o644)
		s.git(s.root, "add", "-A")
		s.git(s.root, "commit", "-q", "-m", "tracker: ready R0011 and R0012")
		s.git(s.root, "push", "-q", "origin", "main")

		// Case 1: c0001 has corrupt approval.md AND post-approval edit to acceptance/a_test.go.
		wt1 := filepath.Join(s.root, ".worktree", "R0011")
		s.git(s.root, "worktree", "add", "-q", "-b", "R0011/1/c0001", wt1, "origin/main")
		write(wt1, ".trackers/z-nile/issues/active/c0001/acceptance/a_test.go", "package a\n// adapted\n", 0o644)
		write(wt1, ".trackers/z-nile/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", 0o644)
		write(wt1, ".trackers/z-nile/issues/active/c0001/approval.md", "not-valid-tsv\n", 0o644)
		s.git(wt1, "add", "-A")
		s.git(wt1, "commit", "-q", "-m", "bad approval with adapted test")

		// Case 2: c0002 has valid approval, then changes design, guesses, AND acceptance/b_test.go.
		wt2 := filepath.Join(s.root, ".worktree", "R0012")
		s.git(s.root, "worktree", "add", "-q", "-b", "R0012/1/c0002", wt2, "origin/main")
		tr2, err := store.OpenTracker(wt2)
		if err != nil {
			t.Fatal(err)
		}
		c2, _ := tr2.Get("c0002")
		parts2, _, err := query.CollectContract(wt2, tr2.Registry, *c2)
		if err != nil {
			t.Fatal(err)
		}
		_, appText2, err := nextApproval("c0002", nil, "tester", parts2, "")
		if err != nil {
			t.Fatal(err)
		}
		write(wt2, ".trackers/z-nile/issues/active/c0002/approval.md", appText2, 0o644)
		s.git(wt2, "add", "-A")
		s.git(wt2, "commit", "-q", "-m", "approved R0012")
		write(wt2, ".trackers/z-nile/issues/active/c0002/c0002.md", strings.Replace(activeDoc2, "## Solution\nS.", "## Solution\nS2.", 1), 0o644)
		write(wt2, ".trackers/z-nile/issues/active/c0002/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/b_test.go quirk Chose: minimal Why: env\n", 0o644)
		write(wt2, ".trackers/z-nile/issues/active/c0002/acceptance/b_test.go", "package b\n// adapted after approval\n", 0o644)
		s.git(wt2, "add", "-A")
		s.git(wt2, "commit", "-q", "-m", "drift design guesses and b_test.go")

		// Check case 1 via standingOfMode.
		trRoot, err := store.OpenTracker(s.root)
		if err != nil {
			t.Fatal(err)
		}
		r, err := newReader(context.Background(), guardutil.Env{RepoRoot: s.root, Environ: s.env})
		if err != nil {
			t.Fatal(err)
		}
		it1, _ := trRoot.Get("c0001")
		stBad, err := r.standingOfMode(trRoot, *it1, false, true, "auto")
		if err != nil {
			t.Fatal(err)
		}
		if stBad.fact.Approval != "bad" {
			t.Fatalf("expected Approval=bad preserved when PostApprovalEdits present, got %q", stBad.fact.Approval)
		}
		if !slices.Contains(stBad.fact.Changed, "acceptance/a_test.go") {
			t.Fatalf("expected PostApprovalEdits merged into Changed, got %v", stBad.fact.Changed)
		}

		// Check case 2 via standingOfMode.
		it2, _ := trRoot.Get("c0002")
		stChanged, err := r.standingOfMode(trRoot, *it2, false, true, "auto")
		if err != nil {
			t.Fatal(err)
		}
		if stChanged.fact.Approval != "stale" {
			t.Fatalf("expected Approval=stale, got %q", stChanged.fact.Approval)
		}
		for _, want := range []string{"design", "guesses", "acceptance/b_test.go"} {
			if !slices.Contains(stChanged.fact.Changed, want) {
				t.Fatalf("expected Changed to contain %q, got %v", want, stChanged.fact.Changed)
			}
		}
	})
}
