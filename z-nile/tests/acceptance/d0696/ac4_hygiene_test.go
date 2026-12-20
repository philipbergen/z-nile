// d0696 AC4: touched Go packages (audit, stagegate, dispatch) obey zz-arch Rule 2 (stdlib-only, no CGO, non-empty doc
// comments on exported functions, methods, types, and values), stagegate.go defines no func audited, and
// dispatch/gate.go delegates (*dispatcher).backstop to stagegate.Audit via AST with no audited/untar helpers.
// SEQUESTERED: check.sh runs it as a command-line test from z-nile/go with D0696_TOP set.
package d0696_ac4_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hasDoc(groups ...*ast.CommentGroup) bool {
	for _, g := range groups {
		if g != nil && strings.TrimSpace(g.Text()) != "" {
			return true
		}
	}
	return false
}

func callsStagegateAudit(fn *ast.FuncDecl) bool {
	if fn.Body == nil {
		return false
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Audit" {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if ok && pkg.Name == "stagegate" {
			found = true
			return false
		}
		return true
	})
	return found
}

func TestD0696AC4_HygieneAndNoDuplicateAudit(t *testing.T) {
	t.Parallel()
	top := os.Getenv("D0696_TOP")
	if top == "" {
		t.Fatal("D0696_TOP is not set")
	}
	goRoot := filepath.Join(top, "z-nile", "go")
	pkgs := []string{
		"internal/cmd/audit",
		"internal/cmd/stagegate",
		"internal/cmd/dispatch",
	}
	fset := token.NewFileSet()
	for _, rel := range pkgs {
		dir := filepath.Join(goRoot, filepath.FromSlash(rel))
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir %s: %v", rel, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse %s/%s: %v", rel, name, err)
			}
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if p == "C" {
					t.Errorf("%s/%s imports C (CGO forbidden)", rel, name)
				}
				if strings.Contains(p, ".") && !strings.HasPrefix(p, "znile/") {
					t.Errorf("%s/%s imports third-party package %q", rel, name, p)
				}
			}
			for _, decl := range f.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if ast.IsExported(d.Name.Name) && !hasDoc(d.Doc) {
						t.Errorf("%s/%s: exported func %s missing non-empty doc comment", rel, name, d.Name.Name)
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if ast.IsExported(s.Name.Name) && !hasDoc(s.Doc, d.Doc) {
								t.Errorf("%s/%s: exported type %s missing non-empty doc comment", rel, name, s.Name.Name)
							}
						case *ast.ValueSpec:
							for _, id := range s.Names {
								if ast.IsExported(id.Name) && !hasDoc(s.Doc, d.Doc) {
									t.Errorf("%s/%s: exported value %s missing non-empty doc comment", rel, name, id.Name)
								}
							}
						}
					}
				}
			}
		}
	}

	sgFile, err := parser.ParseFile(fset, filepath.Join(goRoot, "internal/cmd/stagegate/stagegate.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range sgFile.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "audited" {
			t.Error("stagegate/stagegate.go still defines func audited")
		}
	}

	gateFile, err := parser.ParseFile(fset, filepath.Join(goRoot, "internal/cmd/dispatch/gate.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	sawBackstopCall := false
	for _, decl := range gateFile.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Name.Name == "audited" || fn.Name.Name == "untar" {
			t.Errorf("dispatch/gate.go still defines func %s", fn.Name.Name)
		}
		if fn.Name.Name == "backstop" && callsStagegateAudit(fn) {
			sawBackstopCall = true
		}
	}
	if !sawBackstopCall {
		t.Error("dispatch/gate.go (*dispatcher).backstop does not call stagegate.Audit(...)")
	}
}
