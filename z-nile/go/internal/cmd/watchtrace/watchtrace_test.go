package watchtrace

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

const watchFile = "z-nile/tests/tooling/a.watch.txt"

// fixture is a checkout with two commands, one spec whose watch file names main.luau, and a lune that records how it was
// started and writes $TRACE as the runner would.
func fixture(t *testing.T, trace, exit string) (env guardutil.Env, out, errOut *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"z-nile/engine/main.luau":          "local fsx = require(\"./fsx\")\nlocal a = require(\"./cmd/alpha\")\nlocal b = require(\"./cmd/beta\")\n",
		"z-nile/engine/fsx.luau":           "return {}\n",
		"z-nile/engine/only-alpha.luau":    "return {}\n",
		"z-nile/engine/only-beta.luau":     "return {}\n",
		"z-nile/engine/cmd/alpha.luau":     "local x = require(\"../only-alpha\")\n",
		"z-nile/engine/cmd/beta.luau":      "local x = require(\"../only-beta\")\n",
		"z-nile/lib/x.luau":                "return {}\n",
		"z-nile/tests/tooling/a.spec.luau": "--!strict\n",
		watchFile:                          "z-nile/engine/main.luau\nz-nile/lib/x.luau\n",
		"bin/lune": "#!/bin/sh\necho \"$PWD $*\" >> \"$LOG\"\n[ -z \"$TRACE\" ] || { mkdir -p .cache; printf \"$TRACE\" > .cache/spec-trace-out.tsv; }\n" +
			"exit " + exit + "\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out, errOut = &bytes.Buffer{}, &bytes.Buffer{}
	env = guardutil.Env{RepoRoot: root, Stdout: out, Stderr: errOut, Environ: []string{
		"PATH=" + filepath.Join(root, "bin") + ":/usr/bin:/bin", "TRACE=" + trace, "LOG=" + filepath.Join(root, "log"),
	}}
	return env, out, errOut
}

func read(t *testing.T, env guardutil.Env, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(env.RepoRoot, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTraceRewrite(t *testing.T) {
	t.Parallel()
	const before = "z-nile/engine/main.luau\nz-nile/lib/x.luau\n"
	const row = `z-nile/tests/tooling/a.spec.luau\talpha\n`

	t.Run("the traced command's sources replace main.luau", func(t *testing.T) {
		t.Parallel()
		env, out, errOut := fixture(t, row, "0")
		if code := Run(context.Background(), env, nil); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		if got := out.String(); got != "watch-trace: 1 watch files processed, 1 updated (1 specs traced)\n" {
			t.Errorf("stdout %q", got)
		}
		got := read(t, env, watchFile)
		for _, want := range []string{"z-nile/engine/cmd/alpha.luau\n", "z-nile/engine/only-alpha.luau\n", "z-nile/engine/fsx.luau\n", "z-nile/lib/x.luau\n"} {
			if !strings.Contains(got, want) {
				t.Errorf("%q is not in the new watch file:\n%s", want, got)
			}
		}
		if strings.Contains(got, "beta") {
			t.Errorf("a command the spec never started is watched:\n%s", got)
		}
		if _, err := os.Stat(filepath.Join(env.RepoRoot, "z-nile", traceRel)); !os.IsNotExist(err) {
			t.Errorf("the trace file is left behind: %v", err)
		}
		home, err := filepath.EvalSymlinks(filepath.Join(env.RepoRoot, "z-nile"))
		if err != nil {
			t.Fatal(err)
		}
		want := home + " run tests/run -- --trace-out .cache/spec-trace-out.tsv tests/tooling/a.spec.luau\n"
		if log := read(t, env, "log"); log != want && !strings.HasSuffix(want, strings.TrimPrefix(log, "/private")) {
			t.Errorf("the runner was started as %q, want %q", log, want)
		}
	})

	t.Run("--dry-run writes nothing", func(t *testing.T) {
		t.Parallel()
		env, out, errOut := fixture(t, row, "0")
		if code := Run(context.Background(), env, []string{"--dry-run"}); code != 0 || !strings.Contains(out.String(), "1 would change") {
			t.Fatalf("exit %d: %s%s", code, out, errOut)
		}
		if got := read(t, env, watchFile); got != before {
			t.Errorf("the watch file changed:\n%s", got)
		}
	})

	for name, c := range map[string]struct{ trace, exit, why string }{
		"a red run":                 {row, "1", "tests/run failed with exit code 1; no watch files modified"},
		"no trace file":             {"", "0", "trace output file missing: z-nile/.cache/spec-trace-out.tsv"},
		"a spec with no trace row":  {`z-nile/tests/tooling/b.spec.luau\t-\n`, "0", "missing trace record for spec: z-nile/tests/tooling/a.spec.luau"},
		"a malformed trace row":     {`z-nile/tests/tooling/a.spec.luau\n`, "0", "malformed trace line"},
		"a command nobody knows of": {`z-nile/tests/tooling/a.spec.luau\tgamma\n`, "0", "unknown traced command: gamma"},
	} {
		t.Run(name+" changes no watch file", func(t *testing.T) {
			t.Parallel()
			env, _, errOut := fixture(t, c.trace, c.exit)
			if code := Run(context.Background(), env, nil); code != 1 || !strings.Contains(errOut.String(), c.why) {
				t.Errorf("exit %d, stderr %q, want %q", code, errOut, c.why)
			}
			if got := read(t, env, watchFile); got != before {
				t.Errorf("the watch file changed:\n%s", got)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		code int
		why  string
	}{
		"an unknown option":       {[]string{"--all"}, 2, "unknown argument: --all"},
		"--watch with no value":   {[]string{"--watch"}, 2, "missing value for --watch"},
		"a watch file not there":  {[]string{"--watch", "z-nile/tests/no.watch.txt"}, 1, "watch file does not exist"},
		"a watch file of no spec": {[]string{"--watch", "z-nile/tests/lone.watch.txt"}, 1, "covers no spec files"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, _, errOut := fixture(t, "", "0")
			if err := os.WriteFile(filepath.Join(env.RepoRoot, "z-nile/tests/lone.watch.txt"), []byte("z-nile/lib/x.luau\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code := Run(context.Background(), env, c.args); code != c.code || !strings.Contains(errOut.String(), c.why) {
				t.Errorf("exit %d, stderr %q; want %d, %q", code, errOut, c.code, c.why)
			}
		})
	}
}
