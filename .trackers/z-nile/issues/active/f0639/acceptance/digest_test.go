package f0639_test

// f0639 acceptance tests (sequestered, strictly black-box over the compiled `zn` binary in throwaway git fixtures).
// Standard library only; one test per checked acceptance criterion (c0665).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	if override := os.Getenv("F0639_TEST_ZN_BIN"); override != "" {
		return override
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0639-bin-*")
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
	f.write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline.\"\n")
	f.write(".trackers/next", "issue 100 alpha-bravo\nraft 100 alpha-bravo\n")
	f.commitMain("seed repo")
	return f
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	full := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) commitMain(msg string) {
	f.t.Helper()
	f.git(f.root, "add", "-A")
	f.git(f.root, "commit", "-qm", msg)
	f.git(f.root, "push", "-qu", "origin", "main")
	f.git(f.root, "fetch", "-q", "origin", "main")
}

func (f *fixture) pullMain() {
	f.t.Helper()
	f.git(f.root, "fetch", "-q", "origin", "main")
	f.git(f.root, "merge", "--ff-only", "-q", "origin/main")
}

func (f *fixture) addIssue(id, typ, risk, trib, approval, title string, size int, touched string, extraDir map[string]string) {
	f.t.Helper()
	dir := ".trackers/z-nile/issues/" + id
	sizeLine := ""
	if size > 0 {
		sizeLine = fmt.Sprintf("size: %d\n", size)
	}
	touchedBlock := "- `z-nile/skills/zz-rules/SKILL.md`\n"
	if touched != "" {
		touchedBlock = touched
	}
	doc := fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
raft: 
depends_on: []
tributary: %s
risk: %s
approval: %s
%semergent: false
design: ready
created: 2026-12-24
idea: challenged
status: prepared-quiet-silver-lark
---

# %s: %s

## Problem
- Problem for %s.

## Solution
- Solution for %s.

## Design
- Design for %s.

### Touched modules
%s
## Test plan
- Unit test.

## Acceptance criteria

### Checked
- AC1: ok

## Open to the human
none
`, id, typ, title, id, trib, risk, approval, sizeLine, id, title, id, id, id, touchedBlock)
	f.write(dir+"/"+id+".md", doc)
	f.write(dir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	for rel, content := range extraDir {
		f.write(dir+"/"+rel, content)
	}
}

func (f *fixture) runZn(dir string, extraEnv []string, stdin string, args ...string) (stdout, stderr string, code int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, znBin(f.t), args...)
	cmd.Dir = dir
	cmd.Env = append(append([]string(nil), f.env...), extraEnv...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.WaitDelay = 2 * time.Second
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec zn %v: %v", args, err)
		}
	}
	return outBuf.String(), errBuf.String(), code
}

func (f *fixture) runZnTTY(dir string, extraEnv []string, input string, args ...string) (stdout, stderr string, code int) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bin := znBin(f.t)
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		scriptArgs := append([]string{"-q", "/dev/null", bin}, args...)
		cmd = exec.CommandContext(ctx, "/usr/bin/script", scriptArgs...)
	} else {
		quoted := append([]string{bin}, args...)
		for i, a := range quoted {
			quoted[i] = "'" + strings.ReplaceAll(a, "'", "'\"'\"'") + "'"
		}
		cmd = exec.CommandContext(ctx, "script", "-qec", strings.Join(quoted, " "), "/dev/null")
	}
	cmd.Dir = dir
	cmd.Env = append(append([]string(nil), f.env...), extraEnv...)
	cmd.WaitDelay = 2 * time.Second
	inPipe, err := cmd.StdinPipe()
	if err != nil {
		f.t.Fatalf("stdin pipe: %v", err)
	}
	var outBuf, errBuf bytes.Buffer
	var outMu sync.Mutex
	cmd.Stdout = &lockedWriter{mu: &outMu, buf: &outBuf}
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		f.t.Fatalf("start tty zn %v: %v", args, err)
	}
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			outMu.Lock()
			seen := strings.Contains(outBuf.String(), "[y/N]")
			outMu.Unlock()
			if seen {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		_, _ = io.WriteString(inPipe, input)
		time.Sleep(150 * time.Millisecond)
		_ = inPipe.Close()
	}()
	err = cmd.Wait()
	<-sent
	code = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec tty zn %v: %v", args, err)
		}
	}
	outMu.Lock()
	defer outMu.Unlock()
	return outBuf.String(), errBuf.String(), code
}

type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func runIDFromQueue(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "approval run "); ok {
			id, _, _ := strings.Cut(rest, ":")
			return strings.TrimSpace(id)
		}
	}
	t.Fatalf("no approval run id found in queue output:\n%s", out)
	return ""
}

const validApprovedRule = `version = 1

[[rule]]
id = "chore-easy-pipeline"
status = "approved"
summary = "Easy chores in pipeline"
type = ["chore"]
risk = ["easy"]
tributary = ["pipeline"]
source = "manual"
evidence_count = 0
approved_by = "human:Owner Test"
approved_at = "2026-12-24T20:00:00Z"
`

func TestAC1_UnclassifiedDefaultsHighRiskAndConfigProtected(t *testing.T) {
	t.Parallel()

	// 1. No approval-rules.toml -> legacy one-at-a-time output with no digest and no stderr warning.
	f := newFixture(t)
	f.addIssue("c0011", "chore", "easy", "pipeline", "pre-code", "First chore", 20, "", nil)
	f.addIssue("c0012", "chore", "easy", "pipeline", "pre-code", "Second chore", 20, "", nil)
	f.commitMain("add chores")
	out, stderr, code := f.runZn(f.root, nil, "", "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue failed (%d): %s", code, stderr)
	}
	if strings.Contains(out, "digest (") {
		t.Fatalf("expected no digest without approved rules, got:\n%s", out)
	}
	if !strings.Contains(out, "1. c0011 First chore:") || !strings.Contains(out, "2. c0012 Second chore:") {
		t.Fatalf("expected legacy numbered queue lines, got:\n%s", out)
	}

	// 2. Proposed rule + unmerged working-tree approved rule never widen classification.
	f.write(".trackers/z-nile/approval-rules.toml", strings.Replace(validApprovedRule, `status = "approved"`, `status = "proposed"`, 1))
	f.commitMain("add proposed rule")
	f.write(".trackers/z-nile/approval-rules.toml", validApprovedRule) // uncommitted local edit
	out, stderr, code = f.runZn(f.root, nil, "", "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue with proposed/local rule failed (%d): %s", code, stderr)
	}
	if strings.Contains(out, "digest (") {
		t.Fatalf("proposed or unmerged working-tree rule must not create a digest:\n%s", out)
	}

	// 3. Malformed approval-rules.toml on origin/main fails closed to high-risk.
	f.write(".trackers/z-nile/approval-rules.toml", "version = 99\nbad = [\n")
	f.commitMain("malformed rules")
	out, stderr, code = f.runZn(f.root, nil, "", "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue should fail closed without crashing (%d): %s", code, stderr)
	}
	if strings.Contains(out, "digest (") {
		t.Fatalf("malformed rules must not create a digest:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(stderr), "approval-rules.toml") {
		t.Fatalf("expected stderr warning naming approval-rules.toml, got: %q", stderr)
	}

	// 4. Dispatched wrapper rejects pushing approval-rules.toml via trackerstate.IsConfig.
	f.write(".trackers/z-nile/approval-rules.toml", validApprovedRule)
	f.git(f.root, "add", ".trackers/z-nile/approval-rules.toml")
	f.git(f.root, "commit", "-qm", "agent tries to push rules")
	_, wrapErr, wrapCode := f.runZn(f.root, []string{"ZN_DISPATCH=1", "ZN_REAL_GIT=" + realGitPath()}, "", "wrap", "--", "git", "push", "origin", "HEAD:refs/heads/main")
	if wrapCode == 0 {
		t.Fatalf("expected wrap -- git push to refuse approval-rules.toml")
	}
	if !strings.Contains(wrapErr, "approval-rules.toml") {
		t.Fatalf("expected refusal naming approval-rules.toml, got: %q", wrapErr)
	}
}

func TestAC2_MatchingApprovedRuleFormsOneDigest(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write(".trackers/z-nile/approval-rules.toml", validApprovedRule)
	f.addIssue("c0021", "chore", "easy", "pipeline", "pre-code", "Update help line", 15, "", nil)
	f.addIssue("c0022", "chore", "easy", "pipeline", "pre-code", "Tighten doc link", 25, "", nil)
	f.addIssue("f0023", "feature", "normal", "pipeline", "pre-code", "New feature", 80, "", nil)
	f.commitMain("add rules and tickets")

	out, stderr, code := f.runZn(f.root, nil, "", "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue failed (%d): %s", code, stderr)
	}
	runID := runIDFromQueue(t, out)
	if !strings.Contains(out, "digest (") || !strings.Contains(out, "chore-easy-pipeline") {
		t.Fatalf("expected digest naming rule chore-easy-pipeline, got:\n%s", out)
	}
	if !strings.Contains(out, "c0021 Update help line") || !strings.Contains(out, "c0022 Tighten doc link") {
		t.Fatalf("expected every covered ticket listed by id and title, got:\n%s", out)
	}
	if !strings.Contains(out, "one-at-a-time") || !strings.Contains(out, "f0023 New feature") {
		t.Fatalf("expected unclassified feature in one-at-a-time section, got:\n%s", out)
	}
	digestPath := filepath.Join(f.root, ".cache", "approve", runID, "digest.tsv")
	raw, err := os.ReadFile(digestPath)
	if err != nil {
		t.Fatalf("expected digest.tsv at %s: %v", digestPath, err)
	}
	text := string(raw)
	if !strings.HasPrefix(text, "id\trule\thash\ttitle\n") {
		t.Fatalf("unexpected digest.tsv header: %q", text)
	}
	if !strings.Contains(text, "c0021\tchore-easy-pipeline\t") || !strings.Contains(text, "c0022\tchore-easy-pipeline\t") {
		t.Fatalf("digest.tsv missing covered tickets:\n%s", text)
	}
	if strings.Contains(text, "f0023") {
		t.Fatalf("digest.tsv must not include unclassified f0023:\n%s", text)
	}
}

func TestAC3_NotableTicketsExcludedFromDigest(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write(".trackers/z-nile/approval-rules.toml", validApprovedRule)
	f.addIssue("c0031", "chore", "easy", "pipeline", "pre-code", "Clean ticket", 10, "", nil)
	f.addIssue("c0032", "chore", "easy", "pipeline", "pre-code", "Guessed ticket", 10, "", map[string]string{
		"guesses.md": "# guesses\n- G1 (design, 2026-12-24): Pick name? Chose: alpha Why: shorter.\n",
	})
	f.addIssue("c0033", "chore", "easy", "pipeline", "pre-code", "Reworked ticket", 10, "", map[string]string{
		"rework.md": "# rework\n\n## W1 (design, 2026-12-24T12:00:00Z)\n- guess: none\n- rejected: 0000000000000000000000000000000000000000000000000000000000000000\n- owner: fix wording\n",
	})
	f.addIssue("c0034", "chore", "easy", "pipeline", "pre-code", "Failed dispatch ticket", 10, "", nil)
	f.addIssue("c0035", "chore", "easy", "pipeline", "pre-code", "Failed results ticket", 10, "", map[string]string{
		"results.txt": "FAIL\tz-nile/tests/sample.spec.luau\n",
	})
	f.commitMain("add clean and notable tickets")

	dispatchDir := filepath.Join(f.root, ".cache", "dispatch", "c0034")
	if err := os.MkdirAll(dispatchDir, 0o755); err != nil {
		t.Fatal(err)
	}
	attempts := "step\toutcome\tstarted\tended\tquestions\nz-design\tfailed\t2026-12-24T10:00:00Z\t2026-12-24T10:01:00Z\tno\n"
	if err := os.WriteFile(filepath.Join(dispatchDir, "attempts.tsv"), []byte(attempts), 0o644); err != nil {
		t.Fatal(err)
	}

	out, stderr, code := f.runZn(f.root, nil, "", "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue failed (%d): %s", code, stderr)
	}
	runID := runIDFromQueue(t, out)
	raw, err := os.ReadFile(filepath.Join(f.root, ".cache", "approve", runID, "digest.tsv"))
	if err != nil {
		t.Fatalf("read digest.tsv: %v", err)
	}
	digest := string(raw)
	if !strings.Contains(digest, "c0031\t") {
		t.Fatalf("clean c0031 should be in digest:\n%s", digest)
	}
	for _, excluded := range []string{"c0032", "c0033", "c0034", "c0035"} {
		if strings.Contains(digest, excluded) {
			t.Fatalf("notable %s must not be in digest:\n%s", excluded, digest)
		}
	}
	for _, want := range []string{"open guess", "reject in history", "failed check"} {
		if !strings.Contains(strings.ToLower(out), want) {
			t.Fatalf("expected queue output to explain exclusion reason %q, got:\n%s", want, out)
		}
	}
}

func TestAC4_DigestApprovesOnlySeenVerifiedTickets(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write(".trackers/z-nile/approval-rules.toml", validApprovedRule)
	f.addIssue("c0041", "chore", "easy", "pipeline", "pre-code", "Stable chore one", 10, "", nil)
	f.addIssue("c0042", "chore", "easy", "pipeline", "pre-code", "Stable chore two", 10, "", nil)
	f.addIssue("c0043", "chore", "easy", "pipeline", "pre-code", "Drifted chore", 10, "", nil)
	f.addIssue("c0045", "chore", "easy", "pipeline", "pre-code", "Newly notable chore", 10, "", nil)
	f.commitMain("add four clean chores")

	out, stderr, code := f.runZn(f.root, nil, "", "approve", "--queue")
	if code != 0 {
		t.Fatalf("approve --queue failed (%d): %s", code, stderr)
	}
	runID := runIDFromQueue(t, out)

	// Record digest ruling.
	_, stderr, code = f.runZn(f.root, nil, "", "approve", "--ruling", runID, "digest", "approve")
	if code != 0 {
		t.Fatalf("approve --ruling digest approve failed (%d): %s", code, stderr)
	}

	// Drift c0043, mark c0045 newly notable (failed dispatch), AND add unseen c0044.
	c0043Doc := ".trackers/z-nile/issues/c0043/c0043.md"
	rawDoc, err := os.ReadFile(filepath.Join(f.root, c0043Doc))
	if err != nil {
		t.Fatal(err)
	}
	f.write(c0043Doc, strings.Replace(string(rawDoc), "Solution for c0043.", "Changed solution for c0043.", 1))
	f.addIssue("c0044", "chore", "easy", "pipeline", "pre-code", "Unseen chore", 10, "", nil)
	f.commitMain("drift c0043 and add unseen c0044")
	dDir := filepath.Join(f.root, ".cache", "dispatch", "c0045")
	if err := os.MkdirAll(dDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dDir, "attempts.tsv"), []byte("step\toutcome\tstarted\tended\tquestions\nz-design\tfailed\t2026-12-24T10:00:00Z\t2026-12-24T10:01:00Z\tno\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Apply in a real TTY with one "y" confirmation (must exit 0 even with dropped tickets).
	applyOut, applyErr, applyCode := f.runZnTTY(f.root, nil, "y\n", "approve", "--apply", runID)
	if applyCode != 0 {
		t.Fatalf("approve --apply failed (%d):\nout=%s\nerr=%s", applyCode, applyOut, applyErr)
	}
	if !strings.Contains(applyOut, "c0041") || !strings.Contains(applyOut, "Stable chore one") ||
		!strings.Contains(applyOut, "c0042") || !strings.Contains(applyOut, "Stable chore two") {
		t.Fatalf("expected apply prompt to list verified tickets by id and title:\n%s", applyOut)
	}
	f.pullMain()
	for _, approvedID := range []string{"c0041", "c0042"} {
		for _, file := range []string{"approval.md", "provenance.md"} {
			p := filepath.Join(f.root, ".trackers/z-nile/issues", approvedID, file)
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("expected %s to be recorded for %s: %v", file, approvedID, err)
			}
		}
	}
	for _, untouchedID := range []string{"c0043", "c0044", "c0045"} {
		p := filepath.Join(f.root, ".trackers/z-nile/issues", untouchedID, "approval.md")
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s must NOT be approved by the digest", untouchedID)
		}
	}
}

func TestAC5_HistoryOnlyProposalsRequireHumanApproval(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Seed 4 realistic approval.md rows (raw git name, NO "human:" prefix) + 1 provenance.md-only human approval (total = 5).
	for i := 1; i <= 4; i++ {
		id := fmt.Sprintf("c005%d", i)
		f.addIssue(id, "chore", "easy", "pipeline", "pre-code", "Clean chore "+id, 10, "", map[string]string{
			"approval.md": fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-20T00:00:00Z\tOwner Test\t%s\tdesign=%s\n", strings.Repeat("a", 64), strings.Repeat("a", 64)),
		})
	}
	f.addIssue("c0055", "chore", "easy", "pipeline", "pre-code", "Clean chore c0055", 10, "", map[string]string{
		"provenance.md": "# Provenance: c0055\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 00:00 | approved | human:Owner Test | design=aaaaaaaaaaaa |\n",
	})
	// Seed 4 human + 1 agent-only provenance easy chores in another bucket (must NOT hit 5 human approvals).
	for i := 1; i <= 4; i++ {
		id := fmt.Sprintf("c005%d", i+5)
		f.addIssue(id, "chore", "normal", "pipeline", "pre-code", "Normal chore "+id, 10, "", map[string]string{
			"approval.md": fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-20T00:00:00Z\tOwner Test\t%s\tdesign=%s\n", strings.Repeat("d", 64), strings.Repeat("d", 64)),
		})
	}
	f.addIssue("c0060", "chore", "normal", "pipeline", "pre-code", "Agent-only c0060", 10, "", map[string]string{
		"provenance.md": "# Provenance: c0060\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-20 00:00 | approved | agent:bot effort high | design=dddddddddddd |\n",
	})
	// Seed 5 human-approved easy defects, one with a rework rejection (must NOT propose).
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("d006%d", i)
		extra := map[string]string{
			"approval.md": fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-20T00:00:00Z\tOwner Test\t%s\tdesign=%s\n", strings.Repeat("b", 64), strings.Repeat("b", 64)),
		}
		if i == 3 {
			extra["rework.md"] = "# rework\n\n## W1 (design, 2026-12-20T01:00:00Z)\n- guess: none\n- rejected: 0000000000000000000000000000000000000000000000000000000000000000\n- owner: rejected\n"
		}
		f.addIssue(id, "defect", "easy", "pipeline", "pre-code", "Defect "+id, 10, "", extra)
	}
	// Seed 5 human-approved risky features (must NEVER propose).
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("f007%d", i)
		f.addIssue(id, "feature", "risky", "pipeline", "pre-code", "Risky "+id, 50, "", map[string]string{
			"approval.md": fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-20T00:00:00Z\tOwner Test\t%s\tdesign=%s\n", strings.Repeat("c", 64), strings.Repeat("c", 64)),
		})
	}
	// Seed 5 outcomes.md rows with zero owner approvals (must NOT propose).
	f.write(".trackers/z-nile/outcomes.md", "# Outcomes\n\n| merged | merged_at | filed_at | kind | ref | risk | approval | findings | flagged | summary |\n|---|---|---|---|---|---|---|---|---|---|\n"+
		"| abcdef1 | 2026-12-20T00:00:00Z | 2026-12-20T00:00:00Z | revert | f0091 | easy | auto | none | no | s |\n")
	f.commitMain("seed history")

	out, stderr, code := f.runZn(f.root, nil, "", "approve", "--rules")
	if code != 0 {
		t.Fatalf("approve --rules failed (%d): %s", code, stderr)
	}
	if !strings.Contains(out, "proposed") || !strings.Contains(out, "chore-easy-pipeline-pre-code") {
		t.Fatalf("expected proposed chore-easy-pipeline-pre-code rule:\n%s", out)
	}
	for _, forbidden := range []string{"chore-normal-pipeline-pre-code", "defect-easy-pipeline-pre-code", "feature-risky"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("bucket %s must not be proposed:\n%s", forbidden, out)
		}
	}

	// Non-TTY AND agent sessions must be refused for all three --rule-* commands.
	for _, flag := range []string{"--rule-approve", "--rule-reject", "--rule-revoke"} {
		if _, refErr, refCode := f.runZn(f.root, []string{"CLAUDECODE=1"}, "", "approve", flag, "chore-easy-pipeline-pre-code"); refCode == 0 || !strings.Contains(strings.ToLower(refErr), "refused") {
			t.Fatalf("expected agent %s refusal, got code=%d err=%q", flag, refCode, refErr)
		}
		if _, refErr, refCode := f.runZn(f.root, nil, "", "approve", flag, "chore-easy-pipeline-pre-code"); refCode == 0 || !strings.Contains(strings.ToLower(refErr), "refused") {
			t.Fatalf("expected non-TTY %s refusal, got code=%d err=%q", flag, refCode, refErr)
		}
	}

	// Approve rule in human TTY -> enables digest for waiting pre-code c0080.
	ruleID := "chore-easy-pipeline-pre-code"
	if appOut, appErr, appCode := f.runZnTTY(f.root, nil, "y\n", "approve", "--rule-approve", ruleID); appCode != 0 {
		t.Fatalf("approve --rule-approve failed (%d):\nout=%s\nerr=%s", appCode, appOut, appErr)
	}
	f.pullMain()
	f.addIssue("c0080", "chore", "easy", "pipeline", "pre-code", "Post-approve chore", 10, "", nil)
	f.commitMain("add post-approve chore")
	qOut, qErr, qCode := f.runZn(f.root, nil, "", "approve", "--queue")
	if qCode != 0 {
		t.Fatalf("approve --queue after rule-approve failed (%d): %s", qCode, qErr)
	}
	if !strings.Contains(qOut, "digest (") || !strings.Contains(qOut, "c0080 Post-approve chore") {
		t.Fatalf("approved rule must put waiting c0080 into digest:\n%s", qOut)
	}

	// Revoke rule in human TTY -> c0080 still waits, now one-at-a-time (no digest).
	if revOut, revErr, revCode := f.runZnTTY(f.root, nil, "y\n", "approve", "--rule-revoke", ruleID); revCode != 0 {
		t.Fatalf("approve --rule-revoke failed (%d):\nout=%s\nerr=%s", revCode, revOut, revErr)
	}
	f.pullMain()
	qOut, qErr, qCode = f.runZn(f.root, nil, "", "approve", "--queue")
	if qCode != 0 {
		t.Fatalf("approve --queue after revoke failed (%d): %s", qCode, qErr)
	}
	if strings.Contains(qOut, "digest (") || !strings.Contains(qOut, "c0080 Post-approve chore") {
		t.Fatalf("revoked rule must keep c0080 waiting one-at-a-time without digest:\n%s", qOut)
	}

	// Reject a second clean proposed bucket -> must not be re-proposed on --rules.
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("c008%d", i)
		f.addIssue(id, "chore", "easy", "pipeline", "post-code", "Post chore "+id, 10, "", map[string]string{
			"approval.md": fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n2026-12-20T00:00:00Z\tOwner Test\t%s\tdesign=%s\n", strings.Repeat("e", 64), strings.Repeat("e", 64)),
		})
	}
	f.commitMain("add second clean history bucket")
	rejID := "chore-easy-pipeline-post-code"
	if out2, err2, code2 := f.runZn(f.root, nil, "", "approve", "--rules"); code2 != 0 || !strings.Contains(out2, rejID) {
		t.Fatalf("expected second proposed bucket %s before reject: code=%d out=%s err=%s", rejID, code2, out2, err2)
	}
	if rejOut, rejErr, rejCode := f.runZnTTY(f.root, nil, "y\n", "approve", "--rule-reject", rejID); rejCode != 0 {
		t.Fatalf("approve --rule-reject failed (%d):\nout=%s\nerr=%s", rejCode, rejOut, rejErr)
	}
	f.pullMain()
	if out3, err3, code3 := f.runZn(f.root, nil, "", "approve", "--rules"); code3 != 0 || strings.Contains(out3, "proposed  "+rejID) {
		t.Fatalf("rejected rule %s must not be re-proposed: code=%d out=%s err=%s", rejID, code3, out3, err3)
	}
}

func TestAC6_RuleGuardsAndLegacyUsagePreserved(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	// 1. Existing usage strings remain intact.
	out, _, code := f.runZn(f.root, nil, "", "approve", "--help")
	if code != 0 || !strings.Contains(out, "usage: approve <issue-id>") {
		t.Fatalf("unexpected approve --help: code=%d out=%q", code, out)
	}
	_, errOut, code := f.runZn(f.root, nil, "", "approve", "--queue", "--json")
	if code == 0 || !strings.Contains(errOut, "usage: approve [<R-id>] [--walk <issue-id>] [--queue] (unknown option --json)") {
		t.Fatalf("unexpected --queue --json refusal: code=%d err=%q", code, errOut)
	}

	// 2. guard-bash allows read-only --rules and refuses --rule-*, --digest, and flag-mixing/value-spoofing bypasses.
	askGuard := func(command string) bool {
		payload, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}})
		_, _, rc := f.runZn(f.root, nil, string(payload), "guard-bash")
		return rc == 0
	}
	if !askGuard("./zn approve --rules") {
		t.Fatalf("expected guard-bash to allow read-only ./zn approve --rules")
	}
	for _, blocked := range []string{
		"./zn approve --rule-approve chore-easy-pipeline",
		"./zn approve --rule-reject chore-easy-pipeline",
		"./zn approve --rule-revoke chore-easy-pipeline",
		"./zn approve --digest 20261224T120000Z-abcd",
		"./zn approve --rules --rule-approve chore-easy-pipeline",
		"./zn approve --check --digest 20261224T120000Z-abcd",
		"./zn approve --rule-approve --help",
	} {
		if askGuard(blocked) {
			t.Fatalf("expected guard-bash to refuse %q", blocked)
		}
	}

	// 3. Invalid rules (risky, catch-all empty, unknown key, duplicate ID, non-human approved_by) fail closed on both --rules and --queue.
	f.addIssue("c0091", "chore", "easy", "pipeline", "pre-code", "Guard chore", 10, "", nil)
	for name, badTOML := range map[string]string{
		"risky": `version = 1
[[rule]]
id = "bad-risky"
status = "approved"
risk = ["risky"]
approved_by = "human:Owner Test"
approved_at = "2026-12-24T20:00:00Z"
`,
		"catch-all": `version = 1
[[rule]]
id = "bad-empty"
status = "approved"
approved_by = "human:Owner Test"
approved_at = "2026-12-24T20:00:00Z"
`,
		"unknown-key": `version = 1
[[rule]]
id = "bad-key"
status = "approved"
type = ["chore"]
bogus_key = true
approved_by = "human:Owner Test"
approved_at = "2026-12-24T20:00:00Z"
`,
		"duplicate-id": `version = 1
[[rule]]
id = "dup-id"
status = "approved"
type = ["chore"]
approved_by = "human:Owner Test"
approved_at = "2026-12-24T20:00:00Z"

[[rule]]
id = "dup-id"
status = "approved"
type = ["defect"]
approved_by = "human:Owner Test"
approved_at = "2026-12-24T20:00:00Z"
`,
		"non-human": `version = 1
[[rule]]
id = "bad-actor"
status = "approved"
type = ["chore"]
risk = ["easy"]
approved_by = "agent:bot"
approved_at = "2026-12-24T20:00:00Z"
`,
	} {
		f.write(".trackers/z-nile/approval-rules.toml", badTOML)
		f.commitMain("bad rule " + name)
		_, rErr, rCode := f.runZn(f.root, nil, "", "approve", "--rules")
		if rCode == 0 && !strings.Contains(strings.ToLower(rErr), "approval-rules.toml") {
			t.Fatalf("invalid rule %s should fail or warn naming approval-rules.toml: code=%d err=%q", name, rCode, rErr)
		}
		qOut, qErr, qCode := f.runZn(f.root, nil, "", "approve", "--queue")
		if qCode != 0 || strings.Contains(qOut, "digest (") || !strings.Contains(strings.ToLower(qErr), "approval-rules.toml") {
			t.Fatalf("invalid rule %s should fail closed to high-risk on --queue: code=%d out=%q err=%q", name, qCode, qOut, qErr)
		}
	}
}
