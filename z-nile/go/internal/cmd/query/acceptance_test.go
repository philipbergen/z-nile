package query_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/gittest"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

func accRunGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.RealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v failed: %v\nstdout=%s\nstderr=%s", args, err, out.String(), errOut.String())
	}
	return strings.TrimSpace(out.String())
}

func accWriteFile(t *testing.T, root, rel, body string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func newAccFixture(t *testing.T) (mainDir string, env []string, origin string) {
	t.Helper()
	base := t.TempDir()
	origin = filepath.Join(base, "origin.git")
	mainDir = filepath.Join(base, "main")
	env = gittest.Env(t, "ZN_LIVE=off", "GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL="+gittest.Email, "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL="+gittest.Email)
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	accRunGit(t, mainDir, env, "init", "-q", "-b", "main")
	accWriteFile(t, mainDir, "z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/rafts/active/R0001/R0001.md", "---\nid: R0001\nslug: r\ntitle: r\nstatus: active\nissues: [c0001, c0002]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/c0001.md", "---\nid: c0001\nslug: a\ntitle: a\nstatus: active\nraft: R0001\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/acceptance/a_test.go", "package a\n// orig\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/acceptance/a.spec.luau", "--!strict\nreturn true\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0002/c0002.md", "---\nid: c0002\nslug: b\ntitle: b\nstatus: active\nraft: R0001\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0002/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0002/acceptance/b_test.go", "package b\n// orig\n", 0o644)
	accRunGit(t, mainDir, env, "add", "-A")
	accRunGit(t, mainDir, env, "commit", "-q", "-m", "base")
	accRunGit(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	accRunGit(t, mainDir, env, "remote", "add", "origin", origin)
	accRunGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	return mainDir, env, origin
}

func TestAcceptanceDiffModesAndCase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mainDir, env, _ := newAccFixture(t)
	base := accRunGit(t, mainDir, env, "rev-parse", "HEAD")

	t.Run("pure R100 legacy move omitted", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, ".trackers/pickman/issues/c0003/acceptance/m_test.go", "package m\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "add c0003 backlog")
		b := accRunGit(t, d, e, "rev-parse", "HEAD")
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0003/acceptance/m_test.go", "package m\n", 0o644)
		if err := os.Remove(filepath.Join(d, ".trackers/pickman/issues/c0003/acceptance/m_test.go")); err != nil {
			t.Fatal(err)
		}
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "move c0003 to active")
		tip := accRunGit(t, d, e, "rev-parse", "HEAD")
		changes, err := query.AcceptanceDiff(ctx, d, e, []string{".trackers/pickman"}, b, tip)
		if err != nil {
			t.Fatal(err)
		}
		if len(changes) != 0 {
			t.Fatalf("expected pure R100 move omitted, got %+v", changes)
		}
	})

	t.Run("same-blob D+A symlink swap preserved with OldMode and NewMode", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		target := "target_file"
		accWriteFile(t, d, ".trackers/pickman/issues/c0004/acceptance/s_test.go", target, 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "add regular c0004")
		b := accRunGit(t, d, e, "rev-parse", "HEAD")
		if err := os.Remove(filepath.Join(d, ".trackers/pickman/issues/c0004/acceptance/s_test.go")); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(d, ".trackers/pickman/issues/active/c0004/acceptance/s_test.go")
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, dst); err != nil {
			t.Fatal(err)
		}
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "move and swap to symlink")
		tip := accRunGit(t, d, e, "rev-parse", "HEAD")
		changes, err := query.AcceptanceDiff(ctx, d, e, []string{".trackers/pickman"}, b, tip)
		if err != nil {
			t.Fatal(err)
		}
		if len(changes) != 1 || changes[0].OldMode != "100644" || changes[0].NewMode != "120000" {
			t.Fatalf("expected symlink mode swap preserved, got %+v", changes)
		}
	})

	t.Run("case variants detected", func(t *testing.T) {
		t.Parallel()
		accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/Acceptance/case_test.go", "package a\n", 0o644)
		accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/CHECK.SH", "exit 0\n", 0o755)
		accRunGit(t, mainDir, env, "add", "-A")
		accRunGit(t, mainDir, env, "commit", "-q", "-m", "case variants")
		tip := accRunGit(t, mainDir, env, "rev-parse", "HEAD")
		changes, err := query.AcceptanceDiff(ctx, mainDir, env, []string{".trackers/pickman"}, base, tip)
		if err != nil {
			t.Fatal(err)
		}
		if len(changes) != 2 {
			t.Fatalf("expected 2 case-variant changes, got %+v", changes)
		}
		res := trackerfmt.CheckAcceptanceAdaptations(trackerfmt.AcceptanceGateInput{
			Changes:      changes,
			AllMemberIDs: []string{"c0001", "c0002"},
			TargetIDs:    []string{"c0001"},
		})
		if len(res.Problems) != 2 {
			t.Fatalf("expected 2 case-variant refusals, got %v", res.Problems)
		}
	})
}

func TestCollectAcceptanceSummarySiblingSilenceAndTipRef(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mainDir, env, _ := newAccFixture(t)
	accRunGit(t, mainDir, env, "switch", "-q", "-c", "R0001/2/c0002")
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0002/acceptance/b_test.go", "package b\n// adapted\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0002/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/b_test.go quirk Chose: minimal Why: test\n", 0o644)
	accWriteFile(t, mainDir, ".trackers/pickman/rafts/active/R0001/final-review-001.md", "# Review 001\n\nAcceptance audit: c0002 pass — acceptance/b_test.go: preserves AC1\n\nVerdict: approve\n", 0o644)
	accRunGit(t, mainDir, env, "add", "-A")
	accRunGit(t, mainDir, env, "commit", "-q", "-m", "c0002 adapts")
	layerTip := accRunGit(t, mainDir, env, "rev-parse", "HEAD")
	accRunGit(t, mainDir, env, "push", "-q", "origin", "R0001/2/c0002")
	accRunGit(t, mainDir, env, "switch", "-q", "main")

	tracker, err := store.OpenTracker(mainDir)
	if err != nil {
		t.Fatal(err)
	}
	c1, err := tracker.Get("c0001")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := tracker.Get("c0002")
	if err != nil {
		t.Fatal(err)
	}

	// Unadapted sibling c0001 emits nothing even when c0002 adapts on the shared top layer.
	sum1, rev1, err := query.CollectAcceptanceSummary(ctx, mainDir, env, tracker, *c1, "", layerTip, 1)
	if err != nil {
		t.Fatal(err)
	}
	if lines := trackerfmt.FormatAcceptanceSummary(sum1, rev1); len(lines) != 0 {
		t.Fatalf("expected unadapted sibling c0001 silent, got %v", lines)
	}

	// Reading c0002 from main checkout via tipRef reads guesses.md and final-review-001.md from gitx.Reader.
	sum2, rev2, err := query.CollectAcceptanceSummary(ctx, mainDir, env, tracker, *c2, "", layerTip, 1)
	if err != nil {
		t.Fatal(err)
	}
	lines2 := trackerfmt.FormatAcceptanceSummary(sum2, rev2)
	if len(lines2) == 0 || !strings.Contains(lines2[0], "G1") || !strings.Contains(lines2[0], "pass") || !strings.Contains(lines2[0], "final-review-001.md") {
		t.Fatalf("expected tipRef summary for c0002, got rev=%q lines=%v", rev2, lines2)
	}

	// Non-member target rejected by CheckRaftAcceptance.
	raft, err := tracker.Get("R0001")
	if err != nil {
		t.Fatal(err)
	}
	resThrough, _, err := query.CheckRaftAcceptance(ctx, mainDir, env, tracker, *raft, []store.Item{*c1}, "", layerTip, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(resThrough.Problems) == 0 || !strings.Contains(strings.Join(resThrough.Problems, "\n"), "outside") {
		t.Fatalf("expected c0002 adaptation outside bindIssues=[c0001] refused, got %v", resThrough.Problems)
	}
}

func TestCanFinishAdaptationDrift(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mainDir, env, _ := newAccFixture(t)
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a.spec.luau quirk Chose: minimal Why: env\n", 0o644)
	reg := projects.Registry{}
	tracker, err := store.OpenTracker(mainDir)
	if err != nil {
		t.Fatal(err)
	}
	c1, err := tracker.Get("c0001")
	if err != nil {
		t.Fatal(err)
	}

	if ok, why := query.CanFinishAdaptationDrift(ctx, mainDir, env, reg, *c1, []string{"guesses", "a.spec.luau"}, "refs/remotes/origin/main"); !ok {
		t.Fatalf("expected build-guess + covered .spec.luau drift allowed, got why=%q", why)
	}
	if ok, _ := query.CanFinishAdaptationDrift(ctx, mainDir, env, reg, *c1, []string{"design"}, "refs/remotes/origin/main"); ok {
		t.Fatalf("expected design drift refused")
	}
	if ok, _ := query.CanFinishAdaptationDrift(ctx, mainDir, env, reg, *c1, []string{"check.sh"}, "refs/remotes/origin/main"); ok {
		t.Fatalf("expected check.sh drift refused")
	}
	if ok, _ := query.CanFinishAdaptationDrift(ctx, mainDir, env, reg, *c1, []string{"risk"}, "refs/remotes/origin/main"); ok {
		t.Fatalf("expected risk drift refused")
	}
	accWriteFile(t, mainDir, ".trackers/pickman/issues/active/c0001/c0001.md", "---\nid: c0001\nslug: a\ntitle: a\nstatus: active\nraft: R0001\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: `tests/acceptance/c0001/a.spec.luau`\n", 0o644)
	if ok, _ := query.CanFinishAdaptationDrift(ctx, mainDir, env, reg, *c1, []string{"guesses"}, "refs/remotes/origin/main"); ok {
		t.Fatalf("expected Overrides: drift refused")
	}
}

func TestAcceptanceReview001Regressions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("F2 PostApprovalAcceptanceEdits and CheckRaftAcceptance fail closed on bad ref", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		changes := []trackerfmt.AcceptanceChange{{IssueID: "c0001", RelPath: "acceptance/a_test.go", Status: "M"}}
		if _, err := query.PostApprovalAcceptanceEdits(ctx, d, e, ".trackers/pickman/issues/active/c0001", "refs/heads/no-such-base", "HEAD", changes); err == nil {
			t.Fatalf("expected PostApprovalAcceptanceEdits to return error on bad ref")
		}
		tr, err := store.OpenTracker(d)
		if err != nil {
			t.Fatal(err)
		}
		raft, _ := tr.Get("R0001")
		c1, _ := tr.Get("c0001")
		if _, _, err := query.CheckRaftAcceptance(ctx, d, e, tr, *raft, []store.Item{*c1}, "refs/heads/no-such-base", "HEAD", 1); err == nil {
			t.Fatalf("expected CheckRaftAcceptance to return error on bad ref")
		}
	})

	t.Run("F2 legacy-started raft with unchanged Overrides passes", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, ".trackers/pickman/issues/c0010/c0010.md", "---\nid: c0010\nslug: l\ntitle: l\nstatus: prepared\nraft: R0010\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/c0010/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/pickman/issues/c0010/acceptance/l_test.go", "package l\n// orig\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/rafts/R0010/R0010.md", "---\nid: R0010\nslug: rl\ntitle: rl\nstatus: prepared\nissues: [c0010]\n---\n# R0010\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "legacy backlog")
		base := accRunGit(t, d, e, "rev-parse", "HEAD")

		accRunGit(t, d, e, "switch", "-q", "-c", "R0010/1/c0010")
		if err := os.RemoveAll(filepath.Join(d, ".trackers/pickman/issues/c0010")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(d, ".trackers/pickman/rafts/R0010")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0010/c0010.md", "---\nid: c0010\nslug: l\ntitle: l\nstatus: active\nraft: R0010\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0010/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0010/acceptance/l_test.go", "package l\n// adapted\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0010/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/l_test.go quirk Chose: minimal Why: env\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/rafts/active/R0010/R0010.md", "---\nid: R0010\nslug: rl\ntitle: rl\nstatus: active\nissues: [c0010]\n---\n# R0010\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/rafts/active/R0010/final-review-001.md", "# Review 001\n\nAcceptance audit: c0010 pass — acceptance/l_test.go: ok\n\nVerdict: approve\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "move and adapt")
		tip := accRunGit(t, d, e, "rev-parse", "HEAD")

		tr, err := store.OpenTracker(d)
		if err != nil {
			t.Fatal(err)
		}
		raft, _ := tr.Get("R0010")
		c10, _ := tr.Get("c0010")
		res, _, err := query.CheckRaftAcceptance(ctx, d, e, tr, *raft, []store.Item{*c10}, base, tip, 1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(res.Problems) != 0 {
			t.Fatalf("expected legacy-started unchanged Overrides: to pass, got %v", res.Problems)
		}
	})

	t.Run("F3 RunGuesses stays silent for backlog prep edits", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, ".trackers/pickman/issues/c0020/c0020.md", "---\nid: c0020\nslug: p\ntitle: p\nstatus: prepared\ndesign: ready\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/c0020/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/pickman/issues/c0020/acceptance/p_test.go", "package p\n// orig\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "add c0020")
		accRunGit(t, d, e, "push", "-q", "origin", "main")

		accRunGit(t, d, e, "switch", "-q", "-c", "prep-p")
		accWriteFile(t, d, ".trackers/pickman/issues/c0020/acceptance/p_test.go", "package p\n// edited in prep\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "prep edit")

		var out bytes.Buffer
		if err := query.RunGuesses(ctx, []string{"c0020"}, nil, query.Options{Dir: d, Env: e, Stdout: &out, Stderr: &out}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "acceptance adaptation:") {
			t.Fatalf("expected RunGuesses silent for backlog prep edit, got:\n%s", out.String())
		}
	})

	t.Run("F4 unsynced local backlog finds active final-review and respects layers reviewed minRound", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, ".trackers/pickman/rafts/R0020/R0020.md", "---\nid: R0020\nslug: rr\ntitle: rr\nstatus: prepared\nlayers: reviewed\nissues: [c0021]\n---\n# R0020\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/c0021/c0021.md", "---\nid: c0021\nslug: u\ntitle: u\nstatus: prepared\nraft: R0020\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/c0021/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/pickman/issues/c0021/acceptance/u_test.go", "package u\n// orig\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "seed R0020 backlog")
		accRunGit(t, d, e, "push", "-q", "origin", "main")

		// Push an active branch with final-review-001.md while local main stays at backlog.
		accRunGit(t, d, e, "switch", "-q", "-c", "R0020/1/c0021")
		if err := os.RemoveAll(filepath.Join(d, ".trackers/pickman/rafts/R0020")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(d, ".trackers/pickman/issues/c0021")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/pickman/rafts/active/R0020/R0020.md", "---\nid: R0020\nslug: rr\ntitle: rr\nstatus: active\nlayers: reviewed\nissues: [c0021]\n---\n# R0020\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/rafts/active/R0020/final-review-001.md", "# Review 001\n\nAcceptance audit: c0021 pass — acceptance/u_test.go: ok\n\nVerdict: approve\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0021/c0021.md", "---\nid: c0021\nslug: u\ntitle: u\nstatus: active\nraft: R0020\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0021/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0021/acceptance/u_test.go", "package u\n// adapted\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0021/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/u_test.go quirk Chose: minimal Why: env\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "active R0020")
		tip := accRunGit(t, d, e, "rev-parse", "HEAD")
		accRunGit(t, d, e, "switch", "-q", "main")

		tr, err := store.OpenTracker(d)
		if err != nil {
			t.Fatal(err)
		}
		activeItem := store.Item{ID: "c0021", Kind: store.KindIssue, State: store.StateActive, Root: ".trackers/pickman", Dir: ".trackers/pickman/issues/active/c0021", Doc: ".trackers/pickman/issues/active/c0021/c0021.md"}
		sum, rev, err := query.CollectAcceptanceSummary(ctx, d, e, tr, activeItem, "", tip, 0)
		if err != nil {
			t.Fatal(err)
		}
		if rev != "final-review-001.md" || len(sum.Audits) != 1 || sum.Audits[0].Status != "pass" {
			t.Fatalf("expected active final-review-001.md found despite local backlog raft, got rev=%q audits=%+v", rev, sum.Audits)
		}

		// Now simulate an earlier --through landing putting R0020 active + final-review-001.md on origin/main and confirm minRound=0 skips round 1.
		if err := os.RemoveAll(filepath.Join(d, ".trackers/pickman/rafts/R0020")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/pickman/rafts/active/R0020/R0020.md", "---\nid: R0020\nslug: rr\ntitle: rr\nstatus: active\nlayers: reviewed\nissues: [c0021]\n---\n# R0020\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/rafts/active/R0020/final-review-001.md", "# Review 001\n\nAcceptance audit: c0021 pass — acceptance/u_test.go: old\n\nVerdict: approve\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "old final-review-001 on main")
		accRunGit(t, d, e, "push", "-q", "origin", "main")
		sumAfter, revAfter, err := query.CollectAcceptanceSummary(ctx, d, e, tr, activeItem, "", tip, 0)
		if err != nil {
			t.Fatal(err)
		}
		if revAfter != "" || len(sumAfter.Audits) != 0 {
			t.Fatalf("expected minRound=0 to ignore origin/main final-review-001.md, got rev=%q audits=%+v", revAfter, sumAfter.Audits)
		}

		// F1: CollectAcceptanceSummary infers issue.Root from issue.Dir when issue.Root is empty.
		noRootItem := store.Item{ID: "c0021", Kind: store.KindIssue, State: store.StateActive, Root: "", Dir: ".trackers/pickman/issues/active/c0021", Doc: ".trackers/pickman/issues/active/c0021/c0021.md"}
		sumNoRoot, revNoRoot, err := query.CollectAcceptanceSummary(ctx, d, e, tr, noRootItem, "", tip, 1)
		if err != nil {
			t.Fatal(err)
		}
		if revNoRoot != "final-review-001.md" || len(sumNoRoot.Audits) != 1 || sumNoRoot.Audits[0].Status != "pass" {
			t.Fatalf("expected empty-Root CollectAcceptanceSummary to infer root and find final-review-001.md, got rev=%q audits=%+v", revNoRoot, sumNoRoot.Audits)
		}
	})
}

func TestAcceptanceDiffInDoneAndCrossRootMoves(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("D+A move from active to done and cross-root done to done both set InDone false", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, "z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		accWriteFile(t, d, ".trackers/pickman/issues/active/c0030/check.sh", "#!/usr/bin/env bash\n# old\n", 0o755)
		accWriteFile(t, d, ".trackers/pickman/issues/done/c0031/check.sh", "#!/usr/bin/env bash\n# old\n", 0o755)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "seed moves")
		b := accRunGit(t, d, e, "rev-parse", "HEAD")

		if err := os.Remove(filepath.Join(d, ".trackers/pickman/issues/active/c0030/check.sh")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/pickman/issues/done/c0030/check.sh", "#!/usr/bin/env bash\n# new\n", 0o755)
		if err := os.Remove(filepath.Join(d, ".trackers/pickman/issues/done/c0031/check.sh")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/z-nile/issues/done/c0031/check.sh", "#!/usr/bin/env bash\n# new\n", 0o755)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "move and edit both")
		tip := accRunGit(t, d, e, "rev-parse", "HEAD")

		changes, err := query.AcceptanceDiff(ctx, d, e, []string{".trackers/pickman", ".trackers/z-nile"}, b, tip)
		if err != nil {
			t.Fatal(err)
		}
		if len(changes) != 2 {
			t.Fatalf("expected 2 moved check.sh changes, got %+v", changes)
		}
		for _, ch := range changes {
			if ch.InDone {
				t.Fatalf("expected InDone=false on D+A move %+v", ch)
			}
			if ch.Path == "" {
				t.Fatalf("expected Path populated on %+v", ch)
			}
		}
	})

	t.Run("legacy backlog-to-active move uses backlog BaseTargetTypes fallback", func(t *testing.T) {
		t.Parallel()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, "z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		maskRe := regexp.MustCompile(`[fdcR][0-9]{4}`)
		maskedHex := func(s string) string {
			sum := sha256.Sum256(maskRe.ReplaceAll([]byte(s), []byte("ID")))
			return hex.EncodeToString(sum[:])
		}
		makeSame := func(dig string) string {
			return "#!/usr/bin/env bash\n" +
				"A=\"$HERE/acceptance\"\n" +
				"[[ -d $A ]] || A=\"$PWD/tests/acceptance/f0630\"\n" +
				"digest() { cat \"$@\" | sed -E \"s|[fdcR][0-9]{4}|ID|g\" | shasum -a 256 | cut -d\" \" -f1; }\n" +
				"same() {\n  local want=$1 got\n  shift\n  got=$(digest \"$@\")\n  [[ $got == \"$want\" ]] && return 0\n  return 1\n}\n" +
				"G=" + dig + "\n" +
				"check \"AC1: g\" same \"$G\" \"$A/godview.test.mjs\"\n" +
				"finish\n"
		}
		origSpec := "// orig\n"
		newSpec := "// narrowed\n"
		digOrig := maskedHex(origSpec)
		digNew := maskedHex(newSpec)
		ov := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (c0040), `.trackers/z-nile/issues/done/f0630/check.sh` (c0040)"
		accWriteFile(t, d, "z-nile/tests/acceptance/f0630/godview.test.mjs", origSpec, 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/done/f0630/f0630.md", "---\nid: f0630\ntype: feature\nslug: gv\ntitle: gv\nstatus: done\n---\n# f0630\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/done/f0630/check.sh", makeSame(digOrig), 0o755)
		accWriteFile(t, d, ".trackers/z-nile/issues/c0040/c0040.md", "---\nid: c0040\ntype: chore\nslug: ch\ntitle: ch\nstatus: prepared\nraft: R0040\n---\n## Problem\n- p\n\n## Regression guard\n"+ov+"\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/c0040/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/z-nile/rafts/R0040/R0040.md", "---\nid: R0040\ntype: chore\nslug: rch\ntitle: rch\nstatus: prepared\nissues: [c0040]\n---\n# R0040\n", 0o644)
		// Also seed a feature that tries to self-promote to chore on a legacy move.
		ovF := "Overrides: `z-nile/tests/acceptance/f0630/godview.test.mjs` (f0041), `.trackers/z-nile/issues/done/f0630/check.sh` (f0041)"
		accWriteFile(t, d, ".trackers/z-nile/issues/f0041/f0041.md", "---\nid: f0041\ntype: feature\nslug: fe\ntitle: fe\nstatus: prepared\nraft: R0041\n---\n## Problem\n- p\n\n## Regression guard\n"+ovF+"\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/f0041/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/z-nile/rafts/R0041/R0041.md", "---\nid: R0041\ntype: feature\nslug: rfe\ntitle: rfe\nstatus: prepared\nissues: [f0041]\n---\n# R0041\n", 0o644)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "seed legacy backlog")
		base := accRunGit(t, d, e, "rev-parse", "HEAD")

		// Move c0040 to active and update digest.
		if err := os.RemoveAll(filepath.Join(d, ".trackers/z-nile/issues/c0040")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(d, ".trackers/z-nile/rafts/R0040")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/z-nile/issues/active/c0040/c0040.md", "---\nid: c0040\ntype: chore\nslug: ch\ntitle: ch\nstatus: active\nraft: R0040\n---\n## Problem\n- p\n\n## Regression guard\n"+ov+"\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/active/c0040/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/z-nile/rafts/active/R0040/R0040.md", "---\nid: R0040\ntype: chore\nslug: rch\ntitle: rch\nstatus: active\nissues: [c0040]\n---\n# R0040\n", 0o644)
		accWriteFile(t, d, "z-nile/tests/acceptance/f0630/godview.test.mjs", newSpec, 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/done/f0630/check.sh", makeSame(digNew), 0o755)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "legacy chore move")
		tipChore := accRunGit(t, d, e, "rev-parse", "HEAD")

		trChore, err := store.OpenTracker(d)
		if err != nil {
			t.Fatal(err)
		}
		r40, _ := trChore.Get("R0040")
		c40, _ := trChore.Get("c0040")
		resChore, _, err := query.CheckRaftAcceptance(ctx, d, e, trChore, *r40, []store.Item{*c40}, base, tipChore, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(resChore.Problems) != 0 {
			t.Fatalf("expected legacy chore move to pass via backlog BaseTargetTypes fallback, got %v", resChore.Problems)
		}

		// Move f0041 to active and self-promote to chore -> must refuse because backlog baseType is "feature".
		accRunGit(t, d, e, "reset", "-q", "--hard", base)
		if err := os.RemoveAll(filepath.Join(d, ".trackers/z-nile/issues/f0041")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(d, ".trackers/z-nile/rafts/R0041")); err != nil {
			t.Fatal(err)
		}
		accWriteFile(t, d, ".trackers/z-nile/issues/active/f0041/f0041.md", "---\nid: f0041\ntype: chore\nslug: fe\ntitle: fe\nstatus: active\nraft: R0041\n---\n## Problem\n- p\n\n## Regression guard\n"+ovF+"\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/active/f0041/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accWriteFile(t, d, ".trackers/z-nile/rafts/active/R0041/R0041.md", "---\nid: R0041\ntype: chore\nslug: rfe\ntitle: rfe\nstatus: active\nissues: [f0041]\n---\n# R0041\n", 0o644)
		accWriteFile(t, d, "z-nile/tests/acceptance/f0630/godview.test.mjs", newSpec, 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/done/f0630/check.sh", makeSame(digNew), 0o755)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "legacy feature self promote")
		tipFeat := accRunGit(t, d, e, "rev-parse", "HEAD")

		trFeat, err := store.OpenTracker(d)
		if err != nil {
			t.Fatal(err)
		}
		r41, _ := trFeat.Get("R0041")
		f41, _ := trFeat.Get("f0041")
		resFeat, _, err := query.CheckRaftAcceptance(ctx, d, e, trFeat, *r41, []store.Item{*f41}, base, tipFeat, 1)
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.ToLower(strings.Join(resFeat.Problems, "\n"))
		if len(resFeat.Problems) == 0 || !strings.Contains(joined, "type") || !strings.Contains(joined, "chore") {
			t.Fatalf("expected legacy feature->chore refusal naming type/chore, got %v", resFeat.Problems)
		}
	})
}

func TestAcceptanceDiffDoneRaftPromotion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const specBody = "--!strict\nreturn true\n"

	seedMultiProj := func(t *testing.T) (dir string, env []string, base string) {
		t.Helper()
		d, e, _ := newAccFixture(t)
		accWriteFile(t, d, "z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/rafts/done/R0371/R0371.md", "---\nid: R0371\nslug: r\ntitle: r\nstatus: done\nissues: []\n---\n# R0371\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/rafts/done/R0371/acceptance/rc1.spec.luau", specBody, 0o644)
		accWriteFile(t, d, ".trackers/z-nile/rafts/active/R0512/R0512.md", "---\nid: R0512\nslug: p\ntitle: p\nstatus: active\nissues: [d0775]\n---\n# R0512\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/active/d0775/d0775.md", "---\nid: d0775\nslug: p\ntitle: p\nstatus: active\nraft: R0512\n---\n## Problem\n- p\n\n## Regression guard\nOverrides: none\n", 0o644)
		accWriteFile(t, d, ".trackers/z-nile/issues/active/d0775/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "seed done R0371 and active R0512")
		return d, e, accRunGit(t, d, e, "rev-parse", "HEAD")
	}

	t.Run("pure R100 done raft promotion passes CheckRaftAcceptance on unrelated raft", func(t *testing.T) {
		t.Parallel()
		d, e, base := seedMultiProj(t)
		accWriteFile(t, d, "z-nile/tests/acceptance/R0371/rc1.spec.luau", specBody, 0o644)
		if err := os.Remove(filepath.Join(d, ".trackers/z-nile/rafts/done/R0371/acceptance/rc1.spec.luau")); err != nil {
			t.Fatal(err)
		}
		accRunGit(t, d, e, "add", "-A")
		accRunGit(t, d, e, "commit", "-q", "-m", "promote R0371")
		tip := accRunGit(t, d, e, "rev-parse", "HEAD")
		tr, err := store.OpenTracker(d)
		if err != nil {
			t.Fatal(err)
		}
		raft, _ := tr.Get("R0512")
		issue, _ := tr.Get("d0775")
		res, _, err := query.CheckRaftAcceptance(ctx, d, e, tr, *raft, []store.Item{*issue}, base, tip, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Problems) != 0 {
			t.Fatalf("expected pure R100 done raft promotion allowed, got %v", res.Problems)
		}
	})

	for _, tc := range []struct {
		name   string
		mutate func(t *testing.T, d string)
	}{
		{
			name: "delete without promotion rejected",
			mutate: func(t *testing.T, d string) {
				if err := os.Remove(filepath.Join(d, ".trackers/z-nile/rafts/done/R0371/acceptance/rc1.spec.luau")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "modified blob promotion rejected",
			mutate: func(t *testing.T, d string) {
				accWriteFile(t, d, "z-nile/tests/acceptance/R0371/rc1.spec.luau", "--!strict\nreturn false\n", 0o644)
				if err := os.Remove(filepath.Join(d, ".trackers/z-nile/rafts/done/R0371/acceptance/rc1.spec.luau")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "symlink mode swap rejected",
			mutate: func(t *testing.T, d string) {
				if err := os.Remove(filepath.Join(d, ".trackers/z-nile/rafts/done/R0371/acceptance/rc1.spec.luau")); err != nil {
					t.Fatal(err)
				}
				dst := filepath.Join(d, "z-nile/tests/acceptance/R0371/rc1.spec.luau")
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(specBody, dst); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "wrong project home rejected",
			mutate: func(t *testing.T, d string) {
				accWriteFile(t, d, "pickman/tests/acceptance/R0371/rc1.spec.luau", specBody, 0o644)
				if err := os.Remove(filepath.Join(d, ".trackers/z-nile/rafts/done/R0371/acceptance/rc1.spec.luau")); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "active item acceptance move before done rejected",
			mutate: func(t *testing.T, d string) {
				accWriteFile(t, d, "pickman/tests/acceptance/c0001/a.spec.luau", "--!strict\nreturn true\n", 0o644)
				if err := os.Remove(filepath.Join(d, ".trackers/pickman/issues/active/c0001/acceptance/a.spec.luau")); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, e, base := seedMultiProj(t)
			tc.mutate(t, d)
			accRunGit(t, d, e, "add", "-A")
			accRunGit(t, d, e, "commit", "-q", "-m", tc.name)
			tip := accRunGit(t, d, e, "rev-parse", "HEAD")
			tr, err := store.OpenTracker(d)
			if err != nil {
				t.Fatal(err)
			}
			raft, _ := tr.Get("R0512")
			issue, _ := tr.Get("d0775")
			res, _, err := query.CheckRaftAcceptance(ctx, d, e, tr, *raft, []store.Item{*issue}, base, tip, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Problems) == 0 {
				t.Fatalf("expected %s to be rejected by CheckRaftAcceptance", tc.name)
			}
		})
	}
}
