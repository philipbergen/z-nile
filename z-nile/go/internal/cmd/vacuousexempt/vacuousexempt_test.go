package vacuousexempt

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runVE(t *testing.T, root string, gitEnv []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: gitEnv, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func TestVacuousExemptClauses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	gitEnv := gittest.Env(t)

	// Bad flags exit 2.
	if code, _, errOut := runVE(t, root, gitEnv, "--nope"); code != 2 || !strings.Contains(errOut, "usage:") {
		t.Errorf("bad flag: exit %d stderr %q", code, errOut)
	}

	put(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	put(t, root, "z-nile/tests/acceptance/c0001/a.spec.luau", "return {}\n")
	put(t, root, "z-nile/tests/acceptance/c0462/b.spec.luau", "return {}\n")
	gittest.Run(t, root, gitEnv, "init", "-q", "-b", "main")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "seed")

	// Default print lists c0001 and excludes c0462.
	code, out, errOut := runVE(t, root, gitEnv)
	if code != 0 || errOut != "" || !strings.Contains(out, "\nc0001\n") || strings.Contains(out, "c0462") {
		t.Errorf("list: exit %d out %q err %q", code, out, errOut)
	}

	// --check fails when exempt file is malformed.
	put(t, root, listFile, "not a valid id line\n")
	if code, _, errOut := runVE(t, root, gitEnv, "--check"); code != 1 || !strings.Contains(errOut, "malformed") {
		t.Errorf("malformed: exit %d stderr %q", code, errOut)
	}

	// --check fails with missing and extra when out of date.
	put(t, root, listFile, header+"\nc9999\n")
	if code, _, errOut := runVE(t, root, gitEnv, "--check"); code != 1 || !strings.Contains(errOut, "is out of date (extra c9999, missing c0001)") {
		t.Errorf("out of date: exit %d stderr %q", code, errOut)
	}

	// --write followed by --check exits 0.
	if code, _, errOut := runVE(t, root, gitEnv, "--write"); code != 0 || errOut != "" {
		t.Fatalf("--write: exit %d stderr %q", code, errOut)
	}
	if code, _, errOut := runVE(t, root, gitEnv, "--check"); code != 0 || errOut != "" {
		t.Errorf("--check after --write: exit %d stderr %q", code, errOut)
	}

	// --gate-needed refuses unknown refs and reports yes/no on valid commit ranges.
	if code, _, errOut := runVE(t, root, gitEnv, "--gate-needed", "nope", "HEAD"); code != 1 || !strings.Contains(errOut, "cannot resolve ref: nope") {
		t.Errorf("--gate-needed bad ref: exit %d stderr %q", code, errOut)
	}
	put(t, root, "z-nile/tests/tooling/new.spec.luau", "return {}\n")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "add spec")
	if code, out, errOut := runVE(t, root, gitEnv, "--gate-needed", "HEAD~1", "HEAD"); code != 0 || strings.TrimSpace(out) != "yes" || errOut != "" {
		t.Errorf("--gate-needed spec commit: exit %d out %q err %q", code, out, errOut)
	}
}
