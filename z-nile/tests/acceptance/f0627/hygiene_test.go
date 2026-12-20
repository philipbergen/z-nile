package handoff

// f0627 AC3: internal/handoff is pure (it imports no z-nile package and nothing that reads, writes or starts anything)
// and documents every exported identifier. check.sh copies this file into z-nile/go/internal/handoff.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// the standard packages a pure reader of texts may import
var pure = []string{"errors", "fmt", "go/ast", "go/parser", "go/token", "path", "regexp", "slices", "sort", "strconv", "strings", "time", "unicode", "unicode/utf8"}

func TestF0627HandoffIsPureAndDocumented(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		read++
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name.Name != "handoff" {
			t.Errorf("%s: package %s", name, f.Name.Name)
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if !slices.Contains(pure, p) {
				t.Errorf("%s imports %s: internal/handoff imports only pure standard packages (%s)", name, p, strings.Join(pure, " "))
			}
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: func %s has no doc comment", name, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
							t.Errorf("%s: type %s has no doc comment", name, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.IsExported() && d.Doc == nil && s.Doc == nil && s.Comment == nil {
								t.Errorf("%s: %s has no doc comment", name, n.Name)
							}
						}
					}
				}
			}
		}
	}
	if read == 0 {
		t.Fatal("internal/handoff holds no Go source")
	}
}
