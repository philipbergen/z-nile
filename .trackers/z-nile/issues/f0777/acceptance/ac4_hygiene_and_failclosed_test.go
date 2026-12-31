// f0777 AC4: z-nile/go/go.mod remains stdlib-only, cmd/gobudget keeps its 90s default, and vcs.DispatchGit fails
// closed with ErrUnsupportedGitArg on unsupported commands without spawning real git.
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

func ac4Top(t *testing.T) string {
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

func ac4HasDefault90sBudget(t *testing.T, path string) bool {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Duration" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || lit.Value != `"budget"` {
			return true
		}
		bin, ok := call.Args[1].(*ast.BinaryExpr)
		if !ok || bin.Op != token.MUL {
			return true
		}
		num, ok := bin.X.(*ast.BasicLit)
		if !ok || num.Kind != token.INT || num.Value != "90" {
			return true
		}
		unit, ok := bin.Y.(*ast.SelectorExpr)
		if ok && unit.Sel.Name == "Second" {
			found = true
			return false
		}
		return true
	})
	return found
}

// ac4CheckVCSFailClosedAST verifies:
// 1. non-test internal/vcs defines var ErrUnsupportedGitArg and DispatchGit transitively references it;
// 2. at least one Test*(Unsupported|FailClosed)* function in internal/vcs/*_test.go references both DispatchGit and ErrUnsupportedGitArg.
func ac4CheckVCSFailClosedAST(t *testing.T, vcsDir string) (hasSentinel, dispatchUsesSentinel, testCallsDispatchAndChecksSentinel bool) {
	t.Helper()
	entries, err := os.ReadDir(vcsDir)
	if err != nil {
		return false, false, false
	}
	fset := token.NewFileSet()
	prodFuncs := map[string]*ast.FuncDecl{}
	prodMethods := map[string][]*ast.FuncDecl{}
	testNameRe := regexp.MustCompile(`(?i)^Test[A-Za-z0-9_]*(Unsupported|FailClosed)[A-Za-z0-9_]*$`)

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, perr := parser.ParseFile(fset, filepath.Join(vcsDir, e.Name()), nil, 0)
		if perr != nil {
			t.Fatalf("parse %s: %v", e.Name(), perr)
		}
		if strings.HasSuffix(e.Name(), "_test.go") {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || !testNameRe.MatchString(fn.Name.Name) || fn.Body == nil {
					continue
				}
				callsDispatch := false
				refsSentinel := false
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if id.Name == "DispatchGit" {
							callsDispatch = true
						}
						if id.Name == "ErrUnsupportedGitArg" {
							refsSentinel = true
						}
					}
					return true
				})
				if callsDispatch && refsSentinel {
					testCallsDispatchAndChecksSentinel = true
				}
			}
			continue
		}
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.GenDecl:
				if decl.Tok != token.VAR {
					continue
				}
				for _, spec := range decl.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, name := range vs.Names {
						if name.Name == "ErrUnsupportedGitArg" {
							hasSentinel = true
						}
					}
				}
			case *ast.FuncDecl:
				if decl.Recv == nil {
					prodFuncs[decl.Name.Name] = decl
				} else {
					prodMethods[decl.Name.Name] = append(prodMethods[decl.Name.Name], decl)
				}
			}
		}
	}

	// BFS from DispatchGit across both package functions and receiver methods in internal/vcs.
	visited := map[*ast.FuncDecl]bool{}
	var queue []*ast.FuncDecl
	if root := prodFuncs["DispatchGit"]; root != nil {
		queue = append(queue, root)
	}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		if fn == nil || visited[fn] {
			continue
		}
		visited[fn] = true
		if fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.Ident:
				if node.Name == "ErrUnsupportedGitArg" {
					dispatchUsesSentinel = true
				}
				if callee := prodFuncs[node.Name]; callee != nil && !visited[callee] {
					queue = append(queue, callee)
				}
			case *ast.SelectorExpr:
				if node.Sel.Name == "ErrUnsupportedGitArg" {
					dispatchUsesSentinel = true
				}
				for _, m := range prodMethods[node.Sel.Name] {
					if !visited[m] {
						queue = append(queue, m)
					}
				}
			}
			return true
		})
	}
	return hasSentinel, dispatchUsesSentinel, testCallsDispatchAndChecksSentinel
}

func TestF0777AC4_StdlibOnlyAndFailClosed(t *testing.T) {
	t.Parallel()
	top := ac4Top(t)
	goRoot := filepath.Join(top, "z-nile", "go")

	// 1. go.mod remains standard-library only (no require directives).
	goModPath := filepath.Join(goRoot, "go.mod")
	raw, err := os.ReadFile(goModPath)
	if err != nil {
		t.Fatalf("read %s: %v", goModPath, err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "require ") || trimmed == "require (" {
			t.Errorf("%s must remain standard-library only, found: %s", goModPath, trimmed)
		}
	}

	// 2. gobudget's default --budget remains 90s.
	gobudgetMain := filepath.Join(goRoot, "cmd", "gobudget", "main.go")
	if !ac4HasDefault90sBudget(t, gobudgetMain) {
		t.Errorf("%s no longer defaults --budget to 90*time.Second", gobudgetMain)
	}

	// 3. internal/vcs exports ErrUnsupportedGitArg, DispatchGit uses it, and its test exercises it under empty PATH.
	vcsDir := filepath.Join(goRoot, "internal", "vcs")
	hasSentinel, dispatchUses, testChecks := ac4CheckVCSFailClosedAST(t, vcsDir)
	if !hasSentinel {
		t.Errorf("internal/vcs missing exported sentinel ErrUnsupportedGitArg")
	}
	if !dispatchUses {
		t.Errorf("internal/vcs DispatchGit path does not reference ErrUnsupportedGitArg")
	}
	if !testChecks {
		t.Errorf("internal/vcs missing Test*(Unsupported|FailClosed)* test that invokes DispatchGit and checks ErrUnsupportedGitArg")
	}
	if t.Failed() {
		return
	}

	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("look up go binary: %v", err)
	}
	emptyPath := t.TempDir()
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "PATH" || k == "ZN_REAL_GIT" || k == "GOTELEMETRY" || k == "CGO_ENABLED" {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+emptyPath, "GOTELEMETRY=off", "CGO_ENABLED=0")

	cmd := exec.Command(goBin, "test", "-count=1", "-v", "-run", `(?i)Test[A-Za-z0-9_]*(Unsupported|FailClosed)[A-Za-z0-9_]*`, "./internal/vcs")
	cmd.Dir = goRoot
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		t.Fatalf("fail-closed DispatchGit test failed with empty PATH: %v\n%s", err, text)
	}
	passRe := regexp.MustCompile(`(?im)^\s*--- PASS:\s+Test[A-Za-z0-9_]*(Unsupported|FailClosed)[A-Za-z0-9_]*`)
	if !passRe.MatchString(text) || strings.Contains(text, "--- SKIP:") || strings.Contains(text, "--- FAIL:") {
		t.Fatalf("fail-closed DispatchGit test did not run and pass cleanly:\n%s", text)
	}
}
