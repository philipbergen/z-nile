// f0670 AC3: non-goal scope fence (no VCS backend interface, contract suite, in-memory fake backend, or packfile reader
// added in the branch diff), gobudget default budget unchanged at 90s, and stdlib-only go.mod.
package f0670

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var forbiddenPathRe = regexp.MustCompile(`(?i)(^|[^a-z0-9])(vcs|fakebackend|inmemory|packfile)([^a-z0-9]|$)`)

func ac3Top(t *testing.T) string {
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

func ac3Base(t *testing.T, top string) string {
	t.Helper()
	if base := os.Getenv("F0670_BASE"); base != "" {
		return base
	}
	cmd := exec.Command("git", "-C", top, "merge-base", "origin/main", "HEAD")
	if out, err := cmd.Output(); err == nil {
		if sha := strings.TrimSpace(string(out)); sha != "" {
			return sha
		}
	}
	out, err := exec.Command("git", "-C", top, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func ac3HasDefault90sBudget(t *testing.T, path string) bool {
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

func TestF0670AC3_ScopeFenceAndHygiene(t *testing.T) {
	t.Parallel()
	top := ac3Top(t)
	base := ac3Base(t, top)

	// 1. No VCS backend interface/fake/in-memory/packfile files added in the diff against base.
	out, err := exec.Command("git", "-C", top, "diff", "--name-only", "--diff-filter=A", base+"...HEAD", "--", "z-nile/go").Output()
	if err != nil {
		t.Fatalf("git diff --name-only %s...HEAD: %v", base, err)
	}
	var forbidden []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		for _, seg := range strings.Split(line, "/") {
			if forbiddenPathRe.MatchString(seg) {
				forbidden = append(forbidden, line)
				break
			}
		}
	}
	sort.Strings(forbidden)
	if len(forbidden) > 0 {
		t.Errorf("non-goal VCS/fake/packfile paths added in z-nile/go: %s", strings.Join(forbidden, ", "))
	}

	// 2. gobudget's default --budget remains 90s.
	gobudgetMain := filepath.Join(top, "z-nile", "go", "cmd", "gobudget", "main.go")
	if !ac3HasDefault90sBudget(t, gobudgetMain) {
		t.Errorf("%s no longer defaults --budget to 90*time.Second", gobudgetMain)
	}

	// 3. go.mod remains standard-library only (no require directives).
	goModPath := filepath.Join(top, "z-nile", "go", "go.mod")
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
}
