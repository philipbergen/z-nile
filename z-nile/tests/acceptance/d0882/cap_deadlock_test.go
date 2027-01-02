package d0882_acceptance_test

// Black-box acceptance tests for d0882 (Design round cap deadlock).
// Runs only the compiled Go `zn` binary against throwaway temp repositories
// with bare local origins committing as @example.invalid.
// One top-level TestD0882ACn_ function per Checked criterion (AC1..AC5).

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
	hex64Re   = regexp.MustCompile(`contract ([0-9a-f]{64})`)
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
	for _, envKey := range []string{"D0882_TOP", "ZN_ROOT"} {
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
	if override := os.Getenv("D0882_ZN_BIN"); override != "" {
		return override
	}
	buildOnce.Do(func() {
		builtDir, buildErr = os.MkdirTemp("", "d0882-zn-*")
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
		"GIT_AUTHOR_NAME=d0882-test",
		"GIT_AUTHOR_EMAIL=d0882-test@example.invalid",
		"GIT_COMMITTER_NAME=d0882-test",
		"GIT_COMMITTER_EMAIL=d0882-test@example.invalid",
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
		wt:     filepath.Join(base, "main", ".worktree", "prep-cap"),
		gitBin: realGit(t),
		zn:     znBin(t),
		token:  filepath.Join(base, "agent-token"),
		calls:  filepath.Join(base, "cli-calls.log"),
		record: filepath.Join(base, "review-body.md"),
	}
	f.write(f.token, "tok-d0882\n", 0o600)
	f.write(filepath.Join(f.home, ".gitconfig"), "[user]\n\tname = d0882-test\n\temail = d0882-test@example.invalid\n", 0o644)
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
	f.write(filepath.Join(f.repo, ".cache", "bin", "claude"),
		"#!/bin/sh\n"+
			"echo \"called\" >> \""+f.calls+"\"\n"+
			"cat \""+f.record+"\" > \"${ZN_DISPATCH_DIR:-/tmp}/review.md\" 2>/dev/null || true\n"+
			"echo '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"done\",\"usage\":{\"input_tokens\":10,\"output_tokens\":5}}'\n",
		0o755)
	f.git(f.base, "init", "-q", "-b", "main", f.repo)
	f.git(f.repo, "config", "user.name", "d0882-test")
	f.git(f.repo, "config", "user.email", "d0882-test@example.invalid")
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

func (f *fixture) stageIssueDir(id string) string {
	return filepath.Join(f.repo, ".cache", "plumbing", id, filepath.FromSlash(zRoot), "issues", id)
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
	f.git(f.repo, "worktree", "add", "-q", "-b", "prep-cap", f.wt, "origin/main")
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

func (f *fixture) resetCalls() {
	_ = os.Remove(f.calls)
}

func issueDoc(id, risk, design, status, openHuman string) string {
	if openHuman == "" {
		openHuman = "none"
	}
	return fmt.Sprintf(`---
id: %s
type: feature
title: Cap deadlock fixture
slug: cap-deadlock-%s
raft: 
depends_on: []
emergent: false
design: %s
risk: %s
size: 50
created: 2026-12-31
idea: challenged
status: %s
---

# %s: Cap deadlock fixture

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

## Open to the human
%s
`, id, id, design, risk, status, id, openHuman)
}

func checkSh() string {
	return "#!/usr/bin/env bash\nsource \"$(git -C \"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd -P)\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: fixture\" true\nfinish\n"
}

func changesReview(n int) string {
	return fmt.Sprintf("# Review %03d\n\n### F1 [high] Finding %d\n\nVerdict: changes\n", n, n)
}

func fixedRefute(n int) string {
	return fmt.Sprintf("- F1: fixed in round %d; consequences: none\n", n)
}

func seedIssue(f *fixture, id, risk, design, status string) {
	dir := f.issueDir(id)
	f.write(filepath.Join(dir, id+".md"), issueDoc(id, risk, design, status, "none"), 0o644)
	f.write(filepath.Join(dir, "idea-review-001.md"), "# Idea review 001\n\nVerdict: approve\n", 0o644)
	f.write(filepath.Join(dir, "check.sh"), checkSh(), 0o755)
}

func writeReviewDraft(f *fixture, runDir, id, verdict string) string {
	out, errOut, code := f.runZn(runDir, "design-record", id)
	rec := strings.TrimSpace(out)
	if code != 0 || !hex12Re.MatchString(rec) {
		f.t.Fatalf("design-record %s failed (%d): out=%q err=%q", id, code, out, errOut)
	}
	var body string
	if verdict == "approve" {
		body = fmt.Sprintf("# Review\n\n## Findings\nnone\n\nDesign record: %s\nVerdict: approve\n", rec)
	} else {
		body = fmt.Sprintf("# Review\n\n### F1 [high] Still needs change\n\nDesign record: %s\nVerdict: changes\n", rec)
	}
	f.write(f.record, body, 0o644)
	return rec
}

func validExplainerHTML(id, hash string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="zn-contract" content="%s"><title>%s</title></head>
<body>
<section id="idea"><h2>The idea</h2><p>Plain summary.</p></section>
<section id="before"><h2>Before</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><rect x="10" y="10" width="80" height="40"/><text x="20" y="35">Before</text></svg></section>
<section id="changes"><h2>What changes where</h2><code class="path">z-nile/go/internal/cmd/query/rounds.go</code></section>
<section id="after"><h2>After</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><rect x="10" y="10" width="80" height="40"/><text x="20" y="35">After</text></svg></section>
<section id="choices"><h2>Choices</h2><div class="choice"><ul class="pros"><li>Bounded</li></ul><ul class="cons"><li>Extra check</li></ul></div></section>
</body></html>
`, hash, id)
}

// AC1: origin/main design: ready with >=1 unquoted design-review-NNN.md rebases minRound once
// past mainRef's reviews; once a Design record:-quoted review lands on origin/main, minRound stays 1.
func TestD0882AC1_LegacyReadyRebasesOnceForDesignRecord(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0010"
	seedIssue(f, id, "risky", "ready", "prepared-alpha-beta-gamma")
	for n := 1; n <= 3; n++ {
		v := "changes"
		if n == 3 {
			v = "approve"
		}
		f.write(filepath.Join(f.issueDir(id), fmt.Sprintf("design-review-%03d.md", n)),
			fmt.Sprintf("# Review %03d\n\nVerdict: %s\n", n, v), 0o644)
	}
	f.pushMain("tracker: legacy ready " + id + " with 3 unquoted reviews")

	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "round 4 of at most 6") {
		t.Fatalf("legacy ready rounds = (%d, %q, %q), want round 4 of at most 6", code, out, errOut)
	}

	f.addPrepWorktree()
	rec := writeReviewDraft(f, f.wt, id, "approve")
	out, errOut, code = f.runZn(f.wt, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
	if code != 0 || !strings.Contains(out+errOut, "design-review-004.md") {
		t.Fatalf("dispatch zz-review %s = (%d, %q, %q), want design-review-004.md", id, code, out, errOut)
	}
	if out, errOut, code := f.runZn(f.wt, "status", id, "preparing"); code != 0 {
		t.Fatalf("status preparing failed (%d): %s\n%s", code, out, errOut)
	}
	if out, errOut, code := f.runZn(f.wt, "status", id, "prepared"); code != 0 {
		t.Fatalf("status prepared after round 4 approval failed (%d): %s\n%s", code, out, errOut)
	}

	// Commit round 4 (with Design record:) onto origin/main with design: ready -> no second rebase.
	f.write(filepath.Join(f.issueDir(id), "design-review-004.md"),
		fmt.Sprintf("# Review 004\n\n## Findings\nnone\n\nDesign record: %s\nVerdict: approve\n", rec), 0o644)
	f.pushMain("tracker: land quoted review 004 for " + id)

	out, errOut, code = f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "settled at round 4") {
		t.Fatalf("after quoted review lands, rounds = (%d, %q, %q), want settled at round 4", code, out, errOut)
	}
}

// AC2: Staged issue hitting epoch cap N with Verdict: changes, all-fixed refute, and passing
// check-design, explain (when present), and decision check (when present) gets round N+1.
func TestD0882AC2_StagedCapFixedOnlyGrantsVerificationRound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0020"
	seedIssue(f, id, "normal", "draft", "new-alpha-beta-gamma")
	f.pushMain("tracker: new " + id)

	if out, errOut, code := f.runZn(f.repo, "status", id, "preparing"); code != 0 {
		t.Fatalf("status preparing failed (%d): %s\n%s", code, out, errOut)
	}
	if out, errOut, code := f.runZn(f.repo, "stage", id, "--kind", "prep"); code != 0 {
		t.Fatalf("stage %s failed (%d): %s\n%s", id, code, out, errOut)
	}
	stageDir := f.stageIssueDir(id)
	for n := 1; n <= 2; n++ {
		f.write(filepath.Join(stageDir, fmt.Sprintf("design-review-%03d.md", n)), changesReview(n), 0o644)
		f.write(filepath.Join(stageDir, fmt.Sprintf("design-refute-%03d.md", n)), fixedRefute(n), 0o644)
	}
	f.write(filepath.Join(stageDir, "decisions.md"), "# decisions\n\nNo interesting choices.\n", 0o644)
	// Write a valid explainer.html matching the staged contract hash.
	exOut, _, _ := f.runZn(f.repo, "explain", id)
	if m := hex64Re.FindStringSubmatch(exOut); m != nil {
		f.write(filepath.Join(stageDir, "explainer.html"), validExplainerHTML(id, m[1]), 0o644)
	}

	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "round 3 of at most 3") {
		t.Fatalf("staged cap rounds = (%d, %q, %q), want round 3 of at most 3", code, out, errOut)
	}

	writeReviewDraft(f, f.repo, id, "approve")
	out, errOut, code = f.runZn(f.repo, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
	if code != 0 || !strings.Contains(out+errOut, "design-review-003.md") {
		t.Fatalf("dispatch verification round 3 = (%d, %q, %q), want design-review-003.md", code, out, errOut)
	}

	f.write(filepath.Join(stageDir, id+".md"), issueDoc(id, "normal", "ready", "preparing-alpha-beta-gamma", "none"), 0o644)
	if out, errOut, code := f.runZn(f.repo, "status", id, "prepared"); code != 0 {
		t.Fatalf("status prepared after approving round 3 failed (%d): %s\n%s", code, out, errOut)
	}
}

// AC3: Reopen epoch closes immediately after round N+1: if round N+1 says Verdict: changes,
// round N+2 is refused without invoking CLI and validateLatestRound keeps refusing prepared.
func TestD0882AC3_EpochClosesImmediatelyAfterVerificationRound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0030"
	seedIssue(f, id, "normal", "draft", "new-alpha-beta-gamma")
	f.pushMain("tracker: new " + id)

	if out, errOut, code := f.runZn(f.repo, "status", id, "preparing"); code != 0 {
		t.Fatalf("status preparing failed (%d): %s\n%s", code, out, errOut)
	}
	if out, errOut, code := f.runZn(f.repo, "stage", id, "--kind", "prep"); code != 0 {
		t.Fatalf("stage %s failed (%d): %s\n%s", id, code, out, errOut)
	}
	stageDir := f.stageIssueDir(id)
	for n := 1; n <= 2; n++ {
		f.write(filepath.Join(stageDir, fmt.Sprintf("design-review-%03d.md", n)), changesReview(n), 0o644)
		f.write(filepath.Join(stageDir, fmt.Sprintf("design-refute-%03d.md", n)), fixedRefute(n), 0o644)
	}

	// Round 3 (N+1) runs and returns Verdict: changes.
	writeReviewDraft(f, f.repo, id, "changes")
	if out, errOut, code := f.runZn(f.repo, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design"); code != 0 {
		t.Fatalf("verification round 3 failed (%d): %s\n%s", code, out, errOut)
	}
	// Even after marking round 3's finding fixed, round 4 (N+2) must be refused without invoking CLI.
	f.write(filepath.Join(stageDir, "design-refute-003.md"), fixedRefute(3), 0o644)
	f.resetCalls()
	writeReviewDraft(f, f.repo, id, "approve")
	out, errOut, code := f.runZn(f.repo, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
	if code == 0 {
		t.Fatalf("expected round 4 (N+2) to be refused, got ok: %s", out)
	}
	if f.callCount() != 0 {
		t.Fatalf("refused round 4 invoked CLI %d time(s)", f.callCount())
	}

	// validateLatestRound still refuses prepared while latest review says Verdict: changes.
	f.write(filepath.Join(stageDir, id+".md"), issueDoc(id, "normal", "ready", "preparing-alpha-beta-gamma", "none"), 0o644)
	out, errOut, code = f.runZn(f.repo, "status", id, "prepared")
	if code == 0 || !strings.Contains(out+errOut, "Verdict: changes") {
		t.Fatalf("expected status prepared to refuse Verdict: changes, got (%d, %q, %q)", code, out, errOut)
	}
}

// AC4: At cap N, verification round N+1 is refused without invoking CLI when refute is non-fixed,
// an open human question exists, or check-design / explain / decision check fails.
func TestD0882AC4_CapVerificationRefusedWhenRefuteOrChecksFail(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0040"
	seedIssue(f, id, "normal", "draft", "new-alpha-beta-gamma")
	f.pushMain("tracker: new " + id)

	if out, errOut, code := f.runZn(f.repo, "status", id, "preparing"); code != 0 {
		t.Fatalf("status preparing failed (%d): %s\n%s", code, out, errOut)
	}
	if out, errOut, code := f.runZn(f.repo, "stage", id, "--kind", "prep"); code != 0 {
		t.Fatalf("stage %s failed (%d): %s\n%s", id, code, out, errOut)
	}
	stageDir := f.stageIssueDir(id)
	f.write(filepath.Join(stageDir, "design-review-001.md"), changesReview(1), 0o644)
	f.write(filepath.Join(stageDir, "design-refute-001.md"), fixedRefute(1), 0o644)
	f.write(filepath.Join(stageDir, "design-review-002.md"), changesReview(2), 0o644)

	assertRefused := func(label string) {
		t.Helper()
		f.resetCalls()
		writeReviewDraft(f, f.repo, id, "approve")
		out, errOut, code := f.runZn(f.repo, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
		if code == 0 {
			t.Fatalf("%s: expected round 3 refusal, got ok: %s\n%s", label, out, errOut)
		}
		if f.callCount() != 0 {
			t.Fatalf("%s: refused round 3 invoked CLI %d time(s)", label, f.callCount())
		}
	}

	// (a) Refuted finding (even when ruled under ## Open to the human).
	f.write(filepath.Join(stageDir, "design-refute-002.md"), "- F1: refuted: not applicable\n", 0o644)
	f.write(filepath.Join(stageDir, id+".md"), issueDoc(id, "normal", "draft", "preparing-alpha-beta-gamma",
		"- design-review-002 F1: finding. Ruled (user, 2026-12-31): keep"), 0o644)
	assertRefused("refuted finding")

	// (b) All-fixed refute, but unruled open human bullet.
	f.write(filepath.Join(stageDir, "design-refute-002.md"), fixedRefute(2), 0o644)
	f.write(filepath.Join(stageDir, id+".md"), issueDoc(id, "normal", "draft", "preparing-alpha-beta-gamma",
		"- F9: unruled question"), 0o644)
	assertRefused("unruled open human bullet")

	// (c) All-fixed refute, no open bullets, but invalid decisions.md.
	f.write(filepath.Join(stageDir, id+".md"), issueDoc(id, "normal", "draft", "preparing-alpha-beta-gamma", "none"), 0o644)
	f.write(filepath.Join(stageDir, "decisions.md"), "malformed decisions content\n", 0o644)
	assertRefused("invalid decisions.md")
	_ = os.Remove(filepath.Join(stageDir, "decisions.md"))

	// (d) Invalid explainer.html (stale contract hash).
	f.write(filepath.Join(stageDir, "explainer.html"), validExplainerHTML(id, strings.Repeat("0", 64)), 0o644)
	assertRefused("stale explainer.html")
	_ = os.Remove(filepath.Join(stageDir, "explainer.html"))

	// (e) Failing check-design (missing AC1 in check.sh).
	f.write(filepath.Join(stageDir, "check.sh"), "#!/usr/bin/env bash\nfinish\n", 0o755)
	assertRefused("failing check-design")
}

// AC5: Unmerged edits in a worktree or .cache/plumbing/<id>/ (rework.md, design: draft, or
// stripping Design record: from committed reviews) never change minRound or create a reopen epoch.
func TestD0882AC5_UnmergedStageOrWorktreeEditsNeverResetMinRound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const id = "f0050"
	seedIssue(f, id, "normal", "ready", "prepared-alpha-beta-gamma")
	f.write(filepath.Join(f.issueDir(id), "design-review-001.md"),
		"# Review 001\n\n## Findings\nnone\n\nDesign record: 0123456789ab\nVerdict: approve\n", 0o644)
	f.pushMain("tracker: ready " + id + " with quoted review 001")

	if out, errOut, code := f.runZn(f.repo, "status", id, "preparing"); code != 0 {
		t.Fatalf("status preparing failed (%d): %s\n%s", code, out, errOut)
	}
	if out, errOut, code := f.runZn(f.repo, "stage", id, "--kind", "prep"); code != 0 {
		t.Fatalf("stage %s failed (%d): %s\n%s", id, code, out, errOut)
	}
	stageDir := f.stageIssueDir(id)
	// Attempt to self-reset epoch via unmerged stage edits.
	f.write(filepath.Join(stageDir, id+".md"), issueDoc(id, "normal", "draft", "preparing-alpha-beta-gamma", "none"), 0o644)
	f.write(filepath.Join(stageDir, "rework.md"),
		"# rework\n\n## W1 (design, 2026-12-31T00:00:00Z)\n- guess: none\n- rejected: "+strings.Repeat("a", 64)+"\n- owner: Fake local rework.\n", 0o644)
	f.write(filepath.Join(stageDir, "design-review-001.md"), "# Review 001\n\nVerdict: approve\n", 0o644)

	out, errOut, code := f.runZn(f.repo, "rounds", id, "--kind", "design")
	if code != 0 || !strings.Contains(out, "settled at round 1") {
		t.Fatalf("unmerged stage edits must not rebase minRound: got (%d, %q, %q)", code, out, errOut)
	}
	f.resetCalls()
	writeReviewDraft(f, f.repo, id, "approve")
	out, errOut, code = f.runZn(f.repo, "dispatch", "zz-review", id, "--cli", "claude", "--mode", "design")
	if code == 0 {
		t.Fatalf("expected unmerged stage edits to stay refused, got ok: %s", out)
	}
	if f.callCount() != 0 {
		t.Fatalf("refused self-reset invoked CLI %d time(s)", f.callCount())
	}
}
