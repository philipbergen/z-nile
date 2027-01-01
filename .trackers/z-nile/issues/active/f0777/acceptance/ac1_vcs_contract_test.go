// f0777 AC1: z-nile/go/internal/vcs defines the stdlib-only VCS Backend interface, context helpers, Real and Memory
// implementations, and DispatchGit; passes its shared contract suite against both Real and Memory (multiple subcases);
// wires vcs.FromContext into production git seams (cli, gitx, proofcache, projects, host, spendutil); and executes
// Memory's contract subtests and wired seam tests with an empty PATH (zero real git subprocesses).
package f0777

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func ac1Top(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0777_TOP"); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func ac1StripEnv(base []string, drop map[string]bool, extra ...string) []string {
	out := make([]string, 0, len(base)+len(extra))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, extra...)
}

// ac1PkgCallsVCSFromContext reports whether any non-test Go file in dir imports znile/internal/vcs and calls FromContext.
func ac1PkgCallsVCSFromContext(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		f, perr := parser.ParseFile(fset, full, nil, 0)
		if perr != nil {
			t.Fatalf("parse %s: %v", full, perr)
		}
		vcsAlias := ""
		for _, imp := range f.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "znile/internal/vcs" {
				if imp.Name != nil && imp.Name.Name != "" {
					vcsAlias = imp.Name.Name
				} else {
					vcsAlias = "vcs"
				}
			}
		}
		if vcsAlias == "" {
			continue
		}
		called := false
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "FromContext" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == vcsAlias {
				called = true
				return false
			}
			return true
		})
		if called {
			return true
		}
	}
	return false
}

func TestF0777AC1_VCSInterfaceAndContractSuite(t *testing.T) {
	t.Parallel()
	top := ac1Top(t)
	goRoot := filepath.Join(top, "z-nile", "go")
	vcsDir := filepath.Join(goRoot, "internal", "vcs")

	entries, err := os.ReadDir(vcsDir)
	if err != nil {
		t.Fatalf("internal/vcs package missing at %s: %v", vcsDir, err)
	}

	// 1. Verify required exported declarations and leaf stdlib-only imports in non-test files of internal/vcs.
	fset := token.NewFileSet()
	hasBackendIface := false
	hasRealType := false
	hasMemoryType := false
	hasWithBackend := false
	hasFromContext := false
	hasDispatchGit := false

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(vcsDir, e.Name())
		f, perr := parser.ParseFile(fset, full, nil, 0)
		if perr != nil {
			t.Fatalf("parse %s: %v", full, perr)
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(p, "znile/") {
				t.Errorf("%s imports %q; internal/vcs must remain a leaf stdlib-only package", e.Name(), p)
			}
		}
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.GenDecl:
				if decl.Tok != token.TYPE {
					continue
				}
				for _, spec := range decl.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					switch ts.Name.Name {
					case "Backend":
						if _, isIface := ts.Type.(*ast.InterfaceType); isIface {
							hasBackendIface = true
						}
					case "Real":
						hasRealType = true
					case "Memory":
						hasMemoryType = true
					}
				}
			case *ast.FuncDecl:
				if decl.Recv != nil {
					continue
				}
				switch decl.Name.Name {
				case "WithBackend":
					hasWithBackend = true
				case "FromContext":
					hasFromContext = true
				case "DispatchGit":
					hasDispatchGit = true
				}
			}
		}
	}
	for name, ok := range map[string]bool{
		"type Backend interface": hasBackendIface,
		"type Real":              hasRealType,
		"type Memory":            hasMemoryType,
		"func WithBackend":       hasWithBackend,
		"func FromContext":       hasFromContext,
		"func DispatchGit":       hasDispatchGit,
	} {
		if !ok {
			t.Errorf("internal/vcs missing required exported symbol: %s", name)
		}
	}

	// 2. Verify production git seams call vcs.FromContext.
	for _, seamPkg := range []string{
		"internal/cmd/cli",
		"internal/gitx",
		"internal/proofcache",
		"internal/projects",
		"internal/host",
		"internal/cmd/spendutil",
	} {
		if !ac1PkgCallsVCSFromContext(t, filepath.Join(goRoot, filepath.FromSlash(seamPkg))) {
			t.Errorf("%s non-test code does not wire vcs.FromContext", seamPkg)
		}
	}
	if t.Failed() {
		return
	}

	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go binary: %v", err)
	}

	// 3. Run the full internal/vcs test suite and assert both Real and Memory contract subtests + subcases pass with zero skips.
	cmd := exec.Command(goBin, "test", "-count=1", "-v", "./internal/vcs")
	cmd.Dir = goRoot
	cmd.Env = ac1StripEnv(os.Environ(), map[string]bool{"GOTELEMETRY": true, "CGO_ENABLED": true}, "GOTELEMETRY=off", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		t.Fatalf("go test ./internal/vcs failed: %v\n%s", err, text)
	}
	if strings.Contains(text, "--- SKIP:") || strings.Contains(text, "--- FAIL:") {
		t.Fatalf("internal/vcs tests had skips or failures:\n%s", text)
	}
	realSubRe := regexp.MustCompile(`(?im)^\s*--- PASS:\s+Test[A-Za-z0-9_]*Contract[A-Za-z0-9_]*/[^\s/]*real[^\s/]*/[^\s]+`)
	memSubRe := regexp.MustCompile(`(?im)^\s*--- PASS:\s+Test[A-Za-z0-9_]*Contract[A-Za-z0-9_]*/[^\s/]*memory[^\s/]*/[^\s]+`)
	if n := len(realSubRe.FindAllString(text, -1)); n < 3 {
		t.Errorf("internal/vcs contract suite passed only %d Real subcases (want >= 3):\n%s", n, text)
	}
	if n := len(memSubRe.FindAllString(text, -1)); n < 3 {
		t.Errorf("internal/vcs contract suite passed only %d Memory subcases (want >= 3):\n%s", n, text)
	}

	// 4. Run Memory's contract subtest and wired seam tests with empty PATH and unset ZN_REAL_GIT (zero git subprocesses).
	emptyPath := t.TempDir()
	noGitEnv := ac1StripEnv(os.Environ(), map[string]bool{
		"PATH":        true,
		"ZN_REAL_GIT": true,
		"GOTELEMETRY": true,
		"CGO_ENABLED": true,
	}, "PATH="+emptyPath, "GOTELEMETRY=off", "CGO_ENABLED=0")

	memCmd := exec.Command(goBin, "test", "-count=1", "-v", "-run", `(?i)Test[A-Za-z0-9_]*Contract[A-Za-z0-9_]*/(?i).*memory`, "./internal/vcs")
	memCmd.Dir = goRoot
	memCmd.Env = noGitEnv
	memOut, memErr := memCmd.CombinedOutput()
	memText := string(memOut)
	if memErr != nil {
		t.Fatalf("Memory contract subtest failed with empty PATH (leaked git subprocess?): %v\n%s", memErr, memText)
	}
	if len(memSubRe.FindAllString(memText, -1)) < 3 || strings.Contains(memText, "--- SKIP:") || strings.Contains(memText, "--- FAIL:") {
		t.Fatalf("Memory contract subtest with empty PATH did not pass cleanly:\n%s", memText)
	}

	for _, seam := range []struct {
		pkg  string
		test string
	}{
		{"./internal/cmd/cli", "TestVCSMemorySeam"},
		{"./internal/cmd/work", "TestVCSMemorySeams"},
	} {
		sc := exec.Command(goBin, "test", "-count=1", "-v", "-run", "^"+seam.test+"$", seam.pkg)
		sc.Dir = goRoot
		sc.Env = noGitEnv
		sOut, sErr := sc.CombinedOutput()
		sText := string(sOut)
		if sErr != nil || !strings.Contains(sText, "--- PASS: "+seam.test) || strings.Contains(sText, "--- SKIP:") || strings.Contains(sText, "--- FAIL:") {
			t.Fatalf("%s %s failed with empty PATH (unwired seam or leaked git subprocess?): %v\n%s", seam.pkg, seam.test, sErr, sText)
		}
	}
}
