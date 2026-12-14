package f0564_acceptance_test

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

func TestAC1_RuleTriagePureRulesAndGoHygiene(t *testing.T) {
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

	// 2. Required new Go files exist, carry exported doc comments, zero .luau/lunepin/perl/os.Chdir, pure ruletriage imports.
	requiredNew := []string{
		"internal/ruletriage/openrule.go",
		"internal/ruletriage/triage.go",
		"internal/cmd/rulecmd/rulecmd.go",
		"internal/cmd/triagecmd/triagecmd.go",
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
		if strings.HasPrefix(rel, "internal/ruletriage/") {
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
				for _, spec := range d.Specs {
					switch sp := spec.(type) {
					case *ast.TypeSpec:
						if sp.Name.IsExported() && d.Doc == nil && sp.Doc == nil {
							t.Errorf("%s: exported type %s lacks doc comment (zz-arch Rule 2)", rel, sp.Name.Name)
						}
					case *ast.ValueSpec:
						for _, nm := range sp.Names {
							if nm.IsExported() && d.Doc == nil && sp.Doc == nil {
								t.Errorf("%s: exported identifier %s lacks doc comment (zz-arch Rule 2)", rel, nm.Name)
							}
						}
					}
				}
			}
		}
	}

	// 3. Daemon isolation: internal/web must not import os/exec or znile/internal/cmd/.
	webDir := filepath.Join(goRoot, "internal", "web")
	if err := filepath.WalkDir(webDir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return werr
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		f, perr := parser.ParseFile(fset, p, raw, 0)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			if imp.Path.Value == `"os/exec"` || strings.Contains(imp.Path.Value, "znile/internal/cmd/") {
				t.Errorf("%s must not import %s", p, imp.Path.Value)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("walk internal/web: %v", err)
	}

	// 4. Required integration hooks across publish, boundcmd, cmd/zn, closecmd, livefacts, web, and livecmd.
	hooks := []struct {
		rel    string
		needle string
	}{
		{"internal/ruletriage/openrule.go", "ValidatePublishOpenRule"},
		{"internal/ruletriage/openrule.go", "ApplyOpenRuling"},
		{"internal/ruletriage/openrule.go", "ParseOpenBulletsWithHint"},
		{"internal/ruletriage/triage.go", "ValidatePublishTriageDoc"},
		{"internal/ruletriage/triage.go", "ApplyTriage"},
		{"internal/ruletriage/triage.go", "SetRankField"},
		{"internal/ruletriage/triage.go", "HasCycle"},
		{"internal/publish/guard.go", "ValidateOpenRule"},
		{"internal/publish/guard.go", "ValidateTriageDoc"},
		{"cmd/zn/commands.go", `"rule"`},
		{"cmd/zn/commands.go", `"triage"`},
		{"internal/cmd/closecmd/closecmd.go", "--owner-close"},
		{"internal/cmd/triagecmd/triagecmd.go", "stateutil.Who"},
		{"internal/cmd/audit/audit.go", "ParseRank"},
		{"internal/cmd/query/list.go", "ParseRank"},
		{"internal/web/approvals.go", "open_rulings"},
		{"internal/web/units.go", "doc_hash"},
		{"internal/web/units.go", "grouped_by"},
		{"internal/web/units.go", "project_tributaries"},
		{"internal/web/actions.go", "/api/rule"},
		{"internal/web/actions.go", "/api/triage"},
		{"internal/livecmd/engine.go", "--owner-rule"},
		{"internal/livecmd/engine.go", "--owner-triage"},
		{"internal/livecmd/engine.go", "--owner-close"},
	}
	for _, h := range hooks {
		raw, err := os.ReadFile(filepath.Join(goRoot, filepath.FromSlash(h.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", h.rel, err)
		}
		if !strings.Contains(string(raw), h.needle) {
			t.Errorf("%s missing expected hook %q", h.rel, h.needle)
		}
	}

	// Confirm boundcmd refuses --owner-rule, --owner-triage, and --owner-close.
	boundDir := filepath.Join(goRoot, "internal", "boundcmd")
	foundRule, foundTriage, foundClose := false, false, false
	_ = filepath.WalkDir(boundDir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return werr
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		s := string(raw)
		if strings.Contains(s, "--owner-rule") {
			foundRule = true
		}
		if strings.Contains(s, "--owner-triage") {
			foundTriage = true
		}
		if strings.Contains(s, "--owner-close") {
			foundClose = true
		}
		return nil
	})
	if !foundRule || !foundTriage || !foundClose {
		t.Errorf("internal/boundcmd must refuse --owner-rule (%v), --owner-triage (%v), and --owner-close (%v)", foundRule, foundTriage, foundClose)
	}

	// 5. Run Go unit test suites across all touched packages.
	pkgs := []string{
		"./internal/ruletriage",
		"./internal/publish",
		"./internal/boundcmd",
		"./internal/web",
		"./internal/livecmd",
		"./cmd/zn",
		"./internal/cmd/rulecmd",
		"./internal/cmd/triagecmd",
		"./internal/cmd/closecmd",
		"./internal/cmd/audit",
		"./internal/cmd/work",
		"./internal/cmd/query",
		"./internal/cmd/livefacts",
	}
	runGoCmdAC1(t, goRoot, append([]string{"test", "-count=1"}, pkgs...)...)
}
