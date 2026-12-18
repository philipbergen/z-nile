// Helpers shared by f0615's black-box acceptance tests. check.sh runs each acceptance file together with this one as a
// command-line test from z-nile/go, inside the signal jail, with F0615_TOP set to the checkout under test. The tests
// reach z-nile only through commands built from that checkout (go build, go test, bash z-nile/check.sh) and the files
// they write, and every fixture lives under t.TempDir(). Standard library only (z-nile is Go only, owner ruling
// 2026-12-15).
package f0615

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// top is the checkout under test (F0615_TOP).
func top(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("F0615_TOP")
	if dir == "" {
		t.Fatal("F0615_TOP is not set: run this file through the item's check.sh")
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

// build compiles one main package of the module at dir into a temporary binary, failing with a message naming it.
func build(t *testing.T, dir, pkg string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), filepath.Base(pkg))
	r := run(t, dir, nil, "go", "build", "-buildvcs=false", "-o", bin, pkg)
	if r.code != 0 {
		t.Fatalf("go build %s in %s failed (does it exist yet?):\n%s", pkg, dir, r.all())
	}
	return bin
}

// write writes text to path, making its folder.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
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

// lines splits output into trimmed non-empty lines.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// sameSet reports whether got holds exactly want, in any order.
func sameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	g := append([]string(nil), got...)
	w := append([]string(nil), want...)
	sort.Strings(g)
	sort.Strings(w)
	for i := range g {
		if g[i] != w[i] {
			return false
		}
	}
	return true
}

// has reports whether list holds s.
func has(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// gitBin is the real git: ZN_REAL_GIT when set (under ./zn dispatch, z-nile/bin/git is first on PATH and refuses a
// push to any main, even a fixture's), else the git on PATH.
func gitBin() string {
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	return "git"
}

// gitEnv makes commits in fixtures under a throwaway identity.
var gitEnv = []string{
	"GIT_AUTHOR_NAME=f0615", "GIT_AUTHOR_EMAIL=f0615@example.invalid",
	"GIT_COMMITTER_NAME=f0615", "GIT_COMMITTER_EMAIL=f0615@example.invalid",
}
