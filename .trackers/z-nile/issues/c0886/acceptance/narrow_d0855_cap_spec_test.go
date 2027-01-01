package c0886_acceptance_test

// Black-box acceptance tests for c0886 (Narrow d0855 cap spec).
// Verifies that z-nile/tests/acceptance/d0855/reopen_epoch_test.go narrows
// round-N cap-refusal refutes in AC2..AC4 to non-fixed answers while leaving
// AC1 untouched and keeping all four d0855 acceptance tests green.

import (
	"bytes"
	"context"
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

func repoRoot(t *testing.T) string {
	t.Helper()
	for _, envKey := range []string{"C0886_TOP", "ZN_ROOT"} {
		if root := os.Getenv(envKey); root != "" {
			if _, err := os.Stat(filepath.Join(root, "z-nile", "projects.toml")); err == nil {
				return root
			}
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatalf("cannot locate repo root from %s", wd)
		}
	}
}

func targetSpecPath(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("C0886_SPEC_FILE"); p != "" {
		return p
	}
	return filepath.Join(repoRoot(t), "z-nile", "tests", "acceptance", "d0855", "reopen_epoch_test.go")
}

func collectStrings(node ast.Node, funcs map[string]*ast.FuncDecl, depth int) []string {
	if node == nil || depth > 2 {
		return nil
	}
	var out []string
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				if s, err := strconv.Unquote(x.Value); err == nil {
					out = append(out, s)
				}
			}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok {
				if fn, found := funcs[id.Name]; found {
					out = append(out, collectStrings(fn.Body, funcs, depth+1)...)
				}
			}
		}
		return true
	})
	return out
}

func isRefutePathExpr(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, "design-refute-") {
			found = true
			return false
		}
		return true
	})
	return found
}

func isNonFixedRefute(lits []string) bool {
	joined := strings.Join(lits, "\n")
	if strings.Contains(joined, "- F1: fixed") {
		return false
	}
	for _, kw := range []string{"refuted", "deferred", "dropped", "added", "- F1:"} {
		if strings.Contains(joined, kw) {
			return true
		}
	}
	return false
}

// AC1: AC2, AC3, and AC4 in reopen_epoch_test.go write non-fixed cap-refusal refutes
// (never "- F1: fixed"), while AC1 remains untouched.
func TestC0886AC1_CapRefutesNarrowedToNonFixed(t *testing.T) {
	t.Parallel()
	specPath := targetSpecPath(t)
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, specPath, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", specPath, err)
	}

	funcs := make(map[string]*ast.FuncDecl)
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil {
			funcs[fn.Name.Name] = fn
		}
	}

	ac1, ok := funcs["TestD0855AC1_ScopeReopenRebasesToRoundFourAndPrepares"]
	if !ok {
		t.Fatalf("%s: missing TestD0855AC1_ScopeReopenRebasesToRoundFourAndPrepares", specPath)
	}
	ac1CallsSeed := false
	ast.Inspect(ac1.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "seedThreeLegacyReviews" {
			ac1CallsSeed = true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "write" && len(call.Args) >= 2 && isRefutePathExpr(call.Args[0]) {
			t.Errorf("AC1 must remain unchanged, but writes a design-refute file directly")
		}
		return true
	})
	if !ac1CallsSeed {
		t.Errorf("AC1 must keep its seedThreeLegacyReviews setup unchanged")
	}

	for _, name := range []string{
		"TestD0855AC2_UnreopenedTicketStopsAtRoundThree",
		"TestD0855AC3_EpochPinnedAndSecondReopenRebases",
		"TestD0855AC4_ReworkEpochPinnedAndC0161Strict",
	} {
		fn, ok := funcs[name]
		if !ok {
			t.Fatalf("%s: missing %s", specPath, name)
		}
		refuteWrites := 0
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "write" || len(call.Args) < 2 {
				return true
			}
			if !isRefutePathExpr(call.Args[0]) {
				return true
			}
			refuteWrites++
			lits := collectStrings(call.Args[1], funcs, 0)
			if !isNonFixedRefute(lits) {
				t.Errorf("%s: design-refute write must use a non-fixed refute (not '- F1: fixed'), got literals %q", name, lits)
			}
			return true
		})
		if refuteWrites == 0 {
			t.Errorf("%s: expected an explicit non-fixed design-refute write for its cap-refusal fixture, found none", name)
		}
	}
}

// AC2: reopen_epoch_test.go is gofmt-clean and all four TestD0855AC1..AC4 cases pass.
func TestC0886AC2_D0855AcceptanceSuitePasses(t *testing.T) {
	t.Parallel()
	specPath := targetSpecPath(t)
	root := repoRoot(t)

	fmtCmd := exec.Command("gofmt", "-l", specPath)
	fmtOut, err := fmtCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gofmt -l %s: %v: %s", specPath, err, fmtOut)
	}
	if strings.TrimSpace(string(fmtOut)) != "" {
		t.Fatalf("gofmt needed on %s: %s", specPath, strings.TrimSpace(string(fmtOut)))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-timeout", "120s", "-run", "^TestD0855AC[1-4]_", specPath)
	cmd.Dir = filepath.Join(root, "z-nile", "go")
	cmd.Env = append(os.Environ(),
		"GOTELEMETRY=off",
		"GOTOOLCHAIN=local",
		"D0855_TOP="+root,
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("go test %s failed: %v\n%s", specPath, err, out.String())
	}
	text := out.String()
	for _, tc := range []string{
		"--- PASS: TestD0855AC1_ScopeReopenRebasesToRoundFourAndPrepares",
		"--- PASS: TestD0855AC2_UnreopenedTicketStopsAtRoundThree",
		"--- PASS: TestD0855AC3_EpochPinnedAndSecondReopenRebases",
		"--- PASS: TestD0855AC4_ReworkEpochPinnedAndC0161Strict",
	} {
		if !strings.Contains(text, tc) {
			t.Errorf("missing expected pass line %q in go test output:\n%s", tc, text)
		}
	}
	if strings.Contains(text, "--- FAIL:") || strings.Contains(text, "--- SKIP:") {
		t.Fatalf("unexpected FAIL or SKIP in d0855 output:\n%s", text)
	}
}
