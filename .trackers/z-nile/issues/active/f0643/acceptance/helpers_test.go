// Helpers shared by f0643's black-box acceptance tests. check.sh runs each acceptance file together with this one as a
// command-line test from z-nile/go, inside the signal jail, with F0643_TOP set to the checkout under test and
// F0643_ACCEPTANCE to this folder. The tests reach z-nile only through commands run on a copy of its Go module under
// t.TempDir() (go test, go build, git) and the files they write. Standard library only (z-nile is Go only).
package f0643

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

// top is the checkout under test (F0643_TOP).
func top(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("F0643_TOP")
	if dir == "" {
		t.Fatal("F0643_TOP is not set: run this file through the item's check.sh")
	}
	return dir
}

// acceptance is this folder (F0643_ACCEPTANCE), where the injected test files live.
func acceptance(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("F0643_ACCEPTANCE")
	if dir == "" {
		t.Fatal("F0643_ACCEPTANCE is not set: run this file through the item's check.sh")
	}
	return dir
}

// goDir is the checkout's Go module.
func goDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(top(t), "z-nile", "go")
}

// result is one finished command.
type result struct {
	stdout, stderr string
	code           int
}

func (r result) all() string { return r.stdout + r.stderr }

// run runs name in dir with the test's environment plus extra (later entries win), and never fails the test itself.
func run(t *testing.T, dir string, extra []string, name string, args ...string) result {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off", "GIT_CONFIG_NOSYSTEM=1")
	cmd.Env = append(cmd.Env, extra...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("%s %v in %s could not start: %v", name, args, dir, err)
	}
	return result{out.String(), errb.String(), code}
}

// must runs a command that has to succeed.
func must(t *testing.T, dir string, extra []string, name string, args ...string) string {
	t.Helper()
	r := run(t, dir, extra, name, args...)
	if r.code != 0 {
		t.Fatalf("%s %v in %s exited %d:\n%s", name, args, dir, r.code, r.all())
	}
	return r.stdout
}

// copyModule copies the checkout's z-nile/go to <tmp>/z-nile/go and returns that folder; changes to the copy never reach
// the checkout. The copy sits two levels down, as in the checkout, so a test that climbs out of the module finds no
// z-nile files and skips, as it does in any lone copy of the module.
func copyModule(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "z-nile", "go")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	must(t, top(t), nil, "cp", "-R", goDir(t), dst)
	return dst
}

// inject copies the acceptance file name (a .go.txt, so no build sees it here) into the module copy as rel.
func inject(t *testing.T, module, name, rel string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(acceptance(t), name))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(module, filepath.FromSlash(rel))
	if _, err := os.Stat(filepath.Dir(dst)); err != nil {
		t.Fatalf("%s: the package folder does not exist yet: %v", rel, err)
	}
	if err := os.WriteFile(dst, text, 0o644); err != nil {
		t.Fatal(err)
	}
}

var testFuncRe = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(t \*testing\.T\)`)

// injectedTests lists the top-level tests an injected file declares.
func injectedTests(t *testing.T, name string) []string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(acceptance(t), name))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range testFuncRe.FindAllStringSubmatch(string(text), -1) {
		names = append(names, m[1])
	}
	if len(names) == 0 {
		t.Fatalf("%s declares no test", name)
	}
	return names
}

// runInjected runs the injected file's tests in pkg of the module copy and requires each to pass, none to skip or fail.
func runInjected(t *testing.T, module, name, pkg string) {
	t.Helper()
	names := injectedTests(t, name)
	r := run(t, module, nil, "go", "test", "-count=1", "-v", "-timeout", "600s", "-run", "^("+strings.Join(names, "|")+")$", pkg)
	out := r.all()
	if r.code != 0 {
		t.Fatalf("go test %s (%s) exited %d:\n%s", pkg, name, r.code, tail(out, 120))
	}
	for _, n := range names {
		if !strings.Contains(out, "--- PASS: "+n+" ") {
			t.Errorf("%s did not pass in %s:\n%s", n, pkg, tail(out, 60))
		}
	}
	if strings.Contains(out, "--- SKIP: ") || strings.Contains(out, "--- FAIL: ") {
		t.Errorf("a test of %s skipped or failed:\n%s", name, tail(out, 60))
	}
}

// tail keeps the last n lines of s.
func tail(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
