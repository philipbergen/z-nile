package affected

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

func runAffected(t *testing.T, root string, gitEnv []string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: gitEnv, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func TestAffectedRefusalsAndBranches(t *testing.T) {
	t.Parallel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitEnv := gittest.Env(t)

	// Missing flag values exit 2.
	for _, flag := range []string{"--base", "--touches", "--project"} {
		code, _, errOut := runAffected(t, root, gitEnv, flag)
		if code != 2 || !strings.Contains(errOut, flag+" requires a value") {
			t.Errorf("%s: exit %d stderr %q", flag, code, errOut)
		}
	}

	// Missing/broken projects.toml exits 2.
	if code, _, errOut := runAffected(t, root, gitEnv, "z-nile/lib/a.luau"); code != 2 || errOut == "" {
		t.Errorf("missing projects.toml: exit %d stderr %q", code, errOut)
	}

	// Seed a git repo with one project and a broken watch file.
	put(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	put(t, root, "z-nile/lib/a.luau", "return 1\n")
	put(t, root, "z-nile/lib/b.luau", "return 2\n")
	put(t, root, "z-nile/tests/tooling/a.spec.luau", "return {}\n")
	put(t, root, "z-nile/tests/tooling/a.watch.txt", "z-nile/lib/does-not-exist.luau\n")
	gittest.Run(t, root, gitEnv, "init", "-q", "-b", "main")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "seed")

	// Broken watch file fails closed with exit 2.
	if code, _, errOut := runAffected(t, root, gitEnv, "z-nile/lib/a.luau"); code != 2 || !strings.Contains(errOut, "does-not-exist.luau") {
		t.Errorf("broken watch: exit %d stderr %q", code, errOut)
	}

	// Unknown project exits 2.
	if code, _, errOut := runAffected(t, root, gitEnv, "--project", "nope", "z-nile/lib/a.luau"); code != 2 || !strings.Contains(errOut, "no project nope") {
		t.Errorf("unknown project: exit %d stderr %q", code, errOut)
	}

	// Fix watch file and test deleted spec filtering.
	put(t, root, "z-nile/tests/tooling/a.watch.txt", "z-nile/lib/a.luau\n")
	code, out, errOut := runAffected(t, root, gitEnv, "z-nile/tests/tooling/deleted.spec.luau")
	if code != 0 || strings.Contains(out, "deleted.spec.luau") || errOut != "" {
		t.Errorf("deleted spec: exit %d out %q err %q", code, out, errOut)
	}

	// Layer branch R0001/1/c0001: watch file present suppresses acceptance spec when changed path is not named,
	// and includes it when changed path is named.
	put(t, root, ".trackers/z-nile/rafts/active/R0001/R0001.md", "---\nid: R0001\ntype: chore\ntitle: R\nslug: r\nissues: [c0001]\n---\n")
	put(t, root, ".trackers/z-nile/issues/active/c0001/c0001.md", "---\nid: c0001\ntype: chore\ntitle: C\nslug: c\nraft: R0001\n---\n")
	put(t, root, ".trackers/z-nile/issues/active/c0001/acceptance/ac.spec.luau", "return {}\n")
	put(t, root, ".trackers/z-nile/issues/active/c0001/acceptance/watch.txt", "z-nile/lib/a.luau\n")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "add active raft")

	gittest.Run(t, root, gitEnv, "checkout", "-q", "-b", "R0001/1/c0001")
	code, out, errOut = runAffected(t, root, gitEnv, "--own-acceptance", "z-nile/lib/b.luau")
	if code != 0 || strings.Contains(out, "ac.spec.luau") || errOut != "" {
		t.Errorf("layer watch miss: exit %d out %q err %q", code, out, errOut)
	}
	code, out, errOut = runAffected(t, root, gitEnv, "--own-acceptance", "z-nile/lib/a.luau")
	if code != 0 || !strings.Contains(out, "ac.spec.luau") || errOut != "" {
		t.Errorf("layer watch hit: exit %d out %q err %q", code, out, errOut)
	}

	// Legacy R0001-slug raft branch selects member acceptance specs whenever a source file changes.
	gittest.Run(t, root, gitEnv, "checkout", "-q", "-b", "R0001-legacy")
	code, out, errOut = runAffected(t, root, gitEnv, "--own-acceptance", "z-nile/lib/b.luau")
	if code != 0 || !strings.Contains(out, "ac.spec.luau") || errOut != "" {
		t.Errorf("legacy raft branch: exit %d out %q err %q", code, out, errOut)
	}
}

func TestTouchesMultipleAndExactFileAndMissingValue(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	put(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	gitEnv := gittest.Env(t)

	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{
			name: "dir match with multiple --touches",
			args: []string{"--touches", "z-nile/app", "--touches", "z-nile/tests/acceptance/f0483/setup-ui.node.js", "z-nile/app/index.html"},
			code: 0,
			want: "yes",
		},
		{
			name: "exact file match with multiple --touches",
			args: []string{"--touches", "z-nile/app", "--touches", "z-nile/tests/acceptance/f0483/setup-ui.node.js", "z-nile/tests/acceptance/f0483/setup-ui.node.js"},
			code: 0,
			want: "yes",
		},
		{
			name: "miss when unrelated",
			args: []string{"--touches", "z-nile/app", "--touches", "z-nile/tests/acceptance/f0483/setup-ui.node.js", "z-nile/engine/main.luau"},
			code: 0,
			want: "no",
		},
		{
			name: "partial prefix does not match",
			args: []string{"--touches", "z-nile/app", "z-nile/app-other.js"},
			code: 0,
			want: "no",
		},
		{
			name: "empty --touches skipped cleanly",
			args: []string{"--touches", "", "z-nile/app/index.html"},
			code: 0,
			want: "no",
		},
		{
			name: "missing --touches value exits 2",
			args: []string{"--touches"},
			code: 2,
			want: "",
		},
	} {
		code, out, errOut := runAffected(t, root, gitEnv, tc.args...)
		if code != tc.code {
			t.Errorf("%s: exit %d want %d (out=%q err=%q)", tc.name, code, tc.code, out, errOut)
		}
		if tc.want != "" && strings.TrimSpace(out) != tc.want {
			t.Errorf("%s: out=%q want %q", tc.name, out, tc.want)
		}
	}
}

func TestGoFlag(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	gitEnv := gittest.Env(t)

	// Missing flag values and unknown/non---go flags exit 2 with empty stdout and goaffected: on stderr.
	for _, args := range [][]string{
		{"--go", "--go-dir"},
		{"--go", "--go-prefix"},
		{"--go", "--repo-root"},
		{"--go", "--bogus"},
		{"--go", "--project", "z-nile"},
		{"--go", "--touches", "z-nile/go"},
		{"--go", "--static"},
		{"--go", "--own-acceptance"},
	} {
		code, out, errOut := runAffected(t, root, gitEnv, args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "goaffected:") {
			t.Errorf("%v: exit %d out %q stderr %q", args, code, out, errOut)
		}
	}

	// Missing go.mod (LoadGraph failure) exits 1 with empty stdout and goaffected: on stderr.
	emptyRoot := t.TempDir()
	code, out, errOut := runAffected(t, emptyRoot, gitEnv, "--go", "--repo-root", emptyRoot, "z-nile/go/pkg/a/a.go")
	if code != 1 || out != "" || !strings.Contains(errOut, "goaffected:") {
		t.Errorf("missing go.mod: exit %d out %q stderr %q", code, out, errOut)
	}

	// Build a minimal Go module inside the temp root.
	put(t, root, "z-nile/go/go.mod", "module example.com/testmod\n\ngo 1.24\n")
	put(t, root, "z-nile/go/pkg/a/a.go", "package a\nfunc A() int { return 1 }\n")
	put(t, root, "z-nile/go/pkg/a/a_test.go", "package a\nimport \"testing\"\nfunc TestA(t *testing.T) {}\n")
	put(t, root, "z-nile/go/pkg/b/b.go", "package b\nimport \"example.com/testmod/pkg/a\"\nfunc B() int { return a.A() }\n")
	put(t, root, "z-nile/go/pkg/b/b_test.go", "package b\nimport \"testing\"\nfunc TestB(t *testing.T) {}\n")

	// 1. go.mod change selects ./...
	code, out, errOut = runAffected(t, root, gitEnv, "--go", "--repo-root", root, "z-nile/go/go.mod")
	if code != 0 || strings.TrimSpace(out) != "./..." || errOut != "" {
		t.Errorf("go.mod change: exit %d out=%q err=%q", code, out, errOut)
	}

	// 2. Package change selects affected packages (reverse closure).
	code, out, errOut = runAffected(t, root, gitEnv, "--go", "--repo-root", root, "z-nile/go/pkg/a/a.go")
	if code != 0 || errOut != "" {
		t.Errorf("pkg/a change: exit %d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "./pkg/a") || !strings.Contains(out, "./pkg/b") {
		t.Errorf("pkg/a change: expected ./pkg/a and ./pkg/b, got %q", out)
	}

	// 3. Unrelated file prints empty output.
	code, out, errOut = runAffected(t, root, gitEnv, "--go", "--repo-root", root, "docs/readme.md")
	if code != 0 || out != "" || errOut != "" {
		t.Errorf("unrelated change: exit %d out=%q err=%q", code, out, errOut)
	}

	// 4. Explicit --go-dir and --go-prefix work with --flag=value and -- separator.
	code, out, errOut = runAffected(t, root, gitEnv, "--go-dir="+filepath.Join(root, "z-nile/go"), "--go-prefix=z-nile/go", "--go", "--", "z-nile/go/pkg/b/b.go")
	if code != 0 || strings.TrimSpace(out) != "./pkg/b" || errOut != "" {
		t.Errorf("explicit go-dir/go-prefix: exit %d out=%q err=%q", code, out, errOut)
	}

	// 5. nil Environ falls back safely to os.Environ().
	var nilOut, nilErr bytes.Buffer
	code = Run(context.Background(), guardutil.Env{RepoRoot: root, Environ: nil, Stdout: &nilOut, Stderr: &nilErr}, []string{"--go", "--repo-root", root, "z-nile/go/pkg/b/b.go"})
	if code != 0 || strings.TrimSpace(nilOut.String()) != "./pkg/b" || nilErr.String() != "" {
		t.Errorf("nil Environ: exit %d out=%q err=%q", code, nilOut.String(), nilErr.String())
	}

	// 6. --base git-diff mode with no positional file args invokes watchmap.ChangedFiles.
	gittest.Run(t, root, gitEnv, "init", "-q", "-b", "main")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "seed")
	baseSHA := strings.TrimSpace(gittest.Run(t, root, gitEnv, "rev-parse", "HEAD"))
	put(t, root, "z-nile/go/pkg/a/a.go", "package a\nfunc A() int { return 2 }\n")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "change a")
	code, out, errOut = runAffected(t, root, gitEnv, "--go", "--repo-root", root, "--base", baseSHA)
	if code != 0 || errOut != "" || !strings.Contains(out, "./pkg/a") || !strings.Contains(out, "./pkg/b") {
		t.Errorf("--base git-diff mode: exit %d out=%q err=%q", code, out, errOut)
	}

	// 7. -- --go stays in normal affected mode (treats --go as a filename).
	put(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	code, out, errOut = runAffected(t, root, gitEnv, "--touches", "z-nile/go", "--", "--go")
	if code != 0 || strings.TrimSpace(out) != "no" || errOut != "" {
		t.Errorf("-- --go passthrough: exit %d out=%q err=%q", code, out, errOut)
	}
}

func TestSuiteFlag(t *testing.T) {
	t.Parallel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitEnv := gittest.Env(t)

	put(t, root, "z-nile/projects.toml",
		"[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n"+
			"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n"+
			"[[project]]\nname = \"arcade\"\nroot = \".trackers/arcade\"\n")

	// Missing and unknown --suite values exit 2.
	for _, args := range [][]string{{"--suite"}, {"--suite", "bogus"}} {
		code, out, errOut := runAffected(t, root, gitEnv, args...)
		if code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: exit %d out=%q err=%q", args, code, out, errOut)
		}
	}

	// harness, game, all return registry-ordered subsets without needing git.
	for _, tc := range []struct {
		suite string
		want  string
	}{
		{"harness", "z-nile\n"},
		{"game", "pickman\narcade\n"},
		{"all", "pickman\nz-nile\narcade\n"},
	} {
		code, out, errOut := runAffected(t, root, gitEnv, "--suite", tc.suite)
		if code != 0 || out != tc.want || errOut != "" {
			t.Errorf("--suite %s: exit %d out=%q want=%q err=%q", tc.suite, code, out, tc.want, errOut)
		}
	}

	// --suite changed with explicit paths.
	for _, tc := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"game", []string{"pickman/src/A.luau"}, "pickman\narcade\n"},
		{"harness", []string{"z-nile/check.sh"}, "z-nile\n"},
		{"root", []string{".luaurc"}, "z-nile\n"},
		{"mixed", []string{"z-nile/check.sh", "arcade/src/B.luau"}, "pickman\nz-nile\narcade\n"},
		{"tracker", []string{".trackers/z-nile/issues/c0083/c0083.md"}, ""},
	} {
		args := append([]string{"--suite", "changed"}, tc.paths...)
		code, out, errOut := runAffected(t, root, gitEnv, args...)
		if code != 0 || out != tc.want || errOut != "" {
			t.Errorf("changed %s: exit %d out=%q want=%q err=%q", tc.name, code, out, tc.want, errOut)
		}
	}

	// --suite changed without paths reads git diff and honors --base.
	put(t, root, "pickman/src/A.luau", "return 1\n")
	gittest.Run(t, root, gitEnv, "init", "-q", "-b", "main")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "base")
	gittest.Run(t, root, gitEnv, "checkout", "-q", "-b", "work")
	put(t, root, "pickman/src/A.luau", "return 2\n")
	gittest.Run(t, root, gitEnv, "add", "-A")
	gittest.Run(t, root, gitEnv, "commit", "-qm", "edit")

	code, out, errOut := runAffected(t, root, gitEnv, "--suite", "changed")
	if code != 0 || out != "pickman\narcade\n" || errOut != "" {
		t.Errorf("changed git diff: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runAffected(t, root, gitEnv, "--suite", "changed", "--base", "work")
	if code != 0 || out != "" || errOut != "" {
		t.Errorf("changed --base work: exit %d out=%q err=%q", code, out, errOut)
	}
}
