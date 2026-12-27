package backtest

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
)

func TestParseArgsValidAndDefaults(t *testing.T) {
	t.Parallel()
	opts, err := ParseArgs([]string{"--check", "true"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	if !slices.Equal(opts.Checks, []string{"true"}) || opts.Limit != 0 || opts.TimeoutSec != 30 || opts.JSON || opts.Help || opts.Project != "" {
		t.Fatalf("unexpected defaults: %+v", opts)
	}

	opts, err = ParseArgs([]string{"--check", "a", "--check=b", "--project", "z-nile", "--limit=5", "--timeout", "600", "--json"})
	if err != nil {
		t.Fatalf("ParseArgs all flags: %v", err)
	}
	if !slices.Equal(opts.Checks, []string{"a", "b"}) || opts.Project != "z-nile" || opts.Limit != 5 || opts.TimeoutSec != 600 || !opts.JSON {
		t.Fatalf("unexpected opts: %+v", opts)
	}

	h, err := ParseArgs([]string{"--help"})
	if err != nil || !h.Help {
		t.Fatalf("--help got (%+v, %v)", h, err)
	}
	h2, err := ParseArgs([]string{"-h"})
	if err != nil || !h2.Help {
		t.Fatalf("-h got (%+v, %v)", h2, err)
	}
}

func TestParseArgsRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args []string
		want string
	}{
		{nil, "--check"},
		{[]string{"--check"}, "--check"},
		{[]string{"--check", ""}, "--check"},
		{[]string{"--check", "   \t"}, "--check"},
		{[]string{"--check", "true", "--check", "true"}, "duplicate"},
		{[]string{"--check", "true", "--project"}, "--project"},
		{[]string{"--check", "true", "--project", ""}, "--project"},
		{[]string{"--check", "true", "--project", "a", "--project", "b"}, "--project"},
		{[]string{"--check", "true", "--limit"}, "--limit"},
		{[]string{"--check", "true", "--limit", "-1"}, "--limit"},
		{[]string{"--check", "true", "--limit", "abc"}, "--limit"},
		{[]string{"--check", "true", "--limit", "1", "--limit", "2"}, "--limit"},
		{[]string{"--check", "true", "--timeout"}, "--timeout"},
		{[]string{"--check", "true", "--timeout", "0"}, "--timeout"},
		{[]string{"--check", "true", "--timeout", "-5"}, "--timeout"},
		{[]string{"--check", "true", "--timeout", "601"}, "--timeout"},
		{[]string{"--check", "true", "--timeout", "abc"}, "--timeout"},
		{[]string{"--check", "true", "--timeout", "1", "--timeout", "2"}, "--timeout"},
		{[]string{"--bogus"}, "--bogus"},
		{[]string{"--check", "true", "extra"}, "extra"},
	}
	for _, tc := range cases {
		_, err := ParseArgs(tc.args)
		if err == nil {
			t.Errorf("%v: expected error containing %q, got nil", tc.args, tc.want)
			continue
		}
		if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
			t.Errorf("%v: err=%q, want substring %q", tc.args, err.Error(), tc.want)
		}
	}
}

func TestSanitizeEnv(t *testing.T) {
	t.Parallel()
	in := []string{
		"PATH=/repo/z-nile/bin:/usr/bin:/bin",
		"HOME=/home/test",
		"USER=test",
		"LANG=C.UTF-8",
		"LC_ALL=C",
		"TERM=xterm",
		"TZ=UTC",
		"XDG_CACHE_HOME=/cache",
		"GIT_DIR=/real/.git",
		"GIT_CONFIG_GLOBAL=/evil",
		"ZN_TOP=/real",
		"ZN_LIVE=on",
		"GH_TOKEN=secret",
		"SSH_AUTH_SOCK=/tmp/ssh",
		"ANTHROPIC_API_KEY=sk-secret",
		"RANDOM_VAR=drop-me",
	}
	out := SanitizeEnv(in, "/tmp/scratch")
	m := map[string]string{}
	for _, kv := range out {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	for _, kept := range []string{"PATH", "HOME", "USER", "LANG", "LC_ALL", "TERM", "TZ", "XDG_CACHE_HOME"} {
		if _, ok := m[kept]; !ok {
			t.Errorf("expected %s to be kept", kept)
		}
	}
	for _, dropped := range []string{"GIT_DIR", "GIT_CONFIG_GLOBAL", "ZN_TOP", "ZN_LIVE", "GH_TOKEN", "SSH_AUTH_SOCK", "ANTHROPIC_API_KEY", "RANDOM_VAR"} {
		if _, ok := m[dropped]; ok {
			t.Errorf("expected %s to be dropped, got %q", dropped, m[dropped])
		}
	}
	if m["PATH"] != "/usr/bin:/bin" {
		t.Errorf("PATH = %q, want /usr/bin:/bin (z-nile/bin stripped)", m["PATH"])
	}
	if m["TMPDIR"] != "/tmp/scratch" {
		t.Errorf("TMPDIR = %q, want /tmp/scratch", m["TMPDIR"])
	}
	if m["GIT_TERMINAL_PROMPT"] != "0" {
		t.Errorf("GIT_TERMINAL_PROMPT = %q, want 0", m["GIT_TERMINAL_PROMPT"])
	}
	if m["GIT_CONFIG_COUNT"] != "4" {
		t.Errorf("GIT_CONFIG_COUNT = %q, want 4", m["GIT_CONFIG_COUNT"])
	}
}

func TestRunCheckCancelledContextReturnsError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := runCheck(ctx, t.TempDir(), SanitizeEnv(os.Environ(), t.TempDir()), "true", 5*time.Second)
	if err == nil {
		t.Fatal("expected error for pre-cancelled context, got nil")
	}
}

func TestRunCheckUnstartableShellReturnsError(t *testing.T) {
	t.Parallel()
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	_, err := runCheck(context.Background(), missingDir, SanitizeEnv(os.Environ(), t.TempDir()), "true", 5*time.Second)
	if err == nil {
		t.Fatal("expected error when RunBounded cannot start sh in a missing directory, got nil")
	}
}

func TestRunIgnoresInheritedGitDir(t *testing.T) {
	t.Parallel()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}

	// Fixture repository with minimal z-nile/projects.toml and no defects.
	repo := t.TempDir()
	runGit(repo, "init", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", "z-nile/projects.toml")
	runGit(repo, "commit", "-m", "init")

	// Separate sentinel repository whose origin and HEAD must never be touched.
	sentinel := t.TempDir()
	runGit(sentinel, "init", "-b", "main")
	runGit(sentinel, "remote", "add", "origin", "https://example.com/sentinel.git")
	if err := os.WriteFile(filepath.Join(sentinel, "keep.txt"), []byte("safe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(sentinel, "add", "keep.txt")
	runGit(sentinel, "commit", "-m", "sentinel init")
	sentinelHeadBefore := runGit(sentinel, "rev-parse", "HEAD")

	env := append(os.Environ(),
		"GIT_DIR="+filepath.Join(sentinel, ".git"),
		"GIT_WORK_TREE="+sentinel,
	)
	var stdout, stderr bytes.Buffer
	rc := Run(context.Background(), guardutil.Env{
		RepoRoot: repo,
		Environ:  env,
		Stdout:   &stdout,
		Stderr:   &stderr,
	}, []string{"--check", "true"})
	if rc != 0 {
		t.Fatalf("Run rc=%d, want 0; stderr=%s", rc, stderr.String())
	}
	if got := runGit(sentinel, "remote", "get-url", "origin"); got != "https://example.com/sentinel.git" {
		t.Fatalf("sentinel origin mutated: got %q", got)
	}
	if got := runGit(sentinel, "rev-parse", "HEAD"); got != sentinelHeadBefore {
		t.Fatalf("sentinel HEAD mutated: got %s want %s", got, sentinelHeadBefore)
	}
	if raw, err := os.ReadFile(filepath.Join(sentinel, "keep.txt")); err != nil || string(raw) != "safe\n" {
		t.Fatalf("sentinel keep.txt mutated: raw=%q err=%v", raw, err)
	}
}
