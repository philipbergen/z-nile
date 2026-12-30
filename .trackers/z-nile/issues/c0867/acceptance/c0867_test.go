// c0867 acceptance checks (black-box, standard library only).
// Runs injected contract tests against a throwaway copy of z-nile/go under t.TempDir()
// so the real repository is never modified.
package c0867_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("C0867_TOP"); dir != "" {
		return dir
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "go", "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/go/go.mod above %s", wd)
		}
	}
}

func acceptanceDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("C0867_ACCEPTANCE")
	if dir == "" {
		t.Fatal("C0867_ACCEPTANCE is not set: run this file through c0867 check.sh")
	}
	return dir
}

type cmdRes struct {
	stdout, stderr string
	code           int
}

func (r cmdRes) all() string { return r.stdout + r.stderr }

func runCmd(t *testing.T, dir string, extra []string, name string, args ...string) cmdRes {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off", "GIT_CONFIG_NOSYSTEM=1")
	cmd.Env = append(cmd.Env, extra...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("%s %v in %s failed to start: %v", name, args, dir, err)
	}
	return cmdRes{out.String(), errb.String(), code}
}

func copyModule(t *testing.T) string {
	t.Helper()
	src := filepath.Join(repoTop(t), "z-nile", "go")
	dst := filepath.Join(t.TempDir(), "z-nile", "go")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runCmd(t, repoTop(t), nil, "cp", "-R", src, dst); r.code != 0 {
		t.Fatalf("cp module failed: %s", r.all())
	}
	return dst
}

var testNameRe = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(t \*testing\.T\)`)

func injectAndRun(t *testing.T, injectFile, pkg, relDst string) {
	t.Helper()
	module := copyModule(t)
	text, err := os.ReadFile(filepath.Join(acceptanceDir(t), injectFile))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(module, filepath.FromSlash(relDst))
	if err := os.WriteFile(dst, text, 0o644); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range testNameRe.FindAllStringSubmatch(string(text), -1) {
		names = append(names, m[1])
	}
	if len(names) == 0 {
		t.Fatalf("no tests found in %s", injectFile)
	}
	r := runCmd(t, module, nil, "go", "test", "-count=1", "-v", "-timeout", "180s", "-run", "^("+strings.Join(names, "|")+")$", pkg)
	if r.code != 0 {
		t.Fatalf("go test %s (%s) exited %d:\n%s", pkg, injectFile, r.code, tailLines(r.all(), 80))
	}
	for _, n := range names {
		if !strings.Contains(r.all(), "--- PASS: "+n+" ") {
			t.Fatalf("%s did not pass:\n%s", n, tailLines(r.all(), 60))
		}
	}
	if strings.Contains(r.all(), "--- SKIP: ") || strings.Contains(r.all(), "--- FAIL: ") {
		t.Fatalf("unexpected skip or fail in %s:\n%s", injectFile, tailLines(r.all(), 60))
	}
}

func injectAndRunOne(t *testing.T, injectFile, pkg, relDst, testName string) {
	t.Helper()
	module := copyModule(t)
	text, err := os.ReadFile(filepath.Join(acceptanceDir(t), injectFile))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(module, filepath.FromSlash(relDst))
	if err := os.WriteFile(dst, text, 0o644); err != nil {
		t.Fatal(err)
	}
	r := runCmd(t, module, nil, "go", "test", "-count=1", "-v", "-timeout", "180s", "-run", "^"+testName+"$", pkg)
	if r.code != 0 || !strings.Contains(r.all(), "--- PASS: "+testName+" ") || strings.Contains(r.all(), "--- SKIP: ") {
		t.Fatalf("go test %s -run %s exited %d:\n%s", pkg, testName, r.code, tailLines(r.all(), 80))
	}
}

func tailLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// TestC0867AC1_SessionCachesCanonicalDirAndOpenNative verifies session caching cuts allocations
// while preserving parity and keeping uncached no-session Native safe for daemon callers.
func TestC0867AC1_SessionCachesCanonicalDirAndOpenNative(t *testing.T) {
	injectAndRunOne(t, "inject_gitx_session.go.txt", "./internal/gitx", "internal/gitx/zz_c0867_session_test.go", "TestC0867InjectAC1_SessionCachesCanonicalDirAndOpenNative")
}

// TestC0867AC2_SessionInvalidatesOnMutationAndClose verifies invalidation on mutating gitx operations,
// explicit InvalidateSession, Reader stamp mismatch (c0858), and session end(), plus fail-closed allowlist rules.
func TestC0867AC2_SessionInvalidatesOnMutationAndClose(t *testing.T) {
	injectAndRunOne(t, "inject_gitx_session.go.txt", "./internal/gitx", "internal/gitx/zz_c0867_session_test.go", "TestC0867InjectAC2_SessionInvalidatesOnMutationAndClose")
}

// TestC0867AC3_CLIGitRunSessionAndInvalidation verifies cli.GitRun uses session caching, drops the redundant
// double Native pass on fallthrough, and invalidates on mutating commands.
func TestC0867AC3_CLIGitRunSessionAndInvalidation(t *testing.T) {
	injectAndRun(t, "inject_cli_session.go.txt", "./internal/cmd/cli", "internal/cmd/cli/zz_c0867_cli_test.go")
}
