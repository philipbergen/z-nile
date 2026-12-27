package rework

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gitx"
)

func testCleanPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func testRealGit(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return gitx.PreferRealGit(rg)
	}
	for _, seg := range filepath.SplitList(testCleanPath()) {
		cand := filepath.Join(seg, "git")
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return gitx.PreferRealGit(cand)
		}
	}
	t.Fatal("git not found")
	return ""
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(testRealGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\nstderr: %s", args, err, errBuf.String())
	}
	return string(out)
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReworkGuardsAndDesignIdeaPublish(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt")
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + testCleanPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Test User",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test User",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LIVE=off",
	}

	runGit(t, base, env, "init", "--bare", "-b", "main", bare)
	runGit(t, base, env, "clone", bare, mainDir)
	runGit(t, mainDir, env, "checkout", "-b", "main")
	writeFile(t, filepath.Join(mainDir, ".gitignore"), ".cache/\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/projects.toml"), "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(t, filepath.Join(mainDir, "z-nile/lib/fence.sh"), "pickman_guarded() { echo unguarded; }\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft:\ndepends_on: []\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n\n## Problem\nMissing.\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/check.sh"), "#!/usr/bin/env bash\ncheck \"AC1\" true\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0010/guesses.md"), "# guesses\n- G1 (design, 2026-12-01): q. Chose: a. Why: b.\n")
	writeFile(t, filepath.Join(mainDir, ".trackers/demo/issues/c0011/c0011.md"), "---\nid: c0011\ntype: chore\ntitle: Prep\nslug: prep\nraft:\ndepends_on: []\ndesign: ready\nstatus: preparing-amber-otter-lynx\n---\n\n# c0011\n\n## Problem\nMissing.\n")

	runGit(t, mainDir, env, "add", ".")
	runGit(t, mainDir, env, "commit", "-m", "init")
	runGit(t, mainDir, env, "push", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-b", "work", wtDir, "main")

	// --help and --lessons work even without TTY.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return false }}, []string{"--help"})
	if code != 0 || !strings.Contains(out.String(), "usage: rework ") {
		t.Fatalf("expected --help exit 0, code=%d out=%q", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return false }}, []string{"--lessons"})
	if code == 0 || !strings.Contains(errBuf.String(), "usage: rework <issue-id> --lessons") {
		t.Fatalf("expected --lessons usage refusal without issue id, code=%d stderr=%q", code, errBuf.String())
	}

	// Non-TTY refused.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return false }}, []string{"c0010", "--stage", "design", "--note", "fix"})
	if code == 0 || !strings.Contains(errBuf.String(), "without a terminal on stdin") {
		t.Fatalf("expected non-TTY refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Agent marker refused even with TTY.
	agentEnv := append(append([]string{}, env...), "CLAUDECODE=1")
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: agentEnv, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0010", "--stage", "design", "--note", "fix"})
	if code == 0 || !strings.Contains(errBuf.String(), "CLAUDECODE is set") {
		t.Fatalf("expected agent marker refusal, code=%d stderr=%q", code, errBuf.String())
	}

	// Design rework with TTY publishes rework.md and resets design: draft + new stamp.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0010", "--stage", "design", "--guess", "G1", "--note", "recheck"})
	if code != 0 || strings.TrimSpace(out.String()) != "reworked c0010 at design stage (W1)" {
		t.Fatalf("rework design failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	rwText := runGit(t, wtDir, env, "show", "origin/main:.trackers/demo/issues/c0010/rework.md")
	if !strings.Contains(rwText, "## W1 (design, ") || !strings.Contains(rwText, "- guess: G1") || !strings.Contains(rwText, "- owner: recheck") {
		t.Fatalf("unexpected rework.md:\n%s", rwText)
	}

	// Idea rework on preparing issue preserves preparing stamp.
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true, StdinIsTTY: func() bool { return true }}, []string{"c0011", "--stage", "idea", "--note", "rethink"})
	if code != 0 || strings.TrimSpace(out.String()) != "reworked c0011 at idea stage (W1)" {
		t.Fatalf("rework idea failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	doc11 := runGit(t, wtDir, env, "show", "origin/main:.trackers/demo/issues/c0011/c0011.md")
	if !strings.Contains(doc11, "design: draft") || !strings.Contains(doc11, "status: preparing-amber-otter-lynx") {
		t.Fatalf("expected preserved preparing stamp and design: draft:\n%s", doc11)
	}
}

func TestReworkLessonsHelpersAndValidation(t *testing.T) {
	t.Parallel()
	// ReworkLessonSkill covers all guess steps and stage fallbacks.
	cases := []struct {
		stage, guessStep, wantSkill, wantWhen string
	}{
		{"code", "design", "z-design", "design"},
		{"code", "raft", "z-raft", "design"},
		{"design", "build", "zz-execute", "build"},
		{"idea", "", "z-idea", "design"},
		{"design", "", "z-design", "design"},
		{"code", "", "zz-execute", "build"},
	}
	for _, tc := range cases {
		sk, wh := ReworkLessonSkill(tc.stage, tc.guessStep)
		if sk != tc.wantSkill || wh != tc.wantWhen {
			t.Errorf("ReworkLessonSkill(%q,%q) = (%q,%q), want (%q,%q)", tc.stage, tc.guessStep, sk, wh, tc.wantSkill, tc.wantWhen)
		}
	}

	// LessonSlug collision appends -2.
	taken := map[string]bool{"check-stream-chunk-size": true}
	slug := LessonSlug("Check stream chunk size.", func(s string) bool { return taken[s] })
	if slug != "check-stream-chunk-size-2" {
		t.Fatalf("LessonSlug collision = %q, want check-stream-chunk-size-2", slug)
	}

	// Setup a worktree fixture for positive --into, idempotency, mid-batch atomicity, and .. rejection.
	base := t.TempDir()
	originDir := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt")
	env := []string{
		"PATH=" + testCleanPath(),
		"HOME=" + base,
		"GIT_AUTHOR_NAME=T",
		"GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=T",
		"GIT_COMMITTER_EMAIL=t@example.invalid",
	}
	runGit(t, base, env, "init", "--bare", "-b", "main", originDir)
	runGit(t, base, env, "init", "-b", "main", mainDir)
	runGit(t, mainDir, env, "remote", "add", "origin", originDir)
	writeFile := func(rel, content string) {
		t.Helper()
		p := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile("z-nile/skills/z-design/lessons/existing.md", "---\ntitle: Existing\nwhen: design\ntags: [guess, ruled]\ncheck: Did you check?\n---\n\nExisting body.\n")
	writeFile(".trackers/demo/issues/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: Into test\nslug: into-test\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
	writeFile(".trackers/demo/issues/c0020/rework.md", "# rework\n\n## W1 (design, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Extend existing\n- lesson: Keep existing rule sharp.\n- ask: Did you extend?\n- into: z-design/existing\n")
	writeFile(".trackers/demo/issues/c0021/c0021.md", "---\nid: c0021\ntype: chore\ntitle: Mid-batch fail\nslug: mid-batch-fail\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
	writeFile(".trackers/demo/issues/c0021/rework.md", "# rework\n\n## W1 (code, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: First valid\n- lesson: Never orphan first lesson.\n- ask: Did you validate all?\n\n## W2 (design, 2026-12-20T12:01:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Second invalid\n- lesson: Missing target.\n- ask: Does it exist?\n- into: z-design/missing\n")
	writeFile(".trackers/demo/issues/c0022/c0022.md", "---\nid: c0022\ntype: chore\ntitle: Dotdot skill\nslug: dotdot-skill\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
	writeFile(".trackers/demo/issues/c0022/rework.md", "# rework\n\n## W1 (design, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Bad path\n- lesson: Reject dotdot.\n- ask: Safe?\n- into: ../evil\n")
	writeFile(".trackers/demo/issues/c0023/c0023.md", "---\nid: c0023\ntype: chore\ntitle: Dotdot slug\nslug: dotdot-slug\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
	writeFile(".trackers/demo/issues/c0023/rework.md", "# rework\n\n## W1 (design, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Bad slug\n- lesson: Reject dotdot.\n- ask: Safe?\n- into: z-design/..\n")
	writeFile(".trackers/demo/issues/c0024/c0024.md", "---\nid: c0024\ntype: chore\ntitle: Same into twice\nslug: same-into-twice\ndesign: ready\nstatus: prepared-a-b-c\n---\n")
	writeFile(".trackers/demo/issues/c0024/rework.md", "# rework\n\n## W1 (design, 2026-12-20T12:00:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: First note\n- lesson: First rule.\n- ask: First ask?\n- into: z-design/existing\n\n## W2 (design, 2026-12-20T12:01:00Z)\n- guess: none\n- rejected: 0123456789012345678901234567890123456789012345678901234567890123\n- owner: Second note\n- lesson: Second rule.\n- ask: Second ask?\n- into: z-design/existing\n")
	runGit(t, mainDir, env, "add", "-A")
	runGit(t, mainDir, env, "commit", "-q", "-m", "seed")
	runGit(t, mainDir, env, "push", "-q", "-u", "origin", "main")
	runGit(t, mainDir, env, "worktree", "add", "-q", "-b", "work", wtDir, "main")

	call := func(id string) (int, string, string) {
		var out, errBuf bytes.Buffer
		c := Run(context.Background(), guardutil.Env{RepoRoot: wtDir, Environ: env, Stdout: &out, Stderr: &errBuf, SkipBeat: true}, []string{id, "--lessons"})
		return c, out.String(), errBuf.String()
	}

	// Positive --into appends Note and harvest.md once; re-run is a strict no-op.
	if c, out, errOut := call("c0020"); c != 0 {
		t.Fatalf("c0020 --lessons failed (%d): %s%s", c, out, errOut)
	}
	existingRaw, _ := os.ReadFile(filepath.Join(wtDir, "z-nile/skills/z-design/lessons/existing.md"))
	if strings.Count(string(existingRaw), "**Note**") != 1 || !strings.Contains(string(existingRaw), "Keep existing rule sharp.") {
		t.Fatalf("expected 1 appended Note in existing.md:\n%s", existingRaw)
	}
	harvestRaw, _ := os.ReadFile(filepath.Join(wtDir, ".trackers/demo/issues/c0020/harvest.md"))
	if strings.Count(string(harvestRaw), "rework W1 none overruled by the owner") != 1 {
		t.Fatalf("expected 1 harvest note:\n%s", harvestRaw)
	}
	if c, out, errOut := call("c0020"); c != 0 || !strings.Contains(out, "0 lessons written") {
		t.Fatalf("c0020 re-run unexpected (%d): %s%s", c, out, errOut)
	}
	existingRaw2, _ := os.ReadFile(filepath.Join(wtDir, "z-nile/skills/z-design/lessons/existing.md"))
	harvestRaw2, _ := os.ReadFile(filepath.Join(wtDir, ".trackers/demo/issues/c0020/harvest.md"))
	if string(existingRaw2) != string(existingRaw) || string(harvestRaw2) != string(harvestRaw) {
		t.Fatalf("idempotent re-run mutated files")
	}

	// Mid-batch invalid W2 leaves zero lesson files written for W1.
	if c, _, _ := call("c0021"); c == 0 {
		t.Fatalf("c0021 expected failure for missing W2 --into")
	}
	if _, err := os.Stat(filepath.Join(wtDir, "z-nile/skills/zz-execute/lessons")); !os.IsNotExist(err) {
		t.Fatalf("mid-batch error must leave no zz-execute/lessons dir/files, err=%v", err)
	}

	// Path traversal segments in --into are refused.
	for _, id := range []string{"c0022", "c0023"} {
		if c, out, errOut := call(id); c == 0 || (!strings.Contains(out+errOut, "must be <skill>/<slug>") && !strings.Contains(out+errOut, "invalid into")) {
			t.Fatalf("%s expected invalid --into refusal, got (%d): %s%s", id, c, out, errOut)
		}
	}

	// Two entries targeting the same --into lesson preserve both notes and report len(missing).
	if c, out, errOut := call("c0024"); c != 0 || !strings.Contains(out, "2 lesson(s) written for c0024") {
		t.Fatalf("c0024 --lessons failed (%d): %s%s", c, out, errOut)
	}
	existingBoth, _ := os.ReadFile(filepath.Join(wtDir, "z-nile/skills/z-design/lessons/existing.md"))
	for _, want := range []string{"First rule.", "Second rule.", "c0024 W1", "c0024 W2"} {
		if !strings.Contains(string(existingBoth), want) {
			t.Fatalf("existing.md missing %q after same-target batch:\n%s", want, existingBoth)
		}
	}
	harvestBoth, _ := os.ReadFile(filepath.Join(wtDir, ".trackers/demo/issues/c0024/harvest.md"))
	if !strings.Contains(string(harvestBoth), "rework W1 none") || !strings.Contains(string(harvestBoth), "rework W2 none") {
		t.Fatalf("harvest.md missing W1/W2 notes:\n%s", harvestBoth)
	}
}
