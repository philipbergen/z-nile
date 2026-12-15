package leadtime_test

// f0532 AC5 (sequestered): internal/leadtime stays pure and shareable, so f0446's internal/stats and f0565's flow view can call it
// without change: it imports only the standard library's pure packages (no file, process, network or clock), nothing of internal/cmd
// or any other z-nile package, and documents every exported identifier. check.sh runs this file from a copy of z-nile/go under the
// home's .cache, placed in internal/leadtime, whose source files are then the working directory's.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestF0532LeadtimeIsPureAndDocumented(t *testing.T) {
	allowed := map[string]bool{"errors": true, "fmt": true, "math": true, "slices": true, "sort": true, "strings": true, "strconv": true, "cmp": true}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	files := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		files++
		f, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name.Name != "leadtime" {
			t.Errorf("%s is package %s", name, f.Name.Name)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if !allowed[path] {
				t.Errorf("%s imports %s: leadtime reads no file, runs no process, asks no clock and imports no z-nile package", name, path)
			}
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: func %s has no doc comment", name, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					var names []*ast.Ident
					var doc *ast.CommentGroup
					switch s := s.(type) {
					case *ast.TypeSpec:
						names, doc = []*ast.Ident{s.Name}, s.Doc
					case *ast.ValueSpec:
						names, doc = s.Names, s.Doc
					}
					for _, n := range names {
						if n.IsExported() && doc == nil && d.Doc == nil {
							t.Errorf("%s: %s has no doc comment", name, n.Name)
						}
					}
				}
			}
		}
	}
	if files == 0 {
		t.Fatal("no source file of internal/leadtime in the working directory")
	}
}
