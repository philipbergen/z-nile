// c0644 AC1: structural checks over z-nile/go/internal/porttest and its promoted copy z-nile/tests/acceptance/c0594.
// Verifies byte-identity of the three test files, standard-library-only imports (preserving d0634 Darwin real-git
// resolution inline), template sync.Once and TestMain cleanup, OS copy dispatch (darwin clonefileat, Linux reflink,
// cp -Rp fallback), measured golden semaphore, f0615 parallel/serial and outside-read annotations, c0633 anchors,
// and unchanged goldens and scope.
package c0644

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
)

var portTestFiles = []string{
	"port_golden_test.go",
	"port_cases_test.go",
	"port_cases_run_test.go",
}

func repoTop(t *testing.T) string {
	t.Helper()
	top := os.Getenv("C0644_TOP")
	if top == "" {
		t.Fatal("C0644_TOP is not set: run this file through c0644's check.sh")
	}
	return top
}

func modPortDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoTop(t), "z-nile", "go", "internal", "porttest")
}

func promotedPortDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoTop(t), "z-nile", "tests", "acceptance", "c0594")
}

func parsePortFiles(t *testing.T) (*token.FileSet, map[string]*ast.File, map[string]string) {
	t.Helper()
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	raw := map[string]string{}
	dir := modPortDir(t)
	for _, name := range portTestFiles {
		path := filepath.Join(dir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		f, err := parser.ParseFile(fset, path, b, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		files[name] = f
		raw[name] = string(b)
	}
	return fset, files, raw
}

func funcNamed(files map[string]*ast.File, name string) *ast.FuncDecl {
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
				return fn
			}
		}
	}
	return nil
}

func callsParallel(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	for _, st := range body.List {
		es, ok := st.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			continue
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parallel" {
			return true
		}
	}
	return false
}

func hasSerialReason(cg *ast.CommentGroup) bool {
	if cg == nil {
		return false
	}
	for _, c := range cg.List {
		line := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if rest, ok := strings.CutPrefix(line, "serial:"); ok && strings.TrimSpace(rest) != "" {
			return true
		}
	}
	return false
}

func commentEndingOnLine(fset *token.FileSet, f *ast.File, wantLine int) *ast.CommentGroup {
	for _, cg := range f.Comments {
		if fset.Position(cg.End()).Line == wantLine {
			return cg
		}
	}
	return nil
}

func affectedOnLineOrAbove(fset *token.FileSet, f *ast.File, callLine int) (string, bool) {
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			ln := fset.Position(c.Pos()).Line
			if ln != callLine && ln != callLine-1 {
				continue
			}
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if rest, ok := strings.CutPrefix(text, "affected:"); ok {
				return strings.TrimSpace(rest), true
			}
		}
	}
	return "", false
}

func TestC0644CopiesIdenticalAndStdlibOnly(t *testing.T) {
	modDir := modPortDir(t)
	promDir := promotedPortDir(t)

	for _, name := range portTestFiles {
		modBytes, err := os.ReadFile(filepath.Join(modDir, name))
		if err != nil {
			t.Fatalf("read module %s: %v", name, err)
		}
		promBytes, err := os.ReadFile(filepath.Join(promDir, name))
		if err != nil {
			t.Fatalf("read promoted %s: %v", name, err)
		}
		if !bytes.Equal(modBytes, promBytes) {
			t.Errorf("internal/porttest/%s differs from z-nile/tests/acceptance/c0594/%s: both copies must be byte-for-byte identical", name, name)
		}
	}

	_, files, raw := parsePortFiles(t)
	for _, name := range portTestFiles {
		f := files[name]
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Errorf("%s: bad import %s: %v", name, imp.Path.Value, err)
				continue
			}
			first, _, _ := strings.Cut(p, "/")
			if strings.HasPrefix(p, "znile/") || strings.Contains(first, ".") {
				t.Errorf("%s imports non-stdlib package %q: porttest files must be standard library only so both copies run standalone", name, p)
			}
		}
	}

	goldenSrc := raw["port_golden_test.go"]
	if n := strings.Count(goldenSrc, "sync.Once"); n < 2 {
		t.Errorf("port_golden_test.go has %d sync.Once occurrence(s), want at least 2 (portBuild and the fixture template)", n)
	}
	if !strings.Contains(goldenSrc, "portTplOnce") {
		t.Errorf("port_golden_test.go must place its once-built fixture template behind portTplOnce")
	}

	mainFn := funcNamed(files, "TestMain")
	if mainFn == nil {
		t.Fatal("port_golden_test.go is missing TestMain")
	}
	mainHasTplClean := false
	ast.Inspect(mainFn.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "portTplDir" {
			mainHasTplClean = true
		}
		return true
	})
	if !mainHasTplClean {
		t.Errorf("TestMain must remove portTplDir when the test binary exits")
	}

	for _, want := range []string{"clonefileat", "--reflink=auto", `"-Rp"`, "libxcselect.dylib", "CommandLineTools"} {
		if !strings.Contains(goldenSrc, want) {
			t.Errorf("port_golden_test.go is missing %q (required for OS template copy or inline d0634 Darwin real-git resolution)", want)
		}
	}

	// Verify TestPortGolden's semaphore uses one of the four Solution forms.
	legalSem := []string{
		"make(chan struct{}, max(2, runtime.NumCPU()))",
		"make(chan struct{}, max(2, runtime.NumCPU()/2))",
		"make(chan struct{}, max(2, 2*runtime.NumCPU()))",
		"make(chan struct{}, max(2, min(8, runtime.NumCPU()/2)))",
	}
	semOK := false
	for _, form := range legalSem {
		if strings.Contains(goldenSrc, form) {
			semOK = true
			break
		}
	}
	if !semOK {
		t.Errorf("TestPortGolden semaphore must be one of the four measured forms (%s)", strings.Join(legalSem, " | "))
	}

	// Preserve c0633's two exact anchor lines so c0633 and c0644 land cleanly in either order.
	a1 := "// goldenName is the file of a case's golden."
	a2 := "\t\t\tgot := f.text()"
	if n := strings.Count(goldenSrc, a1); n != 1 {
		t.Errorf("port_golden_test.go must hold %q once (got %d) for c0633 compatibility", a1, n)
	}
	if n := strings.Count(goldenSrc, a2); n != 1 {
		t.Errorf("port_golden_test.go must hold %q once (got %d) for c0633 compatibility", a2, n)
	}
	if strings.Index(goldenSrc, a2) < strings.Index(goldenSrc, a1) {
		t.Errorf("port_golden_test.go must keep %q after %q for c0633 compatibility", a2, a1)
	}
}

func TestC0644ParallelAndSerialAnnotations(t *testing.T) {
	fset, files, _ := parsePortFiles(t)

	// f0615 TestEveryTestIsParallelOrSaysWhy rule across all three porttest files.
	for _, name := range portTestFiles {
		f := files[name]
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			if strings.HasPrefix(fn.Name.Name, "Test") && fn.Name.Name != "TestMain" {
				if !callsParallel(fn.Body) && !hasSerialReason(fn.Doc) {
					t.Errorf("%s: %s neither calls t.Parallel() nor carries a \"// serial: <reason>\" doc line", name, fn.Name.Name)
				}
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
				lit, isLit := call.Args[1].(*ast.FuncLit)
				if isLit && callsParallel(lit.Body) {
					return true
				}
				callLine := fset.Position(call.Pos()).Line
				if hasSerialReason(commentEndingOnLine(fset, f, callLine-1)) {
					return true
				}
				t.Errorf("%s:%d: %s subtest neither calls t.Parallel() nor has a \"// serial: <reason>\" line just above it", name, callLine, fn.Name.Name)
				return true
			})
		}
	}

	// Explicit Solution requirements: all three top-level tests call t.Parallel(), and TestPortHostRefusal has parallel subtests.
	for _, testName := range []string{"TestPortGolden", "TestPortBothForms", "TestPortHostRefusal"} {
		fn := funcNamed(files, testName)
		if fn == nil {
			t.Errorf("missing %s", testName)
			continue
		}
		if !callsParallel(fn.Body) {
			t.Errorf("%s must call t.Parallel()", testName)
		}
	}

	if fn := funcNamed(files, "TestPortHostRefusal"); fn != nil {
		hasParallelSub := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Run" {
				return true
			}
			if lit, ok := call.Args[1].(*ast.FuncLit); ok && callsParallel(lit.Body) {
				hasParallelSub = true
			}
			return true
		})
		if !hasParallelSub {
			t.Errorf("TestPortHostRefusal must run each command as a parallel t.Run subtest")
		}
	}
}

func TestC0644OutsideReadAnnotations(t *testing.T) {
	fset, files, _ := parsePortFiles(t)

	// Rows of f0615's WatchedScripts table that list internal/porttest and survive c0524 (z-nile/engine is deleted).
	validRows := map[string]bool{
		"zn":               true,
		"z-nile/lib":       true,
		"z-nile/bin":       true,
		"z-nile/vendor":    true,
		"z-nile/templates": true,
	}

	validateAffected := func(file string, line int, list string) {
		if list == "" {
			t.Errorf("%s:%d: empty // affected: comment", file, line)
			return
		}
		if strings.HasPrefix(list, "local (") && strings.HasSuffix(list, ")") {
			if strings.TrimSpace(list[len("local ("):len(list)-1]) == "" {
				t.Errorf("%s:%d: empty local (...) reason in // affected:", file, line)
			}
			return
		}
		if strings.HasPrefix(list, "module (") && strings.HasSuffix(list, ")") {
			fields := strings.Fields(list[len("module (") : len(list)-1])
			if len(fields) != 2 {
				t.Errorf("%s:%d: invalid module (...) form in // affected: %q", file, line, list)
			}
			return
		}
		parts := strings.Split(list, ",")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if !validRows[p] {
				t.Errorf("%s:%d: // affected: prefix %q is not a post-c0524 f0615 WatchedScripts row for internal/porttest", file, line, p)
			}
		}
	}

	pathFuncs := map[string]bool{
		"filepath.Abs":  true,
		"os.ReadFile":   true,
		"os.Open":       true,
		"os.Stat":       true,
		"os.Lstat":      true,
		"os.ReadDir":    true,
		"filepath.Join": true,
		"path.Join":     true,
	}
	walkFuncs := map[string]bool{
		"os.Getwd":       true,
		"filepath.Abs":   true,
		"runtime.Caller": true,
	}

	for _, name := range portTestFiles {
		f := files[name]
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			qname := pkg.Name + "." + sel.Sel.Name
			line := fset.Position(call.Pos()).Line

			needsAffected := false
			if walkFuncs[qname] {
				needsAffected = true
			}
			if qname == "exec.Command" || qname == "exec.CommandContext" {
				for _, arg := range call.Args {
					if bl, ok := arg.(*ast.BasicLit); ok && bl.Kind == token.STRING {
						if s, err := strconv.Unquote(bl.Value); err == nil && s == "--show-toplevel" {
							needsAffected = true
						}
					}
				}
			}
			if pathFuncs[qname] {
				isJoin := qname == "filepath.Join" || qname == "path.Join"
				firstIsLit := false
				if len(call.Args) > 0 {
					_, firstIsLit = call.Args[0].(*ast.BasicLit)
				}
				dotDotsInRow := 0
				maxDotDots := 0
				hasOutsideLit := false
				for _, arg := range call.Args {
					if bl, ok := arg.(*ast.BasicLit); ok && bl.Kind == token.STRING {
						if s, err := strconv.Unquote(bl.Value); err == nil {
							if s == ".." {
								dotDotsInRow++
								if dotDotsInRow > maxDotDots {
									maxDotDots = dotDotsInRow
								}
								hasOutsideLit = true
							} else {
								dotDotsInRow = 0
								if strings.HasPrefix(s, "../") {
									hasOutsideLit = true
								}
							}
						}
					} else {
						dotDotsInRow = 0
					}
				}
				if hasOutsideLit && !(isJoin && !firstIsLit && maxDotDots < 3) {
					needsAffected = true
				}
			}

			if needsAffected {
				list, ok := affectedOnLineOrAbove(fset, f, line)
				if !ok {
					t.Errorf("%s:%d: %s requires a // affected: <list> comment on its line or the line above", name, line, qname)
				} else {
					validateAffected(name, line, list)
				}
			}
			return true
		})
	}

	// Ensure portTop (and portHome, when present) actually contains an annotated os.Getwd call.
	for _, fnName := range []string{"portTop", "portHome"} {
		fn := funcNamed(files, fnName)
		if fn == nil {
			if fnName == "portTop" {
				t.Errorf("missing portTop in port_golden_test.go")
			}
			continue
		}
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Getwd" {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" {
					found = true
					line := fset.Position(call.Pos()).Line
					if _, ok := affectedOnLineOrAbove(fset, files["port_golden_test.go"], line); !ok {
						t.Errorf("%s:%d: os.Getwd() must carry a // affected: comment", fnName, line)
					}
				}
			}
			return true
		})
		if !found {
			t.Errorf("%s has no os.Getwd() call", fnName)
		}
	}
}

func TestC0644GoldensAndScopeUnchanged(t *testing.T) {
	modGoldDir := filepath.Join(modPortDir(t), "testdata", "port")
	promDir := promotedPortDir(t)

	modEntries, err := os.ReadDir(modGoldDir)
	if err != nil {
		t.Fatalf("read %s: %v", modGoldDir, err)
	}
	modGoldens := map[string]bool{}
	for _, e := range modEntries {
		if strings.HasPrefix(e.Name(), "golden-") && strings.HasSuffix(e.Name(), ".txt") {
			modGoldens[e.Name()] = true
		}
	}
	if len(modGoldens) < 74 {
		t.Fatalf("expected at least 74 goldens in %s, got %d", modGoldDir, len(modGoldens))
	}

	promEntries, err := os.ReadDir(promDir)
	if err != nil {
		t.Fatalf("read %s: %v", promDir, err)
	}
	promGoldens := map[string]bool{}
	for _, e := range promEntries {
		if strings.HasPrefix(e.Name(), "golden-") && strings.HasSuffix(e.Name(), ".txt") {
			promGoldens[e.Name()] = true
		}
	}
	if len(promGoldens) != len(modGoldens) {
		t.Errorf("golden count mismatch: testdata/port has %d, tests/acceptance/c0594 has %d", len(modGoldens), len(promGoldens))
	}
	for name := range modGoldens {
		a, err := os.ReadFile(filepath.Join(modGoldDir, name))
		if err != nil {
			t.Errorf("read %s: %v", name, err)
			continue
		}
		b, err := os.ReadFile(filepath.Join(promDir, name))
		if err != nil {
			t.Errorf("read promoted %s: %v", name, err)
			continue
		}
		if !bytes.Equal(a, b) {
			t.Errorf("golden %s differs between testdata/port and tests/acceptance/c0594", name)
		}
	}

	if os.Getenv("C0644_SEQUESTERED") != "1" {
		return
	}
	top := repoTop(t)
	baseCmd := exec.Command("git", "-C", top, "merge-base", "HEAD", "origin/main")
	baseOut, err := baseCmd.Output()
	if err != nil {
		t.Fatalf("git merge-base HEAD origin/main: %v", err)
	}
	base := strings.TrimSpace(string(baseOut))
	diffCmd := exec.Command("git", "-C", top, "diff", "--name-only", base, "--", "z-nile/go", "z-nile/tests/acceptance/c0594")
	diffOut, err := diffCmd.Output()
	if err != nil {
		t.Fatalf("git diff --name-only: %v", err)
	}
	allowed := map[string]bool{
		"z-nile/go/internal/porttest/port_golden_test.go":      true,
		"z-nile/go/internal/porttest/port_cases_test.go":       true,
		"z-nile/go/internal/porttest/port_cases_run_test.go":   true,
		"z-nile/tests/acceptance/c0594/port_golden_test.go":    true,
		"z-nile/tests/acceptance/c0594/port_cases_test.go":     true,
		"z-nile/tests/acceptance/c0594/port_cases_run_test.go": true,
	}
	for _, line := range strings.Split(strings.TrimSpace(string(diffOut)), "\n") {
		if line == "" {
			continue
		}
		if !allowed[line] {
			t.Errorf("c0644 must not change %s (only the three porttest .go files in both folders may change; every golden and product file stays untouched)", line)
		}
	}
}
