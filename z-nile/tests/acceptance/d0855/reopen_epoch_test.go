package d0855_acceptance_test

// Black-box acceptance tests for d0855 (Design round reopen epoch).
// Runs only the compiled Go `zn` binary against throwaway temp repositories
// with bare local origins committing as @example.invalid.
// One top-level TestD0855ACn_ function per Checked criterion (AC1..AC4).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtDir  string
	builtZn   string
	buildErr  error
	hex12Re   = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

const (
	zRoot = ".trackers/z-nile"
	cmdTO = 90 * time.Second
)

const modelsTOML = `[dispatch]
auto_merge = ["prep"]
stall_seconds = 60
tool_seconds = 60

[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }

[activities.idea]
max_tokens = 500000
all = "light"

[activities.idea-challenge]
max_tokens = 500000
all = "light"

[activities.design]
max_tokens = 3000000
all = "heavy"

[activities.design-review]
max_tokens = 3000000
all = "heavy"

[activities.raft]
max_tokens = 3000000
all = "heavy"

[activities.raft-review]
max_tokens = 3000000
all = "heavy"

[activities.code]
max_tokens = 12000000
all = "heavy"

[activities.final-review]
max_tokens = 3000000
all = "heavy"

[activities.approve]
max_tokens = 3000000
all = "light"
`

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		_ = os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	for _, envKey := range []string{"D0855_TOP", "ZN_ROOT"} {
		if root := os.Getenv(envKey); root != "" {
			if _, err := os.Stat(filepath.Join(root, "z-nile", "projects.toml")); err == nil {
				return root
			}
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatalf("cannot locate repo root from %s", wd)
		}
	}
}

func znBin(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		builtDir, buildErr = os.MkdirTemp("", "d0855-zn-*")
		if buildErr != nil {
			return
		}
		builtZn = filepath.Join(builtDir, "zn")
		cmd := exec.Command("go", "build", "-o", builtZn, "./cmd/zn")
		cmd.Dir = filepath.Join(repoRoot(t), "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w: %s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtZn
}

func cleanPath(p string) string {
	parts := filepath.SplitList(p)
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		norm := filepath.ToSlash(filepath.Clean(d))
		if norm == "z-nile/bin" || strings.HasSuffix(norm, "/z-nile/bin") {
			continue
		}
		out = append(out, d)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func realGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, d := range filepath.SplitList(cleanPath(os.Getenv("PATH"))) {
		cand := filepath.Join(d, "git")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("git not found on cleaned PATH")
	return ""
}

func fixtureEnv(home string, extra ...string) []string {
	drop := map[string]bool{
		"ZN_TOP": true, "ZN_CWD": true, "ZN_LAUNCHER_TOP": true,
		"ZN_GO_BIN": true, "ZN_PREBUILT_ZN": true,
		"ZN_LIVE": true, "ZN_LIVE_DIR": true, "ZN_LIVE_ROOT": true, "ZN_LIVE_BIN": true,
		"ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true,
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true, "ZN_DISPATCH_CLI": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_AGENT_GH_TOKEN": true,
		"ZN_ACTOR": true, "ZN_CLI": true, "ZN_HEADLESS": true, "ZN_WORKER_PID": true,
		"ZN_PROFILE": true, "ZN_WORK_PROFILE": true,
		"CLAUDECODE": true, "AI_AGENT": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
	}
	env := make([]string, 0, len(os.Environ())+len(extra)+10)
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "ANTIGRAVITY_") {
			continue
		}
		if k == "PATH" {
			v = cleanPath(v)
		}
		env = append(env, k+"="+v)
	}
	env = append(env,
		"HOME="+home,
		"ZN_LIVE=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_SPEC_CACHE=off",
		"GIT_AUTHOR_NAME=d0855-test",
		"GIT_AUTHOR_EMAIL=d0855-test@example.invalid",
		"GIT_COMMITTER_NAME=d0855-test",
		"GIT_COMMITTER_EMAIL=d0855-test@example.invalid",
	)
	return append(env, extra...)
}

type fixture struct {
	t      *testing.T
	base   string
	home   string
	bare   string
	repo   string
	wt     string
	gitBin string
	zn     string
	token  string
	calls  string
	record string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("evalsymlinks: %v", err)
	}
	f := &fixture{
		t:      t,
		base:   base,
		home:   filepath.Join(base, "home"),
		bare:   filepath.Join(base, "origin.git"),
		repo:   filepath.Join(base, "main"),
		wt:     filepath.Join(base, "main", ".worktree", "prep-reopen"),
		gitBin: realGit(t),
		zn:     znBin(t),
		token:  filepath.Join(base, "agent-token"),
		calls:  filepath.Join(base, "cli-calls.log"),
		record: filepath.Join(base, "review-body.md"),
	}
	f.write(f.token, "tok-d0855\n", 0o600)
	f.write(filepath.Join(f.home, ".gitconfig"), "[user]\n\tname = d0855-test\n\temail = d0855-test@example.invalid\n", 0o644)
	f.write(filepath.Join(f.repo, ".gitignore"), ".cache/\n.worktree/\n", 0o644)
	f.write(filepath.Join(f.repo, ".trackers", "next"), "issue 100 alpha-bravo-gamma\nraft 100 charlie-delta-echo\n", 0o644)
	f.write(filepath.Join(f.repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	f.write(filepath.Join(f.repo, "z-nile", "settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n", 0o644)
	f.write(filepath.Join(f.repo, "z-nile", "lib", "ac.sh"), "#!/usr/bin/env bash\ncheck() { :; }\nfinish() { exit 0; }\n", 0o755)
	if fenceBytes, err := os.ReadFile(filepath.Join(repoRoot(t), "z-nile", "lib", "fence.sh")); err != nil {
		t.Fatalf("read fence.sh: %v", err)
	} else {
		f.write(filepath.Join(f.repo, "z-nile", "lib", "fence.sh"), string(fenceBytes), 0o644)
	}
	f.write(filepath.Join(f.repo, ".models.toml"), modelsTOML, 0o644)
	// Fake claude CLI under repo/.cache/bin/claude (required by dispatch preflight).
	f.write(filepath.Join(f.repo, ".cache", "bin", "claude"),
		"#!/bin/sh\n"+
			"echo \"called\" >> \""+f.calls+"\"\n"+
			"printf '%s\\n' \"$@\" >> \""+f.calls+".args\"\n"+
			"cat \""+f.record+"\" > \"${ZN_DISPATCH_DIR:-/tmp}/review.md\" 2>/dev/null || true\n"+
			"echo '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"done\",\"usage\":{\"input_tokens\":10,\"output_tokens\":5}}'\n",
		0o755)
	f.git(f.base, "init", "-q", "-b", "main", f.repo)
	f.git(f.repo, "config", "user.name", "d0855-test")
	f.git(f.repo, "config", "user.email", "d0855-test@example.invalid")
	f.git(f.repo, "add", ".gitignore", ".trackers/next", "z-nile", ".models.toml")
	f.git(f.repo, "commit", "-qm", "seed repo")
	f.git(f.base, "clone", "--bare", "-q", f.repo, f.bare)
	f.git(f.repo, "remote", "add", "origin", f.bare)
	f.git(f.repo, "fetch", "-q", "origin", "main")
	return f
}

func (f *fixture) write(path, content string, mode os.FileMode) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		f.t.Fatalf("write %s: %v", path, err)
	}
}

func (f *fixture) issueDir(id string) string {
	return filepath.Join(f.repo, filepath.FromSlash(zRoot), "issues", id)
}

func (f *fixture) wtIssueDir(id string) string {
	return filepath.Join(f.wt, filepath.FromSlash(zRoot), "issues", id)
}

func (f *fixture) runCmd(dir, bin string, extraEnv []string, args ...string) (string, string, int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cmdTO)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = fixtureEnv(f.home, extraEnv...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return out.String(), errBuf.String(), code
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.runCmd(dir, f.gitBin, nil, args...)
	if code != 0 {
		f.t.Fatalf("git %v in %s failed (%d): %s\n%s", args, dir, code, out, errOut)
	}
	return out
}

func (f *fixture) runZn(dir string, args ...string) (string, string, int) {
	path := filepath.Join(dir, ".cache", "bin") + string(os.PathListSeparator) + cleanPath(os.Getenv("PATH"))
	return f.runCmd(dir, f.zn, []string{"PATH=" + path, "ZN_AGENT_TOKEN_FILE=" + f.token}, args...)
}

func (f *fixture) pushMain(msg string) {
	f.t.Helper()
	f.git(f.repo, "add", zRoot)
	f.git(f.repo, "commit", "-qm", msg)
	f.git(f.repo, "push", "-q", "origin", "main")
	f.git(f.repo, "fetch", "-q", "origin", "main")
}

func (f *fixture) addPrepWorktree() {
	f.t.Helper()
	f.git(f.repo, "worktree", "add", "-q", "-b", "prep-reopen", f.wt, "origin/main")
	// Copy fake CLI into worktree .cache/bin/claude so dispatch finds it there too.
	src, err := os.ReadFile(filepath.Join(f.repo, ".cache", "bin", "claude"))
	if err != nil {
		f.t.Fatalf("read fake claude: %v", err)
	}
	f.write(filepath.Join(f.wt, ".cache", "bin", "claude"), string(src), 0o755)
}

func (f *fixture) callCount() int {
	b, err := os.ReadFile(f.calls)
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return 0
	}
	return len(lines)
}

func (f *fixture) lastArgs() string {
	b, err := os.ReadFile(f.calls + ".args")
	if err != nil {
		return ""
	}
	return string(b)
}

func issueDoc(id, design, status string) string {
	return fmt.Sprintf(`---
id: %s
type: feature
title: Reopen epoch fixture
slug: reopen-epoch-%s
raft: 
depends_on: []
emergent: false
design: %s
risk: risky
size: 100
created: 2026-12-14
idea: challenged
status: %s
---

# %s: Reopen epoch fixture

## Problem
- Fixture problem statement.

## Non-goals
- None.

## Solution
- Fixture solution.

## Steelman
Premise: none found.
Simpler: single helper.

## Design
- Concrete design.

### Scalability
- Small.

### Maintainability
- Clear.

### Usability
- Clear.

### Touched modules
- `+"`z-nile/go/internal/cmd/query/rounds.go`"+`

### Affected specs
- none

## Unknowns & experiments
- E1 (reasoned): fixture.

## Regression guard
Overrides: none

## Test plan
- none
Mutants: mutants.md

## Acceptance criteria

### Checked
- AC1: Fixture check.

### Judged
### Observed

## Implementation steps
- Step 1.

## Verification log
`, id, id, design, status, id)
}

func legacyReview(n int, verdict string) string {
	return fmt.Sprintf("# Review %03d\n\n### F1 [high] Legacy finding %d\n\nVerdict: %s\n", n, n, verdict)
}

func legacyRefute(n int) string {
	return fmt.Sprintf("- F1: fixed in round %d; consequences: none\n", n)
}

func nonFixedRefute(n int) string {
	return fmt.Sprintf("- F1: refuted: round %d cap fixture\n", n)
}

func issueDocWithRuledCap(id, design, status string, round int) string {
	return issueDoc(id, design, status) + fmt.Sprintf(
		"\n## Open to the human\n- design-review-%03d F1: Legacy finding %d. Answer: refuted. Decision: cap fixture.\n  Ruled (user, 2026-12-28): keep cap fixture\n",
		round, round,
	)
}

func seedThreeLegacyReviews(f *fixture, id, design, status string) {
	dir := f.issueDir(id)
	f.write(filepath.Join(dir, id+".md"), issueDoc(id, design, status), 0o644)
	f.write(filepath.Join(dir, "idea-review-001.md"), "# Idea review 001\n\nVerdict: approve\n", 0o644)
	f.write(filepath.Join(dir, "check.sh"), "#!/usr/bin/env bash\nsource \"$(git -C \"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: fixture\" true\nfinish\n", 0o755)
	for n := 1; n <= 3; n++ {
		f.write(filepath.Join(dir, fmt.Sprintf("design-review-%03d.md", n)), legacyReview(n, "changes"), 0o644)
		f.write(filepath.Join(dir, fmt.Sprintf("design-refute-%03d.md", n)), legacyRefute(n), 0o644)
	}
}

func writeDesignRecordReview(f *fixture, wtDir, id, verdict string) string {
	out, errOut, code := f.runZn(wtDir, "design-record", id)
	rec := strings.TrimSpace(out)
	if code != 0 || !hex12Re.MatchString(rec) {
		f.t.Fatalf("design-record %s failed (%d): out=%q err=%q", id, code, out, errOut)
	}
	var body string
	if verdict == "approve" {
		body = fmt.Sprintf("# Review\n\n## Findings\nnone\n\nDesign record: %s\nVerdict: approve\n", rec)
	} else {
		body = fmt.Sprintf("# Review\n\n### F1 [high] Needs change\n\nDesign record: %s\nVerdict: changes\n", rec)
	}
	f.write(f.record, body, 0o644)
	return rec
}

// AC1: Scope-decision reopen (design: ready -> design: draft without rework.md) rebases to round 4 of 6
// as round 1 of the new epoch, preserves legacy reviews, and allows c0161-compliant approval.
func TestD0855AC1_ScopeReopenRebasesToRoundFourAndPrepares(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0010"
	seedThreeLegacyReviews(f, id, "ready", "prepared-alpha-beta-gamma")
	f.pushMain("tracker: prep " + id)

	// Reopen via scope decision (design: ready -> design: draft, no rework.md).
	f.write(filepath.Join(f.issueDir(id), id+".md"), issueDoc(id, "draft", "new-god-view-rework"), 0o644)
	f.pushMain("tracker: reopen " + id + " scope change")

	// zn rounds must report round 4 of at most 6 (not settled at round 3).
	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "round 4 of at most 6") {
		t.Fatalf("rounds %s = (%d, %q, %q), want 'round 4 of at most 6'", id, code, out, errOut)
	}

	// Dispatch design review round 4 in a prep worktree.
	f.addPrepWorktree()
	writeDesignRecordReview(f, f.wt, id, "approve")
	out, errOut, code = f.runZn(f.wt, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
	if code != 0 || !strings.Contains(out+errOut, "design-review-004.md") {
		t.Fatalf("dispatch zz-review %s = (%d, %q, %q), want design-review-004.md", id, code, out, errOut)
	}
	if args := f.lastArgs(); strings.Contains(args, "design-review-003.md") || strings.Contains(args, "This is round 4, not round 1") {
		t.Fatalf("round 4 prompt treated as continuation of pre-reopen epoch:\n%s", args)
	}
	for n := 1; n <= 3; n++ {
		if _, err := os.Stat(filepath.Join(f.wtIssueDir(id), fmt.Sprintf("design-review-%03d.md", n))); err != nil {
			t.Fatalf("legacy design-review-%03d.md missing after reopen review: %v", n, err)
		}
	}
	// c0161 accepts prepared status once design-review-004.md approves with Design record: <hash>.
	if out, errOut, code := f.runZn(f.wt, "status", id, "preparing"); code != 0 {
		t.Fatalf("status %s preparing failed (%d): %s\n%s", id, code, out, errOut)
	}
	f.write(filepath.Join(f.wtIssueDir(id), id+".md"), issueDoc(id, "ready", "preparing-alpha-beta-gamma"), 0o644)
	if out, errOut, code := f.runZn(f.wt, "status", id, "prepared"); code != 0 {
		t.Fatalf("status %s prepared after approving round 4 failed (%d): %s\n%s", id, code, out, errOut)
	}
}

// AC2: Un-reopened risky issue with 3 design reviews and design: draft stays capped at round 3.
func TestD0855AC2_UnreopenedTicketStopsAtRoundThree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0020"
	seedThreeLegacyReviews(f, id, "draft", "new-alpha-beta-gamma")
	f.write(filepath.Join(f.issueDir(id), id+".md"), issueDocWithRuledCap(id, "draft", "new-alpha-beta-gamma", 3), 0o644)
	f.write(filepath.Join(f.issueDir(id), "design-refute-003.md"), nonFixedRefute(3), 0o644)
	f.pushMain("tracker: draft " + id + " with 3 reviews never ready")

	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "settled at the maximum (round 3 of 3)") {
		t.Fatalf("rounds %s = (%d, %q, %q), want settled at round 3 of 3", id, code, out, errOut)
	}

	f.addPrepWorktree()
	writeDesignRecordReview(f, f.wt, id, "approve")
	out, errOut, code = f.runZn(f.wt, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
	if code == 0 {
		t.Fatalf("expected un-reopened %s to refuse round 4, got ok: %s", id, out)
	}
	if f.callCount() != 0 {
		t.Fatalf("refused round 4 invoked CLI %d time(s)", f.callCount())
	}
}

// AC3: Epoch stays pinned to the reopen commit (caps at round 6) and a second reopen rebases to round 7 of 9.
func TestD0855AC3_EpochPinnedAndSecondReopenRebases(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0030"
	seedThreeLegacyReviews(f, id, "ready", "prepared-alpha-beta-gamma")
	f.pushMain("tracker: prep " + id)
	f.write(filepath.Join(f.issueDir(id), id+".md"), issueDoc(id, "draft", "new-god-view-rework"), 0o644)
	f.pushMain("tracker: reopen " + id + " epoch 2")

	// Commit rounds 4, 5, 6 as changes+answered with design: draft (no new reopen).
	for n := 4; n <= 6; n++ {
		f.write(filepath.Join(f.issueDir(id), fmt.Sprintf("design-review-%03d.md", n)), legacyReview(n, "changes"), 0o644)
		f.write(filepath.Join(f.issueDir(id), fmt.Sprintf("design-refute-%03d.md", n)), nonFixedRefute(n), 0o644)
		if n == 6 {
			f.write(filepath.Join(f.issueDir(id), id+".md"), issueDocWithRuledCap(id, "draft", "new-god-view-rework", 6), 0o644)
		}
		f.pushMain(fmt.Sprintf("tracker: %s round %d", id, n))
		if n == 4 {
			out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
			if code != 0 || !strings.Contains(out, "run design review round 5 of at most 6") {
				t.Fatalf("after round 4, rounds %s = (%d, %q, %q), want round 5 of at most 6", id, code, out, errOut)
			}
		}
	}

	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "settled at the maximum (round 6 of 6)") {
		t.Fatalf("after round 6, rounds %s = (%d, %q, %q), want settled at round 6 of 6", id, code, out, errOut)
	}

	// Second reopen after round 6 was prepared.
	f.write(filepath.Join(f.issueDir(id), id+".md"), issueDoc(id, "ready", "prepared-second-pass"), 0o644)
	f.pushMain("tracker: prep " + id + " epoch 2")
	f.write(filepath.Join(f.issueDir(id), id+".md"), issueDoc(id, "draft", "new-third-rework"), 0o644)
	f.pushMain("tracker: reopen " + id + " epoch 3")

	out, errOut, code = f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "round 7 of at most 9") {
		t.Fatalf("after second reopen, rounds %s = (%d, %q, %q), want round 7 of at most 9", id, code, out, errOut)
	}
}

// AC4: rework.md design-stage reopen shares the same pinned epoch (stops at 6 of 6 instead of sliding)
// while c0161 keeps rejecting design-review-003.md without a Design record hash.
func TestD0855AC4_ReworkEpochPinnedAndC0161Strict(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0040"
	seedThreeLegacyReviews(f, id, "draft", "new-alpha-beta-gamma")
	rw := "# rework\n\n## W1 (design, 2026-12-20T00:00:00Z)\n- guess: none\n- rejected: " + strings.Repeat("a", 64) + "\n- owner: Redesign after review.\n"
	f.write(filepath.Join(f.issueDir(id), "rework.md"), rw, 0o644)
	f.pushMain("tracker: rework " + id + " design W1")

	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "round 4 of at most 6") {
		t.Fatalf("rework W1 rounds %s = (%d, %q, %q), want round 4 of at most 6", id, code, out, errOut)
	}

	// Commit rounds 4, 5, 6 with design: draft and no W2 -> epoch stays pinned, caps at 6 of 6.
	for n := 4; n <= 6; n++ {
		f.write(filepath.Join(f.issueDir(id), fmt.Sprintf("design-review-%03d.md", n)), legacyReview(n, "changes"), 0o644)
		f.write(filepath.Join(f.issueDir(id), fmt.Sprintf("design-refute-%03d.md", n)), nonFixedRefute(n), 0o644)
		if n == 6 {
			f.write(filepath.Join(f.issueDir(id), id+".md"), issueDocWithRuledCap(id, "draft", "new-alpha-beta-gamma", 6), 0o644)
		}
		f.pushMain(fmt.Sprintf("tracker: %s rework round %d", id, n))
	}

	out, errOut, code = f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "settled at the maximum (round 6 of 6)") {
		t.Fatalf("after 3 rework rounds, rounds %s = (%d, %q, %q), want settled at round 6 of 6", id, code, out, errOut)
	}

	// c0161 still refuses prepared status when the newest review lacks Design record: <hash>.
	f.addPrepWorktree()
	if out, errOut, code := f.runZn(f.wt, "status", id, "preparing"); code != 0 {
		t.Fatalf("status %s preparing failed (%d): %s\n%s", id, code, out, errOut)
	}
	f.write(filepath.Join(f.wtIssueDir(id), id+".md"), issueDocWithRuledCap(id, "ready", "preparing-alpha-beta-gamma", 6), 0o644)
	f.write(filepath.Join(f.wtIssueDir(id), "design-review-006.md"), legacyReview(6, "approve"), 0o644)
	if out, errOut, code := f.runZn(f.wt, "status", id, "prepared"); code == 0 || !strings.Contains(out+errOut, "Design record:") {
		t.Fatalf("expected c0161 to refuse prepared %s without Design record, got (%d, %q, %q)", id, code, out, errOut)
	}
}
