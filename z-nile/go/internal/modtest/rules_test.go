package modtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// module is the parsed test files of the module, read once per test binary.
type module struct {
	root  string               // the module's folder
	fset  *token.FileSet       // positions of every parsed file
	files map[string]*ast.File // module-relative slash path -> parsed _test.go file (outside testdata)
	err   error
}

var (
	parsed     module
	parsedOnce sync.Once
)

// testFiles parses every _test.go file of the module outside testdata (and outside folders starting with "." or "_"),
// keyed by its module-relative slash path.
func testFiles(t *testing.T) module {
	t.Helper()
	parsedOnce.Do(func() {
		root, err := filepath.Abs("../..") // affected: local (the module this package checks; internal/modtest is always run)
		if err != nil {
			parsed.err = err
			return
		}
		parsed = module{root: root, fset: token.NewFileSet(), files: map[string]*ast.File{}}
		parsed.err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(p, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(parsed.fset, p, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			parsed.files[filepath.ToSlash(rel)] = f
			return nil
		})
	})
	if parsed.err != nil {
		t.Fatalf("parse the module's test files: %v", parsed.err)
	}
	return parsed
}

// sortedFiles is the module's test files in path order.
func (m module) sortedFiles() []string {
	out := make([]string, 0, len(m.files))
	for rel := range m.files {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

// pkgOf is the module-relative folder of a module-relative file.
func pkgOf(rel string) string {
	if d := path.Dir(rel); d != "." {
		return d
	}
	return ""
}

// commentLines maps each line of f to the text of the comments that start on it.
func commentLines(fset *token.FileSet, f *ast.File) map[int][]string {
	out := map[int][]string{}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			line := fset.Position(c.Slash).Line
			out[line] = append(out[line], c.Text)
		}
	}
	return out
}

// directive returns the text after "// <name>:" in a comment, trimmed, and whether the comment is that directive.
func directive(comment, name string) (string, bool) {
	text := strings.TrimSpace(strings.TrimPrefix(comment, "//"))
	rest, ok := strings.CutPrefix(text, name+":")
	if !ok {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// hasSerialReason reports whether any of the comments is a "// serial: <reason>" line with a non-empty reason.
func hasSerialReason(comments []string) bool {
	for _, c := range comments {
		for _, l := range strings.Split(c, "\n") {
			if r, ok := directive(strings.TrimSpace(l), "serial"); ok && r != "" {
				return true
			}
		}
	}
	return false
}

// callsParallel reports whether body has a top-level statement <x>.Parallel().
func callsParallel(body *ast.BlockStmt) bool {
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

// isTestFunc reports whether fn is a top-level `func TestXxx(t *testing.T)` other than TestMain.
func isTestFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Name.Name == "TestMain" || !strings.HasPrefix(fn.Name.Name, "Test") {
		return false
	}
	if rest := fn.Name.Name[len("Test"):]; rest != "" && !(rest[0] < 'a' || rest[0] > 'z') {
		return false // TestxYz is not a test
	}
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 || len(fn.Type.Params.List[0].Names) > 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

// TestEveryTestIsParallelOrSaysWhy (f0615 R8): every top-level test of the module calls t.Parallel() at the top of its
// body or carries a "// serial: <reason>" line in its doc comment, and every t.Run(name, fn) call has a function literal
// that calls t.Parallel() at its top, or a "// serial: <reason>" comment ending on the line just above it.
func TestEveryTestIsParallelOrSaysWhy(t *testing.T) {
	t.Parallel()
	m := testFiles(t)
	var errs []string
	for _, rel := range m.sortedFiles() {
		f := m.files[rel]
		byEnd := map[int][]string{} // the line each comment group ends on -> its comments
		for _, cg := range f.Comments {
			line := m.fset.Position(cg.End()).Line
			for _, c := range cg.List {
				byEnd[line] = append(byEnd[line], c.Text)
			}
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTestFunc(fn) {
				continue
			}
			var doc []string
			if fn.Doc != nil {
				for _, c := range fn.Doc.List {
					doc = append(doc, c.Text)
				}
			}
			if !callsParallel(fn.Body) && !hasSerialReason(doc) {
				errs = append(errs, rel+": "+fn.Name.Name+` neither calls t.Parallel() nor carries a "// serial: <reason>" line`)
			}
			if fn.Body == nil {
				continue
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
				line := m.fset.Position(call.Pos()).Line
				if hasSerialReason(byEnd[line-1]) {
					return true
				}
				if lit, ok := call.Args[1].(*ast.FuncLit); ok && callsParallel(lit.Body) {
					return true
				}
				name := "?"
				if s := exprText(m.fset, call.Args[0]); s != "" {
					name = s
				}
				errs = append(errs, rel+":"+strconv.Itoa(line)+": "+fn.Name.Name+"'s subtest "+name+` neither calls t.Parallel() nor has a "// serial: <reason>" line just above it`)
				return true
			})
		}
	}
	for _, e := range errs {
		t.Error(e)
	}
}

// exprText is the source text of a short expression (a subtest's name as written).
func exprText(fset *token.FileSet, e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x.Value
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if s := exprText(fset, x.X); s != "" {
			return s + "." + x.Sel.Name
		}
	case *ast.CallExpr:
		if s := exprText(fset, x.Fun); s != "" {
			return s + "(...)"
		}
	case *ast.BinaryExpr:
		return exprText(fset, x.X) + " " + x.Op.String() + " " + exprText(fset, x.Y)
	case *ast.IndexExpr:
		return exprText(fset, x.X) + "[...]"
	}
	return ""
}

// TestTemplateUsersCleanUp (f0615 R9b): every package whose test files call gittest.Template has a TestMain that calls
// gittest.CleanTemplates, so the templates its test binary builds go when it ends.
func TestTemplateUsersCleanUp(t *testing.T) {
	t.Parallel()
	m := testFiles(t)
	uses, cleans := map[string]bool{}, map[string]bool{}
	for _, rel := range m.sortedFiles() {
		f := m.files[rel]
		pkg := pkgOf(rel)
		gittest := importName(f, "znile/internal/gittest")
		inGittest := pkg == "internal/gittest"
		ast.Inspect(f, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "TestMain" && fn.Body != nil {
				ast.Inspect(fn.Body, func(x ast.Node) bool {
					if call, ok := x.(*ast.CallExpr); ok && isCallTo(call.Fun, gittest, "CleanTemplates", inGittest) {
						cleans[pkg] = true
					}
					return true
				})
			}
			if call, ok := n.(*ast.CallExpr); ok && isCallTo(call.Fun, gittest, "Template", inGittest) {
				uses[pkg] = true
			}
			return true
		})
	}
	var errs []string
	for pkg := range uses {
		if !cleans[pkg] {
			errs = append(errs, pkg+": calls gittest.Template but has no TestMain that calls gittest.CleanTemplates")
		}
	}
	sort.Strings(errs)
	for _, e := range errs {
		t.Error(e)
	}
}

// isCallTo reports whether fun is <pkg>.<name> (pkg being the file's name for the import), or the bare name inside the
// package itself.
func isCallTo(fun ast.Expr, pkg, name string, inside bool) bool {
	switch x := fun.(type) {
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		return ok && pkg != "" && id.Name == pkg && x.Sel.Name == name
	case *ast.Ident:
		return inside && x.Name == name
	}
	return false
}

// importName is the name f uses for the import path ip ("" when f does not import it).
func importName(f *ast.File, ip string) string {
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p != ip {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return path.Base(p)
	}
	return ""
}
