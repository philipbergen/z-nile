package dream

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	rules "znile/internal/dream"
	"znile/internal/modelstep"
)

const testModelsTOML = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
[clis.agy]
light = { model = "gemini-4-neon-medium", effort = "medium" }
heavy = { model = "gemini-4-neon-high", effort = "high" }
[clis.agent]
max_calls = 42
max_minutes = 7
light = { model = "composer-2.5", effort = "medium" }
heavy = { model = "composer-2.5", effort = "high" }
[clis.kimi]
light = { model = "kimi-code-k3.1-pro", effort = "medium" }
heavy = { model = "kimi-code-k3.1-pro", effort = "high" }
[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 1000000
easy = "light"
normal = "light"
risky = "light"
[activities.raft]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 1000
easy = "light"
normal = "light"
risky = "light"
[activities.code]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 1000
easy = "light"
normal = "light"
risky = "light"
[activities.approve]
max_tokens = 1000
all = "heavy"
`

func initDreamRepo(t *testing.T, models string) (repo, sha, realGit string) {
	t.Helper()
	realGit = os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
	}
	repo = t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	if models != "" {
		if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(models), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "fence.sh"), []byte("pickman_checking() { echo free; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Agents\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "init")
	return repo, runGit("rev-parse", "HEAD"), realGit
}

func TestAuditTimeoutIsTwentyMinutes(t *testing.T) {
	t.Parallel()
	if auditTimeout != 20*time.Minute {
		t.Fatalf("auditTimeout=%s, want 20m0s", auditTimeout)
	}
}

func TestAuditScrubbedEnvAndLimits(t *testing.T) {
	t.Parallel()
	repo, sha, realGit := initDreamRepo(t, testModelsTOML)
	home := t.TempDir()
	var gotReq modelstep.DriveRequest
	r := &run{
		ctx:  context.Background(),
		root: repo,
		environ: []string{
			"HOME=" + home,
			"PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin",
			"GH_TOKEN=secret1",
			"GITHUB_TOKEN=secret2",
			"GH_ENTERPRISE_TOKEN=secret3",
			"GITHUB_ENTERPRISE_TOKEN=secret4",
			"SSH_AUTH_SOCK=/tmp/sock",
			"CLAUDECODE=1",
			"ZN_DISPATCH=1",
			"GIT_SSH_COMMAND=evil",
		},
		rev:     sha,
		revName: "HEAD",
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
		driveFn: func(_ context.Context, req modelstep.DriveRequest) modelstep.Driven {
			gotReq = req
			return modelstep.Driven{Outcome: "ok", Prose: "none"}
		},
	}
	got := r.audit("agent", []string{"AGENTS.md"})
	if gotReq.Env == nil {
		t.Fatalf("driveFn not called: audit returned %q", got)
	}
	envMap := guardutil.EnvMap(gotReq.Env)
	for _, banned := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "SSH_AUTH_SOCK", "CLAUDECODE", "ZN_DISPATCH", "GIT_SSH_COMMAND"} {
		if _, exists := envMap[banned]; exists {
			t.Fatalf("scrubbed env leaked %s", banned)
		}
	}
	direct := guardutil.EnvMap(auditChildEnv([]string{"GIT_DIR=/tmp/badgit", "GIT_WORK_TREE=/tmp/wt", "GIT_CONFIG_COUNT=1", "HOME=" + home}))
	for _, banned := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_CONFIG_COUNT"} {
		if _, ok := direct[banned]; ok {
			t.Fatalf("auditChildEnv leaked %s", banned)
		}
	}
	if envMap["HOME"] != home || envMap["ZN_LIVE"] != "off" || envMap["PATH"] == "" {
		t.Fatalf("unexpected preserved env: HOME=%q ZN_LIVE=%q PATH=%q", envMap["HOME"], envMap["ZN_LIVE"], envMap["PATH"])
	}
	if gotReq.Spec.MaxCalls != 42 || gotReq.Spec.MaxMinutes != 7 {
		t.Fatalf("call/minute limits not forwarded: MaxCalls=%d MaxMinutes=%d", gotReq.Spec.MaxCalls, gotReq.Spec.MaxMinutes)
	}
}

func TestAuditToolInputRuntimesAndOrder(t *testing.T) {
	t.Parallel()
	// 1. Malformed .models.toml must fail BEFORE ToolInputRuntimes check even for kimi.
	repoBad, shaBad, realGit := initDreamRepo(t, "[broken toml")
	rBad := &run{
		ctx:     context.Background(),
		root:    repoBad,
		environ: []string{"HOME=" + t.TempDir(), "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		rev:     shaBad,
		revName: "HEAD",
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
	}
	if got := rBad.audit("kimi", []string{"AGENTS.md"}); !strings.Contains(got, ".models.toml at "+shaBad[:12]) {
		t.Fatalf("expected .models.toml error before runtime check, got %q", got)
	}

	// 2. Valid runtimes in ToolInputRuntimes (agy, agent/cursor) are accepted; kimi is refused.
	repo, sha, _ := initDreamRepo(t, testModelsTOML)
	for _, cli := range []string{"agy", "agent"} {
		called := false
		r := &run{
			ctx:     context.Background(),
			root:    repo,
			environ: []string{"HOME=" + t.TempDir(), "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
			rev:     sha,
			revName: "HEAD",
			tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
			driveFn: func(context.Context, modelstep.DriveRequest) modelstep.Driven {
				called = true
				return modelstep.Driven{Outcome: "ok", Prose: "none"}
			},
		}
		got := r.audit(cli, []string{"AGENTS.md"})
		if !called {
			t.Fatalf("expected runtime %s to be accepted by ToolInputRuntimes check; got %q", cli, got)
		}
	}
	rk := &run{
		ctx:     context.Background(),
		root:    repo,
		environ: []string{"HOME=" + t.TempDir(), "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		rev:     sha,
		revName: "HEAD",
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
	}
	if got := rk.audit("kimi", []string{"AGENTS.md"}); !strings.Contains(got, "kimi tool calls cannot be checked") {
		t.Fatalf("expected kimi refusal, got %q", got)
	}
}

func TestAuditWorkFolderInsideCheckoutOrWorktreeRefused(t *testing.T) {
	t.Parallel()
	repo, sha, realGit := initDreamRepo(t, testModelsTOML)
	// Case 1: HOME inside main checkout.
	r := &run{
		ctx:     context.Background(),
		root:    repo,
		environ: []string{"HOME=" + filepath.Join(repo, "subhome"), "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		rev:     sha,
		revName: "HEAD",
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
		driveFn: func(context.Context, modelstep.DriveRequest) modelstep.Driven {
			t.Fatal("driveFn must not run when work folder is inside checkout")
			return modelstep.Driven{}
		},
	}
	if got := r.audit("claude", []string{"AGENTS.md"}); !strings.Contains(got, "lies in the checkout") {
		t.Fatalf("expected checkout containment skip, got %q", got)
	}

	// Case 2: HOME inside a linked worktree outside repo.
	wt := filepath.Join(t.TempDir(), "linked-wt")
	cmd := exec.Command(realGit, "worktree", "add", "-b", "wt-branch", wt)
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v\n%s", err, out)
	}
	r2 := &run{
		ctx:     context.Background(),
		root:    repo,
		environ: []string{"HOME=" + filepath.Join(wt, "home"), "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		rev:     sha,
		revName: "HEAD",
		tree:    map[string]bool{".models.toml": true, "AGENTS.md": true},
		driveFn: func(context.Context, modelstep.DriveRequest) modelstep.Driven {
			t.Fatal("driveFn must not run when work folder is inside linked worktree")
			return modelstep.Driven{}
		},
	}
	if got := r2.audit("claude", []string{"AGENTS.md"}); !strings.Contains(got, "lies in the checkout") {
		t.Fatalf("expected linked worktree containment skip, got %q", got)
	}
}

func TestAuditSweepsStaleDreamWork(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	now := time.Now()
	staleRun := filepath.Join(work, "run-old")
	staleState := filepath.Join(work, "state-old")
	freshRun := filepath.Join(work, "run-fresh")
	other := filepath.Join(work, "keep-me")
	for _, d := range []string{staleRun, staleState, freshRun, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := now.Add(-25 * time.Hour)
	_ = os.Chtimes(staleRun, old, old)
	_ = os.Chtimes(staleState, old, old)
	_ = os.Chtimes(other, old, old)
	sweepStaleDreamWork(work, now)
	for _, gone := range []string{staleRun, staleState} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("expected stale dir %s removed, err=%v", gone, err)
		}
	}
	for _, kept := range []string{freshRun, other} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("expected %s kept, err=%v", kept, err)
		}
	}
}

func TestEvalCasesGuessesAtPrepAfterMove(t *testing.T) {
	t.Parallel()
	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
	}
	repo := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	// Commit 1: prep writes guesses.md in backlog issues/f0120/.
	backlogDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0120")
	if err := os.MkdirAll(backlogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: f0120\ntype: feature\ntitle: Sample ticket\n---\n# f0120\n"
	guesses := "# guesses\n- G1 (design, 2026-12-01): Should foo stay lazy? Chose: Yes. Why: Faster.\n"
	if err := os.WriteFile(filepath.Join(backlogDir, "f0120.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backlogDir, "guesses.md"), []byte(guesses), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "tracker: prep f0120 Sample ticket")

	// Commit 2: item moved to done/f0120/ with rework.md referencing G1.
	time.Sleep(1100 * time.Millisecond)
	doneDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0120")
	if err := os.MkdirAll(doneDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(backlogDir, "f0120.md"), filepath.Join(doneDir, "f0120.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(backlogDir, "guesses.md"), filepath.Join(doneDir, "guesses.md")); err != nil {
		t.Fatal(err)
	}
	when := time.Now().UTC().Format(time.RFC3339)
	rework := guardutil.RenderRework([]guardutil.ReworkEntry{{
		N:        1,
		Stage:    "design",
		When:     when,
		Run:      "20261220T000000Z-abcd",
		Guess:    "G1",
		Rejected: strings.Repeat("a", 64),
		Owner:    "Make foo eager instead",
	}})
	if _, perr := guardutil.ParseRework(rework); perr != nil {
		t.Fatalf("fixture rework invalid: %v", perr)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "rework.md"), []byte(rework), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "-A")
	runGit("commit", "-m", "move f0120 to done with rework")
	sha := runGit("rev-parse", "HEAD")

	now := time.Now().Add(time.Minute)
	r := &run{
		ctx:     context.Background(),
		root:    repo,
		environ: []string{"PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		rev:     sha,
		revName: "HEAD",
		now:     now,
		win:     rules.NewWindow(now, 1),
		tree: map[string]bool{
			".trackers/z-nile/issues/done/f0120/f0120.md":   true,
			".trackers/z-nile/issues/done/f0120/guesses.md": true,
			".trackers/z-nile/issues/done/f0120/rework.md":  true,
		},
		dirs: map[string]bool{},
	}
	got := r.evalCases(nil, map[string]landing{}, map[string]string{})
	if !strings.Contains(got, "Must catch: G1: Should foo stay lazy? (the owner: Make foo eager instead)") {
		t.Fatalf("expected guess question from prep after move, got:\n%s", got)
	}
}

// serial: temporarily overrides scheduleToolTimeout to verify proc.RunBounded kills hung scheduler tools.
func TestScheduleRealRunnerTimeout(t *testing.T) {
	prev := scheduleToolTimeout
	scheduleToolTimeout = 100 * time.Millisecond
	t.Cleanup(func() { scheduleToolTimeout = prev })

	dir := t.TempDir()
	fake := filepath.Join(dir, "crontab")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := realRunner(dir, dir+":/usr/bin:/bin", os.Environ(), false)
	start := time.Now()
	_, _, _, err := runner(context.Background(), "crontab", []string{"-l"}, "")
	elapsed := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got err=%v (elapsed=%s)", err, elapsed)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("hung tool was not killed promptly: elapsed=%s", elapsed)
	}
}

func TestDreamSummaryAndNotReadLines(t *testing.T) {
	t.Parallel()
	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command(realGit, args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.invalid",
			"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doneItem := filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "f0001")
	if err := os.MkdirAll(doneItem, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(doneItem, "f0001.md"), []byte("---\nid: f0001\ntype: feature\ntitle: Bad harvest\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(doneItem, "harvest.md"), []byte("- bad-entry\n"), 0o644)
	_ = os.WriteFile(filepath.Join(doneItem, "rework.md"), []byte("this is not valid rework syntax\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "fixture")

	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: repo,
		Environ:  []string{"HOME=" + t.TempDir(), "PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin"},
		Stdout:   &stdout,
		Stderr:   &stderr,
	}, []string{"--since", "1d"}, []string{"help"})
	if code != 0 {
		t.Fatalf("Run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "0 lesson, 0 taste, 0 dead, 0 pairs, 0 eval)") {
		t.Fatalf("stdout missing summary counts: %q", stdout.String())
	}
	date := time.Now().Format("2006-01-02")
	rep, err := os.ReadFile(filepath.Join(repo, ".cache", "dream", date+".md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(rep)
	if !strings.Contains(text, "Lesson candidates not read:") || !strings.Contains(text, "Taste candidates not read:") {
		t.Fatalf("report missing not read lines:\n%s", text)
	}
}
