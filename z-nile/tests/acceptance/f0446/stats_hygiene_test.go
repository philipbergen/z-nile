package f0446_acceptance_test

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

func runGoAC1(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s failed (%v):\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func TestAC1_StatsHygieneAndUnitSuites(t *testing.T) {
	goRoot := goModuleRootAC1(t)

	// 1. gofmt -l ., go vet ./..., and stdlib-only go.mod (zz-arch Rule 2).
	fmtCmd := exec.Command("gofmt", "-l", ".")
	fmtCmd.Dir = goRoot
	out, err := fmtCmd.Output()
	if err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	runGoAC1(t, goRoot, "vet", "./...")

	goMod, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("z-nile/go/go.mod must remain stdlib-only, found: %s", line)
		}
	}

	// 2. Required new Go files exist, carry exported doc comments, obey pure/daemon boundaries, and have zero .luau/lunepin/perl/os.Chdir.
	requiredNew := []string{
		"internal/stats/types.go",
		"internal/stats/query.go",
		"internal/stats/views.go",
		"internal/cmd/stats/collect.go",
		"internal/cmd/stats/facts.go",
		"internal/cmd/stats/stats.go",
		"internal/web/stats.go",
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
			t.Errorf("%s must contain zero .luau or lunepin references", rel)
		}
		if strings.Contains(src, `"perl"`) || strings.Contains(src, "perl -e") {
			t.Errorf("%s must contain zero perl subprocesses", rel)
		}
		if strings.Contains(src, "os.Chdir") {
			t.Errorf("%s must not call os.Chdir", rel)
		}
		fileAST, err := parser.ParseFile(fset, full, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, imp := range fileAST.Imports {
			pathVal := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(rel, "internal/stats/") {
				if strings.HasPrefix(pathVal, "znile/internal/cmd/") || pathVal == "os" || pathVal == "os/exec" {
					t.Errorf("%s must stay pure without cmd/os/os/exec imports, found %q", rel, pathVal)
				}
			}
			if strings.HasPrefix(rel, "internal/web/") {
				if strings.HasPrefix(pathVal, "znile/internal/cmd/") || pathVal == "os/exec" {
					t.Errorf("%s must not import internal/cmd or os/exec (approvals_test boundary), found %q", rel, pathVal)
				}
			}
		}
		if strings.HasPrefix(rel, "internal/web/") {
			if strings.Contains(src, "os.WriteFile") || strings.Contains(src, "os.Create") {
				t.Errorf("%s must not call os.WriteFile or os.Create (use fsx.ReplaceFile; approvals_test boundary)", rel)
			}
		}
		for _, decl := range fileAST.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: exported func/method %s lacks doc comment (zz-arch Rule 2)", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
							t.Errorf("%s: exported type %s lacks doc comment (zz-arch Rule 2)", rel, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if name.IsExported() && d.Doc == nil && s.Doc == nil {
								t.Errorf("%s: exported identifier %s lacks doc comment (zz-arch Rule 2)", rel, name.Name)
							}
						}
					}
				}
			}
		}
	}

	// 3. Exhaustive wiring hooks in commands.go, web/approvals.go, livecmd/appd.go, and spendutil.
	cmdSrc, err := os.ReadFile(filepath.Join(goRoot, "cmd", "zn", "commands.go"))
	if err != nil {
		t.Fatalf("read cmd/zn/commands.go: %v", err)
	}
	if !strings.Contains(string(cmdSrc), `"stats"`) {
		t.Errorf("cmd/zn/commands.go must register \"stats\" in nativeGoCommands")
	}
	appdSrc, err := os.ReadFile(filepath.Join(goRoot, "internal", "livecmd", "appd.go"))
	if err != nil {
		t.Fatalf("read internal/livecmd/appd.go: %v", err)
	}
	if !strings.Contains(string(appdSrc), "stats.json") || !strings.Contains(string(appdSrc), "stats-views.json") {
		t.Errorf("internal/livecmd/appd.go must wire StatsPath (stats.json) and StatsViewsPath (stats-views.json)")
	}
	apprSrc, err := os.ReadFile(filepath.Join(goRoot, "internal", "web", "approvals.go"))
	if err != nil {
		t.Fatalf("read internal/web/approvals.go: %v", err)
	}
	if !strings.Contains(string(apprSrc), `"/api/stats"`) || !strings.Contains(string(apprSrc), `"/api/stats/views"`) {
		t.Errorf("internal/web/approvals.go must register /api/stats and /api/stats/views in routes")
	}
	indexHTML, err := os.ReadFile(filepath.Join(filepath.Dir(goRoot), "app", "index.html"))
	if err != nil {
		t.Fatalf("read app/index.html: %v", err)
	}
	if strings.Contains(string(indexHTML), `data-mock="plan.stats"`) {
		t.Errorf("app/index.html must delete <script data-mock=\"plan.stats\"> once plan.stats is live")
	}
	if !strings.Contains(string(indexHTML), `id: "plan.stats"`) {
		t.Errorf("app/index.html must keep plan.stats in SURFACES registry")
	}

	// 4. Unit suites pass across all touched Go packages.
	pkgs := []string{
		"./internal/stats",
		"./internal/trackerfmt",
		"./internal/cmd/guardutil",
		"./internal/cmd/spendutil",
		"./internal/cmd/record",
		"./internal/cmd/spend",
		"./internal/cmd/stats",
		"./internal/live",
		"./internal/web",
		"./internal/livecmd",
		"./cmd/zn",
	}
	for _, pkg := range pkgs {
		testOut := runGoAC1(t, goRoot, "test", "-count=1", pkg)
		if strings.Contains(testOut, "[no test files]") {
			t.Errorf("package %s has no test files", pkg)
		}
	}
}
