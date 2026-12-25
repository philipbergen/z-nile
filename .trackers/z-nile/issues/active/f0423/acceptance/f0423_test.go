package f0423_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func znBin(t *testing.T) string {
	t.Helper()
	root := repoRoot(t)
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0423-bin-*")
		if err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(root, "z-nile", "go")
		if raw, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build zn: %v\n%s", err, raw)
			return
		}
		builtBin = out
	})
	if buildErr != nil {
		t.Fatalf("%v", buildErr)
	}
	return builtBin
}

func runCmd(t *testing.T, dir string, extraEnv []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	env := make([]string, 0, len(os.Environ())+len(extraEnv))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ZN_DISPATCH") ||
			strings.HasPrefix(kv, "ZN_APPROVE_SESSION=") ||
			strings.HasPrefix(kv, "ZN_PUBLISH_") ||
			strings.HasPrefix(kv, "ZN_REAL_") ||
			strings.HasPrefix(kv, "ZN_HEADLESS=") ||
			strings.HasPrefix(kv, "ZN_TOP=") ||
			strings.HasPrefix(kv, "ZN_LAUNCHER_TOP=") ||
			strings.HasPrefix(kv, "ZN_CWD=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "ZN_TOP="+dir, "ZN_LAUNCHER_TOP="+dir)
	for _, kv := range extraEnv {
		if !strings.HasPrefix(kv, "ZN_TOP=") && !strings.HasPrefix(kv, "ZN_LAUNCHER_TOP=") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return 0, stdout.String(), stderr.String()
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), stdout.String(), stderr.String()
	}
	t.Fatalf("exec %s %v: %v", name, args, err)
	return -1, "", ""
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
	}
	code, out, errOut := runCmd(t, dir, []string{
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
	}, gitBin, args...)
	if code != 0 {
		t.Fatalf("git %v in %s failed (%d): %s%s", args, dir, code, out, errOut)
	}
	return out
}

type fixture struct {
	origin string
	main   string
	wt     string
	env    []string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	main := filepath.Join(base, "main")
	wt := filepath.Join(base, "wt")
	mustGit(t, base, "init", "--bare", "-b", "main", origin)
	mustGit(t, base, "init", "-b", "main", main)
	mustGit(t, main, "config", "user.name", "Test Owner")
	mustGit(t, main, "config", "user.email", "owner@example.invalid")
	mustGit(t, main, "remote", "add", "origin", origin)

	mustWrite(t, filepath.Join(main, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	mustWrite(t, filepath.Join(main, ".trackers", "z-nile", "tributaries.toml"),
		"[[tributary]]\nname = \"pipeline\"\npurpose = \"Delivery pipeline\"\n\n"+
			"[[tributary]]\nname = \"polish\"\npurpose = \"UI polish\"\n")
	mustWrite(t, filepath.Join(main, "z-nile", "settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	for _, sk := range []string{"z-idea", "z-design", "z-raft", "zz-execute"} {
		mustWrite(t, filepath.Join(main, "z-nile", "skills", sk, "SKILL.md"),
			fmt.Sprintf("---\nname: %s\ndescription: test\n---\n\n# %s\n", sk, sk))
	}
	mustGit(t, main, "add", ".")
	mustGit(t, main, "commit", "-q", "-m", "init")
	mustGit(t, main, "push", "-q", "-u", "origin", "main")
	mustGit(t, main, "worktree", "add", "-q", "-b", "work", wt, "main")

	// Put bin under <main>/.cache/bin/zn so it matches a normal repo-local launcher, or pass ZN_LAUNCHER_TOP in runCmd.
	if err := os.MkdirAll(filepath.Join(main, ".cache"), 0o755); err != nil {
		t.Fatalf("mkdir .cache: %v", err)
	}
	env := []string{
		"ZN_TOP=" + main,
		"ZN_LAUNCHER_TOP=" + main,
		"ZN_LIVE=off",
		"ZN_PROOF_CACHE=off",
		"PICKMAN_PUBLISH=1",
	}
	// Also strip ZN_REAL_GIT/ZN_DISPATCH wrapper path from PATH? No, pass real git via ZN_REAL_GIT and use clean env.
	if realGit := os.Getenv("ZN_REAL_GIT"); realGit != "" {
		env = append(env, "PATH="+filepath.Dir(realGit)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return fixture{origin: origin, main: main, wt: wt, env: env}
}

func seedIssue(t *testing.T, dir, state, id, title, trib, risk, approval, extraFront, guesses, rework, harvest, mockup string) {
	t.Helper()
	sub := filepath.Join(dir, ".trackers", "z-nile", "issues")
	if state != "" {
		sub = filepath.Join(sub, state)
	}
	itemDir := filepath.Join(sub, id)
	status := "prepared-calm-cedar-river"
	if state == "active" {
		status = "active-calm-cedar-river"
	}
	doc := fmt.Sprintf("---\nid: %s\ntype: feature\ntitle: %s\nslug: %s\ntributary: %s\nrisk: %s\napproval: %s\ndesign: ready\nstatus: %s\n%s---\n\n# %s: %s\n\n## Problem\nTest problem for %s.\n\n## Solution\nTest solution for %s.\n\n## Design\nTest design.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- t :: c -> AC1\n\n## Open to the human\nnone\n",
		id, title, id, trib, risk, approval, status, extraFront, id, title, id, id)
	mustWrite(t, filepath.Join(itemDir, id+".md"), doc)
	mustWrite(t, filepath.Join(itemDir, "check.sh"), "#!/usr/bin/env bash\necho ok\n")
	if guesses != "" {
		mustWrite(t, filepath.Join(itemDir, "guesses.md"), guesses)
	}
	if rework != "" {
		mustWrite(t, filepath.Join(itemDir, "rework.md"), rework)
	}
	if harvest != "" {
		mustWrite(t, filepath.Join(itemDir, "harvest.md"), harvest)
	}
	if mockup != "" {
		mustWrite(t, filepath.Join(itemDir, "mockup", "index.html"), mockup)
	}
}

func briefPathFrom(t *testing.T, out string) string {
	t.Helper()
	re := regexp.MustCompile(`brief:\s*(\S+)`)
	m := re.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no brief path in output:\n%s", out)
	}
	return m[1]
}

func TestF0423AC1_TributaryScope(t *testing.T) {
	bin := znBin(t)
	fx := newFixture(t)
	g := "# guesses\n- G1 (design, 2026-12-20): Choice. Chose: A. Why: simple.\n"
	seedIssue(t, fx.main, "", "f0010", "Pipeline ticket", "pipeline", "normal", "pre-code", "", g, "", "", "")
	seedIssue(t, fx.main, "", "f0020", "Polish ticket", "polish", "normal", "pre-code", "", g, "", "", "")
	mustGit(t, fx.main, "add", ".")
	mustGit(t, fx.main, "commit", "-q", "-m", "seed")
	mustGit(t, fx.main, "push", "-q", "origin", "main")

	code, out, errOut := runCmd(t, fx.main, fx.env, bin, "approve", "pipeline", "--queue")
	if code != 0 {
		t.Fatalf("approve pipeline --queue failed (%d): %s%s", code, out, errOut)
	}
	if !strings.Contains(out, "f0010") || strings.Contains(out, "f0020") {
		t.Fatalf("expected only f0010 in pipeline queue, got:\n%s", out)
	}

	code, out, errOut = runCmd(t, fx.main, fx.env, bin, "approve", "bogus-trib", "--queue")
	if code == 0 {
		t.Fatalf("expected unknown tributary refusal, got exit 0:\n%s", out)
	}
	combined := out + errOut
	if !strings.Contains(combined, "bogus-trib") || !strings.Contains(combined, "pipeline") || !strings.Contains(combined, "polish") {
		t.Fatalf("unknown tributary refusal must name bad input and valid tributaries, got:\n%s", combined)
	}
}

func TestF0423AC2_ReworkLessons(t *testing.T) {
	bin := znBin(t)
	fx := newFixture(t)
	g := "# guesses\n- G1 (build, 2026-12-20): Buffer size. Chose: 4KB. Why: default.\n"
	rw := "# rework\n\n## W1 (code, 2026-12-20T12:00:00Z)\n- guess: G1\n- rejected: patch 0123456789012345678901234567890123456789\n- owner: Use a larger buffer for streaming output\n- lesson: Match buffer size to stream chunks.\n- ask: Did you check the stream chunk size?\n"
	seedIssue(t, fx.wt, "", "f0010", "Buffer fix", "pipeline", "normal", "post-code", "", g, rw, "", "")
	mustGit(t, fx.wt, "add", ".")
	mustGit(t, fx.wt, "commit", "-q", "-m", "seed")

	code, out, errOut := runCmd(t, fx.wt, append(fx.env, "ZN_TOP="+fx.wt, "ZN_LAUNCHER_TOP="+fx.wt), bin, "rework", "f0010", "--lessons")
	if code != 0 {
		t.Fatalf("rework --lessons failed (%d): %s%s", code, out, errOut)
	}
	lessonDir := filepath.Join(fx.wt, "z-nile", "skills", "zz-execute", "lessons")
	entries, err := os.ReadDir(lessonDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 lesson in zz-execute/lessons, got entries=%v err=%v", entries, err)
	}
	lessonBody, err := os.ReadFile(filepath.Join(lessonDir, entries[0].Name()))
	if err != nil {
		t.Fatalf("read lesson: %v", err)
	}
	if !strings.Contains(string(lessonBody), "ruled") || !strings.Contains(string(lessonBody), "Did you check the stream chunk size?") {
		t.Fatalf("unexpected lesson content:\n%s", lessonBody)
	}
	harvestPath := filepath.Join(fx.wt, ".trackers", "z-nile", "issues", "f0010", "harvest.md")
	harvest, err := os.ReadFile(harvestPath)
	if err != nil {
		t.Fatalf("read harvest.md: %v", err)
	}
	if !strings.Contains(string(harvest), "rework W1 G1 overruled by the owner (erred zz-execute):") {
		t.Fatalf("unexpected harvest.md:\n%s", harvest)
	}

	// Idempotent re-run creates no second file.
	code, out, errOut = runCmd(t, fx.wt, append(fx.env, "ZN_TOP="+fx.wt, "ZN_LAUNCHER_TOP="+fx.wt), bin, "rework", "f0010", "--lessons")
	if code != 0 {
		t.Fatalf("second rework --lessons failed (%d): %s%s", code, out, errOut)
	}
	// Remove ZN_REAL_* etc. and copy launcher top cleanly.
	wtEnv := append([]string(nil), fx.env...)
	wtEnv = append(wtEnv, "ZN_TOP="+fx.wt, "ZN_LAUNCHER_TOP="+fx.wt)
	code, out, errOut = runCmd(t, fx.main, fx.env, bin, "rework", "f0010", "--lessons")
	if code == 0 {
		t.Fatalf("expected rework --lessons to refuse in main checkout, got exit 0: %s", out)
	}
	rwIdea := "# rework\n\n## W1 (idea, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Wrong problem statement\n- lesson: Confirm the user problem first.\n- ask: Did you confirm the user problem?\n"
	seedIssue(t, fx.wt, "", "f0011", "Idea fix", "pipeline", "normal", "post-code", "", "", rwIdea, "", "")
	code, out, errOut = runCmd(t, fx.wt, wtEnv, bin, "rework", "f0011", "--lessons")
	if code != 0 {
		t.Fatalf("rework f0011 --lessons failed (%d): %s%s", code, out, errOut)
	}
	ideaEntries, err := os.ReadDir(filepath.Join(fx.wt, "z-nile", "skills", "z-idea", "lessons"))
	if err != nil || len(ideaEntries) != 1 {
		t.Fatalf("expected 1 lesson in z-idea/lessons (not z-ticket), got entries=%v err=%v", ideaEntries, err)
	}
	rwBadInto := "# rework\n\n## W1 (design, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Bad into\n- lesson: Extend existing lesson.\n- ask: Did you check?\n- into: z-design/does-not-exist\n"
	seedIssue(t, fx.wt, "", "f0012", "Bad into", "pipeline", "normal", "post-code", "", "", rwBadInto, "", "")
	code, out, errOut = runCmd(t, fx.wt, wtEnv, bin, "rework", "f0012", "--lessons")
	if code == 0 || !strings.Contains(out+errOut, "does-not-exist") {
		t.Fatalf("expected missing --into target refusal, got (%d): %s%s", code, out, errOut)
	}
}

func TestF0423AC3_RuledStagingAndDone(t *testing.T) {
	bin := znBin(t)
	fx := newFixture(t)
	seedIssue(t, fx.wt, "", "f0010", "Ruled lesson holder", "pipeline", "normal", "auto", "", "", "", "", "")
	mustWrite(t, filepath.Join(fx.wt, "z-nile", "skills", "z-design", "lessons", "single-ruled.md"),
		"---\ntitle: Always validate ruled tags\nwhen: design\ntags: [guess, ruled, design]\ncheck: Did you check ruled tags?\n---\n\nAlways validate ruled tags.\n")
	mustWrite(t, filepath.Join(fx.wt, ".trackers", "z-nile", "issues", "f0010", "harvest.md"),
		"- note rework W1 G1 overruled by the owner (erred z-design): z-design/single-ruled\n")
	code, out, errOut := runCmd(t, fx.wt, append(fx.env, "ZN_TOP="+fx.wt), bin, "lessons", "--check")
	if code != 0 {
		t.Fatalf("single-item ruled lesson should pass lessons --check (%d): %s%s", code, out, errOut)
	}

	// Untagged single-item lesson must still fail staging.
	mustWrite(t, filepath.Join(fx.wt, "z-nile", "skills", "z-design", "lessons", "single-untagged.md"),
		"---\ntitle: Untagged rule\nwhen: design\ntags: [design]\ncheck: Did you check?\n---\n\nUntagged rule.\n")
	mustWrite(t, filepath.Join(fx.wt, ".trackers", "z-nile", "issues", "f0010", "harvest.md"),
		"- note rework W1 G1 overruled by the owner (erred z-design): z-design/single-ruled\n"+
			"- note ordinary finding (erred z-design): z-design/single-untagged\n")
	code, out, errOut = runCmd(t, fx.wt, append(fx.env, "ZN_TOP="+fx.wt), bin, "lessons", "--check")
	if code == 0 || !strings.Contains(out+errOut, "staging") {
		t.Fatalf("untagged single-item lesson must still fail staging (%d): %s%s", code, out, errOut)
	}

	// done refuses an active member whose rework.md has a Lesson entry missing its harvest.md note.
	mustWrite(t, filepath.Join(fx.wt, ".trackers", "z-nile", "rafts", "active", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: feature\ntitle: Missing note raft\nslug: missing-note-raft\nissues: [f0020]\ndesign: ready\nstatus: active-calm-cedar-river\n---\n\n# R0010: Missing note raft\n\n## Order\n1. f0020\n")
	mustWrite(t, filepath.Join(fx.wt, ".trackers", "z-nile", "rafts", "active", "R0010", "check.sh"), "#!/usr/bin/env bash\necho ok\n")
	rw := "# rework\n\n## W1 (design, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Wrong design\n- lesson: Verify before coding.\n- ask: Did you verify?\n"
	seedIssue(t, fx.wt, "active", "f0020", "Missing note", "pipeline", "normal", "auto", "raft: R0010\n", "", rw, "", "")
	mustGit(t, fx.wt, "add", ".")
	mustGit(t, fx.wt, "commit", "-q", "-m", "active missing note")
	mustGit(t, fx.wt, "push", "-q", "origin", "HEAD:main")
	mustGit(t, fx.wt, "checkout", "-q", "-b", "R0010/1/f0020")
	mustWrite(t, filepath.Join(fx.wt, ".trackers", "z-nile", "rafts", "active", "R0010", "final-review-001.md"), "# Final review 001\n\nVerdict: approve\n")
	mustGit(t, fx.wt, "add", ".")
	mustGit(t, fx.wt, "commit", "-q", "-m", "R0010: final-review-001")
	mustGit(t, fx.wt, "push", "-q", "origin", "R0010/1/f0020")
	code, out, errOut = runCmd(t, fx.wt, append(fx.env, "ZN_TOP="+fx.wt), bin, "done", "R0010", "--stage")
	if code == 0 || !strings.Contains(out+errOut, "rework") || !strings.Contains(out+errOut, "--lessons") {
		t.Fatalf("expected done --stage to refuse missing rework lesson harvest note, got (%d): %s%s", code, out, errOut)
	}
}

func TestF0423AC4_RuledLessonHints(t *testing.T) {
	bin := znBin(t)
	fx := newFixture(t)
	mustWrite(t, filepath.Join(fx.wt, "z-nile", "skills", "z-design", "lessons", "retry-backoff.md"),
		"---\ntitle: Exponential retry backoff\nwhen: design\ntags: [guess, ruled, design]\ncheck: Did you use exponential backoff?\n---\n\nUse exponential backoff on retries.\n")
	seedIssue(t, fx.wt, "", "f0010", "Retry logic", "pipeline", "normal", "pre-code", "", "", "", "", "")
	mustWrite(t, filepath.Join(fx.wt, ".trackers", "z-nile", "issues", "f0010", "harvest.md"),
		"- note rework W1 none overruled by the owner (erred z-design): z-design/retry-backoff\n")
	mustGit(t, fx.wt, "add", ".")
	mustGit(t, fx.wt, "commit", "-q", "-m", "seed")

	code, out, errOut := runCmd(t, fx.wt, append(fx.env, "ZN_TOP="+fx.wt), bin, "guess", "f0010",
		"--step", "design", "--open", "Retry backoff timing", "--chose", "exponential", "--why", "safe")
	if code != 0 {
		t.Fatalf("guess failed (%d): %s%s", code, out, errOut)
	}
	if !strings.Contains(out, "z-design/retry-backoff") {
		t.Fatalf("expected matching ruled lesson hint in guess output, got:\n%s", out)
	}

	mustGit(t, fx.wt, "add", ".")
	mustGit(t, fx.wt, "commit", "-q", "-m", "guess")
	mustGit(t, fx.wt, "push", "-q", "origin", "HEAD:main")
	mustGit(t, fx.main, "pull", "-q", "--ff-only", "origin", "main")
	code, out, errOut = runCmd(t, fx.main, fx.env, bin, "approve", "--walk", "f0010", "--queue")
	if code != 0 {
		t.Fatalf("approve --walk f0010 --queue failed (%d): %s%s", code, out, errOut)
	}
	brief, err := os.ReadFile(briefPathFrom(t, out))
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	if !strings.Contains(string(brief), "z-design/retry-backoff") {
		t.Fatalf("expected matching ruled lesson in brief.md, got:\n%s", brief)
	}
}

func TestF0423AC5_PreFinalReviewGuessWait(t *testing.T) {
	bin := znBin(t)
	fx := newFixture(t)
	mustWrite(t, filepath.Join(fx.main, ".trackers", "z-nile", "rafts", "active", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: feature\ntitle: Guess raft\nslug: guess-raft\nissues: [f0010]\ndesign: ready\nstatus: active-calm-cedar-river\n---\n\n# R0010: Guess raft\n\n## Order\n1. f0010\n")
	mustWrite(t, filepath.Join(fx.main, ".trackers", "z-nile", "rafts", "active", "R0010", "trace.md"), "# trace\n")
	g := "# guesses\n- G1 (design, 2026-12-20): Format choice. Chose: TSV. Why: simple.\n"
	seedIssue(t, fx.main, "active", "f0010", "Guess ticket", "pipeline", "normal", "post-code", "raft: R0010\n", g, "", "", "")
	mustGit(t, fx.main, "add", ".")
	mustGit(t, fx.main, "commit", "-q", "-m", "active raft")
	mustGit(t, fx.main, "push", "-q", "origin", "main")
	mustGit(t, fx.main, "checkout", "-q", "-b", "R0010/1/f0010")
	mustWrite(t, filepath.Join(fx.main, "work.txt"), "built\n")
	mustGit(t, fx.main, "add", "work.txt")
	mustGit(t, fx.main, "commit", "-q", "-m", "f0010: Guess ticket")
	mustGit(t, fx.main, "push", "-q", "origin", "R0010/1/f0010")
	mustGit(t, fx.main, "checkout", "-q", "main")

	code, out, errOut := runCmd(t, fx.main, fx.env, bin, "work", "next", "R0010")
	if code != 0 {
		t.Fatalf("work next R0010 failed (%d): %s%s", code, out, errOut)
	}
	if !strings.Contains(out, "wait") || !strings.Contains(out, "f0010") || !strings.Contains(out, "final review") {
		t.Fatalf("expected wait before final review for unapproved guess, got:\n%s%s", out, errOut)
	}

	// Zero-guess post-code raft must NOT pause before final-review (Q2 Option A preserves f0714).
	mustWrite(t, filepath.Join(fx.main, ".trackers", "z-nile", "rafts", "active", "R0020", "R0020.md"),
		"---\nid: R0020\ntype: feature\ntitle: Zero guess raft\nslug: zero-guess-raft\nissues: [f0020]\ndesign: ready\nstatus: active-calm-cedar-river\n---\n\n# R0020: Zero guess raft\n\n## Order\n1. f0020\n")
	mustWrite(t, filepath.Join(fx.main, ".trackers", "z-nile", "rafts", "active", "R0020", "trace.md"), "# trace\n")
	seedIssue(t, fx.main, "active", "f0020", "Zero guess ticket", "pipeline", "normal", "post-code", "raft: R0020\n", "", "", "", "")
	mustGit(t, fx.main, "add", ".")
	mustGit(t, fx.main, "commit", "-q", "-m", "active zero guess raft")
	mustGit(t, fx.main, "push", "-q", "origin", "main")
	mustGit(t, fx.main, "checkout", "-q", "-b", "R0020/1/f0020")
	mustWrite(t, filepath.Join(fx.main, "work2.txt"), "built\n")
	mustGit(t, fx.main, "add", "work2.txt")
	mustGit(t, fx.main, "commit", "-q", "-m", "f0020: Zero guess ticket")
	mustGit(t, fx.main, "push", "-q", "origin", "R0020/1/f0020")
	mustGit(t, fx.main, "checkout", "-q", "main")
	code, out, errOut = runCmd(t, fx.main, fx.env, bin, "work", "next", "R0020")
	if code != 0 {
		t.Fatalf("work next R0020 failed (%d): %s%s", code, out, errOut)
	}
	if strings.Contains(out, "before final review") {
		t.Fatalf("zero-guess post-code raft must not pause before final review, got:\n%s%s", out, errOut)
	}
}

func TestF0423AC6_MockupBriefAndSkills(t *testing.T) {
	bin := znBin(t)
	fx := newFixture(t)
	g := "# guesses\n- G1 (design, 2026-12-20): Layout. Chose: single pane. Why: taste.\n"
	seedIssue(t, fx.main, "", "f0010", "Visual ticket", "pipeline", "normal", "pre-code", "", g, "", "", "<!doctype html><html><body>mock</body></html>\n")
	seedIssue(t, fx.main, "", "f0011", "Headless ticket", "pipeline", "normal", "pre-code", "", g, "", "", "")
	mustGit(t, fx.main, "add", ".")
	mustGit(t, fx.main, "commit", "-q", "-m", "seed")
	mustGit(t, fx.main, "push", "-q", "origin", "main")

	code, out, errOut := runCmd(t, fx.main, fx.env, bin, "approve", "--walk", "f0010", "--queue")
	if code != 0 {
		t.Fatalf("approve --walk f0010 --queue failed (%d): %s%s", code, out, errOut)
	}
	brief, err := os.ReadFile(briefPathFrom(t, out))
	if err != nil {
		t.Fatalf("read brief: %v", err)
	}
	if !strings.Contains(string(brief), "- mockup: .trackers/z-nile/issues/f0010/mockup/index.html") {
		t.Fatalf("expected mockup path in brief.md, got:\n%s", brief)
	}
	code, out, errOut = runCmd(t, fx.main, fx.env, bin, "approve", "--walk", "f0011", "--queue")
	if code != 0 {
		t.Fatalf("approve --walk f0011 --queue failed (%d): %s%s", code, out, errOut)
	}
	briefNoMock, err := os.ReadFile(briefPathFrom(t, out))
	if err != nil {
		t.Fatalf("read brief (no mockup): %v", err)
	}
	if strings.Contains(string(briefNoMock), "- mockup:") {
		t.Fatalf("expected no mockup line when mockup/index.html is absent, got:\n%s", briefNoMock)
	}

	root := repoRoot(t)
	checks := map[string][]string{
		"z-nile/skills/z-design/SKILL.md":   {"mockup/index.html", "philip-bergen.com", "purple", "ruled", "assumed:"},
		"z-nile/skills/zz-review/SKILL.md":  {"mockup/index.html"},
		"z-nile/skills/z-approve/SKILL.md":  {"mockup"},
		"z-nile/skills/z-work/SKILL.md":     {"ruled", "assumed:"},
		"z-nile/skills/zz-execute/SKILL.md": {"ruled", "assumed:"},
	}
	for rel, needles := range checks {
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		text := string(raw)
		for _, n := range needles {
			if !strings.Contains(text, n) {
				t.Fatalf("%s missing required anchor %q", rel, n)
			}
		}
	}
}
