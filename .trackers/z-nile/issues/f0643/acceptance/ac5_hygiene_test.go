package f0643

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestF0643AC5_TheModuleIsCleanAndDocumented: gofmt, vet, sigguard and a go.mod with no require; every exported name of
// the reader, the memo and the session has a doc comment; zz-arch and zz-test say what section 8 asks.
func TestF0643AC5_TheModuleIsCleanAndDocumented(t *testing.T) {
	g := goDir(t)
	if out := must(t, g, nil, "gofmt", "-l", "."); strings.TrimSpace(out) != "" {
		t.Errorf("gofmt -l lists:\n%s", out)
	}
	if r := run(t, g, nil, "go", "vet", "./..."); r.code != 0 {
		t.Errorf("go vet ./... failed:\n%s", tail(r.all(), 40))
	}
	if r := run(t, g, nil, "go", "run", "./cmd/sigguard", "."); r.code != 0 {
		t.Errorf("sigguard failed:\n%s", tail(r.all(), 40))
	}
	mod, err := os.ReadFile(filepath.Join(g, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(mod, []byte("module znile")) || bytes.Contains(mod, []byte("\nrequire")) {
		t.Errorf("go.mod must be module znile with no require:\n%s", mod)
	}
	for _, rel := range []string{"internal/gitx/reader.go", "internal/gitx/memo.go", "internal/gitx/session.go"} {
		path := filepath.Join(g, filepath.FromSlash(rel))
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: %s has no doc comment", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					var names []*ast.Ident
					var doc *ast.CommentGroup
					switch s := spec.(type) {
					case *ast.TypeSpec:
						names, doc = []*ast.Ident{s.Name}, s.Doc
					case *ast.ValueSpec:
						names, doc = s.Names, s.Doc
					}
					for _, n := range names {
						if n.IsExported() && doc == nil && d.Doc == nil {
							t.Errorf("%s: %s has no doc comment", rel, n.Name)
						}
					}
				}
			}
		}
	}
	docs := map[string][]string{
		"z-nile/skills/zz-arch/SKILL.md": {"gitx.Reader", "cat-file --batch-command", "gitx.Recall", "StartSession"},
		"z-nile/skills/zz-test/SKILL.md": {"go-suite-over-budget", "--min-cpus"},
	}
	for rel, wants := range docs {
		text, err := os.ReadFile(filepath.Join(top(t), filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range wants {
			if !strings.Contains(string(text), w) {
				t.Errorf("%s does not name %q", rel, w)
			}
		}
	}
}

// TestF0643AC5_PorttestAndItsCopiesAreUntouched: the branch changes nothing under internal/porttest or the promoted
// c0594 copies (c0644's), and each of porttest's three test files still equals its copy.
func TestF0643AC5_PorttestAndItsCopiesAreUntouched(t *testing.T) {
	root := top(t)
	git := "git"
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		git = g
	}
	base := strings.TrimSpace(must(t, root, nil, git, "merge-base", "HEAD", "origin/main"))
	if out := must(t, root, nil, git, "diff", "--name-only", base, "--", "z-nile/go/internal/porttest", "z-nile/tests/acceptance/c0594"); strings.TrimSpace(out) != "" {
		t.Errorf("the branch changes porttest or its promoted copies (c0644's):\n%s", out)
	}
	for _, name := range []string{"port_golden_test.go", "port_cases_test.go", "port_cases_run_test.go"} {
		a, err1 := os.ReadFile(filepath.Join(root, "z-nile/go/internal/porttest", name))
		b, err2 := os.ReadFile(filepath.Join(root, "z-nile/tests/acceptance/c0594", name))
		if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
			t.Errorf("%s differs from its promoted copy (%v, %v)", name, err1, err2)
		}
	}
}
