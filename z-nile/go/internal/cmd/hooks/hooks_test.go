package hooks_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/hooks"
)

func testEnv(home string) []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_COMMON_DIR": true,
		"GIT_CONFIG_COUNT": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_NOSYSTEM": true,
		"HOME": true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || strings.HasPrefix(k, "GIT_CONFIG_KEY_") || strings.HasPrefix(k, "GIT_CONFIG_VALUE_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"HOME="+home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_COMMITTER_NAME=Test",
		"GIT_AUTHOR_EMAIL=real@normal.test",
		"GIT_COMMITTER_EMAIL=real@normal.test",
	)
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestPlanStates(t *testing.T) {
	t.Parallel()
	src := "#!/bin/sh\n" + hooks.Marker + "\necho ok\n"
	old := "#!/bin/sh\n" + hooks.Marker + "\necho old\n"

	cases := []struct {
		name      string
		state     hooks.State
		wantAct   string
		wantOlder bool
		wantSub   string
	}{
		{
			name:    "origin missing hook",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: ""},
			wantAct: "none",
			wantSub: "nothing to install or check",
		},
		{
			name:    "tree missing hook refuses",
			state:   hooks.State{Dest: "/d", From: "tree", Source: "", Kind: "absent"},
			wantAct: "refuse",
			wantSub: "this tree's " + hooks.Source,
		},
		{
			name:    "source lacks marker refuses",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: "#!/bin/sh\n", Kind: "absent"},
			wantAct: "refuse",
			wantSub: "missing or has no",
		},
		{
			name:    "redirect refuses",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: src, Executable: true, Redirects: []hooks.Redirect{{Scope: "local", Path: "/x"}}},
			wantAct: "refuse",
			wantSub: "git reads hooks from /x (local configuration)",
		},
		{
			name:    "dir kind refuses",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "other"},
			wantAct: "refuse",
			wantSub: "is not a regular file",
		},
		{
			name:    "unknown hook refuses",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: "#!/bin/sh\n", Executable: true},
			wantAct: "refuse",
			wantSub: "does not recognise",
		},
		{
			name:      "older reviewed executable",
			state:     hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: old, Executable: true, Reviewed: true},
			wantAct:   "install",
			wantOlder: true,
			wantSub:   "older reviewed copy",
		},
		{
			name:    "older reviewed non-executable is not Older",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: old, Executable: false, Reviewed: true},
			wantAct: "install",
			wantSub: "differs from",
		},
		{
			name:    "unreviewed differing copy",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: old, Executable: true, Reviewed: false},
			wantAct: "install",
			wantSub: "differs from",
		},
		{
			name:    "exact non-executable copy",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: src, Executable: false},
			wantAct: "install",
			wantSub: "is not executable",
		},
		{
			name:    "exact executable copy",
			state:   hooks.State{Dest: "/d", From: "origin/main", Source: src, Kind: "file", Installed: src, Executable: true},
			wantAct: "ok",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := hooks.Plan(tc.state)
			if got.Action != tc.wantAct {
				t.Fatalf("Action = %q, want %q (problems: %v)", got.Action, tc.wantAct, got.Problems)
			}
			if got.Older != tc.wantOlder {
				t.Fatalf("Older = %v, want %v", got.Older, tc.wantOlder)
			}
			if tc.wantSub != "" {
				joined := strings.Join(got.Problems, "\n")
				if !strings.Contains(joined, tc.wantSub) {
					t.Fatalf("problems %q missing %q", joined, tc.wantSub)
				}
			}
		})
	}
}

func TestRedirectsAndBlobIDs(t *testing.T) {
	t.Parallel()
	own := "/repo/.git/hooks"
	if got := hooks.Redirects("command\t/fence\n", own); len(got) != 0 {
		t.Fatalf("command scope only should return empty: %+v", got)
	}
	if got := hooks.Redirects("global\t/a\nlocal\t/b\ncommand\t/fence\n", own); len(got) != 1 || got[0].Scope != "local" || got[0].Path != "/b" {
		t.Fatalf("expected last non-command redirect, got %+v", got)
	}
	if got := hooks.Redirects("global\t/a\nlocal\t"+own+"\n", own); len(got) != 0 {
		t.Fatalf("own folder winner should return empty: %+v", got)
	}

	raw := ":100755 100755 0000000000000000000000000000000000000000 1234567890abcdef1234567890abcdef12345678 A\t" + hooks.Source + "\n" +
		":100755 000000 1234567890abcdef1234567890abcdef12345678 0000000000000000000000000000000000000000 D\t" + hooks.Source + "\n"
	ids := hooks.BlobIDs(raw)
	if !ids["1234567890abcdef1234567890abcdef12345678"] || len(ids) != 1 {
		t.Fatalf("unexpected BlobIDs: %+v", ids)
	}
}

func TestRunOriginWithoutMainFetchedFails(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := testEnv(home)
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-b", "main")
	runGit(t, repo, env, "remote", "add", "origin", filepath.Join(tmp, "nonexistent.git"))

	var out, errBuf bytes.Buffer
	rc := hooks.Run(context.Background(), []string{"--check"}, hooks.Options{
		Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf,
	})
	if rc != 1 || !strings.Contains(errBuf.String(), "origin has no main fetched") {
		t.Fatalf("got rc=%d out=%q err=%q", rc, out.String(), errBuf.String())
	}
}

func TestRunHelpAndBadArgs(t *testing.T) {
	t.Parallel()
	var out, errBuf bytes.Buffer
	if rc := hooks.Run(context.Background(), []string{"--help"}, hooks.Options{Stdout: &out, Stderr: &errBuf}); rc != 0 || !strings.Contains(out.String(), "usage: ./zn hooks [--check]") {
		t.Fatalf("--help got rc=%d out=%q err=%q", rc, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if rc := hooks.Run(context.Background(), []string{"extra"}, hooks.Options{Stdout: &out, Stderr: &errBuf}); rc != 1 || !strings.Contains(errBuf.String(), "usage: ./zn hooks [--check]") {
		t.Fatalf("extra arg got rc=%d out=%q err=%q", rc, out.String(), errBuf.String())
	}
}

func TestRunDirectoryAtDestRefused(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := testEnv(home)
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-b", "main")
	srcPath := filepath.Join(repo, filepath.FromSlash(hooks.Source))
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcPath, []byte("#!/bin/sh\n"+hooks.Marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(repo, ".git", "hooks", hooks.Name)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	rc := hooks.Run(context.Background(), nil, hooks.Options{Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf})
	if rc != 1 || !strings.Contains(errBuf.String(), "is not a regular file") {
		t.Fatalf("dir at dest got rc=%d out=%q err=%q", rc, out.String(), errBuf.String())
	}
}

func TestRunMalformedConfigFailsClosed(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := testEnv(home)
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-b", "main")
	srcPath := filepath.Join(repo, filepath.FromSlash(hooks.Source))
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcPath, []byte("#!/bin/sh\n"+hooks.Marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(repo, ".git", "config")
	if err := os.WriteFile(cfgPath, []byte("[core\n\tbroken = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{nil, {"--check"}} {
		var out, errBuf bytes.Buffer
		rc := hooks.Run(context.Background(), args, hooks.Options{Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf})
		if rc != 1 || !strings.Contains(errBuf.String(), "hooks: cannot ") {
			t.Fatalf("malformed config args=%v got rc=%d out=%q err=%q", args, rc, out.String(), errBuf.String())
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "hooks", hooks.Name)); err == nil {
		t.Fatal("malformed config must not install the hook")
	}
}

func TestRunRedirectRefused(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := testEnv(home)
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-b", "main")
	srcPath := filepath.Join(repo, filepath.FromSlash(hooks.Source))
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcPath, []byte("#!/bin/sh\n"+hooks.Marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	otherHooks := filepath.Join(tmp, "other-hooks")
	if err := os.MkdirAll(otherHooks, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "config", "--local", hooks.ConfigKey, otherHooks)

	for _, args := range [][]string{nil, {"--check"}} {
		var out, errBuf bytes.Buffer
		rc := hooks.Run(context.Background(), args, hooks.Options{Dir: repo, Env: env, Stdout: &out, Stderr: &errBuf})
		if rc != 1 || !strings.Contains(errBuf.String(), "git reads hooks from "+otherHooks) {
			t.Fatalf("redirect args=%v got rc=%d out=%q err=%q", args, rc, out.String(), errBuf.String())
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "hooks", hooks.Name)); err == nil {
		t.Fatal("redirected config must not install the hook")
	}
}

func TestRunFromSubdirNoOrigin(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := testEnv(home)
	repo := filepath.Join(tmp, "repo")
	sub := filepath.Join(repo, "pickman", "nested")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "init", "-b", "main")
	srcBytes := []byte("#!/bin/sh\n" + hooks.Marker + "\necho ok\n")
	srcPath := filepath.Join(repo, filepath.FromSlash(hooks.Source))
	if err := os.MkdirAll(filepath.Dir(srcPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcPath, srcBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	rc := hooks.Run(context.Background(), nil, hooks.Options{Dir: sub, Env: env, Stdout: &out, Stderr: &errBuf})
	if rc != 0 {
		t.Fatalf("install from subdir got rc=%d out=%q err=%q", rc, out.String(), errBuf.String())
	}
	got, err := os.ReadFile(filepath.Join(repo, ".git", "hooks", hooks.Name))
	if err != nil || string(got) != string(srcBytes) {
		t.Fatalf("installed hook mismatch: err=%v got=%q", err, string(got))
	}
	out.Reset()
	errBuf.Reset()
	rc = hooks.Run(context.Background(), []string{"--check"}, hooks.Options{Dir: sub, Env: env, Stdout: &out, Stderr: &errBuf})
	if rc != 0 || !strings.Contains(out.String(), "ok") {
		t.Fatalf("--check from subdir got rc=%d out=%q err=%q", rc, out.String(), errBuf.String())
	}
}
