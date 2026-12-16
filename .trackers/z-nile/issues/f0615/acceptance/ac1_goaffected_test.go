// f0615 AC1: cmd/goaffected selects exactly the reverse-dependency closure of a change (go list -deps), scopes test files
// and testdata to their own package, adds the packages a watched file's row names and the always-run package, fails
// closed to ./..., and internal/modtest names a test that reads outside its package without a matching row.
package f0615

import (
	"path/filepath"
	"strings"
	"testing"
)

// fixtureRepo is a repository whose module "fixmod" sits at mod/ (go prefix "mod"):
//
//	a            (with a_test.go and testdata/)
//	b            imports a;  b/nested imports nothing
//	c            imports a only from c_test.go (package c)
//	d            imports a only from an external d_test package
//	e            unrelated
//	f            imports b (so reaches a through b)
//	root.go      the module's root package
func fixtureRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	m := filepath.Join(repo, "mod")
	write(t, filepath.Join(m, "go.mod"), "module fixmod\n\ngo 1.24\n")
	write(t, filepath.Join(m, "root.go"), "// Package fixmod is the fixture's root.\npackage fixmod\n")
	write(t, filepath.Join(m, "a", "a.go"), "// Package a is the shared leaf.\npackage a\n\n// A is one.\nfunc A() int { return 1 }\n")
	write(t, filepath.Join(m, "a", "a_test.go"), "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Parallel()\n\tif A() != 1 {\n\t\tt.Fatal(\"a\")\n\t}\n}\n")
	write(t, filepath.Join(m, "a", "testdata", "x.txt"), "x\n")
	write(t, filepath.Join(m, "b", "b.go"), "// Package b imports a.\npackage b\n\nimport \"fixmod/a\"\n\n// B is a.\nfunc B() int { return a.A() }\n")
	write(t, filepath.Join(m, "b", "nested", "n.go"), "// Package nested imports nothing.\npackage nested\n")
	write(t, filepath.Join(m, "c", "c.go"), "// Package c imports a from its tests only.\npackage c\n")
	write(t, filepath.Join(m, "c", "c_test.go"), "package c\n\nimport (\n\t\"testing\"\n\n\t\"fixmod/a\"\n)\n\nfunc TestC(t *testing.T) {\n\tt.Parallel()\n\t_ = a.A()\n}\n")
	write(t, filepath.Join(m, "d", "d.go"), "// Package d imports a from its external tests only.\npackage d\n")
	write(t, filepath.Join(m, "d", "d_ext_test.go"), "package d_test\n\nimport (\n\t\"testing\"\n\n\t\"fixmod/a\"\n)\n\nfunc TestD(t *testing.T) {\n\tt.Parallel()\n\t_ = a.A()\n}\n")
	write(t, filepath.Join(m, "e", "e.go"), "// Package e is unrelated.\npackage e\n")
	write(t, filepath.Join(m, "f", "f.go"), "// Package f imports b.\npackage f\n\nimport \"fixmod/b\"\n\n// F is b.\nfunc F() int { return b.B() }\n")
	return repo
}

// selectIn runs goaffected over the fixture with the given changed paths and returns its result.
func selectIn(t *testing.T, bin, repo string, changed ...string) result {
	t.Helper()
	args := append([]string{"--repo-root", repo, "--go-dir", filepath.Join(repo, "mod"), "--go-prefix", "mod", "--"}, changed...)
	return run(t, repo, nil, bin, args...)
}

func TestF0615AC1_ExactClosureOnAFixtureModule(t *testing.T) {
	bin := build(t, goDir(t), "./cmd/goaffected")
	repo := fixtureRepo(t)
	cases := []struct {
		name    string
		changed []string
		want    []string
	}{
		{"a production file reaches importers, test importers, external test importers and transitive importers", []string{"mod/a/a.go"}, []string{"./a", "./b", "./c", "./d", "./f"}},
		{"a test file stays in its package", []string{"mod/a/a_test.go"}, []string{"./a"}},
		{"testdata stays in its package", []string{"mod/a/testdata/x.txt"}, []string{"./a"}},
		{"a nested package is its own package, not its parent's", []string{"mod/b/nested/n.go"}, []string{"./b/nested"}},
		{"a middle package reaches only its own importers", []string{"mod/b/b.go"}, []string{"./b", "./f"}},
		{"an unrelated package selects itself", []string{"mod/e/e.go"}, []string{"./e"}},
		{"two changes give the union", []string{"mod/e/e.go", "mod/b/nested/n.go"}, []string{"./b/nested", "./e"}},
		{"go.mod selects everything", []string{"mod/go.mod"}, []string{"./..."}},
		{"go.sum selects everything", []string{"mod/go.sum"}, []string{"./..."}},
		{"a module-root Go file selects everything", []string{"mod/root.go"}, []string{"./..."}},
		{"a file in a folder no package owns selects everything", []string{"mod/gone/gone.go"}, []string{"./..."}},
	}
	for _, c := range cases {
		r := selectIn(t, bin, repo, c.changed...)
		if r.code != 0 {
			t.Errorf("%s: exit %d:\n%s", c.name, r.code, r.all())
			continue
		}
		if got := lines(r.stdout); !sameSet(got, c.want) {
			t.Errorf("%s: %v selected %v, want exactly %v", c.name, c.changed, got, c.want)
		}
		if got := lines(r.stdout); len(got) > 1 && strings.Join(got, "\n") != strings.Join(sortedCopy(got), "\n") {
			t.Errorf("%s: the output is not sorted: %v", c.name, got)
		}
	}
	r := selectIn(t, bin, repo, "docs/notes.md")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "" {
		t.Errorf("a change outside the module and every row must print nothing and exit 0, got exit %d:\n%s", r.code, r.all())
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestF0615AC1_ChangedFilesComeFromGitWhenNoneAreGiven(t *testing.T) {
	bin := build(t, goDir(t), "./cmd/goaffected")
	repo := fixtureRepo(t)
	must(t, repo, gitEnv, gitBin(), "init", "-q", "-b", "main")
	must(t, repo, gitEnv, gitBin(), "add", "-A")
	must(t, repo, gitEnv, gitBin(), "commit", "-q", "-m", "seed")
	must(t, repo, gitEnv, gitBin(), "branch", "base")
	write(t, filepath.Join(repo, "mod", "e", "e.go"), "// Package e is unrelated (edited).\npackage e\n")
	r := run(t, repo, nil, bin, "--repo-root", repo, "--go-dir", filepath.Join(repo, "mod"), "--go-prefix", "mod", "--base", "base")
	if r.code != 0 || !sameSet(lines(r.stdout), []string{"./e"}) {
		t.Fatalf("with no paths given, an edit of mod/e/e.go against --base base must select ./e only, got exit %d:\n%s", r.code, r.all())
	}
}

func TestF0615AC1_FailuresAndUsage(t *testing.T) {
	bin := build(t, goDir(t), "./cmd/goaffected")
	repo := fixtureRepo(t)
	bad := run(t, repo, nil, bin, "--no-such-flag")
	if bad.code != 2 || strings.TrimSpace(bad.stdout) != "" || !strings.Contains(bad.stderr, "goaffected") {
		t.Errorf("an unknown flag must exit 2 with usage on stderr and nothing on stdout, got exit %d:\n%s", bad.code, bad.all())
	}
	write(t, filepath.Join(repo, "mod", "broken", "broken.go"), "this is not Go: go list cannot read its package clause\n")
	broke := selectIn(t, bin, repo, "mod/e/e.go")
	if broke.code != 1 || !strings.Contains(broke.stderr, "go list -deps") || strings.TrimSpace(broke.stdout) != "" {
		t.Errorf("a module go list cannot load must exit 1 naming go list -deps on stderr, got exit %d:\n%s", broke.code, broke.all())
	}
}

// The tool's own rows, edges and always-run package, on the real module: membership only, so a new importer elsewhere
// never turns this red. A main package has no importers, so its selection is exact.
func TestF0615AC1_RowsEdgesAndTheAlwaysRunPackageOnTheRealModule(t *testing.T) {
	bin := build(t, goDir(t), "./cmd/goaffected")
	sel := func(changed ...string) []string {
		args := append([]string{"--repo-root", top(t), "--"}, changed...)
		r := run(t, goDir(t), nil, bin, args...)
		if r.code != 0 {
			t.Fatalf("goaffected %v exited %d:\n%s", changed, r.code, r.all())
		}
		return lines(r.stdout)
	}
	member := func(changed string, want ...string) {
		got := sel(changed)
		if has(got, "./...") {
			t.Errorf("%s selected ./...; a known file must be narrowed", changed)
		}
		for _, w := range want {
			if !has(got, w) {
				t.Errorf("%s must select %s, got %v", changed, w, got)
			}
		}
	}
	member("z-nile/check.sh", "./internal/proofcache")
	member("z-nile/lib/fence.sh", "./internal/proc", "./cmd/zn", "./internal/porttest")
	member("z-nile/go/cmd/zn/main.go", "./cmd/zn", "./internal/porttest", "./internal/cmd/sync", "./internal/modtest")
	member("z-nile/tests/tooling/live-cli.watch.txt", "./internal/modtest", "./cmd/znlive")
	if got := sel("z-nile/go/cmd/sigguard/main.go"); !sameSet(got, []string{"./cmd/sigguard", "./internal/modtest"}) {
		t.Errorf("a leaf main package's source must select itself and the always-run package only, got %v", got)
	}
	if got := sel("z-nile/go/cmd/sigguard/f0615_new_test.go"); !sameSet(got, []string{"./cmd/sigguard", "./internal/modtest"}) {
		t.Errorf("a new test file must select its own package and the always-run package only, got %v", got)
	}
	if got := sel("pickman/src/shared/Nothing.luau"); len(got) != 0 {
		t.Errorf("a file no row names and outside z-nile/go must select nothing, got %v", got)
	}
}

// internal/modtest's completeness rule: a test that reads outside its package, or builds another package, without a row,
// an edge or an annotation that covers it, fails TestOutsideReadsAreWatched, which names the file.
func TestF0615AC1_AnUnwatchedOutsideReadIsNamed(t *testing.T) {
	cases := []struct {
		name, body string
		fail       bool
	}{
		{"an unannotated read three folders up", "\tb, _ := os.ReadFile(\"../../../check.sh\")\n\t_ = b\n", true},
		{"an annotation naming a row that does not list the package", "\t// affected: z-nile/check.sh\n\tb, _ := os.ReadFile(\"../../../check.sh\")\n\t_ = b\n", true},
		{"a build of another package with no edge", "\t_ = exec.Command(\"go\", \"build\", \"./cmd/zn\")\n", true},
		{"a read that stays local", "\t// affected: local (the fixture's own parent folder)\n\tb, _ := os.ReadFile(\"../x\")\n\t_ = b\n", false},
		// review 002 F4: a helper that walks up from the working folder to the checkout reads outside with no ".." literal
		{"an unannotated walk up from os.Getwd to z-nile/check.sh", "\twd, _ := os.Getwd()\n\tfor d := wd; d != filepath.Dir(d); d = filepath.Dir(d) {\n\t\tif _, err := os.Stat(filepath.Join(d, \"z-nile\", \"check.sh\")); err == nil {\n\t\t\tbreak\n\t\t}\n\t}\n", true},
		{"an unannotated walk-up start through filepath.Abs", "\td, _ := filepath.Abs(\".\")\n\t_ = d\n", true},
		{"an annotated walk-up start", "\t// affected: local (the probe reads nothing outside its package)\n\twd, _ := os.Getwd()\n\t_ = wd\n", false},
	}
	for _, c := range cases {
		mod := copyModule(t)
		src := "package f0615probe\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\nvar _ = exec.Command\nvar _ = os.ReadFile\nvar _ = filepath.Join\n\nfunc TestProbe(t *testing.T) {\n\tt.Parallel()\n" + c.body + "}\n"
		write(t, filepath.Join(mod, "internal", "f0615probe", "probe.go"), "// Package f0615probe is an injected probe.\npackage f0615probe\n")
		write(t, filepath.Join(mod, "internal", "f0615probe", "probe_test.go"), src)
		r := run(t, mod, nil, "go", "test", "-count=1", "-run", "^TestOutsideReadsAreWatched$", "-v", "./internal/modtest")
		named := strings.Contains(r.all(), "internal/f0615probe/probe_test.go")
		if c.fail && (r.code == 0 || !named) {
			t.Errorf("%s: TestOutsideReadsAreWatched must fail naming internal/f0615probe/probe_test.go, got exit %d:\n%s", c.name, r.code, r.all())
		}
		if !c.fail && (r.code != 0 || !strings.Contains(r.stdout, "--- PASS: TestOutsideReadsAreWatched")) {
			t.Errorf("%s: TestOutsideReadsAreWatched must pass, got exit %d:\n%s", c.name, r.code, r.all())
		}
	}
}
