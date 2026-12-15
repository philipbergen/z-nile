package f0529_acceptance_test

// AC6: eval is registered (sorted in nativeGoCommands, --help exits 0 with the usage), zz-rules and zz-arch document it,
// compaction leaves z-nile/evals/ unchanged, the Go packages pass gofmt, go vet and their tests with every exported
// identifier documented, and no Luau file belongs to the eval.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func goIn(t *testing.T, args ...string) string {
	t.Helper()
	root, err := goModuleRoot()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = cleanEnv("CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func TestF0529AC6_CommandRegistered(t *testing.T) {
	root, _ := goModuleRoot()
	src := read(t, filepath.Join(root, "cmd", "zn", "commands.go"))
	m := regexp.MustCompile(`(?s)var nativeGoCommands = \[\]string\{(.*?)\n\}`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("no nativeGoCommands list")
	}
	var names []string
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, q[1])
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("nativeGoCommands is not sorted: %v", names)
	}
	found := false
	for _, n := range names {
		if n == "eval" {
			found = true
		}
	}
	if !found {
		t.Fatalf("nativeGoCommands lacks eval: %v", names)
	}
	out := goIn(t, "test", "-count=1", "-run", "^TestNativeGoCommands$", "./cmd/zn")
	if !strings.Contains(out, "ok") {
		t.Fatalf("TestNativeGoCommands: %s", out)
	}
	f := newFixture(t)
	code, stdout, errOut := f.run("", "--help")
	wantExit(t, code, 0, stdout, errOut)
	for _, flag := range []string{"usage: zn eval <target>", "--trials", "--model", "--holdout", "--cli", "--judge-cli", "--case", "--parallel", "--dry-run", "--relock", "--reason", "--set-baseline"} {
		contains(t, "eval --help", stdout, flag)
	}
}

func TestF0529AC6_Docs(t *testing.T) {
	top := repoTop(t)
	rules := read(t, filepath.Join(top, "z-nile", "skills", "zz-rules", "SKILL.md"))
	for _, want := range []string{
		"| eval | `./zn eval <target> [--trials N] [--model <alias>]... [--holdout]",
		"--relock --reason",
		"--set-baseline <report.json>",
		".cache/evals/<target>/<date>.md",
		"`./zn eval` runs in the main checkout",
	} {
		contains(t, "zz-rules SKILL.md", rules, want)
	}
	arch := read(t, filepath.Join(top, "z-nile", "skills", "zz-arch", "SKILL.md"))
	for _, want := range []string{"`z-nile/evals/<target>/`", "`z-nile/go/internal/eval/`"} {
		contains(t, "zz-arch SKILL.md", arch, want)
	}
}

const compactProbe = `package idutil_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"znile/internal/cmd/idutil"
)

func TestF0529ProbeCompactLeavesEvals(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=F", "GIT_AUTHOR_EMAIL=f@example.invalid", "GIT_COMMITTER_NAME=F", "GIT_COMMITTER_EMAIL=f@example.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	put := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	text := "capture: f0101\nsee tests/acceptance/f0101/x.spec.luau and d0102\n"
	run("init", "-q", "-b", "main")
	put("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	put(".trackers/z-nile/issues/f0101/f0101.md", "---\nid: f0101\n---\n")
	put("z-nile/evals/demo/cases/c1/input.md", text)
	put("z-nile/evals/demo/cases/c1/notes.md", text)
	put("z-nile/other.md", text)
	run("add", "-A")
	run("commit", "-q", "-m", "fixture")
	if err := idutil.Apply(context.Background(), root, os.Environ(), map[string]string{"f0101": "f0001", "d0102": "d0002"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"z-nile/evals/demo/cases/c1/input.md", "z-nile/evals/demo/cases/c1/notes.md"} {
		got, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if string(got) != text {
			t.Fatalf("compaction rewrote %s: %q", rel, got)
		}
	}
	other, _ := os.ReadFile(filepath.Join(root, "z-nile", "other.md"))
	if string(other) == text {
		t.Fatalf("the probe's map rewrote nothing outside z-nile/evals: %q", other)
	}
}
`

func TestF0529AC6_CompactLeavesEvals(t *testing.T) {
	out := overlayTest(t, "internal/cmd/idutil", "zz_f0529_compact_probe_test.go", compactProbe, "^TestF0529ProbeCompactLeavesEvals$")
	contains(t, "probe", out, "--- PASS: TestF0529ProbeCompactLeavesEvals")
}

func TestF0529AC6_GoOnly(t *testing.T) {
	root, _ := goModuleRoot()
	top := repoTop(t)
	for _, pkg := range []string{"internal/eval", "internal/cmd/eval"} {
		dir := filepath.Join(root, filepath.FromSlash(pkg))
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		out, err := exec.Command("gofmt", "-l", dir).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "" {
			t.Fatalf("gofmt -l %s: %v %s", pkg, err, out)
		}
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkgs {
			for fname, file := range p.Files {
				for _, d := range file.Decls {
					switch x := d.(type) {
					case *ast.FuncDecl:
						if x.Name.IsExported() && x.Doc == nil {
							t.Errorf("%s: exported func %s has no doc comment", fname, x.Name.Name)
						}
					case *ast.GenDecl:
						for _, s := range x.Specs {
							if ts, ok := s.(*ast.TypeSpec); ok && ts.Name.IsExported() && x.Doc == nil && ts.Doc == nil {
								t.Errorf("%s: exported type %s has no doc comment", fname, ts.Name.Name)
							}
						}
					}
				}
			}
		}
	}
	goIn(t, "vet", "./internal/eval/...", "./internal/cmd/eval/...", "./internal/modelstep/...", "./internal/cmd/guardutil/...", "./internal/cmd/idutil/...")
	goIn(t, "test", "-count=1", "./internal/eval/...", "./internal/cmd/eval/...", "./internal/modelstep/...", "./internal/cmd/guardutil/...", "./internal/cmd/idutil/...")
	for _, line := range strings.Split(read(t, filepath.Join(root, "go.mod")), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("go.mod must stay standard library only: %s", line)
		}
	}
	_, self, _, _ := runtime.Caller(0)
	for _, dir := range []string{filepath.Dir(self), filepath.Join(top, "z-nile", "evals"), filepath.Join(root, "internal", "eval"), filepath.Join(root, "internal", "cmd", "eval")} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".luau") {
				t.Errorf("a Luau file belongs to the eval: %s", p)
			}
			return nil
		})
	}
}
