package specs

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

// fixture is a z-nile home with a fast and a slow spec and a lune that writes $DOC to the results file and exits $CODE.
func fixture(t *testing.T, doc, code string) (env guardutil.Env, out, errOut *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"z-nile/projects.toml":          "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		"z-nile/tests/run.luau":         "",
		"z-nile/tests/fast.spec.luau":   "",
		"z-nile/tests/d/slow.spec.luau": "",
		"z-nile/tests/slow.tsv":         "9.5\ttests/d/slow.spec.luau\n",
		"bin/lune":                      "#!/bin/sh\necho \"$*\" >> \"$LOG\"\n[ -z \"$DOC\" ] || printf '%s' \"$DOC\" > \"$PICKMAN_RESULTS\"\nexit $CODE\n",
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
	return guardutil.Env{RepoRoot: root, Stdout: out, Stderr: errOut, Environ: []string{
		"PATH=" + filepath.Join(root, "bin") + ":/usr/bin:/bin", "DOC=" + doc, "CODE=" + code, "LOG=" + filepath.Join(root, "log"),
	}}, out, errOut
}

const greenDoc = `{"files":[{"file":"tests/fast.spec.luau","loaded":true,"cases":[{"name":"b\tc","ok":true},{"name":"a","ok":true}]}]}`

func TestRunRecordsGreenCases(t *testing.T) {
	t.Parallel()
	env, _, errOut := fixture(t, greenDoc, "0")
	old := "old/x.spec.luau\n\tz\n\ty\nz-nile/tests/fast.spec.luau\n\tgone\n"
	file := filepath.Join(env.RepoRoot, "out.txt")
	if err := os.WriteFile(file, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", "out.txt"}); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := "old/x.spec.luau\n\ty\n\tz\nz-nile/tests/fast.spec.luau\n\tb c\n\ta\n"; string(got) != want {
		t.Errorf("the results file is\n%s\nwant\n%s", got, want)
	}
}

// A suspended spec's record (tests/lib/suspend.luau's skipRecord) has no cases, which Lune encodes as {}: it is a result,
// as the Luau original's type(rec.cases) == "table" took it (c0524: finish runs the Go form). A case list that is an
// object with keys is still out of shape.
func TestRunTakesASkipRecord(t *testing.T) {
	t.Parallel()
	skip := `{"files":[{"file":"tests/fast.spec.luau","loaded":true,"cases":{},"detail":"SKIP tests/fast.spec.luau: suspended","seconds":0}]}`
	env, out, errOut := fixture(t, skip, "0")
	if code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", "out.txt", "--", "tests/fast.spec.luau"}); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	got, err := os.ReadFile(filepath.Join(env.RepoRoot, "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "z-nile/tests/fast.spec.luau\n"; string(got) != want {
		t.Errorf("the results file is %q, want %q", got, want)
	}
	keyed := `{"files":[{"file":"tests/fast.spec.luau","loaded":true,"cases":{"a":{"name":"a","ok":true}}}]}`
	env, out, _ = fixture(t, keyed, "0")
	if code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", "out.txt", "--", "tests/fast.spec.luau"}); code != 1 ||
		out.String() != "FAIL tests/fast.spec.luau: no result for it\n" {
		t.Errorf("a keyed case table: exit %d, stdout %q", code, out)
	}
}

func TestRunPicksTheTier(t *testing.T) {
	t.Parallel()
	slowDoc := `{"files":[{"file":"tests/d/slow.spec.luau","loaded":true,"cases":[]}]}`
	for name, c := range map[string]struct {
		doc, want string
		args      []string
	}{
		"fast by default":          {greenDoc, "run tests/run -- tests/fast.spec.luau\n", nil},
		"--slow runs only slow":    {slowDoc, "run tests/run -- tests/d/slow.spec.luau\n", []string{"--slow"}},
		"a named slow spec is out": {greenDoc, "run tests/run -- tests/fast.spec.luau\n", []string{"--", "tests/d/slow.spec.luau", "tests/fast.spec.luau"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, out, errOut := fixture(t, c.doc, "0")
			if code := Run(context.Background(), env, append([]string{"run", "--project", "z-nile"}, c.args...)); code != 0 {
				t.Fatalf("exit %d: %s%s", code, out, errOut)
			}
			if log, _ := os.ReadFile(filepath.Join(env.RepoRoot, "log")); string(log) != c.want {
				t.Errorf("the runner was started with %q, want %q", log, c.want)
			}
		})
	}
}

// A run that did not prove every spec green writes nothing to --out.
func TestRunFailsClosed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		doc, runner, stdout string
		code                int
	}{
		"a red run":                 {greenDoc, "1", "", 1},
		"no results":                {"", "0", "results file missing\n", 1},
		"results that do not parse": {"{", "0", "results file missing\n", 1},
		"another file's record":     {`{"files":[{"file":"tests/x.spec.luau","loaded":true,"cases":[]}]}`, "0", "FAIL tests/fast.spec.luau: no result for it\n", 1},
		"a record out of shape":     {`{"files":[{"file":"tests/fast.spec.luau","loaded":true,"cases":[{"name":1,"ok":true}]}]}`, "0", "FAIL tests/fast.spec.luau: no result for it\n", 1},
		"a runner that exits 75":    {"", "75", "results file missing\n", 1}, // c0545: no lock code
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, out, errOut := fixture(t, c.doc, c.runner)
			code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", "out.txt"})
			if code != c.code || out.String() != c.stdout {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q", code, out, errOut, c.code, c.stdout)
			}
			if _, err := os.Stat(filepath.Join(env.RepoRoot, "out.txt")); !os.IsNotExist(err) {
				t.Error("--out was written")
			}
			if left, _ := filepath.Glob(filepath.Join(env.RepoRoot, "z-nile/.cache/spec-results-*")); len(left) != 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

func TestBadCommandLines(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"nope"}, {"run"}, {"run", "--project"}, {"run", "--project", "z-nile", "--out"},
		{"run", "--project", "none"}, {"run", "--project", "z-nile", "--bogus"}} {
		env, _, errOut := fixture(t, greenDoc, "0")
		if code := Run(context.Background(), env, args); code != 2 || !strings.HasPrefix(errOut.String(), "specs: ") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
}

func TestSlowTierIsRefusedWhenMalformed(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "x\ttests/a\n", "1.5 tests/a\n", "1\ta\n2\ta\n", "1.2.3\ta\n"} {
		env, _, errOut := fixture(t, greenDoc, "0")
		if err := os.WriteFile(filepath.Join(env.RepoRoot, "z-nile/tests/slow.tsv"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := Run(context.Background(), env, []string{"run", "--project", "z-nile"}); code != 1 || !strings.Contains(errOut.String(), "invalid slow-tier manifest") {
			t.Errorf("%q: exit %d, stderr %q", text, code, errOut)
		}
	}
}

func TestScopeIsAllWhenAnythingIsUnreadable(t *testing.T) {
	t.Parallel()
	env := guardutil.Env{RepoRoot: t.TempDir()}
	var out bytes.Buffer
	env.Stdout, env.Stderr = &out, &out
	if code := Run(context.Background(), env, []string{"scope"}); code != 0 || out.String() != "ALL\n" {
		t.Errorf("exit %d, %q", code, out.String())
	}
}

func TestRunNormalizesAbsoluteSpecPathOutsideHome(t *testing.T) {
	t.Parallel()
	const rel = "../.trackers/z-nile/issues/active/c0248/acceptance/example.spec.luau"
	doc := `{"files":[{"file":"` + rel + `","loaded":true,"cases":[{"name":"AC1","ok":true}]}]}`
	env, out, errOut := fixture(t, doc, "0")
	abs := filepath.Join(env.RepoRoot, ".trackers", "z-nile", "issues", "active", "c0248", "acceptance", "example.spec.luau")
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", "out.txt", "--", abs}); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	got, err := os.ReadFile(filepath.Join(env.RepoRoot, "out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := ".trackers/z-nile/issues/active/c0248/acceptance/example.spec.luau\n\tAC1\n"; string(got) != want {
		t.Errorf("out.txt = %q, want %q", got, want)
	}
}

func TestRunPreservesOutDirSiblingsSweptByRunner(t *testing.T) {
	t.Parallel()
	env, out, errOut := fixture(t, greenDoc, "0")
	// Simulate tests/run's end-of-run sweep deleting z-nile/.cache/<subdir> during a passing run.
	outDir := filepath.Join(env.RepoRoot, "z-nile", ".cache", "c0248-check")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(outDir, "prev.txt")
	if err := os.WriteFile(sibling, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lune := filepath.Join(env.RepoRoot, "bin", "lune")
	script := "#!/bin/sh\nrm -rf \"$SWEEP\"\nprintf '%s' \"$DOC\" > \"$PICKMAN_RESULTS\"\nexit 0\n"
	if err := os.WriteFile(lune, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env.Environ = append(env.Environ, "SWEEP="+outDir)
	outFile := filepath.Join(outDir, "cur.txt")
	if code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", outFile}); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got, err := os.ReadFile(sibling); err != nil || string(got) != "keep\n" {
		t.Fatalf("sibling = (%q, %v), want %q", got, err, "keep\n")
	}
	if _, err := os.Stat(outFile); err != nil {
		t.Fatalf("expected %s to be written: %v", outFile, err)
	}
}

func TestRunRefusesSymlinkedOutDir(t *testing.T) {
	t.Parallel()
	env, out, errOut := fixture(t, greenDoc, "0")
	realDir := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(env.RepoRoot, "z-nile", ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(cacheDir, "c0248-link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(linkDir, "cur.txt")
	if code := Run(context.Background(), env, []string{"run", "--project", "z-nile", "--out", outFile}); code == 0 {
		t.Fatalf("expected symlinked --out dir to be refused (stdout=%q stderr=%q)", out, errOut)
	}
	if _, err := os.Stat(filepath.Join(realDir, "cur.txt")); !os.IsNotExist(err) {
		t.Fatalf("wrote through symlinked --out dir")
	}
}
