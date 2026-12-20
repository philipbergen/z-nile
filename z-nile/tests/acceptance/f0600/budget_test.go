package f0600_acceptance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const budgetHeader = "when\ttributary\tperiod\trun_id\titem_id\tphase\tmodel\tcost_usd\ttokens\toutcome"

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func znBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		root := os.Getenv("ZN_ROOT")
		if root == "" {
			out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
			if err != nil {
				buildErr = fmt.Errorf("cannot locate ZN_ROOT: %w", err)
				return
			}
			root = strings.TrimSpace(string(out))
		}
		dir := os.Getenv("TMPDIR")
		if dir == "" {
			dir = filepath.Join(root, "z-nile", ".cache")
		}
		bin := filepath.Join(dir, "f0600-zn")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn failed: %v\n%s", err, string(out))
			return
		}
		builtBin = bin
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtBin
}

func znRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

func stripWrapperBin(pathEnv string) string {
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		slash := filepath.ToSlash(filepath.Clean(dir))
		if dir != "" && !strings.HasSuffix(slash, "/z-nile/bin") && slash != "z-nile/bin" {
			out = append(out, dir)
		}
	}
	if len(out) == 0 {
		return "/usr/bin:/bin"
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitBin(), args...)
	cmd.Dir = dir
	cmd.Env = cleanBaseEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func cleanBaseEnv() []string {
	out := make([]string, 0, len(os.Environ())+8)
	drop := map[string]bool{
		"ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true,
		"ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true, "ZN_CLI": true,
		"ZN_ACTOR": true, "ZN_VIA": true, "ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true,
		"ZN_LIVE": true, "ZN_REAL_GIT": true, "ZN_REAL_GH": true,
		"CLAUDECODE": true, "AI_AGENT": true, "CURSOR_AGENT": true,
		"CLAUDE_CODE_SESSION_ID": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true,
		"KIMI_CODE_SESSION_ID": true, "ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"PATH": true,
	}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+stripWrapperBin(os.Getenv("PATH")), "ZN_LIVE=off", "GIT_OPTIONAL_LOCKS=0", "ZN_MEASURED=1")
}

func execZN(t *testing.T, bin, dir string, extraEnv []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(cleanBaseEnv(), extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec zn %v failed: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

type fx struct {
	base   string
	origin string
	main   string
	token  string
	fakes  string
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func newFixture(t *testing.T, extra map[string]string) fx {
	t.Helper()
	root := znRoot(t)
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	tokenFile := filepath.Join(base, "agent-token")
	fakesDir := filepath.Join(mainDir, ".cache", "fakes")

	writeFile(t, tokenFile, "fake-agent-token\n", 0o600)
	gitRun(t, base, "init", "--bare", "-q", "-b", "main", origin)
	gitRun(t, base, "init", "-q", "-b", "main", mainDir)
	gitRun(t, mainDir, "config", "user.name", "Budget Tester")
	gitRun(t, mainDir, "config", "user.email", "budget@example.invalid")
	gitRun(t, mainDir, "remote", "add", "origin", origin)

	files := map[string]string{
		".gitignore":                        ".cache/\n.worktree/\n",
		"z-nile/projects.toml":              "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/settings.toml":              "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n",
		"z-nile/lib/fence.sh":               "pickman_guarded() { echo unguarded; return 0; }\n",
		".trackers/z-nile/tributaries.toml": "[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline\"\n\n[[tributary]]\nname = \"gate\"\npurpose = \"Gate\"\n",
		".trackers/next":                    "issue 50 seed-alpha-beta\nraft 50 seed-gamma-delta\n",
		".models.toml": `[dispatch]
auto_merge = ["prep"]
stall_seconds = 30
tool_seconds = 30
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agent]
heavy = { model = "gemini-4-neon" }
max_calls = 50
max_minutes = 30
[activities.idea]
max_tokens = 500000
all = "light"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000000
all = "heavy"
[activities.design-review]
max_tokens = 500000
all = "heavy"
[activities.raft]
max_tokens = 500000
all = "heavy"
[activities.raft-review]
max_tokens = 500000
all = "heavy"
[activities.code]
max_tokens = 5000000
all = "heavy"
[activities.final-review]
max_tokens = 500000
all = "heavy"
[activities.approve]
max_tokens = 500000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`,
	}
	for k, v := range extra {
		files[k] = v
	}
	for rel, body := range files {
		perm := os.FileMode(0o644)
		if strings.HasSuffix(rel, "check.sh") {
			perm = 0o755
		}
		writeFile(t, filepath.Join(mainDir, filepath.FromSlash(rel)), body, perm)
	}
	// Copy board template, prompt/raft templates, and vendored marked when present so `zn board -O` and `zn ready` run cleanly.
	for _, rel := range []string{"z-nile/templates/board.html", "z-nile/templates/prompt.md", "z-nile/templates/raft/doc.md", "z-nile/templates/raft/check.sh", "z-nile/vendor/marked.umd.js", "z-nile/templates/issue/doc.md", "z-nile/templates/issue/check.sh"} {
		src := filepath.Join(root, filepath.FromSlash(rel))
		if raw, err := os.ReadFile(src); err == nil {
			writeFile(t, filepath.Join(mainDir, filepath.FromSlash(rel)), string(raw), 0o644)
		}
	}
	if err := os.MkdirAll(fakesDir, 0o755); err != nil {
		t.Fatalf("mkdir fakes: %v", err)
	}
	gitRun(t, mainDir, "add", "-A")
	gitRun(t, mainDir, "commit", "-qm", "seed")
	gitRun(t, mainDir, "push", "-q", "-u", "origin", "main")
	gitRun(t, mainDir, "fetch", "-q", "origin", "main")
	return fx{base: base, origin: origin, main: mainDir, token: tokenFile, fakes: fakesDir}
}

func commitAndPush(t *testing.T, f fx, msg string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		perm := os.FileMode(0o644)
		if strings.HasSuffix(rel, "check.sh") {
			perm = 0o755
		}
		writeFile(t, filepath.Join(f.main, filepath.FromSlash(rel)), body, perm)
	}
	gitRun(t, f.main, "add", "-A")
	gitRun(t, f.main, "commit", "-qm", msg)
	gitRun(t, f.main, "push", "-q", "origin", "main")
	gitRun(t, f.main, "fetch", "-q", "origin", "main")
}

func seedBudgetRef(t *testing.T, repoDir, writer, tributary string, rows []string) {
	t.Helper()
	content := budgetHeader + "\n" + strings.Join(rows, "\n") + "\n"
	cmd := exec.Command(gitBin(), "hash-object", "-w", "--stdin")
	cmd.Dir = repoDir
	cmd.Stdin = strings.NewReader(content)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hash-object budget tsv: %v", err)
	}
	blob := strings.TrimSpace(string(out))

	mktree := func(input string) string {
		c := exec.Command(gitBin(), "mktree")
		c.Dir = repoDir
		c.Stdin = strings.NewReader(input)
		o, e := c.Output()
		if e != nil {
			t.Fatalf("mktree: %v", e)
		}
		return strings.TrimSpace(string(o))
	}
	tribTree := mktree(fmt.Sprintf("100644 blob %s\t%s.tsv\n", blob, writer))
	tribsTree := mktree(fmt.Sprintf("040000 tree %s\t%s\n", tribTree, tributary))
	rootTree := mktree(fmt.Sprintf("040000 tree %s\ttributaries\n", tribsTree))

	ctArgs := []string{"commit-tree", rootTree, "-m", "seed budget"}
	if parentCmd := exec.Command(gitBin(), "rev-parse", "--verify", "--quiet", "refs/zn/state/budget"); true {
		parentCmd.Dir = repoDir
		parentCmd.Env = cleanBaseEnv()
		if pOut, pErr := parentCmd.Output(); pErr == nil {
			if parent := strings.TrimSpace(string(pOut)); parent != "" {
				ctArgs = append(ctArgs, "-p", parent)
			}
		}
	}
	ct := exec.Command(gitBin(), ctArgs...)
	ct.Dir = repoDir
	ct.Env = append(cleanBaseEnv(),
		"GIT_AUTHOR_NAME=Budget Tester", "GIT_AUTHOR_EMAIL=budget@example.invalid",
		"GIT_COMMITTER_NAME=Budget Tester", "GIT_COMMITTER_EMAIL=budget@example.invalid",
	)
	shaOut, err := ct.Output()
	if err != nil {
		t.Fatalf("commit-tree budget: %v", err)
	}
	sha := strings.TrimSpace(string(shaOut))
	gitRun(t, repoDir, "update-ref", "refs/zn/state/budget", sha)
	gitRun(t, repoDir, "push", "-q", "origin", sha+":refs/zn/state/budget")
	gitRun(t, repoDir, "update-ref", "refs/zn/remote/origin/state/budget", sha)
}

func currentMonthPeriod(now time.Time) string {
	u := now.UTC()
	return fmt.Sprintf("%04d-%02d", u.Year(), u.Month())
}

func previousMonth(now time.Time) (string, string) {
	u := now.UTC()
	first := time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	return fmt.Sprintf("%04d-%02d", first.Year(), first.Month()), first.Add(12 * time.Hour).Format(time.RFC3339)
}

func currentWeekPeriod(now time.Time) string {
	y, w := now.UTC().ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

func issueDoc(id, slug, status, design, raft, tributary string) string {
	return fmt.Sprintf(`---
id: %s
type: feature
title: %s
slug: %s
raft: %s
depends_on: []
tributary: %s
risk: easy
emergent: false
design: %s
created: 2026-12-14
idea: challenged
status: %s
---

# %s: %s

## Problem
- Test problem.

## Solution
- Test solution.

## Design
### Short note
Problem: test.
Change: test.
Files: `+"`z-nile/go/foo.go`"+`
Test: `+"`z-nile/tests/tooling/foo.spec.luau`"+`
Risk: low.

## Regression guard
Overrides: none

## Acceptance criteria
### Checked
- AC1: `+"`z-nile/tests/tooling/foo.spec.luau`"+`

## Open to the human
none
`, id, slug, slug, raft, tributary, design, status, id, slug)
}

func raftDoc(id, slug, status, tributary string, issues []string) string {
	return fmt.Sprintf(`---
id: %s
type: feature
title: %s
slug: %s
issues: [%s]
tributary: %s
risk: easy
design: ready
status: %s
---

# %s: %s

## Theme
Test theme.
`, id, slug, slug, strings.Join(issues, ", "), tributary, status, id, slug)
}

const simpleCheck = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"

const goodBudgetsTOML = `[pricing."claude-heavy"]
input_per_mtok = 10.0
cache_write_per_mtok = 12.5
cache_read_per_mtok = 1.0
output_per_mtok = 50.0

[tributaries.pipeline]
envelope_usd = 100.0
period = "monthly"
hard_cap_usd = 2.0
warn_pct = 85
board_warning = true
`

func TestAC1_ConfigOriginAndFailClosed(t *testing.T) {
	t.Parallel()
	bin := znBinary(t)
	f := newFixture(t, nil)

	// 1. Missing z-nile/budgets.toml imposes no limits.
	code, out, errOut := execZN(t, bin, f.main, nil, "budget")
	if code != 0 || !strings.Contains(strings.ToLower(out), "none configured") {
		t.Fatalf("missing budgets.toml: exit=%d out=%q err=%q, want exit 0 with 'none configured'", code, out, errOut)
	}

	// 2. Commit valid budgets.toml, then edit working tree to weaken it — working tree must be ignored.
	commitAndPush(t, f, "add budgets", map[string]string{"z-nile/budgets.toml": goodBudgetsTOML})
	writeFile(t, filepath.Join(f.main, "z-nile/budgets.toml"), strings.ReplaceAll(goodBudgetsTOML, "envelope_usd = 100.0", "envelope_usd = 99999.0"), 0o644)
	code, out, errOut = execZN(t, bin, f.main, nil, "budget", "pipeline")
	if code != 0 || !strings.Contains(out, "100.00") || strings.Contains(out, "99999") {
		t.Fatalf("working tree override not ignored: exit=%d out=%q err=%q", code, out, errOut)
	}

	// 3. Malformed origin/main:z-nile/budgets.toml fails closed naming the file and rule.
	badCases := []struct {
		name string
		body string
	}{
		{"unknown section", "[bogus]\nx = 1\n"},
		{"non-positive envelope", strings.ReplaceAll(goodBudgetsTOML, "envelope_usd = 100.0", "envelope_usd = 0.0")},
		{"bad period", strings.ReplaceAll(goodBudgetsTOML, `period = "monthly"`, `period = "daily"`)},
		{"bad warn_pct", strings.ReplaceAll(goodBudgetsTOML, "warn_pct = 85", "warn_pct = 100")},
		{"mismatched reviewed_period", goodBudgetsTOML + "\nreviewed_period = \"2026-W50\"\n"},
		{"negative pricing rate", strings.ReplaceAll(goodBudgetsTOML, "output_per_mtok = 50.0", "output_per_mtok = -1.0")},
		{"missing pricing key", strings.ReplaceAll(goodBudgetsTOML, "cache_read_per_mtok = 1.0\n", "")},
	}
	for _, tc := range badCases {
		commitAndPush(t, f, "bad "+tc.name, map[string]string{"z-nile/budgets.toml": tc.body})
		code, out, errOut = execZN(t, bin, f.main, nil, "budget")
		combined := out + errOut
		if code == 0 || !strings.Contains(combined, "budgets.toml") {
			t.Errorf("%s: expected fail-closed refusal naming budgets.toml, got exit=%d out=%q err=%q", tc.name, code, out, errOut)
		}
	}
}

func TestAC2_LedgerPeriodsAndMultiCloneSync(t *testing.T) {
	t.Parallel()
	bin := znBinary(t)
	now := time.Now().UTC()
	curMonth := currentMonthPeriod(now)
	prevMonth, prevTS := previousMonth(now)
	curWeek := currentWeekPeriod(now)

	f := newFixture(t, map[string]string{
		"z-nile/budgets.toml": fmt.Sprintf(`[pricing."claude-heavy"]
input_per_mtok = 10.0
cache_write_per_mtok = 12.5
cache_read_per_mtok = 1.0
output_per_mtok = 50.0

[tributaries.pipeline]
envelope_usd = 100.0
period = "monthly"
hard_cap_usd = 5.0
reviewed_period = %q

[tributaries.gate]
envelope_usd = 50.0
period = "weekly"
hard_cap_usd = 5.0
`, prevMonth),
	})

	mainBefore := gitRun(t, f.origin, "rev-parse", "refs/heads/main")
	// Seed one previous-month row (must NOT count in current month) and one current-month row.
	seedBudgetRef(t, f.main, "host-a", "pipeline", []string{
		fmt.Sprintf("%s\tpipeline\t%s\trun-old\tf0010\tdesign\tclaude-heavy\t99.0000\t1000\tok", prevTS, prevMonth),
		fmt.Sprintf("%s\tpipeline\t%s\trun-cur\tf0011\tdesign\tclaude-heavy\t12.5000\t500\tok", now.Format(time.RFC3339), curMonth),
	})

	// Clone 2 fetches and verifies totals without advancing refs/heads/main.
	clone2 := filepath.Join(f.base, "clone2")
	gitRun(t, f.base, "clone", "-q", f.origin, clone2)
	code, out, errOut := execZN(t, bin, clone2, nil, "budget", "pipeline")
	if code != 0 || !strings.Contains(out, curMonth) || !strings.Contains(out, "12.50") {
		t.Fatalf("clone2 budget pipeline: exit=%d out=%q err=%q, want %s and 12.50", code, out, errOut, curMonth)
	}
	if strings.Contains(out, "111.50") {
		t.Fatalf("previous month leaked into current month total: %s", out)
	}
	if got := gitRun(t, f.origin, "rev-parse", "refs/heads/main"); got != mainBefore {
		t.Fatalf("refs/heads/main moved during budget sync: before=%s after=%s", mainBefore, got)
	}
	code, out, errOut = execZN(t, bin, clone2, nil, "budget", "gate")
	if code != 0 || !strings.Contains(out, curWeek) {
		t.Fatalf("clone2 budget gate weekly period: exit=%d out=%q err=%q, want %s", code, out, errOut, curWeek)
	}
}

func TestAC3_SoftWallDrainAndReviewGate(t *testing.T) {
	t.Parallel()
	bin := znBinary(t)
	now := time.Now().UTC()
	curMonth := currentMonthPeriod(now)
	prevMonth, prevTS := previousMonth(now)

	f := newFixture(t, map[string]string{
		"z-nile/budgets.toml":                    goodBudgetsTOML,
		".trackers/z-nile/issues/f0060/f0060.md": issueDoc("f0060", "wall-single", "prepared-one-two-three", "ready", "", "pipeline"),
		".trackers/z-nile/issues/f0060/check.sh": simpleCheck,
		".trackers/z-nile/issues/f0061/f0061.md": issueDoc("f0061", "wall-member", "prepared-one-two-three", "ready", "R0060", "pipeline"),
		".trackers/z-nile/issues/f0061/check.sh": simpleCheck,
		".trackers/z-nile/rafts/R0060/R0060.md":  raftDoc("R0060", "wall-raft", "prepared-one-two-three", "pipeline", []string{"f0061"}),
		".trackers/z-nile/rafts/R0060/check.sh":  "#!/usr/bin/env bash\n# R0060 of z-nile\ncheck \"RC0: ok\" true\nfinish\n",
	})

	// 1. Seed a TRIPPED PREVIOUS month without reviewed_period: must stay blocked in review in current month!
	seedBudgetRef(t, f.main, "host-a", "pipeline", []string{
		fmt.Sprintf("%s\tpipeline\t%s\trun-prev\tf0010\tdesign\tclaude-heavy\t100.0000\t1000\tok", prevTS, prevMonth),
	})
	code, out, errOut := execZN(t, bin, f.main, nil, "ready", "f0060")
	combined := strings.ToLower(out + errOut)
	if code == 0 || !strings.Contains(combined, "pipeline") || !strings.Contains(combined, "review") || !strings.Contains(combined, "budgets.toml") {
		t.Fatalf("expected ready f0060 blocked by unreviewed previous period naming pipeline, review, and budgets.toml: exit=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = execZN(t, bin, f.main, nil, "ready", "R0060")
	combined = strings.ToLower(out + errOut)
	if code == 0 || !strings.Contains(combined, "pipeline") || !strings.Contains(combined, "review") || !strings.Contains(combined, "budgets.toml") {
		t.Fatalf("expected ready R0060 blocked by unreviewed previous period naming pipeline, review, and budgets.toml: exit=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = execZN(t, bin, f.main, nil, "work", "queue")
	if !strings.Contains(strings.ToLower(out+errOut), "pipeline") || !strings.Contains(strings.ToLower(out+errOut), "budget") {
		t.Fatalf("expected work queue to explain budget skip for pipeline: exit=%d out=%q err=%q", code, out, errOut)
	}
	// Dispatch on a backlog issue must also refuse before launching any CLI.
	marker := filepath.Join(f.base, "wall-should-not-launch")
	writeFile(t, filepath.Join(f.fakes, "claude"), fmt.Sprintf("#!/bin/sh\ntouch %q\nexit 0\n", marker), 0o755)
	dispEnv := []string{"PATH=" + f.fakes + ":/usr/bin:/bin", "ZN_AGENT_TOKEN_FILE=" + f.token}
	code, out, errOut = execZN(t, bin, f.main, dispEnv, "dispatch", "z-design", "f0060", "--cli", "claude")
	if code == 0 || !strings.Contains(strings.ToLower(out+errOut), "pipeline") {
		t.Fatalf("expected dispatch f0060 refused by soft wall: exit=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("fake claude launched despite spent tributary envelope")
	}

	// 2. Owner sets reviewed_period = prevMonth -> unblocks current month!
	commitAndPush(t, f, "review prev month", map[string]string{
		"z-nile/budgets.toml": goodBudgetsTOML + fmt.Sprintf("reviewed_period = %q\n", prevMonth),
	})
	code, out, errOut = execZN(t, bin, f.main, nil, "budget", "pipeline")
	if code != 0 || !strings.Contains(out, "state=ok") {
		t.Fatalf("expected pipeline ok after reviewing %s: exit=%d out=%q err=%q", prevMonth, code, out, errOut)
	}

	// 3. Spend reaches envelope in CURRENT month AND owner sets reviewed_period = curMonth -> MUST stay blocked (no same-period bypass).
	seedBudgetRef(t, f.main, "host-b", "pipeline", []string{
		fmt.Sprintf("%s\tpipeline\t%s\trun-cur\tf0011\tdesign\tclaude-heavy\t100.0000\t2000\tok", now.Format(time.RFC3339), curMonth),
	})
	commitAndPush(t, f, "attempt same-period review", map[string]string{
		"z-nile/budgets.toml": goodBudgetsTOML + fmt.Sprintf("reviewed_period = %q\n", curMonth),
	})
	code, out, errOut = execZN(t, bin, f.main, nil, "ready", "f0060")
	combined = strings.ToLower(out + errOut)
	if code == 0 || !strings.Contains(combined, "pipeline") || !strings.Contains(combined, "budgets.toml") {
		t.Fatalf("same-period reviewed_period must NOT bypass envelope: exit=%d out=%q err=%q", code, out, errOut)
	}
}

func TestAC4_HardCapRequestTimeKillAndIsolation(t *testing.T) {
	t.Parallel()
	bin := znBinary(t)
	f := newFixture(t, map[string]string{
		"z-nile/budgets.toml": `[pricing."claude-heavy"]
input_per_mtok = 10.0
cache_write_per_mtok = 0.0
cache_read_per_mtok = 0.0
output_per_mtok = 0.0

[tributaries.pipeline]
envelope_usd = 100.0
period = "monthly"
hard_cap_usd = 1.0
`,
		".trackers/z-nile/issues/f0070/f0070.md": issueDoc("f0070", "runaway", "new-alpha-beta-gamma", "draft", "", "pipeline"),
		".trackers/z-nile/issues/f0070/check.sh": simpleCheck,
	})

	// Fake claude emits duplicate content blocks for message m1 ($0.60 each -> must count ONCE as $0.60 < $1.00),
	// then message m2 ($0.50 -> cumulative $1.10 >= $1.00), then sleeps 30s and touches sentinel.
	sentinel := filepath.Join(f.base, "survived-past-cap")
	fakeClaude := filepath.Join(f.fakes, "claude")
	script := fmt.Sprintf(`#!/bin/sh
echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":60000,"output_tokens":0},"content":[{"type":"text","text":"a"}]}}'
echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":60000,"output_tokens":0},"content":[{"type":"text","text":"b"}]}}'
sleep 0.2
echo '{"type":"assistant","message":{"id":"m2","usage":{"input_tokens":50000,"output_tokens":0},"content":[{"type":"text","text":"c"}]}}'
sleep 5
touch %q
`, sentinel)
	writeFile(t, fakeClaude, script, 0o755)

	env := []string{
		"PATH=" + f.fakes + ":/usr/bin:/bin",
		"ZN_AGENT_TOKEN_FILE=" + f.token,
	}
	start := time.Now()
	code, out, errOut := execZN(t, bin, f.main, env, "dispatch", "z-design", "f0070", "--cli", "claude")
	elapsed := time.Since(start)
	if code == 0 {
		t.Fatalf("expected non-zero exit when hard_cap_usd reached: out=%q err=%q", out, errOut)
	}
	if _, err := os.Stat(sentinel); err == nil {
		t.Fatalf("fake claude was NOT killed promptly after reaching hard_cap_usd (elapsed=%v)", elapsed)
	}
	stateRaw, err := os.ReadFile(filepath.Join(f.main, ".cache/dispatch/f0070/state.json"))
	if err != nil {
		t.Fatalf("missing state.json: %v (out=%q err=%q)", err, out, errOut)
	}
	var st map[string]any
	if err := json.Unmarshal(stateRaw, &st); err != nil {
		t.Fatalf("invalid state.json: %v", err)
	}
	if st["outcome"] != "budget-cap" {
		t.Fatalf("state.json outcome = %v, want budget-cap (state=%s)", st["outcome"], string(stateRaw))
	}
	// Verify metered USD row was recorded on refs/zn/state/budget.
	refList := gitRun(t, f.main, "ls-tree", "-r", "--name-only", "refs/zn/state/budget")
	if !strings.Contains(refList, "tributaries/pipeline/") {
		t.Fatalf("expected metered USD ledger entry under tributaries/pipeline/, got %q", refList)
	}
}

func TestAC5_FailClosedUnmeteredRuntimeAndUnpricedModel(t *testing.T) {
	t.Parallel()
	bin := znBinary(t)
	f := newFixture(t, map[string]string{
		"z-nile/budgets.toml": `[pricing."claude-heavy"]
input_per_mtok = 10.0
cache_write_per_mtok = 12.5
cache_read_per_mtok = 1.0
output_per_mtok = 50.0

[tributaries.pipeline]
envelope_usd = 100.0
period = "monthly"
hard_cap_usd = 2.0
`,
		".trackers/z-nile/issues/f0080/f0080.md": issueDoc("f0080", "unmetered", "new-alpha-beta-gamma", "draft", "", "pipeline"),
		".trackers/z-nile/issues/f0080/check.sh": simpleCheck,
	})
	// Fake agent and kimi scripts that leave a marker if ever launched.
	marker := filepath.Join(f.base, "should-not-launch")
	for _, name := range []string{"agent", "kimi"} {
		writeFile(t, filepath.Join(f.fakes, name), fmt.Sprintf("#!/bin/sh\ntouch %q\nexit 0\n", marker), 0o755)
	}
	env := []string{
		"PATH=" + f.fakes + ":/usr/bin:/bin",
		"ZN_AGENT_TOKEN_FILE=" + f.token,
	}
	for _, cliName := range []string{"agent", "kimi"} {
		code, out, errOut := execZN(t, bin, f.main, env, "dispatch", "z-design", "f0080", "--cli", cliName)
		if code == 0 {
			t.Fatalf("%s: expected refusal for non-request-metered runtime under hard_cap_usd", cliName)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%s: CLI launched despite hard_cap_usd and non-request-metered runtime", cliName)
		}
		if !strings.Contains(out+errOut, "budgets.toml") {
			t.Fatalf("%s: refusal did not name budgets.toml: out=%q err=%q", cliName, out, errOut)
		}
	}
	// Also verify an unpriced model on a request-metered runtime (claude) refuses before launch.
	commitAndPush(t, f, "drop claude-heavy pricing", map[string]string{
		"z-nile/budgets.toml": `[tributaries.pipeline]
envelope_usd = 100.0
period = "monthly"
hard_cap_usd = 2.0
`,
	})
	writeFile(t, filepath.Join(f.fakes, "claude"), fmt.Sprintf("#!/bin/sh\ntouch %q\nexit 0\n", marker), 0o755)
	code, out, errOut := execZN(t, bin, f.main, env, "dispatch", "z-design", "f0080", "--cli", "claude")
	if code == 0 {
		t.Fatalf("claude unpriced: expected refusal under hard_cap_usd")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("claude unpriced: CLI launched despite missing [pricing.\"claude-heavy\"]")
	}
	if !strings.Contains(out+errOut, "budgets.toml") {
		t.Fatalf("claude unpriced: refusal did not name budgets.toml: out=%q err=%q", out, errOut)
	}
}

func TestAC6_OptionalBoardWarningAndReviewBadge(t *testing.T) {
	t.Parallel()
	bin := znBinary(t)
	now := time.Now().UTC()
	curMonth := currentMonthPeriod(now)

	f := newFixture(t, map[string]string{
		".trackers/z-nile/issues/f0090/f0090.md": issueDoc("f0090", "board-item", "new-alpha-beta-gamma", "draft", "", "pipeline"),
		".trackers/z-nile/issues/f0090/check.sh": simpleCheck,
	})
	page := filepath.Join(f.base, "board.html")

	// 1. Without budgets.toml, board JSON omits "budgets".
	code, _, errOut := execZN(t, bin, f.main, nil, "board", "--out", page, "-O")
	if code != 0 {
		t.Fatalf("board without budgets.toml failed: %d %s", code, errOut)
	}
	htmlBytes, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("read board.html: %v", err)
	}
	if strings.Contains(string(htmlBytes), `"budgets":{`) {
		t.Fatalf("expected board JSON to omit budgets when budgets.toml is absent")
	}

	// 2. With 85% spend and board_warning = true, board shows warn state.
	commitAndPush(t, f, "budgets warn on", map[string]string{"z-nile/budgets.toml": goodBudgetsTOML})
	seedBudgetRef(t, f.main, "host-a", "pipeline", []string{
		fmt.Sprintf("%s\tpipeline\t%s\trun-85\tf0090\tdesign\tclaude-heavy\t85.0000\t1000\tok", now.Format(time.RFC3339), curMonth),
	})
	code, _, errOut = execZN(t, bin, f.main, nil, "board", "--out", page, "-O")
	if code != 0 {
		t.Fatalf("board warn on failed: %d %s", code, errOut)
	}
	htmlBytes, _ = os.ReadFile(page)
	if !strings.Contains(string(htmlBytes), `"state":"warn"`) || !strings.Contains(string(htmlBytes), `"board_warning":true`) {
		t.Fatalf("expected board JSON to contain pipeline warn status with board_warning=true")
	}

	// 3. With board_warning = false, board suppresses warning flag while keeping status data.
	commitAndPush(t, f, "budgets warn off", map[string]string{
		"z-nile/budgets.toml": strings.ReplaceAll(goodBudgetsTOML, "board_warning = true", "board_warning = false"),
	})
	code, _, errOut = execZN(t, bin, f.main, nil, "board", "--out", page, "-O")
	if code != 0 {
		t.Fatalf("board warn off failed: %d %s", code, errOut)
	}
	htmlBytes, _ = os.ReadFile(page)
	if !strings.Contains(string(htmlBytes), `"board_warning":false`) {
		t.Fatalf("expected board JSON to reflect board_warning=false")
	}
}

func TestAC7_CLIHygieneAndUnconfiguredNonRegression(t *testing.T) {
	t.Parallel()
	root := znRoot(t)
	cmdsPath := filepath.Join(root, "z-nile/go/cmd/zn/commands.go")
	raw, err := os.ReadFile(cmdsPath)
	if err != nil {
		t.Fatalf("read commands.go: %v", err)
	}
	re := regexp.MustCompile(`"([a-z0-9-]+)"`)
	matches := re.FindAllStringSubmatch(string(raw), -1)
	names := make([]string, 0, len(matches))
	seen := map[string]bool{}
	foundBudget := false
	for _, m := range matches {
		n := m[1]
		if seen[n] {
			t.Fatalf("duplicate command %q in nativeGoCommands", n)
		}
		seen[n] = true
		if n == "budget" {
			foundBudget = true
		}
		names = append(names, n)
	}
	if !foundBudget {
		t.Fatalf("nativeGoCommands does not register \"budget\"")
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for i := range names {
		if names[i] != sorted[i] {
			t.Fatalf("nativeGoCommands is not sorted at index %d: got %q want %q", i, names[i], sorted[i])
		}
	}
	cmd := exec.Command("go", "test", "-count=1", "-run", "^TestNativeGoCommands$", "./cmd/zn")
	cmd.Dir = filepath.Join(root, "z-nile/go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("TestNativeGoCommands failed: %v\n%s", err, string(out))
	}
}
