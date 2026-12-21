package preflight

import (
	"bytes"
	"context"
	"os"
	"os/exec"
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
	bannedTok := "GIT_" + "DIR"
	for name, text := range map[string]string{
		"z-nile/projects.toml":             "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/check.sh":                  ": pickman_fence_all\necho static \"$@\" >> \"$LOG\"\nexit ${GATE:-0}\n",
		"z-nile/lib/ac.sh":                 "#!/bin/sh\n: pickman_fence_all\n",
		"z-nile/tests/lib/fence.luau":      "--!strict\n-- pickman_fence_all\nreturn {}\n",
		"zn":                               "#!/bin/sh\necho zn \"$@\" >> \"$LOG\"\n",
		"bin/lune":                         "#!/bin/sh\necho lune \"$@\" >> \"$LOG\"\nexit ${LUNE:-0}\n",
		"z-nile/tests/lib/fencerules.luau": "--!strict\nlocal fencerules = {}\nfencerules.NAMES = { \"" + bannedTok + "\" }\nfencerules.ALLOWED = {}\nfencerules.EXEMPT = { [\"z-nile/tests/lib/fencerules.luau\"] = true, [\"z-nile/tests/lib/fence.luau\"] = true }\nreturn fencerules\n",
		"z-nile/tests/lib/cachepaths.luau": "--!strict\nlocal cachepaths = {}\ncachepaths.ALLOWED = {}\ncachepaths.EXTERNAL_DIRS = {}\nreturn cachepaths\n",
		"z-nile/tests/lib/loops.luau":      "--!strict\nlocal loops = {}\nloops.ALLOWED = {}\nreturn loops\n",
		"z-nile/tests/lib/scanners.luau":   "--!strict\nlocal scanners = {}\nscanners.CASES = {}\nreturn scanners\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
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
	if len(lines) != 3 || lines[0] != "static --static" || lines[1] != "zn --help" || lines[2] != "lune run tests/run -- tests/acceptance/c0193/tree.spec.luau" {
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
		"a red guard spec":       {"LUNE=1", "preflight c0193-tree: failed\n", 1},
		"a runner that exits 75": {"LUNE=75", "preflight c0193-tree: failed\n", 1},
	} {
		env, errOut, _ := fixture(t, c.set)
		if code := Run(context.Background(), env, nil); code != c.code || errOut.String() != c.why {
			t.Errorf("%s: exit %d, stderr %q; want %d, %q", name, code, errOut, c.code, c.why)
		}
	}
	// Planted scanning-loops violation must fail preflight scanning-loops in Go.
	envLoop, errLoop, _ := fixture(t)
	spin := filepath.Join(envLoop.RepoRoot, "z-nile", "tests", "lib", "spin.luau")
	if err := os.WriteFile(spin, []byte("--!strict\nlocal i = 1\nwhile i < 5 do\n\tprint(i)\nend\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run(context.Background(), envLoop, nil); code != 1 || !strings.Contains(errLoop.String(), "preflight scanning-loops: failed") {
		t.Errorf("planted spin loop: exit %d, stderr %q", code, errLoop)
	}
	env, errOut, _ := fixture(t)
	if err := os.Remove(filepath.Join(env.RepoRoot, "z-nile/projects.toml")); err != nil {
		t.Fatal(err)
	}
	if code := Run(context.Background(), env, nil); code != 1 || !strings.Contains(errOut.String(), "preflight watch-check: failed") {
		t.Errorf("no registry: exit %d, stderr %q", code, errOut)
	}
}
