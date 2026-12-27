package work_test

// f0803 (sequestered): black-box acceptance test for interactive vs headless/non-TTY
// `zn work next` CLI gap handling and agent worker registration without `(declared)`.
// Standard library only; check.sh overlays this file into internal/cmd/work (`go test -overlay`).

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/work"
)

const f0803WorkModelsTOML = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }

[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }

[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-helium" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240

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
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

func f0803WorkCleanEnv() []string {
	drop := map[string]bool{
		"ZN_CLI":                      true,
		"ZN_DISPATCH":                 true,
		"ZN_DISPATCH_DIR":             true,
		"ZN_DISPATCH_HOME":            true,
		"ZN_DISPATCH_CLI":             true,
		"ZN_DISPATCHER_PID":           true,
		"ZN_PUBLISH_BROKER":           true,
		"ZN_PUBLISH_TOKEN":            true,
		"ZN_STAGE_DIR":                true,
		"ZN_STAGE_ROOT":               true,
		"ZN_ACTOR":                    true,
		"ZN_HEADLESS":                 true,
		"ZN_APPROVE_SESSION":          true,
		"CLAUDECODE":                  true,
		"AI_AGENT":                    true,
		"CLAUDE_CODE_SESSION_ID":      true,
		"CURSOR_AGENT":                true,
		"GROK_SESSION_ID":             true,
		"KIMI_SESSION_ID":             true,
		"KIMI_CODE_SESSION_ID":        true,
		"ANTIGRAVITY_AGENT":           true,
		"ANTIGRAVITY_CONVERSATION_ID": true,
		"HOME":                        true,
		"GIT_CONFIG_GLOBAL":           true,
		"GIT_CONFIG_NOSYSTEM":         true,
		"ZN_WORKER":                   true,
		"ZN_WORKER_PID":               true,
		"ZN_LIVE_BIN":                 true,
		"ZN_ACCOUNT":                  true,
	}
	out := make([]string, 0)
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && !drop[k] {
			out = append(out, kv)
		}
	}
	return append(out, "ZN_LIVE=off")
}

func TestF0803AC4_WorkGapPromptVsHeadlessError(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	run := func(dir, name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(f0803WorkCleanEnv(),
			"GIT_AUTHOR_NAME=Tester",
			"GIT_AUTHOR_EMAIL=tester@example.invalid",
			"GIT_COMMITTER_NAME=Tester",
			"GIT_COMMITTER_EMAIL=tester@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v failed: %v\n%s", name, args, err, string(out))
		}
	}
	run(base, "git", "init", "-q", "--bare", origin)
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"z-nile/projects.toml":                             "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/next":                                   "issue 20 a-b-c\nraft 2 d-e-f\n",
		".models.toml":                                     f0803WorkModelsTOML,
		".trackers/z-nile/issues/f0010/f0010.md":           "---\nid: f0010\ntype: feature\ntitle: Need heavy\nslug: need-heavy\nrisk: normal\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n# f0010\n",
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n",
	}
	for rel, content := range files {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(repo, "git", "init", "-q", "-b", "main")
	run(repo, "git", "config", "user.name", "Tester")
	run(repo, "git", "config", "user.email", "tester@example.invalid")
	run(repo, "git", "remote", "add", "origin", origin)
	run(repo, "git", "add", "-A")
	run(repo, "git", "commit", "-q", "-m", "seed")
	run(origin, "git", "fetch", "-q", repo, "HEAD:refs/heads/main")
	run(repo, "git", "update-ref", "refs/remotes/origin/main", "HEAD")

	// Interactive TTY session AND interactive AI agent session (GROK_SESSION_ID set, piped stdin, no ZN_DISPATCH/ZN_HEADLESS)
	// both prompt with missing tier, eligible one-step-down stand-in, and exact command.
	home := t.TempDir()
	sessID := "11111111-2222-3333-4444-555555555555"
	sessDir := filepath.Join(home, ".grok", "agent-host", "sessions", sessID)
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessDir, "grok-session-model"), []byte("grok-4.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		env  []string
		tty  bool
	}{
		{"tty", f0803WorkCleanEnv(), true},
		{"interactive_agent", append(f0803WorkCleanEnv(), "HOME="+home, "GROK_SESSION_ID="+sessID), false},
	} {
		var iOut, iErr bytes.Buffer
		iCode := work.Run(context.Background(), guardutil.Env{
			RepoRoot:   repo,
			Environ:    tc.env,
			Stdout:     &iOut,
			Stderr:     &iErr,
			StdinIsTTY: func() bool { return tc.tty },
		}, []string{"next", "--cli", "grok", "f0010"})
		if iCode != 0 {
			t.Fatalf("%s work next exit %d, stdout=%q stderr=%q", tc.name, iCode, iOut.String(), iErr.String())
		}
		got := iOut.String()
		for _, want := range []string{"heavy", "grok-4.7-high", "./zn model --consent grok"} {
			if !strings.Contains(got, want) {
				t.Fatalf("%s gap prompt missing %q:\n%s", tc.name, want, got)
			}
		}
	}

	// Headless / bare non-TTY sessions exit 1 reporting the gap on stderr without prompting or substituting.
	for _, tc := range []struct {
		name string
		env  []string
		tty  bool
	}{
		{"dispatch", append(f0803WorkCleanEnv(), "ZN_DISPATCH=1"), true},
		{"headless", append(f0803WorkCleanEnv(), "ZN_HEADLESS=1"), true},
		{"non_tty", f0803WorkCleanEnv(), false},
	} {
		var hOut, hErr bytes.Buffer
		hCode := work.Run(context.Background(), guardutil.Env{
			RepoRoot:   repo,
			Environ:    tc.env,
			Stdout:     &hOut,
			Stderr:     &hErr,
			StdinIsTTY: func() bool { return tc.tty },
		}, []string{"next", "--cli", "grok", "f0010"})
		if hCode != 1 {
			t.Fatalf("%s work next want exit 1, got %d stdout=%q stderr=%q", tc.name, hCode, hOut.String(), hErr.String())
		}
		if !strings.Contains(hErr.String(), "heavy") || strings.Contains(hErr.String(), "./zn model --consent grok") {
			t.Fatalf("%s work next stderr must report heavy gap without interactive prompt: %q", tc.name, hErr.String())
		}
	}

	// Verified agent session must NOT be tagged (declared) when registering with live layer.
	agentHome := t.TempDir()
	agentSess := "22222222-3333-4444-5555-666666666666"
	agentDir := filepath.Join(agentHome, ".grok", "agent-host", "sessions", agentSess)
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "grok-session-model"), []byte("gemini-4-neon\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(t.TempDir(), "live.log")
	fakeLive := filepath.Join(t.TempDir(), "znlive")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + logFile + "'\necho '{\"ok\":true,\"worker\":\"w1\"}'\n"
	if err := os.WriteFile(fakeLive, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	liveEnv := make([]string, 0)
	for _, kv := range f0803WorkCleanEnv() {
		if !strings.HasPrefix(kv, "ZN_LIVE=") {
			liveEnv = append(liveEnv, kv)
		}
	}
	liveEnv = append(liveEnv, "HOME="+agentHome, "ZN_CLI=agent", "GROK_SESSION_ID="+agentSess, "ZN_WORKER_PID=12345", "ZN_LIVE_BIN="+fakeLive)
	var aOut, aErr bytes.Buffer
	_ = work.Run(context.Background(), guardutil.Env{
		RepoRoot: repo,
		Environ:  liveEnv,
		Stdout:   &aOut,
		Stderr:   &aErr,
	}, []string{"next", "f0010"})
	logBytes, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("expected fake znlive register call: %v", err)
	}
	if strings.Contains(string(logBytes), "(declared)") {
		t.Fatalf("verified agent session must not be registered with (declared): %s", string(logBytes))
	}
	if !strings.Contains(string(logBytes), "gemini-4-neon") {
		t.Fatalf("expected agent register call to include gemini-4-neon: %s", string(logBytes))
	}
}
