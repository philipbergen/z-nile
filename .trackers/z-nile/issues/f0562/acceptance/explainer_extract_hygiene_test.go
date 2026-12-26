package f0562_acceptance_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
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

func TestAC1_ExplainerExtractStageStatusAndGoHygiene(t *testing.T) {
	goRoot := goModuleRootAC1(t)

	// 1. gofmt -l ., go vet ./..., and stdlib-only go.mod (zz-arch Rule 2)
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

	// 2. Required new Go files exist, carry exported doc comments, zero .luau/lunepin/perl/os.Chdir, pure core imports
	requiredNew := []string{
		"internal/explainer/extract.go",
		"internal/stageproof/status.go",
		"internal/cmd/deliveryutil/staged.go",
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
		if strings.Contains(src, `"perl"`) || strings.Contains(src, "perl -e") {
			t.Fatalf("%s must contain zero perl subprocesses", rel)
		}
		if strings.Contains(src, "os.Chdir") {
			t.Fatalf("%s must not call os.Chdir", rel)
		}
		fileAST, err := parser.ParseFile(fset, full, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		if strings.HasPrefix(rel, "internal/explainer/") || strings.HasPrefix(rel, "internal/stageproof/") {
			for _, imp := range fileAST.Imports {
				if strings.Contains(imp.Path.Value, "znile/internal/cmd/") || imp.Path.Value == `"os"` || imp.Path.Value == `"os/exec"` {
					t.Errorf("%s must stay pure without cmd/os/exec imports, found %s", rel, imp.Path.Value)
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

	// 3. Daemon and hot-index packages never import znile/internal/cmd/
	for _, pkgDir := range []string{"internal/web", "internal/livecmd", "internal/trackerindex"} {
		_ = filepath.WalkDir(filepath.Join(goRoot, filepath.FromSlash(pkgDir)), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			if strings.Contains(string(b), `"znile/internal/cmd/`) {
				t.Errorf("%s must not import znile/internal/cmd/", p)
			}
			return nil
		})
	}

	// 4. Exhaustive integration hooks across explainer, stageproof, deliveryutil, approve, trackerindex, web, and livecmd
	pinContains := []struct {
		rel    string
		needle string
	}{
		{"internal/explainer/extract.go", "func SanitizeSVG("},
		{"internal/explainer/extract.go", "func Extract("},
		{"internal/explainer/extract.go", "MaxSVGBytes"},
		{"internal/stageproof/status.go", "type StagedStatus struct"},
		{"internal/stageproof/status.go", "func EvaluateStatus("},
		{"internal/cmd/deliveryutil/staged.go", "func ReadStagedStatus("},
		{"internal/trackerindex/webviews.go", "Explainer"},
		{"internal/trackerindex/webviews.go", "Staged"},
		{"internal/web/approvals.go", "Explainer"},
		{"internal/web/approvals.go", "Staged"},
		{"internal/web/approvals.go", "SanitizeSVG"},
		{"internal/web/actions.go", "Landed"},
		{"internal/livecmd/engine.go", "Landed"},
		{"internal/cmd/approve/approve.go", "CheckItem"},
	}
	for _, tc := range pinContains {
		raw, err := os.ReadFile(filepath.Join(goRoot, filepath.FromSlash(tc.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.rel, err)
		}
		if !strings.Contains(string(raw), tc.needle) {
			t.Errorf("%s missing expected f0562 hook %q", tc.rel, tc.needle)
		}
	}

	// 5. Go unit test suites pass across all packages f0562 adds or extends
	expOut := runGoCmdAC1(t, goRoot, "test", "-v", "-count=1", "./internal/explainer", "./internal/stageproof")
	if !strings.Contains(expOut, "--- PASS:") {
		t.Fatalf("expected passing unit tests in ./internal/explainer and ./internal/stageproof, got:\n%s", expOut)
	}
	runGoCmdAC1(t, goRoot, "test", "-count=1",
		"./internal/trackerindex",
		"./internal/web",
		"./internal/livecmd",
		"./internal/cmd/deliveryutil",
		"./internal/cmd/approve",
		"./internal/cmd/livefacts",
		"./internal/cmd/done",
	)
}
