package work

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/store"
)

func TestForRaftAcceptanceProblemAndUnapproved(t *testing.T) {
	t.Parallel()
	stagedFalse := false
	baseBuilt := RaftFact{
		ID:          "R0001",
		Where:       "active",
		Issues:      []string{"c0001"},
		Layers:      []LayerFact{{Position: 1, Issue: "c0001", Name: "R0001/1/c0001", Finished: true}},
		Stacked:     true,
		Trace:       true,
		TraceOK:     true,
		FinalReview: "approved",
		Staged:      &stagedFalse,
	}

	t.Run("acceptance problem returns none before stage wait or done", func(t *testing.T) {
		t.Parallel()
		rf := baseBuilt
		rf.AcceptanceProblem = "c0001: acceptance/a_test.go is missing a passing Acceptance audit: line"
		rf.Unapproved = []string{"c0001: acceptance/a_test.go was edited after approval.md"}
		d := ForRaft(rf, nil)
		if d.Action != "none" || !strings.Contains(d.Why, "Acceptance audit") {
			t.Fatalf("expected action=none naming Acceptance audit, got %+v", d)
		}
	})

	t.Run("valid audited adaptation awaiting approval sequences stage then wait", func(t *testing.T) {
		t.Parallel()
		rf := baseBuilt
		rf.Unapproved = []string{"c0001: acceptance/a_test.go was edited after approval.md; run ./zn approve c0001 again"}
		dStage := ForRaft(rf, nil)
		if dStage.Action != "stage" {
			t.Fatalf("expected action=stage before approval, got %+v", dStage)
		}
		stagedTrue := true
		rf.Staged = &stagedTrue
		dWait := ForRaft(rf, nil)
		if dWait.Action != "wait" || !strings.Contains(dWait.Why, "./zn approve c0001") {
			t.Fatalf("expected action=wait naming ./zn approve c0001, got %+v", dWait)
		}
	})
}

func TestWorkReadAcceptanceAuditIntegration(t *testing.T) {
	t.Parallel()

	setupRepo := func(t *testing.T, preCodeApproval string) (string, []string, func(string, string)) {
		t.Helper()
		base, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		origin := filepath.Join(base, "origin.git")
		root := filepath.Join(base, "main")
		env := gittest.Env(t, "ZN_LIVE=off", "PICKMAN_WATCH_NET=off", "PICKMAN_FENCE_SPECS=1")
		runGit := func(dir string, args ...string) string {
			t.Helper()
			out, errOut, code, gerr := cli.GitRun(context.Background(), dir, env, args...)
			if gerr != nil || code != 0 {
				t.Fatalf("git %v failed (%d, %v):\n%s\n%s", args, code, gerr, out, errOut)
			}
			return strings.TrimSpace(out)
		}
		write := func(rel, content string) {
			t.Helper()
			full := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runGit(base, "init", "-q", "--bare", "-b", "main", origin)
		runGit(base, "init", "-q", "-b", "main", root)
		runGit(root, "config", "user.name", gittest.Name)
		runGit(root, "config", "user.email", gittest.Email)
		runGit(root, "remote", "add", "origin", origin)

		write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \""+preCodeApproval+"\"\n")
		write(".trackers/z-nile/rafts/active/R0010/R0010.md",
			"---\nid: R0010\ntype: chore\ntitle: Adapt\nslug: adapt\nsingle: true\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-24\nstatus: active-a-b-c\n---\n\n# R0010\n")
		write(".trackers/z-nile/issues/active/c0010/c0010.md",
			"---\nid: c0010\ntype: chore\ntitle: Adapt\nslug: adapt\nraft: R0010\ndepends_on: []\nrisk: normal\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-24\nstatus: active-a-b-c\n---\n\n# c0010\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n")
		write(".trackers/z-nile/issues/active/c0010/check.sh", "#!/usr/bin/env bash\nexit 0\n")
		write(".trackers/z-nile/issues/active/c0010/acceptance/a_test.go", "package a\n// orig\n")
		runGit(root, "add", "-A")
		runGit(root, "commit", "-qm", "seed")
		runGit(root, "push", "-qu", "origin", "main")
		return root, env, write
	}

	collectR10 := func(t *testing.T, root string, env []string) RaftFact {
		t.Helper()
		in, err := Collect(context.Background(), guardutil.Env{RepoRoot: root, Environ: env}, "")
		if err != nil {
			t.Fatalf("Collect failed: %v", err)
		}
		for _, rf := range in.Rafts {
			if rf.ID == "R0010" {
				return rf
			}
		}
		t.Fatalf("R0010 missing from collected rafts")
		return RaftFact{}
	}

	t.Run("missing or failing audit sets AcceptanceProblem and yields none", func(t *testing.T) {
		t.Parallel()
		root, env, write := setupRepo(t, "off")
		git := func(args ...string) {
			t.Helper()
			if out, errOut, code, err := cli.GitRun(context.Background(), root, env, args...); err != nil || code != 0 {
				t.Fatalf("git %v failed (%d, %v): %s %s", args, code, err, out, errOut)
			}
		}
		git("checkout", "-qb", "R0010/1/c0010")
		write(".trackers/z-nile/issues/active/c0010/acceptance/a_test.go", "package a\n// adapted\n")
		write(".trackers/z-nile/issues/active/c0010/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n")
		write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Review 001\n\nAcceptance audit: c0010 fail — acceptance/a_test.go: weakened\n\nVerdict: approve\n")
		git("add", "-A")
		git("commit", "-qm", "c0010: Adapt")
		git("push", "-qu", "origin", "R0010/1/c0010")
		git("checkout", "-q", "main")

		rf := collectR10(t, root, env)
		if !strings.Contains(rf.AcceptanceProblem, "fail") {
			t.Fatalf("expected AcceptanceProblem naming fail, got %q", rf.AcceptanceProblem)
		}
		if d := ForRaft(rf, nil); d.Action != "none" {
			t.Fatalf("expected action=none on failing audit, got %+v", d)
		}
	})

	t.Run("post-approval non-spec.luau edit populates Unapproved and yields stage", func(t *testing.T) {
		t.Parallel()
		root, env, write := setupRepo(t, "off")
		git := func(args ...string) {
			t.Helper()
			if out, errOut, code, err := cli.GitRun(context.Background(), root, env, args...); err != nil || code != 0 {
				t.Fatalf("git %v failed (%d, %v): %s %s", args, code, err, out, errOut)
			}
		}
		git("checkout", "-qb", "R0010/1/c0010")
		write(".trackers/z-nile/issues/active/c0010/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n")
		write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Review 001\n\nAcceptance audit: c0010 pass — acceptance/a_test.go: ok\n\nVerdict: approve\n")
		tr, err := store.OpenTracker(root)
		if err != nil {
			t.Fatal(err)
		}
		c10, _ := tr.Get("c0010")
		parts, _, err := query.CollectContract(root, tr.Registry, *c10)
		if err != nil {
			t.Fatal(err)
		}
		hash := query.HashContract(parts)
		appText, err := query.RenderApproval([]query.ApprovalRow{{
			When:  "2026-12-24T12:00:00Z",
			Who:   "tester",
			Hash:  hash,
			Parts: query.PartHashes(parts),
		}})
		if err != nil {
			t.Fatal(err)
		}
		write(".trackers/z-nile/issues/active/c0010/approval.md", appText)
		write(".trackers/z-nile/issues/active/c0010/acceptance/a_test.go", "package a\n// post-approval\n")
		git("add", "-A")
		git("commit", "-qm", "c0010: Adapt")
		git("push", "-qu", "origin", "R0010/1/c0010")
		git("checkout", "-q", "main")

		rf := collectR10(t, root, env)
		if rf.AcceptanceProblem != "" {
			t.Fatalf("unexpected AcceptanceProblem: %q", rf.AcceptanceProblem)
		}
		if len(rf.Unapproved) != 1 || !strings.Contains(rf.Unapproved[0], "acceptance/a_test.go") {
			t.Fatalf("expected only post-approval edit in Unapproved, got %v", rf.Unapproved)
		}
		rf.Trace = true
		rf.TraceOK = true
		stagedFalse := false
		rf.Staged = &stagedFalse
		if d := ForRaft(rf, nil); d.Action != "stage" {
			t.Fatalf("expected action=stage for unstaged post-approval edit awaiting approval, got %+v (rf=%+v)", d, rf)
		}
		rf.Staged = nil
		if d := ForRaft(rf, nil); d.Action != "wait" {
			t.Fatalf("expected action=wait for post-approval edit awaiting approval, got %+v (rf=%+v)", d, rf)
		}
	})

	t.Run("legacy mode unapproved adapted member populates Unapproved", func(t *testing.T) {
		t.Parallel()
		root, env, write := setupRepo(t, "on")
		git := func(args ...string) {
			t.Helper()
			if out, errOut, code, err := cli.GitRun(context.Background(), root, env, args...); err != nil || code != 0 {
				t.Fatalf("git %v failed (%d, %v): %s %s", args, code, err, out, errOut)
			}
		}
		git("checkout", "-qb", "R0010/1/c0010")
		write(".trackers/z-nile/issues/active/c0010/acceptance/a_test.go", "package a\n// adapted\n")
		write(".trackers/z-nile/issues/active/c0010/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n")
		write(".trackers/z-nile/rafts/active/R0010/final-review-001.md", "# Review 001\n\nAcceptance audit: c0010 pass — acceptance/a_test.go: ok\n\nVerdict: approve\n")
		git("add", "-A")
		git("commit", "-qm", "c0010: Adapt")
		git("push", "-qu", "origin", "R0010/1/c0010")
		git("checkout", "-q", "main")

		rf := collectR10(t, root, env)
		if rf.AcceptanceProblem != "" {
			t.Fatalf("unexpected AcceptanceProblem: %q", rf.AcceptanceProblem)
		}
		if len(rf.Unapproved) == 0 || !strings.Contains(strings.Join(rf.Unapproved, "; "), "c0010") {
			t.Fatalf("expected legacy unapproved adaptation in Unapproved, got %v", rf.Unapproved)
		}
	})
}
