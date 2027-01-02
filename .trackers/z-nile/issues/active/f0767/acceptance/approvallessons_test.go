package f0767_test

// f0767 acceptance tests (sequestered, strictly black-box over the compiled `zn` binary in throwaway git fixtures).
// Standard library only; one test per checked acceptance criterion (c0665).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtZn   string
	buildErr  error
)

func znBin(t *testing.T) string {
	t.Helper()
	if override := os.Getenv("F0767_TEST_ZN_BIN"); override != "" {
		return override
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0767-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", out, "./cmd/zn")
		if znRoot := os.Getenv("ZN_ROOT"); znRoot != "" {
			cmd.Dir = filepath.Join(znRoot, "z-nile", "go")
		}
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, b)
			return
		}
		builtZn = out
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtZn
}

func realGitPath() string {
	if p := os.Getenv("ZN_REAL_GIT"); p != "" {
		return p
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(dir)
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func cleanPath() string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		sl := filepath.ToSlash(dir)
		if strings.HasSuffix(sl, "/z-nile/bin") || sl == "z-nile/bin" {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func hex64(ch byte) string {
	return strings.Repeat(string(ch), 64)
}

type fixture struct {
	t      *testing.T
	base   string
	origin string
	root   string
	home   string
	env    []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "main")
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + cleanPath(),
		"HOME=" + home,
		"TMPDIR=" + base,
		"GIT_AUTHOR_NAME=Owner Test",
		"GIT_AUTHOR_EMAIL=owner@example.invalid",
		"GIT_COMMITTER_NAME=Owner Test",
		"GIT_COMMITTER_EMAIL=owner@example.invalid",
		"ZN_LIVE=off",
		"PICKMAN_PUBLISH=1",
		"PICKMAN_WATCH_NET=off",
	}
	f := &fixture{t: t, base: base, origin: origin, root: root, home: home, env: env}
	f.git(base, "init", "-q", "--bare", "-b", "main", origin)
	f.git(base, "init", "-q", "-b", "main", root)
	f.git(root, "config", "user.name", "Owner Test")
	f.git(root, "config", "user.email", "owner@example.invalid")
	f.git(root, "remote", "add", "origin", origin)
	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	f.write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\npickman_checking() { echo normal; }\n")
	f.write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline.\"\n\n[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	f.write("z-nile/skills/z-design/SKILL.md", "---\nname: z-design\ndescription: design\n---\n\n# Design\n")
	f.write("z-nile/skills/z-approve/SKILL.md", "---\nname: z-approve\ndescription: approve\n---\n\n# Approve\n")
	f.write(".trackers/next", "issue 200 alpha-bravo\nraft 200 alpha-bravo\n")
	f.commitMain("seed repo")
	return f
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	p := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) read(rel string) string {
	f.t.Helper()
	b, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %v failed: %v\nstdout: %s\nstderr: %s", args, err, out.String(), errBuf.String())
	}
	return out.String()
}

func (f *fixture) commitMain(msg string) {
	f.t.Helper()
	f.git(f.root, "add", "-A")
	f.git(f.root, "commit", "-q", "-m", msg)
	f.git(f.root, "push", "-q", "-u", "origin", "main")
}

func (f *fixture) runZn(dir string, extraEnv []string, args ...string) (int, string, string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, znBin(f.t), args...)
	cmd.Dir = dir
	cmd.Env = append(append([]string(nil), f.env...), extraEnv...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("zn %v failed to start: %v", args, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func issueDoc(id, typ, title, risk, trib, design, status string, touched []string, approvalMode ...string) string {
	var tb strings.Builder
	if len(touched) == 0 {
		tb.WriteString("- `z-nile/go/internal/example.go`\n")
	} else {
		for _, p := range touched {
			fmt.Fprintf(&tb, "- `%s`\n", p)
		}
	}
	approvalLine := ""
	if len(approvalMode) > 0 && approvalMode[0] != "" {
		approvalLine = "approval: " + approvalMode[0] + "\n"
	}
	return fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
raft:
depends_on: []
tributary: %s
risk: %s
%sdesign: %s
created: 2026-12-20
idea: challenged
status: %s
---

# %s: %s

## Problem
- Problem for %s.

## Non-goals
- None.

## Solution
- Solution for %s.

## Steelman
Simpler: Keep it direct.

## Design
### Touched modules
%s
## Regression guard
Overrides: none

## Test plan
Mutants: mutants.md

## Acceptance criteria
### Checked
- AC1: works

## Open to the human
none
`, id, typ, title, id, trib, risk, approvalLine, design, status, id, title, id, id, tb.String())
}

func approvalRow(when, who string, ch byte) string {
	h := hex64(ch)
	return fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n%s\t%s\t%s\tdesign=%s\n", when, who, h, h)
}

func provApprovedRow(id, when, actor string, ch byte) string {
	return fmt.Sprintf("# Provenance: %s\n\n| when | event | actor | detail |\n|---|---|---|---|\n| %s | approved | %s | design=%s |\n", id, when, actor, hex64(ch)[:12])
}

func reworkEntry(n int, stage, when, owner, lesson, ask string, ch byte) string {
	var b strings.Builder
	rejected := hex64(ch)
	if stage == "code" {
		rejected = "patch " + rejected[:40]
	}
	fmt.Fprintf(&b, "# rework\n\n## W%d (%s, %s)\n- guess: none\n- rejected: %s\n- owner: %s\n", n, stage, when, rejected, owner)
	if lesson != "" && ask != "" {
		fmt.Fprintf(&b, "- lesson: %s\n- ask: %s\n", lesson, ask)
	}
	return b.String()
}

func readBriefForRun(t *testing.T, root, stdout string) string {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "brief: ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "brief: "))
			if !filepath.IsAbs(p) {
				p = filepath.Join(root, p)
			}
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("read brief %s: %v", p, err)
			}
			return string(b)
		}
	}
	t.Fatalf("no brief: line in stdout:\n%s", stdout)
	return ""
}

func readQueueForRun(t *testing.T, root, stdout string) string {
	t.Helper()
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "brief: ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "brief: "))
			if !filepath.IsAbs(p) {
				p = filepath.Join(root, p)
			}
			b, err := os.ReadFile(filepath.Join(filepath.Dir(p), "queue.tsv"))
			if err != nil {
				t.Fatalf("read queue.tsv: %v", err)
			}
			return string(b)
		}
	}
	t.Fatalf("no brief: line in stdout:\n%s", stdout)
	return ""
}

// AC1: `zn lessons --approval <issue-id>` surfaces relevant rejection patterns ahead of approval patterns
// (self-excluded, human-only, respecting type/risk/tributary/path overlap), ignores unrelated/noise records,
// and supports word queries and `--limit`.
func TestAC1_LessonsApprovalMatchesSimilarTicketAndWords(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	// Target issue being designed: feature/normal/pipeline touching z-nile/go/internal/cmd/approve/
	f.write(".trackers/z-nile/issues/f0100/f0100.md", issueDoc("f0100", "feature", "Target approval consumer", "normal", "pipeline", "draft", "new-alpha-beta-gamma", []string{"z-nile/go/internal/cmd/approve/gather.go"}))
	// Own past rework must be self-excluded.
	f.write(".trackers/z-nile/issues/f0100/rework.md", reworkEntry(1, "design", "2026-12-20T09:00:00Z", "self-excluded canary note", "", "", 'a'))

	// Matching rejection history (same type, risk, tributary + overlapping path).
	f.write(".trackers/z-nile/issues/done/f0101/f0101.md", issueDoc("f0101", "feature", "Prior approve change", "normal", "pipeline", "ready", "done", []string{"z-nile/go/internal/cmd/approve/run.go"}))
	f.write(".trackers/z-nile/issues/done/f0101/rework.md", reworkEntry(1, "design", "2026-12-21T10:00:00Z", "must keep golden brief byte-for-byte", "Preserve empty brief output verbatim", "Is brief.md unchanged when empty?", 'b'))

	// Matching human approvals (2 distinct tickets -> approval baseline pattern).
	f.write(".trackers/z-nile/issues/done/f0102/f0102.md", issueDoc("f0102", "feature", "Clean approve tweak", "normal", "pipeline", "ready", "done", []string{"z-nile/go/internal/cmd/approve/"}))
	f.write(".trackers/z-nile/issues/done/f0102/approval.md", approvalRow("2026-12-21T12:00:00Z", "Owner Test", 'c'))

	f.write(".trackers/z-nile/issues/done/f0103/f0103.md", issueDoc("f0103", "feature", "Second clean approve tweak", "normal", "pipeline", "ready", "done", []string{"z-nile/go/internal/cmd/approve/walk.go"}))
	f.write(".trackers/z-nile/issues/done/f0103/provenance.md", provApprovedRow("f0103", "2026-12-22 12:00", "human:Owner Test", 'd'))

	// Agent-only approval must never count as owner approval.
	f.write(".trackers/z-nile/issues/done/f0104/f0104.md", issueDoc("f0104", "feature", "Agent row only", "normal", "pipeline", "ready", "done", []string{"z-nile/go/internal/cmd/approve/"}))
	f.write(".trackers/z-nile/issues/done/f0104/approval.md", approvalRow("2026-12-22T13:00:00Z", "agent:bot", 'e'))
	f.write(".trackers/z-nile/issues/done/f0104/provenance.md", provApprovedRow("f0104", "2026-12-22 13:00", "agent:bot effort high", 'e'))

	// Unrelated ticket in another type/tributary/path must not match f0100.
	f.write(".trackers/z-nile/issues/done/c0105/c0105.md", issueDoc("c0105", "chore", "Unrelated ui chore", "easy", "ui", "ready", "done", []string{"z-nile/app/index.html"}))
	f.write(".trackers/z-nile/issues/done/c0105/rework.md", reworkEntry(1, "code", "2026-12-22T14:00:00Z", "unrelated ui objection zebra-token", "", "", 'f'))

	f.commitMain("seed approval history")

	code, out, errOut := f.runZn(f.root, nil, "lessons", "--approval", "f0100")
	if code != 0 {
		t.Fatalf("lessons --approval f0100 failed: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	rejIdx := strings.Index(out, "[rejection]")
	appIdx := strings.Index(out, "[approval]")
	if rejIdx < 0 {
		t.Fatalf("expected [rejection] pattern in output, got:\n%s", out)
	}
	if appIdx < 0 {
		t.Fatalf("expected [approval] pattern in output, got:\n%s", out)
	}
	if rejIdx > appIdx {
		t.Fatalf("expected [rejection] before [approval], got:\n%s", out)
	}
	if !strings.Contains(out, "f0101") || !strings.Contains(out, "Preserve empty brief output verbatim") {
		t.Fatalf("expected f0101 lesson in output, got:\n%s", out)
	}
	if strings.Contains(out, "self-excluded canary note") {
		t.Fatalf("target issue f0100 must be self-excluded, got:\n%s", out)
	}
	if strings.Contains(out, "f0104") {
		t.Fatalf("agent-only approval f0104 must be excluded, got:\n%s", out)
	}
	if strings.Contains(out, "zebra-token") || strings.Contains(out, "c0105") {
		t.Fatalf("unrelated ticket c0105 must not match f0100, got:\n%s", out)
	}

	// Free-text word query finds the unrelated UI objection when queried directly.
	wCode, wOut, wErr := f.runZn(f.root, nil, "lessons", "--approval", "zebra-token")
	if wCode != 0 || !strings.Contains(wOut, "c0105") || !strings.Contains(wOut, "zebra-token") {
		t.Fatalf("word query failed: code=%d stdout=%q stderr=%q", wCode, wOut, wErr)
	}

	// --limit 1 returns only the top-ranked pattern (rejection).
	lCode, lOut, lErr := f.runZn(f.root, nil, "lessons", "--approval", "f0100", "--limit", "1")
	if lCode != 0 || !strings.Contains(lOut, "[rejection]") || strings.Contains(lOut, "[approval]") {
		t.Fatalf("--limit 1 failed: code=%d stdout=%q stderr=%q", lCode, lOut, lErr)
	}
}

// AC2: Reads strictly from origin/main, returns (none) cleanly when empty, warns on malformed history,
// and exits 2 on invalid option combinations or bad --limit values while keeping existing modes intact.
func TestAC2_LessonsApprovalIgnoresLocalEditsAndHandlesEmptyOrBadHistory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write(".trackers/z-nile/issues/f0110/f0110.md", issueDoc("f0110", "feature", "Empty history target", "normal", "pipeline", "draft", "new-one-two-three", nil))
	f.commitMain("add target only")

	// Empty history returns exit 0 and "(none)".
	code, out, errOut := f.runZn(f.root, nil, "lessons", "--approval", "f0110")
	if code != 0 || !strings.Contains(out, "(none)") {
		t.Fatalf("empty history failed: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Uncommitted local rework.md must not be read (strictly origin/main).
	f.write(".trackers/z-nile/issues/done/f0111/f0111.md", issueDoc("f0111", "feature", "Local unmerged", "normal", "pipeline", "ready", "done", nil))
	f.write(".trackers/z-nile/issues/done/f0111/rework.md", reworkEntry(1, "design", "2026-12-22T10:00:00Z", "unmerged-local-secret", "", "", '1'))
	code, out, errOut = f.runZn(f.root, nil, "lessons", "--approval", "f0110")
	if code != 0 || strings.Contains(out, "unmerged-local-secret") || !strings.Contains(out, "(none)") {
		t.Fatalf("local unmerged rework leaked: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Malformed rework.md on origin/main warns on stderr and does not crash.
	f.write(".trackers/z-nile/issues/done/f0112/f0112.md", issueDoc("f0112", "feature", "Bad rework", "normal", "pipeline", "ready", "done", nil))
	f.write(".trackers/z-nile/issues/done/f0112/rework.md", "not a valid rework header\n")
	f.commitMain("add malformed rework")
	code, out, errOut = f.runZn(f.root, nil, "lessons", "--approval", "f0110")
	if code != 0 || !strings.Contains(errOut, "f0112") {
		t.Fatalf("malformed rework should exit 0 and warn naming f0112: code=%d stdout=%q stderr=%q", code, out, errOut)
	}

	// Invalid option combinations and bad --limit exit 2.
	for _, args := range [][]string{
		{"lessons", "--approval", "--check"},
		{"lessons", "--approval", "--graduate"},
		{"lessons", "--approval", "--tag", "x"},
		{"lessons", "--approval", "--limit", "0"},
		{"lessons", "--approval", "--limit", "abc"},
	} {
		bc, _, be := f.runZn(f.root, nil, args...)
		if bc != 2 || !strings.Contains(be, "--approval") {
			t.Fatalf("%v: expected exit 2 mentioning --approval, got code=%d stderr=%q", args, bc, be)
		}
	}

	// Unknown issue ID exits 1 naming the missing ID.
	mc, _, me := f.runZn(f.root, nil, "lessons", "--approval", "f0999")
	if mc != 1 || !strings.Contains(me, "f0999") {
		t.Fatalf("missing issue ID: expected exit 1 naming f0999, got code=%d stderr=%q", mc, me)
	}
}

// AC3: `approve --walk <id> --queue` includes `- approval & rejection lessons:` in brief.md when matching
// history exists, omits it completely when zero patterns match, and never alters queue.tsv verdicts.
func TestAC3_ApproveBriefSurfacesApprovalLessonsAndOmitsWhenEmpty(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	// Case 1: waiting ticket with zero matching history -> no section in brief.md.
	f.write(".trackers/z-nile/issues/c0120/c0120.md", issueDoc("c0120", "chore", "No history chore", "easy", "ui", "ready", "prepared-one-two-three", []string{"z-nile/app/a.js"}))
	f.write(".trackers/z-nile/issues/c0120/check.sh", "#!/usr/bin/env bash\nfinish\n")
	f.write(".trackers/z-nile/issues/c0120/guesses.md", "# guesses\n- G1 (design, 2026-12-20): layout Chose: single Why: simple\n")
	f.commitMain("add c0120")

	c1, out1, err1 := f.runZn(f.root, nil, "approve", "--walk", "c0120", "--queue")
	if c1 != 0 {
		t.Fatalf("approve --walk c0120 --queue failed: code=%d stdout=%q stderr=%q", c1, out1, err1)
	}
	brief1 := readBriefForRun(t, f.root, out1)
	if strings.Contains(brief1, "approval & rejection lessons") {
		t.Fatalf("expected brief.md to omit approval & rejection lessons when empty, got:\n%s", brief1)
	}

	// Case 2: waiting ticket with matching rejection history -> section appears, queue verdict stays waits.
	f.write(".trackers/z-nile/issues/f0121/f0121.md", issueDoc("f0121", "feature", "Needs approval walkthrough", "normal", "pipeline", "ready", "prepared-red-blue-green", []string{"z-nile/go/internal/cmd/lessons/lessons.go"}, "pre-code"))
	f.write(".trackers/z-nile/issues/f0121/check.sh", "#!/usr/bin/env bash\nfinish\n")
	f.write(".trackers/z-nile/issues/f0121/guesses.md", "# guesses\n- G1 (design, 2026-12-20): flag Chose: bool Why: simple\n")
	f.write(".trackers/z-nile/issues/done/f0122/f0122.md", issueDoc("f0122", "feature", "Prior lessons feature", "normal", "pipeline", "ready", "done", []string{"z-nile/go/internal/cmd/lessons/"}))
	f.write(".trackers/z-nile/issues/done/f0122/rework.md", reworkEntry(1, "design", "2026-12-22T09:00:00Z", "keep usage text compatible with c0455", "", "", '2'))
	f.commitMain("add f0121 and prior rejection f0122")

	c2, out2, err2 := f.runZn(f.root, nil, "approve", "--walk", "f0121", "--queue")
	if c2 != 0 {
		t.Fatalf("approve --walk f0121 --queue failed: code=%d stdout=%q stderr=%q", c2, out2, err2)
	}
	brief2 := readBriefForRun(t, f.root, out2)
	if !strings.Contains(brief2, "- approval & rejection lessons:") {
		t.Fatalf("expected brief.md to include '- approval & rejection lessons:', got:\n%s", brief2)
	}
	if !strings.Contains(brief2, "f0122") || !strings.Contains(brief2, "keep usage text compatible with c0455") {
		t.Fatalf("expected brief.md to cite f0122 objection, got:\n%s", brief2)
	}
	q2 := readQueueForRun(t, f.root, out2)
	if !strings.Contains(q2, "f0121\t") || !strings.Contains(q2, "\twaits\t") {
		t.Fatalf("expected f0121 verdict to stay waits in queue.tsv, got:\n%s", q2)
	}
}

// AC4: Surfacing approval lessons never modifies approval-rules.toml, emits no rule-promotion proposals,
// leaves digest.tsv unchanged when f0639 rules exist, and ignores outcomes.md and AI review files.
func TestAC4_NonGoalRuleGateAndDigestUntouched(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	rulesTOML := `version = 1

[[rule]]
id = "chore-easy-pipeline"
status = "approved"
summary = "Easy chores in pipeline"
type = ["chore"]
risk = ["easy"]
tributary = ["pipeline"]
approved_by = "human:Owner Test"
approved_at = "2026-12-20T00:00:00Z"
`
	f.write(".trackers/z-nile/approval-rules.toml", rulesTOML)
	f.write(".trackers/z-nile/outcomes.md", "# outcomes\n- fake-outcome-canary: should never appear\n")
	f.write(".trackers/z-nile/issues/c0130/c0130.md", issueDoc("c0130", "chore", "Clean chore A", "easy", "pipeline", "ready", "prepared-one-two-four", []string{"z-nile/skills/z-design/SKILL.md"}, "pre-code"))
	f.write(".trackers/z-nile/issues/c0130/check.sh", "#!/usr/bin/env bash\nfinish\n")
	f.write(".trackers/z-nile/issues/c0131/c0131.md", issueDoc("c0131", "chore", "Clean chore B", "easy", "pipeline", "ready", "prepared-one-two-five", []string{"z-nile/skills/z-approve/SKILL.md"}, "pre-code"))
	f.write(".trackers/z-nile/issues/c0131/check.sh", "#!/usr/bin/env bash\nfinish\n")

	f.write(".trackers/z-nile/issues/done/c0132/c0132.md", issueDoc("c0132", "chore", "Prior chore", "easy", "pipeline", "ready", "done", []string{"z-nile/skills/"}))
	f.write(".trackers/z-nile/issues/done/c0132/rework.md", reworkEntry(1, "design", "2026-12-22T08:00:00Z", "keep non-goals crisp", "", "", '3'))
	f.write(".trackers/z-nile/issues/done/c0132/design-review-001.md", "# Design review 001\n\n### F1 [low] ai-review-canary-never-shown\nEvidence: x\nVerdict: approve\n")
	f.commitMain("seed rules and noise")

	code, out, errOut := f.runZn(f.root, nil, "lessons", "--approval", "c0130")
	if code != 0 {
		t.Fatalf("lessons --approval c0130 failed: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if !strings.Contains(out, "c0132") {
		t.Fatalf("expected matching rejection c0132, got:\n%s", out)
	}
	for _, forbidden := range []string{"fake-outcome-canary", "ai-review-canary-never-shown", "--rule-approve", "proposed rule"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("forbidden non-goal/noise token %q in output:\n%s", forbidden, out)
		}
	}
	if got := f.read(".trackers/z-nile/approval-rules.toml"); got != rulesTOML {
		t.Fatalf("approval-rules.toml was modified:\n%s", got)
	}

	// Running approve --queue must leave approval-rules.toml untouched and never drop digest members if f0639 is active.
	qCode, qOut, qErr := f.runZn(f.root, nil, "approve", "--walk", "c0130", "--queue")
	if qCode != 0 {
		t.Fatalf("approve --walk c0130 --queue failed: code=%d stdout=%q stderr=%q", qCode, qOut, qErr)
	}
	if got := f.read(".trackers/z-nile/approval-rules.toml"); got != rulesTOML {
		t.Fatalf("approval-rules.toml changed after approve --queue:\n%s", got)
	}
	brief := readBriefForRun(t, f.root, qOut)
	if strings.Contains(brief, "fake-outcome-canary") || strings.Contains(brief, "ai-review-canary-never-shown") {
		t.Fatalf("brief leaked outcomes/ai-review noise:\n%s", brief)
	}
	// If f0639 digest.tsv is present, verify c0130 remains eligible (lessons never alter digest membership).
	for _, line := range strings.Split(qOut, "\n") {
		if strings.HasPrefix(line, "brief: ") {
			p := strings.TrimSpace(strings.TrimPrefix(line, "brief: "))
			if !filepath.IsAbs(p) {
				p = filepath.Join(f.root, p)
			}
			dp := filepath.Join(filepath.Dir(p), "digest.tsv")
			if b, err := os.ReadFile(dp); err == nil {
				if !strings.Contains(string(b), "c0130\t") {
					t.Fatalf("expected c0130 to stay in digest.tsv, got:\n%s", b)
				}
			}
		}
	}
}

// AC5: z-design and z-approve skills document the approval lessons consumer without instructing rule changes or self-approval.
func TestAC5_DesignAndApproveSkillsDocumentConsumer(t *testing.T) {
	t.Parallel()
	znRoot := os.Getenv("ZN_ROOT")
	if znRoot == "" {
		znRoot = filepath.Join("..", "..")
	}
	designBytes, err := os.ReadFile(filepath.Join(znRoot, "z-nile", "skills", "z-design", "SKILL.md"))
	if err != nil {
		t.Fatalf("read z-design skill: %v", err)
	}
	approveBytes, err := os.ReadFile(filepath.Join(znRoot, "z-nile", "skills", "z-approve", "SKILL.md"))
	if err != nil {
		t.Fatalf("read z-approve skill: %v", err)
	}
	design := string(designBytes)
	approve := string(approveBytes)
	if !strings.Contains(design, "zn lessons --approval") {
		t.Errorf("z-design/SKILL.md must instruct running zn lessons --approval")
	}
	if !strings.Contains(approve, "approval & rejection lessons") {
		t.Errorf("z-approve/SKILL.md must direct walkthroughs to review approval & rejection lessons in brief.md")
	}
	if strings.Contains(approve, "rule-approve") || strings.Contains(design, "rule-approve") {
		t.Errorf("skills must not add rule-promotion instructions in f0767")
	}
}
