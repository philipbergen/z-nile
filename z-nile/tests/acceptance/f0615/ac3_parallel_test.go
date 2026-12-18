// f0615 AC3: internal/modtest holds the module-wide rules, as package tests the gate runs on every Go change: every
// top-level test and t.Run subtest in z-nile/go calls t.Parallel() or carries a `// serial: <reason>` line, and every
// package whose tests use gittest.Template cleans its templates in TestMain. The real module keeps both; an injected
// violation is named. gittest.Template behaves as R9 states. The campaign's one-time facts (porttest's once-built
// template and parallel tests, delivered by c0644 in both copies of its files; dispatch's newRig on gittest.Template)
// hold at delivery.
package f0615

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestF0615AC3_TheRealModuleKeepsTheRules(t *testing.T) {
	r := run(t, goDir(t), nil, "go", "test", "-count=1", "-v", "-run", "^(TestEveryTestIsParallelOrSaysWhy|TestTemplateUsersCleanUp)$", "./internal/modtest")
	if r.code != 0 {
		t.Fatalf("internal/modtest's module-wide rules fail on the real module (or do not exist yet), exit %d:\n%s", r.code, r.all())
	}
	for _, name := range []string{"TestEveryTestIsParallelOrSaysWhy", "TestTemplateUsersCleanUp"} {
		if !strings.Contains(r.stdout, "--- PASS: "+name) {
			t.Errorf("internal/modtest must run %s and pass:\n%s", name, r.stdout)
		}
	}
}

const probeTests = `package f0615probe

import "testing"

func helperSub(t *testing.T) {}

func TestNoReason(t *testing.T) {}

func TestEmptyReason(t *testing.T) {}

// TestWithReason changes the process's environment.
// serial: uses t.Setenv
func TestWithReason(t *testing.T) {}

func TestIsParallel(t *testing.T) {
	t.Parallel()
	t.Run("good-sub", func(t *testing.T) {
		t.Parallel()
	})
	t.Run("bad-sub", func(t *testing.T) {
	})
	// serial: the cases share the parent's fixture in order
	t.Run("reasoned-sub", func(t *testing.T) {
	})
	t.Run("nonlit-sub", helperSub)
}
`

func TestF0615AC3_ViolationsAreNamed(t *testing.T) {
	mod := copyModule(t)
	dir := filepath.Join(mod, "internal", "f0615probe")
	write(t, filepath.Join(dir, "probe.go"), "// Package f0615probe is an injected probe.\npackage f0615probe\n")
	// TestEmptyReason carries a serial line with no reason, which does not count
	write(t, filepath.Join(dir, "probe_test.go"), strings.Replace(probeTests, "func TestEmptyReason", "// serial:\nfunc TestEmptyReason", 1))
	r := run(t, mod, nil, "go", "test", "-count=1", "-v", "-run", "^TestEveryTestIsParallelOrSaysWhy$", "./internal/modtest")
	if r.code == 0 {
		t.Fatalf("TestEveryTestIsParallelOrSaysWhy must fail on the injected probe:\n%s", r.all())
	}
	for _, want := range []string{"TestNoReason", "TestEmptyReason", `"bad-sub"`, `"nonlit-sub"`, "internal/f0615probe/probe_test.go"} {
		if !strings.Contains(r.all(), want) {
			t.Errorf("the failure must name %s:\n%s", want, r.all())
		}
	}
	for _, never := range []string{"TestWithReason", ": TestIsParallel neither", `"good-sub"`, `"reasoned-sub"`} {
		if strings.Contains(r.all(), never) {
			t.Errorf("the failure must not name %s, which keeps the rule:\n%s", never, r.all())
		}
	}

	tpl := filepath.Join(mod, "internal", "f0615tpl")
	write(t, filepath.Join(tpl, "tpl.go"), "// Package f0615tpl is an injected probe.\npackage f0615tpl\n")
	write(t, filepath.Join(tpl, "tpl_test.go"), "package f0615tpl\n\nimport (\n\t\"testing\"\n\n\t\"znile/internal/gittest\"\n)\n\nfunc TestUsesTemplate(t *testing.T) {\n\tt.Parallel()\n\t_ = gittest.Template(t, \"f0615tpl\", nil, func(tb testing.TB, dir string) {})\n}\n")
	r = run(t, mod, nil, "go", "test", "-count=1", "-v", "-run", "^TestTemplateUsersCleanUp$", "./internal/modtest")
	if r.code == 0 || !strings.Contains(r.all(), "internal/f0615tpl") {
		t.Errorf("a package that uses gittest.Template with no TestMain calling gittest.CleanTemplates must be named, got exit %d:\n%s", r.code, r.all())
	}
	write(t, filepath.Join(tpl, "main_test.go"), "package f0615tpl\n\nimport (\n\t\"os\"\n\t\"testing\"\n\n\t\"znile/internal/gittest\"\n)\n\nfunc TestMain(m *testing.M) {\n\tcode := m.Run()\n\tgittest.CleanTemplates()\n\tos.Exit(code)\n}\n")
	r = run(t, mod, nil, "go", "test", "-count=1", "-v", "-run", "^TestTemplateUsersCleanUp$", "./internal/modtest")
	if r.code != 0 {
		t.Errorf("with a TestMain that calls gittest.CleanTemplates the package keeps the rule, got exit %d:\n%s", r.code, r.all())
	}
}

func TestF0615AC3_TemplateBehaves(t *testing.T) {
	mod := copyModule(t)
	src, err := os.ReadFile(filepath.Join(filepath.Dir(thisFile(t)), "inject_gittest_template.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(mod, "internal", "gittest", "f0615_template_test.go"), string(src))
	r := run(t, mod, nil, "go", "test", "-count=1", "-v", "-run", "^TestF0615(Template|CleanTemplates)", "./internal/gittest")
	if r.code != 0 {
		t.Fatalf("gittest.Template does not behave as R9 states (or does not exist yet), exit %d:\n%s", r.code, r.all())
	}
	for _, name := range []string{
		"TestF0615TemplateBuildsOncePerKeyAndCopiesIndependently",
		"TestF0615TemplateFailuresReachEveryCaller",
		"TestF0615CleanTemplatesRemovesItsFolders",
		"TestF0615TemplateSweepsKilledRuns",
		"TestF0615TemplateRefusesAnUnlistedAbsolutePath",
		"TestF0615TemplateRefusesALinkIntoTheTemplate",
	} {
		if !strings.Contains(r.stdout, "--- PASS: "+name) {
			t.Errorf("%s must run and pass:\n%s", name, r.stdout)
		}
	}
}

// thisFile is the acceptance folder's copy of this file, from F0615_ACCEPTANCE (check.sh sets it).
func thisFile(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("F0615_ACCEPTANCE")
	if dir == "" {
		t.Fatal("F0615_ACCEPTANCE is not set: run this file through the item's check.sh")
	}
	return filepath.Join(dir, "ac3_parallel_test.go")
}

// parsePkg parses every test file of one package of the real module.
func parsePkg(t *testing.T, rel string) (*token.FileSet, map[string]*ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	dir := filepath.Join(goDir(t), rel)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	files := map[string]*ast.File{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s/%s: %v", rel, e.Name(), err)
		}
		files[e.Name()] = f
	}
	return fset, files
}

func funcNamed(files map[string]*ast.File, name string) *ast.FuncDecl {
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return fn
			}
		}
	}
	return nil
}

// callsParallel reports whether body has a top-level statement <x>.Parallel().
func callsParallel(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	for _, st := range body.List {
		if es, ok := st.(*ast.ExprStmt); ok {
			if call, ok := es.X.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parallel" && len(call.Args) == 0 {
					return true
				}
			}
		}
	}
	return false
}

func calls(n ast.Node, pkg, name string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if call, ok := x.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// One-time facts of the campaign's per-package plan, checked at delivery only (this file is never run after done).
func TestF0615AC3_CampaignFacts(t *testing.T) {
	_, port := parsePkg(t, "internal/porttest")
	if _, ok := port["port_golden_test.go"]; !ok {
		t.Fatal("internal/porttest/port_golden_test.go is gone")
	}
	raw, _ := os.ReadFile(filepath.Join(goDir(t), "internal", "porttest", "port_golden_test.go"))
	if strings.Count(string(raw), "sync.Once") < 2 {
		t.Errorf("port_golden_test.go must build its fixture template once per test binary (a sync.Once beside portBuilt's)")
	}
	if fn := funcNamed(port, "TestPortGolden"); fn == nil || !callsParallel(fn.Body) {
		t.Errorf("TestPortGolden must call t.Parallel()")
	}
	if fn := funcNamed(port, "TestPortHostRefusal"); fn == nil || !callsParallel(fn.Body) {
		t.Errorf("TestPortHostRefusal must call t.Parallel()")
	} else {
		sub := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" && len(call.Args) == 2 {
					if lit, ok := call.Args[1].(*ast.FuncLit); ok && callsParallel(lit.Body) {
						sub = true
					}
				}
			}
			return true
		})
		if !sub {
			t.Errorf("TestPortHostRefusal must run each command in a parallel subtest")
		}
	}

	_, disp := parsePkg(t, "internal/cmd/dispatch")
	if fn := funcNamed(disp, "newRig"); fn == nil {
		t.Errorf("internal/cmd/dispatch must keep newRig")
	} else {
		if fn.Type.Params == nil || len(fn.Type.Params.List) != 2 {
			t.Errorf("newRig must keep its (t, more) signature")
		}
		if !calls(fn.Body, "gittest", "Template") {
			t.Errorf("newRig must build its seeded repositories through gittest.Template")
		}
	}

	// porttest's three files and their promoted copy stay byte for byte alike: f0615 changes neither (c0644 does, R7)
	for _, f := range []string{"port_golden_test.go", "port_cases_test.go", "port_cases_run_test.go"} {
		mod, err := os.ReadFile(filepath.Join(goDir(t), "internal", "porttest", f))
		if err != nil {
			t.Errorf("read internal/porttest/%s: %v", f, err)
			continue
		}
		cp, err := os.ReadFile(filepath.Join(top(t), "z-nile", "tests", "acceptance", "c0594", f))
		if err != nil {
			t.Errorf("read z-nile/tests/acceptance/c0594/%s: %v", f, err)
			continue
		}
		if string(mod) != string(cp) {
			t.Errorf("internal/porttest/%s differs from its promoted copy z-nile/tests/acceptance/c0594/%s: only a chore changes them, both at once", f, f)
		}
	}
}
