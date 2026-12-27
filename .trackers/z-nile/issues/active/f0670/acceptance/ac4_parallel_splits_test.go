// f0670 AC4: the named serial chains across the five targeted packages are split/parallelized while keeping d0607's
// TestInitControlsUnderInheritedGitConfig intact with its none and all cases.
package f0670

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ac4Top(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0670_TOP"); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func ac4ParsePkg(t *testing.T, dir string) map[string]*ast.FuncDecl {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	funcs := map[string]*ast.FuncDecl{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, full, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", full, err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				funcs[fn.Name.Name] = fn
			}
		}
	}
	return funcs
}

func ac4CallsParallel(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	for _, st := range body.List {
		if es, ok := st.(*ast.ExprStmt); ok {
			if call, ok := es.X.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parallel" && len(call.Args) == 0 {
					return true
				}
			}
		}
	}
	return false
}

func ac4SubtestParallelCounts(fn *ast.FuncDecl) (total int, parallel int) {
	if fn == nil || fn.Body == nil {
		return 0, 0
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Run" {
			return true
		}
		total++
		if lit, ok := call.Args[1].(*ast.FuncLit); ok && ac4CallsParallel(lit.Body) {
			parallel++
		}
		return true
	})
	return total, parallel
}

func ac4MentionsString(fn *ast.FuncDecl, want string) bool {
	if fn == nil || fn.Body == nil {
		return false
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && lit.Value == `"`+want+`"` {
			found = true
			return false
		}
		return true
	})
	return found
}

func TestF0670AC4_SerialChainsBroken(t *testing.T) {
	t.Parallel()
	goRoot := filepath.Join(ac4Top(t), "z-nile", "go")

	// 1. internal/cmd/done: TestDoneRefusesChangedApprovalAndInvalidMode spawns parallel subtests.
	doneFuncs := ac4ParsePkg(t, filepath.Join(goRoot, "internal", "cmd", "done"))
	if fn := doneFuncs["TestDoneRefusesChangedApprovalAndInvalidMode"]; fn == nil {
		t.Errorf("internal/cmd/done: missing TestDoneRefusesChangedApprovalAndInvalidMode")
	} else if _, par := ac4SubtestParallelCounts(fn); par == 0 {
		t.Errorf("internal/cmd/done: TestDoneRefusesChangedApprovalAndInvalidMode must run its cases as t.Parallel() subtests")
	}

	// 2. internal/cmd/dispatch: top two serial chains spawn parallel subtests.
	dispFuncs := ac4ParsePkg(t, filepath.Join(goRoot, "internal", "cmd", "dispatch"))
	for _, name := range []string{"TestStagedRePrepAndRaftAndFastForwardPastPause", "TestVetMainBindMultiOrderAndEmergent"} {
		fn := dispFuncs[name]
		if fn == nil {
			t.Errorf("internal/cmd/dispatch: missing %s", name)
			continue
		}
		if _, par := ac4SubtestParallelCounts(fn); par == 0 {
			t.Errorf("internal/cmd/dispatch: %s must split its independent cases into t.Parallel() subtests", name)
		}
	}

	// 3. internal/cmd/proofcache: TestProofCacheKeyRoundTrip is parallel (no longer blocked on t.Setenv PATH).
	pcFuncs := ac4ParsePkg(t, filepath.Join(goRoot, "internal", "cmd", "proofcache"))
	if fn := pcFuncs["TestProofCacheKeyRoundTrip"]; fn == nil || !ac4CallsParallel(fn.Body) {
		t.Errorf("internal/cmd/proofcache: TestProofCacheKeyRoundTrip must call t.Parallel()")
	}

	// 4. cmd/zn: TestWaveB and TestWaveB2 run every t.Run subtest with t.Parallel().
	znFuncs := ac4ParsePkg(t, filepath.Join(goRoot, "cmd", "zn"))
	for _, name := range []string{"TestWaveB", "TestWaveB2"} {
		fn := znFuncs[name]
		if fn == nil {
			t.Errorf("cmd/zn: missing %s", name)
			continue
		}
		total, par := ac4SubtestParallelCounts(fn)
		if total == 0 || par != total {
			t.Errorf("cmd/zn: %s has %d/%d parallel subtests, want all parallel", name, par, total)
		}
	}

	// 5. internal/host: the three Init tests call t.Parallel(), and d0607's TestInitControlsUnderInheritedGitConfig keeps none/all and all three names.
	hostFuncs := ac4ParsePkg(t, filepath.Join(goRoot, "internal", "host"))
	for _, name := range []string{"TestInitCheckoutIsOfTheScannedCommit", "TestInitRunsNoGlobalHooks", "TestInitHostileTracker"} {
		fn := hostFuncs[name]
		if fn == nil || !ac4CallsParallel(fn.Body) {
			t.Errorf("internal/host: %s must call t.Parallel()", name)
		}
	}
	ctrl := hostFuncs["TestInitControlsUnderInheritedGitConfig"]
	if ctrl == nil {
		t.Errorf("internal/host: missing TestInitControlsUnderInheritedGitConfig")
	} else {
		for _, want := range []string{"none", "all", "TestInitCheckoutIsOfTheScannedCommit", "TestInitRunsNoGlobalHooks", "TestInitHostileTracker"} {
			if !ac4MentionsString(ctrl, want) {
				t.Errorf("internal/host: TestInitControlsUnderInheritedGitConfig must preserve %q for d0607", want)
			}
		}
	}
}
