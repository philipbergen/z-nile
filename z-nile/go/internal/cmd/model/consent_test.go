package model

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/gittest"
)

const consentUnitModels = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "light"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "light"
[activities.approve]
max_tokens = 3000000
all = "light"
`

func setupConsentUnitRepo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	realGit := gittest.RealGit(t)
	run := func(dir string, args ...string) {
		t.Helper()
		c := exec.Command(realGit, args...)
		c.Dir = dir
		c.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Tester",
			"GIT_AUTHOR_EMAIL=tester@example.invalid",
			"GIT_COMMITTER_NAME=Tester",
			"GIT_COMMITTER_EMAIL=tester@example.invalid",
		)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run(base, "init", "-q", "--bare", origin)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "fence.sh"), []byte("pickman_guarded() { echo unguarded; return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 20 a-b-c\nraft 2 d-e-f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(consentUnitModels), 0o644); err != nil {
		t.Fatal(err)
	}
	run(repo, "init", "-q", "-b", "main")
	run(repo, "config", "user.name", "Tester")
	run(repo, "config", "user.email", "tester@example.invalid")
	run(repo, "remote", "add", "origin", origin)
	run(repo, "add", "-A")
	run(repo, "commit", "-q", "-m", "seed")
	run(origin, "fetch", "-q", repo, "HEAD:refs/heads/main")
	run(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	return repo
}

func cleanConsentEnv() []string {
	drop := map[string]bool{
		"ZN_CLI": true, "ZN_DISPATCH": true, "ZN_DISPATCH_DIR": true, "ZN_DISPATCH_HOME": true,
		"ZN_DISPATCH_CLI": true, "ZN_DISPATCHER_PID": true, "ZN_PUBLISH_BROKER": true, "ZN_PUBLISH_TOKEN": true,
		"ZN_STAGE_DIR": true, "ZN_STAGE_ROOT": true, "ZN_ACTOR": true, "ZN_HEADLESS": true,
		"ZN_APPROVE_SESSION": true, "CLAUDECODE": true, "AI_AGENT": true, "CLAUDE_CODE_SESSION_ID": true,
		"CURSOR_AGENT": true, "GROK_SESSION_ID": true, "KIMI_SESSION_ID": true, "KIMI_CODE_SESSION_ID": true,
		"ANTIGRAVITY_AGENT": true, "ANTIGRAVITY_CONVERSATION_ID": true,
		"ZN_WORKER": true, "ZN_WORKER_PID": true, "ZN_LIVE_BIN": true, "ZN_ACCOUNT": true,
		"ZN_REAL_GIT": true, "ZN_REAL_GH": true,
	}
	out := make([]string, 0)
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && !drop[k] {
			if k == "PATH" {
				var kept []string
				for _, p := range filepath.SplitList(v) {
					clean := filepath.ToSlash(filepath.Clean(p))
					if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
						continue
					}
					kept = append(kept, p)
				}
				out = append(out, "PATH="+strings.Join(kept, string(os.PathListSeparator)))
				continue
			}
			out = append(out, kv)
		}
	}
	return append(out, "ZN_LIVE=off")
}

// serial: swaps package-level openTTY seam.
func TestConsentTTYErrorsAndExplicitEnter(t *testing.T) {
	orig := openTTY
	defer func() { openTTY = orig }()

	realGit := gittest.RealGit(t)
	// 1. Unreadable /dev/tty aborts non-zero and publishes nothing.
	repo1 := setupConsentUnitRepo(t)
	openTTY = func() (io.ReadCloser, error) { return nil, errors.New("no controlling tty") }
	var out1, err1 bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--consent": {"grok"}}, query.Options{
		Dir: repo1, Env: cleanConsentEnv(), Stdout: &out1, Stderr: &err1, StdinIsTTY: func() bool { return true },
	})
	if code == 0 || !strings.Contains(err1.String(), "/dev/tty") {
		t.Fatalf("unreadable tty: code=%d err=%q", code, err1.String())
	}
	if err := exec.Command(realGit, "-C", repo1, "show", "origin/main:"+guardutil.ConsentFile).Run(); err == nil {
		t.Fatal("unreadable tty must not publish model-consent.md")
	}

	// 2. EOF (Ctrl-D) partway through prompts aborts non-zero and publishes nothing.
	repo2 := setupConsentUnitRepo(t)
	openTTY = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
	var out2, err2 bytes.Buffer
	code = Run(context.Background(), nil, map[string][]string{"--consent": {"grok"}}, query.Options{
		Dir: repo2, Env: cleanConsentEnv(), Stdout: &out2, Stderr: &err2, StdinIsTTY: func() bool { return true },
	})
	if code == 0 || !strings.Contains(err2.String(), "aborted") {
		t.Fatalf("EOF midway: code=%d err=%q", code, err2.String())
	}
	if err := exec.Command(realGit, "-C", repo2, "show", "origin/main:"+guardutil.ConsentFile).Run(); err == nil {
		t.Fatal("EOF midway must not publish model-consent.md")
	}

	// 3. Explicit empty Enter ("\n") + type-ahead "y\n" records both rows in order (no, yes).
	repo3 := setupConsentUnitRepo(t)
	openTTY = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("\ny\n")), nil }
	var out3, err3 bytes.Buffer
	code = Run(context.Background(), nil, map[string][]string{"--consent": {"grok"}}, query.Options{
		Dir: repo3, Env: cleanConsentEnv(), Stdout: &out3, Stderr: &err3, StdinIsTTY: func() bool { return true },
	})
	if code != 0 {
		t.Fatalf("explicit Enter + type-ahead failed: code=%d err=%q", code, err3.String())
	}
	raw, gerr := exec.Command(realGit, "-C", repo3, "show", "origin/main:"+guardutil.ConsentFile).Output()
	if gerr != nil {
		t.Fatalf("expected published consent file: %v", gerr)
	}
	rows, perr := guardutil.ParseConsent(string(raw), guardutil.ConsentFile)
	if perr != nil || len(rows) != 2 || rows[0].Answer != "no" || rows[1].Answer != "yes" {
		t.Fatalf("unexpected rows: err=%v rows=%+v", perr, rows)
	}
}
