// f0615 AC4: z-nile/go passes gofmt, go vet, sigguard and a standard-library-only go.mod; every exported identifier of
// the new packages has a doc comment; zz-test documents the selector, the always-run package and its rules, the budget
// command and the levers, and says --plan runs the selector; zz-arch's layout names the new packages.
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

func TestF0615AC4_TheModuleIsClean(t *testing.T) {
	g := goDir(t)
	if out := must(t, g, nil, "gofmt", "-l", "."); strings.TrimSpace(out) != "" {
		t.Errorf("gofmt -l lists files:\n%s", out)
	}
	if r := run(t, g, nil, "go", "vet", "./..."); r.code != 0 {
		t.Errorf("go vet ./... failed:\n%s", r.all())
	}
	if r := run(t, g, nil, "go", "run", "./cmd/sigguard", "."); r.code != 0 {
		t.Errorf("sigguard failed:\n%s", r.all())
	}
	mod, err := os.ReadFile(filepath.Join(g, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mod), "require") {
		t.Errorf("z-nile/go/go.mod must stay standard library only:\n%s", mod)
	}
}

func TestF0615AC4_NewPackagesDocumentEveryExportedName(t *testing.T) {
	dirs := []string{"internal/goaffected", "cmd/goaffected", "internal/gobudget", "cmd/gobudget", "internal/modtest"}
	files := 0
	check := func(path string) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return
		}
		files++
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				if x.Name.IsExported() && x.Doc == nil {
					t.Errorf("%s: %s has no doc comment", path, x.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range x.Specs {
					switch y := s.(type) {
					case *ast.TypeSpec:
						if y.Name.IsExported() && x.Doc == nil && y.Doc == nil {
							t.Errorf("%s: type %s has no doc comment", path, y.Name.Name)
						}
					case *ast.ValueSpec:
						for _, n := range y.Names {
							if n.IsExported() && x.Doc == nil && y.Doc == nil {
								t.Errorf("%s: %s has no doc comment", path, n.Name)
							}
						}
					}
				}
			}
		}
	}
	for _, rel := range dirs {
		dir := filepath.Join(goDir(t), rel)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Errorf("%s does not exist yet: %v", rel, err)
			continue
		}
		pkgDoc := false
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			check(filepath.Join(dir, e.Name()))
			fset := token.NewFileSet()
			if f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ParseComments|parser.PackageClauseOnly); err == nil && f.Doc != nil {
				pkgDoc = true
			}
		}
		if !pkgDoc {
			t.Errorf("%s has no package doc comment", rel)
		}
	}
	check(filepath.Join(goDir(t), "internal", "gittest", "template.go"))
	if files < len(dirs)+1 {
		t.Errorf("found %d non-test Go files in the new packages, want at least %d", files, len(dirs)+1)
	}
}

func TestF0615AC4_TheSkillsSayIt(t *testing.T) {
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(top(t), rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	zzTest := read("z-nile/skills/zz-test/SKILL.md")
	for _, want := range []string{
		"cmd/goaffected", "go list -deps", "internal/modtest", "// affected:", "// serial:", "gittest.Template",
		"cmd/gobudget", "--plan",
	} {
		if !strings.Contains(zzTest, want) {
			t.Errorf("zz-test's SKILL.md does not name %q", want)
		}
	}
	planSaysSelector := false
	for _, para := range strings.Split(zzTest, "\n\n") {
		if strings.Contains(para, "--plan") && strings.Contains(para, "goaffected") {
			planSaysSelector = true
		}
	}
	if !planSaysSelector {
		t.Errorf("zz-test's SKILL.md must say, where it describes --plan, that the plan runs the Go selector (cmd/goaffected)")
	}
	arch := read("z-nile/skills/zz-arch/SKILL.md")
	var row string
	for _, l := range strings.Split(arch, "\n") {
		if strings.HasPrefix(l, "| `z-nile/go/` |") {
			row = l
		}
	}
	if row == "" {
		t.Fatal("zz-arch's layout has no `z-nile/go/` row")
	}
	for _, want := range []string{"module znile", "standard library only", "cmd/goaffected", "internal/goaffected", "cmd/gobudget", "internal/gobudget", "internal/modtest"} {
		if !strings.Contains(row, want) {
			t.Errorf("zz-arch's `z-nile/go/` layout row does not name %q:\n%s", want, row)
		}
	}
}
