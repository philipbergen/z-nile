// Black-box acceptance tests for c0833 (znlive and livecmd load-resilient test timeouts).
// check.sh runs this file from z-nile/go inside pickman_signal_jail with C0833_TOP set to
// the checkout root. Standard library only.
package c0833

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func topDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("C0833_TOP")
	if dir == "" {
		t.Fatal("C0833_TOP is not set: run this file through c0833/check.sh")
	}
	return dir
}

func goRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join(topDir(t), "z-nile", "go")
}

func parseGoFile(t *testing.T, path string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return fset, f
}

func receiverName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	switch t := recv.List[0].Type.(type) {
	case *ast.StarExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return "*" + id.Name
		}
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func findFunc(f *ast.File, recv, name string) *ast.FuncDecl {
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name {
			continue
		}
		if receiverName(fn.Recv) == recv {
			return fn
		}
	}
	return nil
}

func findDurationConst(f *ast.File, name string) (time.Duration, bool) {
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, id := range vs.Names {
				if id.Name == name && i < len(vs.Values) {
					return evalDuration(vs.Values[i])
				}
			}
		}
	}
	return 0, false
}

func stringLitValue(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

func hasStringLit(node ast.Node, want string) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if expr, ok := n.(ast.Expr); ok {
			if s, ok := stringLitValue(expr); ok && s == want {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func budgetStringLits(node ast.Node) []string {
	var found []string
	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if expr, ok := n.(ast.Expr); ok {
			if s, ok := stringLitValue(expr); ok && strings.HasPrefix(s, "ZN_LIVE_CALL_BUDGET=") {
				found = append(found, s)
			}
		}
		return true
	})
	return found
}

func assertOnlyBudget20(t *testing.T, fnName string, body *ast.BlockStmt) {
	t.Helper()
	lits := budgetStringLits(body)
	if len(lits) == 0 {
		t.Fatalf("%s must set ZN_LIVE_CALL_BUDGET=20", fnName)
	}
	for _, s := range lits {
		if s != "ZN_LIVE_CALL_BUDGET=20" {
			t.Fatalf("%s contains %q; want only ZN_LIVE_CALL_BUDGET=20", fnName, s)
		}
	}
}

func assertNoBudgetOverride(t *testing.T, fnName string, body *ast.BlockStmt) {
	t.Helper()
	if lits := budgetStringLits(body); len(lits) != 0 {
		t.Fatalf("%s must not override ZN_LIVE_CALL_BUDGET; found %v", fnName, lits)
	}
}

func evalDuration(expr ast.Expr) (time.Duration, bool) {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		id, ok := e.X.(*ast.Ident)
		if !ok || id.Name != "time" {
			return 0, false
		}
		switch e.Sel.Name {
		case "Nanosecond":
			return time.Nanosecond, true
		case "Microsecond":
			return time.Microsecond, true
		case "Millisecond":
			return time.Millisecond, true
		case "Second":
			return time.Second, true
		case "Minute":
			return time.Minute, true
		case "Hour":
			return time.Hour, true
		}
	case *ast.BinaryExpr:
		if e.Op != token.MUL {
			return 0, false
		}
		if lit, ok := e.X.(*ast.BasicLit); ok && lit.Kind == token.INT {
			n, err := strconv.ParseInt(lit.Value, 10, 64)
			if err != nil {
				return 0, false
			}
			unit, ok := evalDuration(e.Y)
			if ok {
				return time.Duration(n) * unit, true
			}
		}
		if lit, ok := e.Y.(*ast.BasicLit); ok && lit.Kind == token.INT {
			n, err := strconv.ParseInt(lit.Value, 10, 64)
			if err != nil {
				return 0, false
			}
			unit, ok := evalDuration(e.X)
			if ok {
				return time.Duration(n) * unit, true
			}
		}
	case *ast.ParenExpr:
		return evalDuration(e.X)
	}
	return 0, false
}

func isSelectorCall(call *ast.CallExpr, pkg, fn string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

func hasFatalCall(stmts []ast.Stmt) bool {
	found := false
	for _, stmt := range stmts {
		ast.Inspect(stmt, func(n ast.Node) bool {
			if found || n == nil {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "Fatal", "Fatalf", "Error", "Errorf":
				found = true
				return false
			}
			return true
		})
	}
	return found
}

func runGoTest(t *testing.T, dir, pkg, pattern string, wantPass []string) {
	t.Helper()
	cmd := exec.Command("go", "test", "-count=1", "-v", "-timeout", "120s", "-run", pattern, pkg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOTELEMETRY=off")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	output := out.String()
	if err != nil {
		t.Fatalf("go test %s -run %q failed: %v\n%s", pkg, pattern, err, output)
	}
	if strings.Contains(output, "--- FAIL:") {
		t.Fatalf("go test %s reported FAIL:\n%s", pkg, output)
	}
	if strings.Contains(output, "--- SKIP:") {
		t.Fatalf("go test %s reported SKIP:\n%s", pkg, output)
	}
	for _, name := range wantPass {
		if !strings.Contains(output, "--- PASS: "+name+" ") {
			t.Fatalf("expected --- PASS: %s in go test %s output:\n%s", name, pkg, output)
		}
	}
}

// AC1: r.env() in znlive_test.go and starter() in review3_test.go set only ZN_LIVE_CALL_BUDGET=20,
// target functions do not override ZN_LIVE_CALL_BUDGET, and the hardened znlive tests pass.
func TestC0833AC1_ZnliveHardenedBudget(t *testing.T) {
	t.Parallel()
	root := goRoot(t)

	_, znliveFile := parseGoFile(t, filepath.Join(root, "cmd", "znlive", "znlive_test.go"))
	envFn := findFunc(znliveFile, "*rig", "env")
	if envFn == nil {
		t.Fatal("missing (*rig).env in cmd/znlive/znlive_test.go")
	}
	assertOnlyBudget20(t, "(*rig).env", envFn.Body)

	_, review3File := parseGoFile(t, filepath.Join(root, "cmd", "znlive", "review3_test.go"))
	starterFn := findFunc(review3File, "", "starter")
	if starterFn == nil {
		t.Fatal("missing starter in cmd/znlive/review3_test.go")
	}
	assertOnlyBudget20(t, "starter", starterFn.Body)

	writeAfterFn := findFunc(review3File, "", "TestWriteRightAfterShutdown")
	if writeAfterFn == nil {
		t.Fatal("missing TestWriteRightAfterShutdown in cmd/znlive/review3_test.go")
	}
	assertNoBudgetOverride(t, "TestWriteRightAfterShutdown", writeAfterFn.Body)

	_, appFile := parseGoFile(t, filepath.Join(root, "cmd", "znlive", "app_test.go"))
	appRestartFn := findFunc(appFile, "", "TestAppKeepsItsPortAcrossRestart")
	if appRestartFn == nil {
		t.Fatal("missing TestAppKeepsItsPortAcrossRestart in cmd/znlive/app_test.go")
	}
	assertNoBudgetOverride(t, "TestAppKeepsItsPortAcrossRestart", appRestartFn.Body)

	_, autostartFile := parseGoFile(t, filepath.Join(root, "cmd", "znlive", "autostart_test.go"))
	stopFn := findFunc(autostartFile, "*rig", "stopAutostarted")
	if stopFn == nil {
		t.Fatal("missing (*rig).stopAutostarted in cmd/znlive/autostart_test.go")
	}
	assertNoBudgetOverride(t, "(*rig).stopAutostarted", stopFn.Body)

	runGoTest(t, root, "./cmd/znlive",
		"^(TestWriteRightAfterShutdown|TestAppKeepsItsPortAcrossRestart|TestDaemonOutlivesItsStartersFolders|TestDefaultDirectoryIsDecidedByItsRealPath)$",
		[]string{
			"TestWriteRightAfterShutdown",
			"TestAppKeepsItsPortAcrossRestart",
			"TestDaemonOutlivesItsStartersFolders",
			"TestDefaultDirectoryIsDecidedByItsRealPath",
		})
}

// AC2: notify_test.go completion waits are >= 10s (while negative/non-blocking checks stay <= 500ms),
// TestMain in livecmd_test.go sets os.Setenv("ZN_LIVE_CALL_BUDGET", "20"), and the livecmd tests pass.
func TestC0833AC2_LivecmdHardenedTimeouts(t *testing.T) {
	t.Parallel()
	root := goRoot(t)

	fset, notifyFile := parseGoFile(t, filepath.Join(root, "internal", "livecmd", "notify_test.go"))
	notifyFn := findFunc(notifyFile, "", "TestRunNotifierOffRequestPathAndFiltered")
	if notifyFn == nil {
		t.Fatal("missing TestRunNotifierOffRequestPathAndFiltered in internal/livecmd/notify_test.go")
	}
	afterChecked := 0
	negAfterChecked := 0
	nonBlockChecked := 0
	deadlineChecked := 0
	ast.Inspect(notifyFn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CommClause:
			if node.Comm == nil {
				return true
			}
			isFatal := hasFatalCall(node.Body)
			ast.Inspect(node.Comm, func(cn ast.Node) bool {
				call, ok := cn.(*ast.CallExpr)
				if !ok || !isSelectorCall(call, "time", "After") || len(call.Args) != 1 {
					return true
				}
				d, ok := evalDuration(call.Args[0])
				if !ok {
					t.Errorf("notify_test.go:%d: could not evaluate time.After duration", fset.Position(call.Pos()).Line)
					return false
				}
				if isFatal {
					afterChecked++
					if d < 10*time.Second {
						t.Errorf("notify_test.go:%d: completion wait time.After(%v) < 10s", fset.Position(call.Pos()).Line, d)
					}
				} else {
					negAfterChecked++
					if d > 500*time.Millisecond {
						t.Errorf("notify_test.go:%d: negative wait time.After(%v) > 500ms", fset.Position(call.Pos()).Line, d)
					}
				}
				return false
			})
		case *ast.BinaryExpr:
			if node.Op != token.GTR {
				return true
			}
			lhsCall, ok := node.X.(*ast.CallExpr)
			if ok && isSelectorCall(lhsCall, "time", "Since") {
				if d, ok := evalDuration(node.Y); ok {
					nonBlockChecked++
					if d > 500*time.Millisecond {
						t.Errorf("notify_test.go:%d: non-blocking check time.Since > %v exceeds 500ms", fset.Position(node.Pos()).Line, d)
					}
				}
				return true
			}
			if bin, ok := node.X.(*ast.Ident); ok {
				if d, ok := evalDuration(node.Y); ok && d <= 500*time.Millisecond {
					_ = bin
					nonBlockChecked++
				}
			}
		case *ast.CallExpr:
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Add" || len(node.Args) != 1 {
				return true
			}
			recvCall, ok := sel.X.(*ast.CallExpr)
			if !ok || !isSelectorCall(recvCall, "time", "Now") {
				return true
			}
			d, ok := evalDuration(node.Args[0])
			if !ok {
				t.Errorf("notify_test.go:%d: could not evaluate time.Now().Add duration", fset.Position(node.Pos()).Line)
				return false
			}
			deadlineChecked++
			if d < 10*time.Second {
				t.Errorf("notify_test.go:%d: poll deadline time.Now().Add(%v) < 10s", fset.Position(node.Pos()).Line, d)
			}
		}
		return true
	})
	// Check `if d := time.Since(t0); d > 100*time.Millisecond` shape explicitly as well.
	ast.Inspect(notifyFn.Body, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok || ifs.Init == nil {
			return true
		}
		assign, ok := ifs.Init.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		lhsIdent, ok := assign.Lhs[0].(*ast.Ident)
		if !ok {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok || !isSelectorCall(call, "time", "Since") {
			return true
		}
		cond, ok := ifs.Cond.(*ast.BinaryExpr)
		if !ok || cond.Op != token.GTR {
			return true
		}
		condIdent, ok := cond.X.(*ast.Ident)
		if !ok || condIdent.Name != lhsIdent.Name {
			return true
		}
		d, ok := evalDuration(cond.Y)
		if !ok {
			t.Errorf("notify_test.go:%d: could not evaluate non-blocking bound", fset.Position(cond.Pos()).Line)
			return true
		}
		if d > 500*time.Millisecond {
			t.Errorf("notify_test.go:%d: non-blocking check %s > %v exceeds 500ms", fset.Position(cond.Pos()).Line, condIdent.Name, d)
		}
		return true
	})
	if afterChecked < 2 {
		t.Fatalf("expected at least 2 fatal time.After waits in TestRunNotifierOffRequestPathAndFiltered, found %d", afterChecked)
	}
	if negAfterChecked < 1 {
		t.Fatalf("expected at least 1 non-fatal negative time.After wait (<= 500ms) in TestRunNotifierOffRequestPathAndFiltered, found %d", negAfterChecked)
	}
	if nonBlockChecked < 1 {
		t.Fatalf("expected at least 1 non-blocking time.Since check (<= 500ms) in TestRunNotifierOffRequestPathAndFiltered, found %d", nonBlockChecked)
	}
	if deadlineChecked < 1 {
		t.Fatalf("expected at least 1 time.Now().Add poll deadline in TestRunNotifierOffRequestPathAndFiltered, found %d", deadlineChecked)
	}

	_, livecmdTestFile := parseGoFile(t, filepath.Join(root, "internal", "livecmd", "livecmd_test.go"))
	mainFn := findFunc(livecmdTestFile, "", "TestMain")
	if mainFn == nil {
		t.Fatal("missing TestMain in internal/livecmd/livecmd_test.go")
	}
	setsBudget := false
	ast.Inspect(mainFn.Body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 || !isSelectorCall(call, "os", "Setenv") {
			return true
		}
		k, okK := stringLitValue(call.Args[0])
		v, okV := stringLitValue(call.Args[1])
		if okK && okV && k == "ZN_LIVE_CALL_BUDGET" {
			if v == "20" {
				setsBudget = true
			} else {
				t.Errorf("TestMain sets ZN_LIVE_CALL_BUDGET=%q; want \"20\"", v)
			}
		}
		return true
	})
	if !setsBudget {
		t.Fatal("TestMain in internal/livecmd/livecmd_test.go must call os.Setenv(\"ZN_LIVE_CALL_BUDGET\", \"20\")")
	}

	runGoTest(t, root, "./internal/livecmd",
		"^(TestRunNotifierOffRequestPathAndFiltered|TestClient.*|TestOwnerAppTokenAndGuards|TestRunAppWithAppRootAgainstRepoDaemon|TestOpenURLOutsideCallBudgetAndBounded|TestPoolNamedDirFlagRefusal|TestTermNoAutoStartAndFallback|TestTermAsksARunningDaemon)$",
		[]string{
			"TestRunNotifierOffRequestPathAndFiltered",
			"TestClientColdDefaultRefusesWithoutPrepare",
			"TestClientWarmDefaultSkipsGuard",
			"TestOwnerAppTokenAndGuards",
			"TestRunAppWithAppRootAgainstRepoDaemon",
			"TestOpenURLOutsideCallBudgetAndBounded",
			"TestPoolNamedDirFlagRefusal",
			"TestTermNoAutoStartAndFallback",
			"TestTermAsksARunningDaemon",
		})
}

// AC3: Production 2s defaults stay unchanged and TestOneShotBudgetEndsAStoppedDaemonCall
// explicitly clears ZN_LIVE_CALL_BUDGET= via r.znEnv and passes with TestBudgetIsSettableAndWaitIsExempt.
func TestC0833AC3_DefaultBudgetPreserved(t *testing.T) {
	t.Parallel()
	root := goRoot(t)

	_, clientFile := parseGoFile(t, filepath.Join(root, "internal", "livecmd", "client.go"))
	callBudgetFn := findFunc(clientFile, "", "callBudget")
	if callBudgetFn == nil {
		t.Fatal("missing callBudget in internal/livecmd/client.go")
	}
	found2sReturn := false
	ast.Inspect(callBudgetFn.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			return true
		}
		if d, ok := evalDuration(ret.Results[0]); ok && d == 2*time.Second {
			found2sReturn = true
		}
		return true
	})
	if !found2sReturn {
		t.Fatal("callBudget in internal/livecmd/client.go must still return 2 * time.Second by default")
	}

	_, autostartFile := parseGoFile(t, filepath.Join(root, "internal", "livecmd", "autostart.go"))
	if d, ok := findDurationConst(autostartFile, "startBudget"); !ok || d != 2*time.Second {
		t.Fatalf("startBudget in internal/livecmd/autostart.go = %v (found=%v), want 2s", d, ok)
	}

	_, wireFile := parseGoFile(t, filepath.Join(root, "internal", "wire", "client.go"))
	if d, ok := findDurationConst(wireFile, "dialBudget"); !ok || d != 2*time.Second {
		t.Fatalf("dialBudget in internal/wire/client.go = %v (found=%v), want 2s", d, ok)
	}

	_, budgetFile := parseGoFile(t, filepath.Join(root, "cmd", "znlive", "budget_test.go"))
	oneShotFn := findFunc(budgetFile, "", "TestOneShotBudgetEndsAStoppedDaemonCall")
	if oneShotFn == nil {
		t.Fatal("missing TestOneShotBudgetEndsAStoppedDaemonCall in cmd/znlive/budget_test.go")
	}
	explicitClear := false
	bareClaimsCall := false
	ast.Inspect(oneShotFn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if sel.Sel.Name == "zn" && hasStringLit(call, "claims") {
			bareClaimsCall = true
		}
		if sel.Sel.Name == "znEnv" && hasStringLit(call, "ZN_LIVE_CALL_BUDGET=") && hasStringLit(call, "claims") {
			explicitClear = true
		}
		return true
	})
	if bareClaimsCall {
		t.Fatal("TestOneShotBudgetEndsAStoppedDaemonCall must not use bare r.zn for claims")
	}
	if !explicitClear {
		t.Fatal("TestOneShotBudgetEndsAStoppedDaemonCall must call r.znEnv with ZN_LIVE_CALL_BUDGET= for claims")
	}

	runGoTest(t, root, "./cmd/znlive",
		"^(TestOneShotBudgetEndsAStoppedDaemonCall|TestBudgetIsSettableAndWaitIsExempt)$",
		[]string{
			"TestOneShotBudgetEndsAStoppedDaemonCall",
			"TestBudgetIsSettableAndWaitIsExempt",
		})
}
