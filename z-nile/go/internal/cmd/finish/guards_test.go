package finish

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/store"
)

// F3 (final-review-001): each guard finish runs before it squashes has a case only it refuses, with its own message
// and an unchanged repository.

func finishOn(t *testing.T, root string, env []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, args)
	return code, out.String(), errBuf.String()
}

func snapshot(t *testing.T, root string) string {
	t.Helper()
	return strings.Join([]string{
		gitRun(t, root, "for-each-ref", "--format=%(refname) %(objectname)"),
		gitRun(t, root, "rev-parse", "HEAD"),
		gitRun(t, root, "status", "--porcelain"),
	}, "\n--\n")
}

func refusedWith(t *testing.T, root string, env []string, id string, match func(string) bool, want string) {
	t.Helper()
	before := snapshot(t, root)
	code, out, errOut := finishOn(t, root, env, id)
	if code != 1 || !match(errOut) {
		t.Fatalf("want exit 1 with %q\ncode=%d\nstdout=%s\nstderr=%q", want, code, out, errOut)
	}
	if after := snapshot(t, root); after != before {
		t.Fatalf("the refusal changed the repository:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func refusedExactly(t *testing.T, root string, env []string, id, want string) {
	t.Helper()
	refusedWith(t, root, env, id, func(s string) bool { return s == want }, want)
}

func TestFinishRefusesADirtyTree(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	if err := os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedExactly(t, root, env, "c0001", "commit everything first (./zn commit); finish needs a clean tree\n")
}

func TestFinishRefusesOffItsLayerBranch(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	gitRun(t, root, "switch", "-q", "main")
	refusedExactly(t, root, env, "c0001", "finish c0001 on its layer branch (this is main)\n")
}

func TestFinishRefusesAFailingCheck(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 1\n")
	refusedWith(t, root, env, "c0001", func(s string) bool {
		return strings.HasSuffix(s, "c0001 check.sh failed; not finished\n")
	}, "c0001 check.sh failed; not finished")
}

// A risky ticket finishes only with the mutants its test plan owes.
func TestFinishRefusesARiskyTicketWithNoMutants(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	doc := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0001", "c0001.md")
	if err := os.WriteFile(doc, []byte("---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\nrisk: risky\ntitle: sample layer\n---\n# c0001\n\n## Test plan\nMutants: mutants.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "risky")
	const want = "finish: c0001 owes mutants.md: write one row per behavioural rule with result killed\n"
	refusedWith(t, root, env, "c0001", func(s string) bool { return s == want }, want)
}

// F2: an unknown id is an engine error, with the "tracker finish: " prefix.
func TestFinishUnknownIDHasTheEnginePrefix(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	refusedExactly(t, root, env, "c9999", "tracker finish: no such tracker item: c9999\n")
}

// twoIssues is setupFinishFixture's repository with R0001 holding c0001 then c0002, back on main.
func twoIssues(t *testing.T) (string, []string) {
	t.Helper()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	gitRun(t, root, "switch", "-q", "main")
	gitRun(t, root, "branch", "-q", "-D", "R0001/1/c0001")
	raft := filepath.Join(root, ".trackers", "pickman", "rafts", "active", "R0001", "R0001.md")
	if err := os.WriteFile(raft, []byte("---\nid: R0001\nslug: sample-raft\nstatus: active\nissues: [c0001, c0002]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0002")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c0002.md"), []byte("---\nid: c0002\nslug: second\nstatus: active\nraft: R0001\ntitle: second layer\n---\n# c0002\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "check.sh"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "tracker: add c0002")
	return root, env
}

func commitFile(t *testing.T, root, name, body, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", name)
	gitRun(t, root, "commit", "-q", "-m", msg)
}

func TestFinishRefusesALayerWhoseLayerBelowIsMissing(t *testing.T) {
	t.Parallel()
	root, env := twoIssues(t)
	gitRun(t, root, "switch", "-q", "-c", "R0001/2/c0002")
	commitFile(t, root, "two.txt", "two\n", "wip")
	refusedExactly(t, root, env, "c0002", "R0001/1/c0001 does not exist: finish the layer below first\n")
}

func TestFinishRefusesALayerNotBasedOnTheLayerBelow(t *testing.T) {
	t.Parallel()
	root, env := twoIssues(t)
	gitRun(t, root, "switch", "-q", "-c", "R0001/1/c0001")
	commitFile(t, root, "one.txt", "one\n", "c0001 work")
	gitRun(t, root, "switch", "-q", "-c", "R0001/2/c0002", "main")
	commitFile(t, root, "two.txt", "two\n", "wip")
	refusedExactly(t, root, env, "c0002", "R0001/2/c0002 is not based on the layer below: ./zn restack R0001\n")
}

// ApprovalRefusal: a recorded approval whose contract hash no longer matches stops finish.
func TestFinishRefusesAChangedApproval(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	row := "2026-12-01T00:00:00Z\tPat\t" + strings.Repeat("0", 64) + "\tdesign=" + strings.Repeat("1", 64) + ";check.sh=" + strings.Repeat("2", 64) + ";guesses=" + strings.Repeat("3", 64) + ";risk=" + strings.Repeat("4", 64) + "\n"
	commitFile(t, root, ".trackers/pickman/issues/active/c0001/approval.md", "# approval\nwhen\twho\thash\tparts\n"+row, "c0001: approval")
	refusedWith(t, root, env, "c0001", func(s string) bool { return strings.Contains(s, "c0001's contract changed since approval") }, "c0001's contract changed since approval")
}

// TestFinishRunsGoGuardAndFailsOnViolation verifies that `zn finish` executes `go-guard` preflight steps in-process
// and fails closed on a planted scanning-loops violation.
func TestFinishRunsGoGuardAndFailsOnViolation(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	write := func(rel, body string, perm os.FileMode) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), perm); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write("zn", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	write("z-nile/tests/lib/loops.luau", "--!strict\nlocal loops = {}\nloops.ALLOWED = {}\nreturn loops\n", 0o644)
	write("z-nile/tests/lib/scanners.luau", "--!strict\nlocal scanners = {}\nscanners.CASES = {}\nreturn scanners\n", 0o644)
	write("z-nile/tests/lib/spin.luau", "--!strict\nlocal i = 1\nwhile i < 5 do\n\tprint(i)\nend\n", 0o644)
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "seed go-guard violation")
	preflightEnv := append(append([]string(nil), env...), "PICKMAN_PREFLIGHT=1", "PICKMAN_FENCE_SPECS=1")
	refusedWith(t, root, preflightEnv, "c0001", func(s string) bool {
		return strings.Contains(s, "preflight scanning-loops: failed")
	}, "preflight scanning-loops: failed")
}

// TestFinishAllowsBuildGuessAdaptationDrift verifies finish allows a pre-code-approved layer with
// --step build guess drift and unchanged Overrides:, while still refusing design/check.sh/Overrides: drift.
func TestFinishAllowsBuildGuessAdaptationDrift(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	originDir := filepath.Join(t.TempDir(), "origin.git")
	gitRun(t, filepath.Dir(originDir), "init", "-q", "--bare", "-b", "main", originDir)
	gitRun(t, root, "remote", "add", "origin", originDir)

	docRel := ".trackers/pickman/issues/active/c0001/c0001.md"
	baseDoc := "---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\ntitle: sample layer\n---\n# c0001\n\n## Problem\n- p\n\n## Solution\n- s\n\n## Design\n- d\n\n## Regression guard\nOverrides: none\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t\n"
	gitRun(t, root, "switch", "-q", "main")
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(docRel)), []byte(baseDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "commit", "-q", "-m", "update doc")
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	it, err := tr.Get("c0001")
	if err != nil {
		t.Fatal(err)
	}
	parts, _, err := query.CollectContract(root, tr.Registry, *it)
	if err != nil {
		t.Fatal(err)
	}
	ph := query.PartHashes(parts)
	row := "2026-12-01T00:00:00Z\tPat\t" + query.HashContract(parts) + "\tdesign=" + ph["design"] + ";check.sh=" + ph["check.sh"] + "\n"
	commitFile(t, root, ".trackers/pickman/issues/active/c0001/approval.md", "# approval\nwhen\twho\thash\tparts\n"+row, "c0001: main approval")
	gitRun(t, root, "push", "-q", "-u", "origin", "main")

	gitRun(t, root, "switch", "-q", "R0001/1/c0001")
	gitRun(t, root, "rebase", "-q", "main")
	commitFile(t, root, ".trackers/pickman/issues/active/c0001/guesses.md", "# guesses\n- G1 (build, 2026-12-24): acceptance/a_test.go quirk Chose: minimal Why: env\n", "c0001: build guess")

	// Allowed: only guesses changed (with --step build guess) and Overrides: unchanged.
	code, out, errOut := finishOn(t, root, env, "c0001")
	if code != 0 || !strings.Contains(out, "will wait for ./zn approve c0001 before it lands") {
		t.Fatalf("expected finish to allow build-guess adaptation drift, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
	}

	// Refused: Overrides: changed alongside build guess.
	changedDoc := strings.Replace(baseDoc, "Overrides: none", "Overrides: `tests/acceptance/c0001/a.spec.luau`", 1)
	commitFile(t, root, docRel, changedDoc, "c0001: change Overrides")
	refusedWith(t, root, env, "c0001", func(s string) bool {
		return strings.Contains(s, "c0001's contract changed since approval")
	}, "c0001's contract changed since approval")
}
