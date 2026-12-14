package f0512_acceptance_test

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

func goModuleRootAC1(t *testing.T) string {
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

func runGoCmdAC1(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s failed (%v):\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func TestAC1_StageproofHygieneAndUnitSuites(t *testing.T) {
	goRoot := goModuleRootAC1(t)

	// 1. gofmt -l ., go vet ./..., and stdlib-only go.mod
	fmtCmd := exec.Command("gofmt", "-l", ".")
	fmtCmd.Dir = goRoot
	out, err := fmtCmd.Output()
	if err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	runGoCmdAC1(t, goRoot, "vet", "./...")

	goMod, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("z-nile/go/go.mod must remain stdlib-only, found: %s", line)
		}
	}

	// 2. Required new Go files exist, carry exported doc comments (zz-arch Rule 2), zero .luau refs, and zero os.Chdir
	requiredNew := []string{
		"internal/stageproof/stageproof.go",
		"internal/stageproof/approveland.go",
		"internal/cmd/approve/land.go",
	}
	fset := token.NewFileSet()
	for _, rel := range requiredNew {
		full := filepath.Join(goRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("missing required Go file %s: %v", rel, err)
		}
		src := string(raw)
		if strings.Contains(src, ".luau") || strings.Contains(src, "lunepin") {
			t.Fatalf("%s must contain zero .luau or lunepin references", rel)
		}
		if strings.Contains(src, "os.Chdir") {
			t.Fatalf("%s must not call os.Chdir", rel)
		}
		fileAST, err := parser.ParseFile(fset, full, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		if strings.HasPrefix(rel, "internal/stageproof/") {
			for _, imp := range fileAST.Imports {
				if strings.Contains(imp.Path.Value, "znile/internal/cmd/") {
					t.Errorf("%s must stay pure below internal/cmd/*, found import %s", rel, imp.Path.Value)
				}
			}
		}
		for _, decl := range fileAST.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: exported func/method %s lacks doc comment (zz-arch Rule 2)", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					switch s := sp.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() && s.Doc == nil && d.Doc == nil {
							t.Errorf("%s: exported type %s lacks doc comment (zz-arch Rule 2)", rel, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if name.IsExported() && s.Doc == nil && d.Doc == nil {
								t.Errorf("%s: exported symbol %s lacks doc comment (zz-arch Rule 2)", rel, name.Name)
							}
						}
					}
				}
			}
		}
	}

	// 3. Exhaustive hooks across guardutil, trace, work, done, approve, and cmd/zn
	pinContains := []struct {
		rel    string
		needle string
	}{
		{"internal/stageproof/stageproof.go", "provenance.md"},
		{"internal/stageproof/stageproof.go", "approval.md"},
		{"internal/stageproof/stageproof.go", "staged.md"},
		{"internal/cmd/guardutil/layergit.go", "staged.md"},
		{"internal/cmd/guardutil/layergit.go", "StagedMemberDirs"},
		{"internal/cmd/guardutil/trail.go", `"staged.md"`},
		{"internal/cmd/trace/trace.go", "staged.md"},
		{"internal/cmd/work/work.go", `"stage"`},
		{"internal/cmd/done/done.go", "--stage"},
		{"internal/cmd/approve/land.go", "MaybeAutoLand"},
		{"cmd/zn/main.go", "done <R-id> [--stage]"},
	}
	for _, tc := range pinContains {
		raw, err := os.ReadFile(filepath.Join(goRoot, filepath.FromSlash(tc.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.rel, err)
		}
		if !strings.Contains(string(raw), tc.needle) {
			t.Errorf("%s missing expected f0512 hook %q", tc.rel, tc.needle)
		}
	}

	// 4. Unit test suites pass across internal/stageproof and all modified command packages
	stageOut := runGoCmdAC1(t, goRoot, "test", "-v", "-count=1", "./internal/stageproof")
	if !strings.Contains(stageOut, "--- PASS:") {
		t.Fatalf("expected non-zero passing unit tests in ./internal/stageproof, got:\n%s", stageOut)
	}
	runGoCmdAC1(t, goRoot, "test", "-count=1",
		"./internal/cmd/guardutil",
		"./internal/cmd/trace",
		"./internal/cmd/done",
		"./internal/cmd/approve",
		"./internal/cmd/work",
		"./cmd/zn",
	)
}
