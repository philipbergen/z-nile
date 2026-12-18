package preflight

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRunStepsStopsAtTheFirstFailure(t *testing.T) {
	t.Parallel()
	var ran []string
	if failed := RunSteps(func(s Step) bool { ran = append(ran, s.Name); return s.Name != "zn-help" }); failed != "zn-help" {
		t.Errorf("failed step %q", failed)
	}
	if got := strings.Join(ran, " "); got != "static watch-check zn-help" {
		t.Errorf("ran %s", got)
	}
	if failed := RunSteps(func(Step) bool { return true }); failed != "" {
		t.Errorf("%q failed", failed)
	}
}

func TestMergeResults(t *testing.T) {
	t.Parallel()
	const guard = "z-nile/tests/tooling/repo-fence.spec.luau"
	pre := guard + "\n\tb\n\ta\nz-nile/tests/other.spec.luau\n\tx\n"
	for name, c := range map[string]struct {
		res, want string
		satisfied []string
	}{
		"only the satisfied are added": {"a.spec.luau\n\tc\n", "a.spec.luau\n\tc\n" + guard + "\n\ta\n\tb\n", []string{guard}},
		"a result of its own wins":     {guard + "\n\tmine\n", guard + "\n\tmine\n", []string{guard}},
		"nothing satisfied":            {"kept as it is", "kept as it is", nil},
	} {
		if got := MergeResults(pre, c.res, c.satisfied); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
	if got := MergeResults("\tno spec", "kept", []string{guard}); got != "kept" {
		t.Errorf("unreadable preflight results: %q", got)
	}
}

// fixture has every step's command, each of which logs itself and exits what the variable named for it says.
func fixture(t *testing.T, environ ...string) (guardutil.Env, *bytes.Buffer, string) {
	t.Helper()
	root := t.TempDir()
	log := filepath.Join(root, "log")
	for name, text := range map[string]string{
		"z-nile/projects.toml": "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/check.sh":      "echo static \"$@\" >> \"$LOG\"\nexit ${GATE:-0}\n",
		"zn":                   "#!/bin/sh\necho zn \"$@\" >> \"$LOG\"\n",
		"bin/lune":             "#!/bin/sh\necho lune \"$@\" >> \"$LOG\"\nexit ${LUNE:-0}\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	errOut := &bytes.Buffer{}
	return guardutil.Env{RepoRoot: root, Stdout: &bytes.Buffer{}, Stderr: errOut,
		Environ: append(environ, "PATH="+filepath.Join(root, "bin")+":/usr/bin:/bin", "LOG="+log)}, errOut, log
}

func TestRunStartsEveryStepInOrder(t *testing.T) {
	t.Parallel()
	env, errOut, log := fixture(t)
	if code := Run(context.Background(), env, nil); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 6 || lines[0] != "static --static" || lines[1] != "zn --help" || lines[2] != "lune run tests/run -- tests/meta/scanning-loops.spec.luau" {
		t.Errorf("started %q", lines)
	}
}

func TestRunNamesTheStepThatFailed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		set, why string
		code     int
	}{
		"a red gate":             {"GATE=3", "preflight static: failed\n", 1},
		"a gate that exits 75":   {"GATE=75", "preflight static: failed\n", 1}, // c0545: no gate queue, 75 is a failure like any other
		"a red guard spec":       {"LUNE=1", "preflight scanning-loops: failed\n", 1},
		"a runner that exits 75": {"LUNE=75", "preflight scanning-loops: failed\n", 1},
	} {
		env, errOut, _ := fixture(t, c.set)
		if code := Run(context.Background(), env, nil); code != c.code || errOut.String() != c.why {
			t.Errorf("%s: exit %d, stderr %q; want %d, %q", name, code, errOut, c.code, c.why)
		}
	}
	env, errOut, _ := fixture(t)
	if err := os.Remove(filepath.Join(env.RepoRoot, "z-nile/projects.toml")); err != nil {
		t.Fatal(err)
	}
	if code := Run(context.Background(), env, nil); code != 1 || !strings.Contains(errOut.String(), "preflight watch-check: failed") {
		t.Errorf("no registry: exit %d, stderr %q", code, errOut)
	}
}
