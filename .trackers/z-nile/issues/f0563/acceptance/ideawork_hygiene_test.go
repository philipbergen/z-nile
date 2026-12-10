package f0563_acceptance_test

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

func TestAC1_IdeaWorkPureRulesAndGoHygiene(t *testing.T) {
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

	// 2. Required new Go files exist, carry exported doc comments, zero .luau/lunepin/perl/os.Chdir, pure ideawork imports
	requiredNew := []string{
		"internal/ideawork/ideawork.go",
		"internal/web/ideas.go",
		"internal/cmd/livefacts/ideasfacts.go",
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
		if strings.HasPrefix(rel, "internal/ideawork/") {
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

	// 3. Daemon packages (internal/web, internal/livecmd) never import znile/internal/cmd/; internal/web never imports os/exec
	for _, pkgDir := range []string{"internal/web", "internal/livecmd"} {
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
			if pkgDir == "internal/web" && strings.Contains(string(b), `"os/exec"`) {
				t.Errorf("%s must not import os/exec", p)
			}
			return nil
		})
	}

	// 4. Exhaustive integration hooks across ideawork, publish, web, livecmd, newcmd, livefacts
	pinContains := []struct {
		rel    string
		needle string
	}{
		{"internal/ideawork/ideawork.go", "func ClassifyIdeaState("},
		{"internal/ideawork/ideawork.go", "func IsCaptured("},
		{"internal/ideawork/ideawork.go", "func BasisDigest("},
		{"internal/ideawork/ideawork.go", "func ReviewBasis("},
		{"internal/ideawork/ideawork.go", "func ApplyIdeaEdit("},
		{"internal/ideawork/ideawork.go", "func ApplyIdeaChallenge("},
		{"internal/ideawork/ideawork.go", "func ValidatePublishIdeaDoc("},
		{"internal/ideawork/ideawork.go", "func OpenLinesMature("},
		{"internal/ideawork/ideawork.go", "func PreserveScopeDecisions("},
		{"internal/publish/guard.go", "ValidateIdeaDoc"},
		{"internal/cmd/trace/trace.go", `"Scope decision ("`},
		{"internal/web/ideas.go", "readIdeas"},
		{"internal/web/web.go", "/api/ideas/list"},
		{"internal/web/web.go", "/api/ideas/edit"},
		{"internal/web/web.go", "/api/ideas/challenge"},
		{"internal/web/actions.go", "EditIdea"},
		{"internal/web/actions.go", "ChallengeIdea"},
		{"internal/livecmd/appd.go", "IdeasPath"},
		{"internal/livecmd/engine.go", "--owner-edit"},
		{"internal/livecmd/engine.go", "--owner-challenge"},
		{"internal/cmd/livefacts/ideasfacts.go", "func RefreshIdeas("},
	}
	for _, tc := range pinContains {
		raw, err := os.ReadFile(filepath.Join(goRoot, filepath.FromSlash(tc.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", tc.rel, err)
		}
		if !strings.Contains(string(raw), tc.needle) {
			t.Errorf("%s missing expected f0563 hook %q", tc.rel, tc.needle)
		}
	}

	// 5. Go unit test suites pass across all packages f0563 adds or extends
	iwOut := runGoCmdAC1(t, goRoot, "test", "-v", "-count=1", "./internal/ideawork")
	if !strings.Contains(iwOut, "--- PASS:") {
		t.Fatalf("expected passing unit tests in ./internal/ideawork, got:\n%s", iwOut)
	}
	runGoCmdAC1(t, goRoot, "test", "-count=1",
		"./internal/publish",
		"./internal/boundcmd",
		"./internal/web",
		"./internal/livecmd",
		"./internal/cmd/newcmd",
		"./internal/cmd/idea",
		"./internal/cmd/land",
		"./internal/cmd/trace",
		"./internal/cmd/work",
		"./internal/cmd/livefacts",
		"./internal/cmd/sync",
		"./internal/cmd/board",
	)
}
