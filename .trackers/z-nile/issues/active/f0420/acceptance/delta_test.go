package f0420_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testRoot = ".trackers/z-nile"

// cmdRes holds the captured output and exit code of one command execution.
type cmdRes struct {
	stdout string
	stderr string
	code   int
}

// resolveRealGit returns the first executable git on env's PATH outside z-nile/bin.
func resolveRealGit(t *testing.T, env []string) string {
	t.Helper()
	rawPath := os.Getenv("PATH")
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			rawPath = strings.TrimPrefix(kv, "PATH=")
			break
		}
	}
	for _, dir := range filepath.SplitList(rawPath) {
		slash := filepath.ToSlash(filepath.Clean(dir))
		if dir == "" || strings.HasSuffix(slash, "/z-nile/bin") || slash == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("no git executable found on PATH outside z-nile/bin")
	return ""
}

// runCmd executes name with args in dir and env, returning captured output without failing the test.
func runCmd(t *testing.T, dir string, env []string, name string, args ...string) cmdRes {
	t.Helper()
	if name == "git" {
		name = resolveRealGit(t, env)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v failed: %v", name, args, err)
		}
	}
	return cmdRes{stdout: outBuf.String(), stderr: errBuf.String(), code: code}
}

func znPath(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("F0420_ZN"); p != "" {
		return p
	}
	t.Fatal("F0420_ZN must point to the zn binary under test")
	return ""
}

func mustRun(t *testing.T, dir string, env []string, name string, args ...string) cmdRes {
	t.Helper()
	res := runCmd(t, dir, env, name, args...)
	if res.code != 0 {
		t.Fatalf("%s %v exited %d\nstdout:\n%s\nstderr:\n%s", name, args, res.code, res.stdout, res.stderr)
	}
	return res
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func fixtureEnv(baseEnv []string, extra ...string) []string {
	out := make([]string, 0, len(baseEnv)+len(extra)+5)
	for _, kv := range baseEnv {
		if strings.HasPrefix(kv, "PATH=") {
			rawPath := strings.TrimPrefix(kv, "PATH=")
			parts := make([]string, 0)
			for _, p := range filepath.SplitList(rawPath) {
				slash := filepath.ToSlash(filepath.Clean(p))
				if p != "" && !strings.HasSuffix(slash, "/z-nile/bin") && slash != "z-nile/bin" {
					parts = append(parts, p)
				}
			}
			out = append(out, "PATH="+strings.Join(parts, string(os.PathListSeparator)))
			continue
		}
		if strings.HasPrefix(kv, "ZN_DISPATCH=") ||
			strings.HasPrefix(kv, "ZN_PUBLISH_BROKER=") ||
			strings.HasPrefix(kv, "ZN_PUBLISH_TOKEN=") ||
			strings.HasPrefix(kv, "ZN_PUBLISH_RUN=") ||
			strings.HasPrefix(kv, "ZN_STAGE_DIR=") ||
			strings.HasPrefix(kv, "ZN_ACTOR=") ||
			strings.HasPrefix(kv, "ZN_VIA=") ||
			strings.HasPrefix(kv, "ZN_LIVE=") ||
			strings.HasPrefix(kv, "ZN_LIVE_BIN=") ||
			strings.HasPrefix(kv, "ZN_LIVE_DIR=") ||
			strings.HasPrefix(kv, "ZN_CLI=") ||
			strings.HasPrefix(kv, "ZN_WORKER=") ||
			strings.HasPrefix(kv, "ZN_WORKER_PID=") ||
			strings.HasPrefix(kv, "ZN_HOST=") ||
			strings.HasPrefix(kv, "ZN_ACCOUNT=") ||
			strings.HasPrefix(kv, "CLAUDECODE=") ||
			strings.HasPrefix(kv, "ANTIGRAVITY_AGENT=") ||
			strings.HasPrefix(kv, "AI_AGENT=") ||
			strings.HasPrefix(kv, "GIT_DIR=") ||
			strings.HasPrefix(kv, "GIT_WORK_TREE=") ||
			strings.HasPrefix(kv, "GIT_INDEX_FILE=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"GIT_AUTHOR_NAME=Tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=Tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
		"ZN_LIVE=off",
	)
	out = append(out, extra...)
	return out
}

type fx struct {
	root   string
	origin string
	main   string
	zn     string
	env    []string
}

func newFixture(t *testing.T) *fx {
	t.Helper()
	dir := t.TempDir()
	origin := filepath.Join(dir, "origin.git")
	mainDir := filepath.Join(dir, "main")
	env := fixtureEnv(os.Environ())
	mustRun(t, dir, env, "git", "init", "--bare", "-b", "main", origin)
	mustRun(t, dir, env, "git", "clone", origin, mainDir)
	mustRun(t, mainDir, env, "git", "checkout", "-b", "main")
	writeFile(t, filepath.Join(mainDir, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, testRoot, "tributaries.toml"), "[[tributary]]\nname = \"pipeline\"\npurpose = \"pipeline work\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, ".trackers", "next"), "issue 100 alpha-bravo-charlie\nraft 100 delta-echo-foxtrot\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\nmutants = \"suspended\"\nlessons_harvest = \"suspended\"\npre_code_approval = \"off\"\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile", "templates", "raft", "doc.md"), "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ndesign: draft\ncreated: {{DATE}}\nstatus: new-alpha-bravo-charlie\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n<!-- theme -->\n\n## Order & dependencies\n<!-- order -->\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile", "templates", "raft", "check.sh"), "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\n", 0o755)
	writeFile(t, filepath.Join(mainDir, "z-nile", "templates", "prompt.md"), "# {{ID}}\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "base.txt"), "base\n", 0o644)
	writeFile(t, filepath.Join(mainDir, "z-nile", "check.sh"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	if wd, err := os.Getwd(); err == nil {
		for d := wd; ; d = filepath.Dir(d) {
			src := filepath.Join(d, "z-nile", "lib", "fence.sh")
			if raw, rerr := os.ReadFile(src); rerr == nil {
				writeFile(t, filepath.Join(mainDir, "z-nile", "lib", "fence.sh"), string(raw), 0o755)
				if gp, gerr := os.ReadFile(filepath.Join(d, "z-nile", "lib", "gitpath.sh")); gerr == nil {
					writeFile(t, filepath.Join(mainDir, "z-nile", "lib", "gitpath.sh"), string(gp), 0o644)
				}
				break
			}
			if d == filepath.Dir(d) {
				break
			}
		}
	}
	mustRun(t, mainDir, env, "git", "config", "user.name", "Tester")
	mustRun(t, mainDir, env, "git", "config", "user.email", "tester@example.invalid")
	mustRun(t, mainDir, env, "git", "add", "-A")
	mustRun(t, mainDir, env, "git", "commit", "-m", "seed")
	mustRun(t, mainDir, env, "git", "push", "-u", "origin", "main")
	return &fx{root: dir, origin: origin, main: mainDir, zn: znPath(t), env: env}
}

func (f *fx) commitAll(t *testing.T, msg string) {
	t.Helper()
	mustRun(t, f.main, f.env, "git", "add", "-A")
	mustRun(t, f.main, f.env, "git", "commit", "-m", msg)
	mustRun(t, f.main, f.env, "git", "push", "origin", "main")
}

func (f *fx) addIssue(t *testing.T, id, typ, title, raft, deps, trib, touched, status, design, risk string) {
	t.Helper()
	if status == "" {
		status = "prepared-alpha-bravo-charlie"
	}
	if design == "" {
		design = "ready"
	}
	if risk == "" {
		risk = "normal"
	}
	doc := fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
raft: %s
depends_on: [%s]
tributary: %s
design: %s
risk: %s
size: 50
created: 2026-12-24
idea: challenged
status: %s
---

# %s: %s

## Problem
- problem

## Non-goals
- none

## Solution
- solution

## Steelman
Simpler: direct implementation.

## Design
design text

### Touched modules
%s

## Unknowns & experiments
none

## Regression guard
Overrides: none

## Test plan
- check.sh :: AC1 -> AC1
Mutants: mutants.md

## Acceptance criteria
### Checked
- AC1: works

### Judged
none

### Observed
none
`, id, typ, title, id, raft, deps, trib, design, risk, status, id, title, touched)
	sub := "issues/" + id
	if strings.HasPrefix(status, "active") {
		sub = "issues/active/" + id
	}
	writeFile(t, filepath.Join(f.main, testRoot, sub, id+".md"), doc, 0o644)
	writeFile(t, filepath.Join(f.main, testRoot, sub, "check.sh"), "#!/usr/bin/env bash\ncheck() { shift; \"$@\"; }\ncheck \"AC1: works\" true\n", 0o755)
	// Seed an approving idea review so `new` issues are genuinely draftable (not blocked on IdeaDesignRefusal).
	writeFile(t, filepath.Join(f.main, testRoot, sub, "idea-review-001.md"), "# Idea Review 001\n\nVerdict: approve\n", 0o644)
}

func (f *fx) addRaft(t *testing.T, id, typ, title string, issues []string, active bool, status string) {
	t.Helper()
	if status == "" {
		if active {
			status = "active-alpha-bravo-charlie"
		} else {
			status = "prepared-alpha-bravo-charlie"
		}
	}
	sub := "rafts/" + id
	if active {
		sub = "rafts/active/" + id
	}
	doc := fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
issues: [%s]
design: ready
created: 2026-12-24
status: %s
---

# %s: %s

## Theme
theme

## Order & dependencies
%s
`, id, typ, title, id, strings.Join(issues, ", "), status, id, title, strings.Join(issues, " -> "))
	writeFile(t, filepath.Join(f.main, testRoot, sub, id+".md"), doc, 0o644)
	writeFile(t, filepath.Join(f.main, testRoot, sub, "check.sh"), "#!/usr/bin/env bash\ncheck() { shift; \"$@\"; }\ncheck \"RC1: ok\" true\n", 0o755)
}

func (f *fx) makeFinishedLayer(t *testing.T, raftID string, pos int, issueID, title, fileName, content string) string {
	t.Helper()
	branch := fmt.Sprintf("%s/%d/%s", raftID, pos, issueID)
	wt := filepath.Join(f.root, fmt.Sprintf("wt-%s-%d", raftID, pos))
	mustRun(t, f.main, f.env, "git", "worktree", "add", "-b", branch, wt, "origin/main")
	writeFile(t, filepath.Join(wt, fileName), content, 0o644)
	mustRun(t, wt, f.env, "git", "add", fileName)
	mustRun(t, wt, f.env, "git", "commit", "-m", fmt.Sprintf("%s: %s", issueID, title))
	mustRun(t, wt, f.env, "git", "push", "-u", "origin", branch)
	return strings.TrimSpace(mustRun(t, wt, f.env, "git", "rev-parse", "HEAD").stdout)
}

func TestAC1_ClosureOnlyBundling(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Dep issue", "", "", "pipeline", "- `z-nile/go/internal/a.go`", "prepared-a-b-c", "ready", "easy")
	f.addIssue(t, "f0020", "feature", "Target issue", "", "f0010", "pipeline", "- `z-nile/go/internal/a.go`", "prepared-d-e-f", "ready", "easy")
	f.addIssue(t, "f0030", "feature", "Unrelated issue", "R0010", "", "pipeline", "- `z-nile/go/internal/a.go`", "prepared-g-h-i", "ready", "easy")
	f.addRaft(t, "R0010", "feature", "Unrelated raft", []string{"f0030"}, false, "prepared-j-k-l")
	f.commitAll(t, "seed closure test")

	res := runCmd(t, f.main, f.env, f.zn, "raft-plan", "--closure", "f0020")
	if res.code != 0 {
		t.Fatalf("expected raft-plan --closure f0020 to exit 0, got %d\nstdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	if strings.Contains(res.stdout, "f0030") || strings.Contains(res.stdout, "R0010") {
		t.Fatalf("expected closure plan to exclude unrelated f0030/R0010, got:\n%s", res.stdout)
	}
	if !strings.Contains(res.stdout, "f0010") || !strings.Contains(res.stdout, "f0020") {
		t.Fatalf("expected closure plan to include f0010 and f0020, got:\n%s", res.stdout)
	}
	wn := runCmd(t, f.main, f.env, f.zn, "work", "next", "f0020")
	if wn.code != 0 || strings.Contains(wn.stdout, "f0030") || strings.Contains(wn.stdout, "R0010") {
		t.Fatalf("expected work next f0020 to exclude unrelated f0030/R0010, got code=%d:\n%s\n%s", wn.code, wn.stdout, wn.stderr)
	}
}

func TestAC2_MultiBaseReadyAndStart(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Base A", "R0010", "", "pipeline", "- `a.txt`", "active-a-b-c", "ready", "easy")
	f.addIssue(t, "f0020", "feature", "Base D", "R0020", "", "pipeline", "- `d.txt`", "active-d-e-f", "ready", "easy")
	f.addIssue(t, "f0030", "feature", "Top R", "R0030", "f0010, f0020", "pipeline", "- `r.txt`", "prepared-g-h-i", "ready", "easy")
	f.addRaft(t, "R0010", "feature", "Raft A", []string{"f0010"}, true, "active-a-b-c")
	f.addRaft(t, "R0020", "feature", "Raft D", []string{"f0020"}, true, "active-d-e-f")
	f.addRaft(t, "R0030", "feature", "Raft R", []string{"f0030"}, false, "prepared-g-h-i")
	f.commitAll(t, "seed multi-base test")
	tipA := f.makeFinishedLayer(t, "R0010", 1, "f0010", "Base A", "a.txt", "from A\n")
	tipD := f.makeFinishedLayer(t, "R0020", 1, "f0020", "Base D", "d.txt", "from D\n")

	res := runCmd(t, f.main, f.env, f.zn, "ready", "R0030", "--on", "R0010", "--on", "R0020")
	if res.code != 0 {
		t.Fatalf("expected ready --on R0010 --on R0020 to exit 0, got %d\nstdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	body := mustRun(t, f.main, f.env, "git", "log", "-1", "--format=%B", "origin/main").stdout
	if !strings.Contains(body, "On: R0010 R0020") {
		t.Fatalf("expected ready commit trailer 'On: R0010 R0020', got:\n%s", body)
	}
	wtR := filepath.Join(f.root, "wt-R0030")
	mustRun(t, f.main, f.env, "git", "worktree", "add", "--detach", wtR, "origin/main")
	mustRun(t, wtR, f.env, f.zn, "start", "R0030")
	mustRun(t, wtR, f.env, "git", "fetch", "-q", "origin")
	baseSHA := strings.TrimSpace(mustRun(t, wtR, f.env, "git", "rev-parse", "origin/R0030/base").stdout)
	if runCmd(t, wtR, f.env, "git", "merge-base", "--is-ancestor", tipA, baseSHA).code != 0 {
		t.Fatalf("expected R0030/base to descend from R0010 tip %s", tipA)
	}
	if runCmd(t, wtR, f.env, "git", "merge-base", "--is-ancestor", tipD, baseSHA).code != 0 {
		t.Fatalf("expected R0030/base to descend from R0020 tip %s", tipD)
	}
}

func TestAC3_MultiBaseConflictAndCapRefused(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Base A", "R0010", "", "pipeline", "- `shared.txt`", "active-a-b-c", "ready", "easy")
	f.addIssue(t, "f0020", "feature", "Base D", "R0020", "", "pipeline", "- `shared.txt`", "active-d-e-f", "ready", "easy")
	f.addIssue(t, "f0030", "feature", "Top R", "R0030", "f0010, f0020", "pipeline", "- `r.txt`", "prepared-g-h-i", "ready", "easy")
	f.addRaft(t, "R0010", "feature", "Raft A", []string{"f0010"}, true, "active-a-b-c")
	f.addRaft(t, "R0020", "feature", "Raft D", []string{"f0020"}, true, "active-d-e-f")
	f.addRaft(t, "R0030", "feature", "Raft R", []string{"f0030"}, false, "prepared-g-h-i")
	f.commitAll(t, "seed conflict test")
	f.makeFinishedLayer(t, "R0010", 1, "f0010", "Base A", "shared.txt", "line from A\n")
	f.makeFinishedLayer(t, "R0020", 1, "f0020", "Base D", "shared.txt", "line from D\n")

	before := strings.TrimSpace(mustRun(t, f.origin, f.env, "git", "rev-parse", "main").stdout)
	res := runCmd(t, f.main, f.env, f.zn, "ready", "R0030", "--on", "R0010", "--on", "R0020")
	if res.code == 0 {
		t.Fatalf("expected conflicting bases to be refused")
	}
	combined := res.stdout + res.stderr
	if !strings.Contains(combined, "R0010") || !strings.Contains(combined, "R0020") {
		t.Fatalf("expected conflict refusal to name R0010 and R0020, got:\n%s", combined)
	}
	after := strings.TrimSpace(mustRun(t, f.origin, f.env, "git", "rev-parse", "main").stdout)
	if after != before {
		t.Fatalf("expected origin/main unchanged (%s), got %s", before, after)
	}

	capRes := runCmd(t, f.main, f.env, f.zn, "ready", "R0030", "--on", "R0010", "--on", "R0020", "--on", "R0040", "--on", "R0050")
	if capRes.code == 0 || !strings.Contains(strings.ToLower(capRes.stdout+capRes.stderr), "at most 3") {
		t.Fatalf("expected >3 bases refusal mentioning 'at most 3', got code=%d:\n%s\n%s", capRes.code, capRes.stdout, capRes.stderr)
	}
}

func TestAC4_MultiBaseRestackAndDoneOrder(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Base A", "R0010", "", "pipeline", "- `a.txt`", "active-a-b-c", "ready", "easy")
	f.addIssue(t, "f0020", "feature", "Base D", "R0020", "", "pipeline", "- `d.txt`", "active-d-e-f", "ready", "easy")
	f.addIssue(t, "f0030", "feature", "Top R", "R0030", "f0010, f0020", "pipeline", "- `r.txt`", "prepared-g-h-i", "ready", "easy")
	f.addRaft(t, "R0010", "feature", "Raft A", []string{"f0010"}, true, "active-a-b-c")
	f.addRaft(t, "R0020", "feature", "Raft D", []string{"f0020"}, true, "active-d-e-f")
	f.addRaft(t, "R0030", "feature", "Raft R", []string{"f0030"}, false, "prepared-g-h-i")
	f.commitAll(t, "seed restack test")
	f.makeFinishedLayer(t, "R0010", 1, "f0010", "Base A", "a.txt", "v1\n")
	f.makeFinishedLayer(t, "R0020", 1, "f0020", "Base D", "d.txt", "d1\n")

	mustRun(t, f.main, f.env, f.zn, "ready", "R0030", "--on", "R0010", "--on", "R0020")
	wtR := filepath.Join(f.root, "wt-R0030")
	mustRun(t, f.main, f.env, "git", "worktree", "add", "--detach", wtR, "origin/main")
	mustRun(t, wtR, f.env, f.zn, "start", "R0030")
	writeFile(t, filepath.Join(wtR, "r.txt"), "r1\n", 0o644)
	mustRun(t, wtR, f.env, "git", "add", "r.txt")
	// Amend `tracker: start R0030` into a single finished layer commit (matching guardutil.Finished without running full-repo preflight).
	mustRun(t, wtR, f.env, "git", "commit", "--amend", "-m", "f0030: Top R")
	writeFile(t, filepath.Join(wtR, testRoot, "rafts/active/R0030/final-review-001.md"), "# Final Review 001\n\nVerdict: approve\n", 0o644)
	mustRun(t, wtR, f.env, "git", "add", "-A")
	mustRun(t, wtR, f.env, "git", "commit", "-m", "R0030: final review 001")
	mustRun(t, wtR, f.env, "git", "push", "--force-with-lease", "origin", "R0030/1/f0030")

	// Advance base A.
	wtA := filepath.Join(f.root, "wt-R0010-1")
	writeFile(t, filepath.Join(wtA, "a.txt"), "v2\n", 0o644)
	mustRun(t, wtA, f.env, "git", "add", "a.txt")
	mustRun(t, wtA, f.env, "git", "commit", "--amend", "-m", "f0010: Base A")
	mustRun(t, wtA, f.env, "git", "push", "--force-with-lease", "origin", "R0010/1/f0010")
	newTipA := strings.TrimSpace(mustRun(t, wtA, f.env, "git", "rev-parse", "HEAD").stdout)

	next := runCmd(t, f.main, f.env, f.zn, "work", "next", "R0030", "--one")
	if next.code != 0 || !strings.Contains(next.stdout, "restack") {
		t.Fatalf("expected work next R0030 --one to answer restack after base A moved, got code=%d:\n%s\n%s", next.code, next.stdout, next.stderr)
	}
	mustRun(t, wtR, f.env, f.zn, "restack", "R0030")
	mustRun(t, wtR, f.env, "git", "fetch", "-q", "origin")
	if runCmd(t, wtR, f.env, "git", "merge-base", "--is-ancestor", newTipA, "origin/R0030/1/f0030").code != 0 {
		t.Fatalf("expected restacked R0030 layer 1 to include updated base A tip %s", newTipA)
	}
	doneRes := runCmd(t, wtR, f.env, f.zn, "done", "R0030")
	if doneRes.code == 0 || !strings.Contains(doneRes.stdout+doneRes.stderr, "not landed") {
		t.Fatalf("expected done R0030 to refuse while bases unlanded, got code=%d:\n%s\n%s", doneRes.code, doneRes.stdout, doneRes.stderr)
	}
}

func TestAC5_CLINoneMechanicalOnly(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Needs design", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.addIssue(t, "f0020", "feature", "Ready easy", "", "", "pipeline", "- `b.txt`", "prepared-d-e-f", "ready", "easy")
	f.commitAll(t, "seed cli none test")

	res := runCmd(t, f.main, f.env, f.zn, "work", "next", "--cli", "none")
	if res.code != 0 {
		t.Fatalf("expected work next --cli none to exit 0, got %d\nstderr:\n%s", res.code, res.stderr)
	}
	if !strings.Contains(res.stdout, "f0020: ready") {
		t.Fatalf("expected --cli none to return mechanical ready for f0020, got:\n%s", res.stdout)
	}
	resOnlyDraft := runCmd(t, f.main, f.env, f.zn, "work", "next", "f0010", "--cli", "none")
	if resOnlyDraft.code != 0 {
		t.Fatalf("expected work next f0010 --cli none to exit 0, got %d\nstderr:\n%s", resOnlyDraft.code, resOnlyDraft.stderr)
	}
	for _, modelAct := range []string{": draft", ": rafting", ": implement", ": finish", ": review", ": trace", ": final-review"} {
		if strings.Contains(resOnlyDraft.stdout, modelAct) {
			t.Fatalf("--cli none returned model activity %q:\n%s", modelAct, resOnlyDraft.stdout)
		}
	}
}

func TestAC6_WorkReleaseRefusesDirtyAndUnpushed(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Active layer", "R0010", "", "pipeline", "- `a.txt`", "active-a-b-c", "ready", "easy")
	f.addRaft(t, "R0010", "feature", "Raft A", []string{"f0010"}, true, "active-a-b-c")
	f.commitAll(t, "seed release test")
	f.makeFinishedLayer(t, "R0010", 1, "f0010", "Active layer", "a.txt", "clean\n")
	wt := filepath.Join(f.root, "wt-R0010-1")

	writeFile(t, filepath.Join(wt, "a.txt"), "dirty\n", 0o644)
	dirty := runCmd(t, wt, f.env, f.zn, "work", "release", "R0010", "--back")
	if dirty.code == 0 || !strings.Contains(dirty.stdout+dirty.stderr, "a.txt") {
		t.Fatalf("expected work release to refuse dirty a.txt, got code=%d:\n%s\n%s", dirty.code, dirty.stdout, dirty.stderr)
	}

	mustRun(t, wt, f.env, "git", "add", "a.txt")
	mustRun(t, wt, f.env, "git", "commit", "-m", "unpushed change")
	unpushed := runCmd(t, wt, f.env, f.zn, "work", "release", "R0010")
	if unpushed.code == 0 || !strings.Contains(unpushed.stdout+unpushed.stderr, "unpushed") {
		t.Fatalf("expected work release to refuse unpushed commit, got code=%d:\n%s\n%s", unpushed.code, unpushed.stdout, unpushed.stderr)
	}

	mustRun(t, wt, f.env, "git", "push", "origin", "R0010/1/f0010")
	ok := runCmd(t, wt, f.env, f.zn, "work", "release", "R0010")
	if ok.code != 0 {
		t.Fatalf("expected work release to succeed once clean and pushed, got code=%d:\n%s\n%s", ok.code, ok.stdout, ok.stderr)
	}
}

func TestAC7_GateSlotsLimitPassedToClaim(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.main, ".models.toml"), "[workers]\ngate_slots = 3\n", 0o644)
	f.addIssue(t, "f0010", "feature", "Draft issue", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed gate_slots test")

	logFile := filepath.Join(f.root, "live.log")
	fakeBin := filepath.Join(f.root, "fake-znlive")
	script := fmt.Sprintf(`#!/usr/bin/env bash
echo "$*" >> %q
case "$1" in
  register) echo '{"ok":true,"worker":"fake-1@host","seq":1}' ;;
  beat) echo '{"ok":true,"seq":2}' ;;
  claims) echo '{"ok":true,"claims":[],"seq":3}' ;;
  claim)
    if [[ "$*" == *"--limit"* ]]; then
      echo '{"ok":false,"refused":"cap","why":"gate_slots limit reached","seq":4}'
      exit 1
    fi
    echo '{"ok":true,"seq":4}'
    ;;
  *) echo '{"ok":true,"seq":5}' ;;
esac
`, logFile)
	writeFile(t, fakeBin, script, 0o755)
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=12345")

	res := runCmd(t, f.main, env, f.zn, "work", "next", "--cli", "claude")
	if res.code != 0 {
		t.Fatalf("work next failed: %d\n%s\n%s", res.code, res.stdout, res.stderr)
	}
	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("expected fake znlive log: %v", err)
	}
	if !strings.Contains(string(raw), "claim") || !strings.Contains(string(raw), "--limit gate=3") {
		t.Fatalf("expected claim call to include --limit gate=3, got:\n%s", string(raw))
	}
	if !strings.Contains(res.stdout, "wait") {
		t.Fatalf("expected cap refusal to answer wait, got:\n%s", res.stdout)
	}
}

func TestAC8_LiveHolderAndSameModelPreference(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft A", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.addIssue(t, "f0020", "feature", "Draft B", "", "", "pipeline", "- `b.txt`", "new-d-e-f", "draft", "normal")
	f.commitAll(t, "seed live holder test")

	fakeBin := filepath.Join(f.root, "fake-znlive")
	script := `#!/usr/bin/env bash
case "$1" in
  register) echo '{"ok":true,"worker":"w2-2@host","seq":1}' ;;
  beat) echo '{"ok":true,"seq":2}' ;;
  workers) echo '{"ok":true,"workers":[{"id":"w1-1@host","cli":"claude","state":"working"},{"id":"w2-2@host","cli":"claude","state":"idle"}],"seq":3}' ;;
  claims) echo '{"ok":true,"claims":[{"unit":"f0010","activity":"draft","worker":"w1-1@host"}],"seq":3}' ;;
  status) echo '{"ok":true,"workers":[{"id":"w1-1@host","cli":"claude","state":"working"}],"claims":[{"unit":"f0010","activity":"draft","worker":"w1-1@host"}],"seq":3}' ;;
  *) echo '{"ok":true,"seq":4}' ;;
esac
`
	writeFile(t, fakeBin, script, 0o755)
	env := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=22222")

	// Unnamed pick skips held f0010 and picks unheld f0020.
	pick := runCmd(t, f.main, env, f.zn, "work", "next", "--cli", "claude")
	if pick.code != 0 || !strings.Contains(pick.stdout, "f0020: draft") {
		t.Fatalf("expected unnamed work next to skip held f0010 and pick f0020, got code=%d:\n%s\n%s", pick.code, pick.stdout, pick.stderr)
	}
	// Named held unit waits and names holder w1-1@host.
	held := runCmd(t, f.main, env, f.zn, "work", "next", "f0010", "--cli", "claude")
	if held.code != 0 || !strings.Contains(held.stdout, "wait") || !strings.Contains(held.stdout, "w1-1@host") {
		t.Fatalf("expected named held unit to wait naming w1-1@host, got code=%d:\n%s\n%s", held.code, held.stdout, held.stderr)
	}
}

func TestAC9_WorkWaitTimeoutAndWake(t *testing.T) {
	f := newFixture(t)
	start := time.Now()
	res := runCmd(t, f.main, f.env, f.zn, "work", "wait", "--timeout", "1")
	elapsed := time.Since(start)
	if res.code != 75 {
		t.Fatalf("expected work wait --timeout 1 to exit 75, got %d\nstdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	if elapsed < 800*time.Millisecond || elapsed > 5*time.Second {
		t.Fatalf("expected work wait --timeout 1 duration in [0.8s, 5s], got %v", elapsed)
	}

	// Verify live wake returns exit 0 within 1.5s when an activity becomes free.
	f.addIssue(t, "f0010", "feature", "Draft wake", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed wake test")
	stateFile := filepath.Join(f.root, "wake-state")
	fakeBin := filepath.Join(f.root, "fake-znlive")
	script := fmt.Sprintf(`#!/usr/bin/env bash
case "$1" in
  register) echo '{"ok":true,"worker":"w-1@host","seq":1}' ;;
  beat) echo '{"ok":true,"seq":2}' ;;
  claims)
    if [[ ! -f %q ]]; then
      echo '{"ok":true,"claims":[{"unit":"f0010","activity":"draft","worker":"other-1@host"}],"seq":3}'
    else
      echo '{"ok":true,"claims":[],"seq":4}'
    fi
    ;;
  wait)
    sleep 0.2
    touch %q
    echo '{"ok":true,"seq":4,"event":{"kind":"released","unit":"f0010","worker":"other-1@host"}}'
    ;;
  *) echo '{"ok":true,"seq":5}' ;;
esac
`, stateFile, stateFile)
	writeFile(t, fakeBin, script, 0o755)
	envWake := fixtureEnv(os.Environ(), "ZN_LIVE=on", "ZN_LIVE_BIN="+fakeBin, "ZN_CLI=claude", "ZN_WORKER_PID=33333")
	t0 := time.Now()
	woke := runCmd(t, f.main, envWake, f.zn, "work", "wait", "f0010", "--cli", "claude", "--timeout", "10")
	wakeElapsed := time.Since(t0)
	if woke.code != 0 || !strings.Contains(woke.stdout, "f0010: draft") || wakeElapsed > 1500*time.Millisecond {
		t.Fatalf("expected work wait to wake in <1.5s with f0010: draft, got code=%d elapsed=%v:\n%s\n%s", woke.code, wakeElapsed, woke.stdout, woke.stderr)
	}
}

func TestAC10_WorkRunOnce(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Draft issue", "", "", "pipeline", "- `a.txt`", "new-a-b-c", "draft", "normal")
	f.commitAll(t, "seed work run test")

	marker := filepath.Join(f.root, "ran.txt")
	standIn := filepath.Join(f.root, "standin-cli")
	writeFile(t, standIn, fmt.Sprintf("#!/usr/bin/env bash\nprintf 'worker=%%s\\npwd=%%s\\n' \"${ZN_WORKER:-}\" \"$PWD\" > %q\n", marker), 0o755)
	env := fixtureEnv(os.Environ(), "ZN_CLI=claude")

	res := runCmd(t, f.main, env, f.zn, "work", "run", "--cli", standIn, "--once")
	if res.code != 0 {
		t.Fatalf("expected work run --once to exit 0, got %d\nstdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("expected stand-in CLI to run and write %s: %v", marker, err)
	}
	mText := string(raw)
	if !strings.Contains(mText, "worker=") || strings.Contains(mText, "worker=\n") {
		t.Fatalf("expected non-empty ZN_WORKER in stand-in env, got:\n%s", mText)
	}
	if !strings.Contains(res.stdout, "1 done") {
		t.Fatalf("expected summary containing '1 done', got:\n%s", res.stdout)
	}
}

func TestAC11_HostTrailerRefusesOtherHost(t *testing.T) {
	f := newFixture(t)
	f.addIssue(t, "f0010", "feature", "Host test", "R0010", "", "pipeline", "- `a.txt`", "prepared-a-b-c", "ready", "easy")
	f.addRaft(t, "R0010", "feature", "Raft H", []string{"f0010"}, false, "prepared-a-b-c")
	f.commitAll(t, "seed host test")

	envA := fixtureEnv(os.Environ(), "ZN_HOST=host-a")
	mustRun(t, f.main, envA, f.zn, "ready", "R0010")
	body := mustRun(t, f.main, f.env, "git", "log", "-1", "--format=%B", "origin/main").stdout
	if !strings.Contains(body, "Host: host-a") {
		t.Fatalf("expected ready commit to carry 'Host: host-a', got:\n%s", body)
	}

	same := runCmd(t, f.main, envA, f.zn, "work", "next", "R0010", "--one")
	if same.code != 0 || strings.Contains(same.stdout, "held on ") {
		t.Fatalf("expected same host to proceed, got code=%d:\n%s\n%s", same.code, same.stdout, same.stderr)
	}

	envB := fixtureEnv(os.Environ(), "ZN_HOST=host-b")
	other := runCmd(t, f.main, envB, f.zn, "work", "next", "R0010", "--one")
	if other.code != 0 || !strings.Contains(other.stdout, "held on host-a") {
		t.Fatalf("expected foreign host to answer 'held on host-a', got code=%d:\n%s\n%s", other.code, other.stdout, other.stderr)
	}
}
