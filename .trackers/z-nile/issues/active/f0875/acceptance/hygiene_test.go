package f0875_acceptance_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func goModRootAC4(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func TestAC4_GoHygieneAndBoundaries(t *testing.T) {
	t.Parallel()
	goRoot := goModRootAC4(t)

	// 1. gofmt -l and go vet on touched packages.
	pkgs := []string{
		"./internal/dispatch",
		"./internal/cmd/dispatch",
		"./internal/cmd/leadfacts",
		"./internal/stats",
		"./internal/cmd/stats",
		"./internal/livecmd",
		"./cmd/zn",
	}
	fmtCmd := exec.Command("gofmt", "-l", "internal/dispatch", "internal/cmd/dispatch", "internal/cmd/leadfacts", "internal/stats", "internal/cmd/stats", "internal/livecmd", "cmd/zn")
	fmtCmd.Dir = goRoot
	if out, err := fmtCmd.Output(); err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	} else if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	vetArgs := append([]string{"vet"}, pkgs...)
	vetCmd := exec.Command("go", vetArgs...)
	vetCmd.Dir = goRoot
	vetCmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var vetOut bytes.Buffer
	vetCmd.Stdout = &vetOut
	vetCmd.Stderr = &vetOut
	if err := vetCmd.Run(); err != nil {
		t.Fatalf("go vet failed: %v\n%s", err, vetOut.String())
	}

	// 2. internal/stats/bottlenecks.go exists, stays pure, and documents every exported identifier.
	fset := token.NewFileSet()
	bnPath := filepath.Join(goRoot, "internal", "stats", "bottlenecks.go")
	bnRaw, err := os.ReadFile(bnPath)
	if err != nil {
		t.Fatalf("missing internal/stats/bottlenecks.go: %v", err)
	}
	bnAST, err := parser.ParseFile(fset, bnPath, bnRaw, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse bottlenecks.go: %v", err)
	}
	for _, imp := range bnAST.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if strings.HasPrefix(p, "znile/internal/cmd/") || p == "os" || p == "os/exec" {
			t.Errorf("bottlenecks.go must stay pure, found import %q", p)
		}
	}
	for _, decl := range bnAST.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.IsExported() && d.Doc == nil {
				t.Errorf("bottlenecks.go: exported func %s lacks doc comment", d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
						t.Errorf("bottlenecks.go: exported type %s lacks doc comment", s.Name.Name)
					}
				case *ast.ValueSpec:
					for _, n := range s.Names {
						if n.IsExported() && d.Doc == nil && s.Doc == nil {
							t.Errorf("bottlenecks.go: exported identifier %s lacks doc comment", n.Name)
						}
					}
				}
			}
		}
	}

	// 3. internal/dispatch/times.go exists and internal/livecmd/ never imports internal/cmd/.
	if _, err := os.Stat(filepath.Join(goRoot, "internal", "dispatch", "times.go")); err != nil {
		t.Fatalf("missing internal/dispatch/times.go: %v", err)
	}
	liveEntries, err := os.ReadDir(filepath.Join(goRoot, "internal", "livecmd"))
	if err != nil {
		t.Fatalf("read internal/livecmd: %v", err)
	}
	for _, ent := range liveEntries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(goRoot, "internal", "livecmd", ent.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"znile/internal/cmd/`) {
			t.Errorf("internal/livecmd/%s must not import znile/internal/cmd/", ent.Name())
		}
	}
}
