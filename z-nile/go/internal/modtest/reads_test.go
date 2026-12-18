package modtest

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"znile/internal/goaffected"
)

// site is one place where a test may read outside its package.
type site struct {
	line int
	kind byte   // 'a' a ".." literal in a path call, 'b' a build of another package, 'c' a walk-up start
	pkg  string // kind b: the module folder built
	what string // the call, for the message
}

// TestOutsideReadsAreWatched (f0615 R3b) keeps goaffected's tables complete. In every _test.go file outside testdata,
// a site is (a) a call to filepath.Abs, os.ReadFile, os.Open, os.Stat, os.Lstat, os.ReadDir, filepath.Join or path.Join
// with a string-literal argument that is ".." or starts with "../" (except a Join whose first argument is not a literal
// and that has fewer than three ".." literals in a row: a fixture climbing out of its own temp folder); (b) an
// exec.Command or exec.CommandContext call with a literal argument "./cmd/<x>" or "./internal/<x>"; or (c) a call to
// os.Getwd, filepath.Abs or runtime.Caller, or an exec call with a literal "--show-toplevel" (the ways a helper finds
// the checkout and walks up to it). A site of kind (a) or (c) needs a comment `// affected: <list>` on its line or the
// line above: repository-relative prefixes, each a goaffected.WatchedScripts() row that lists the file's package;
// `module (<folder> <TestName>)`, naming a test of a goaffected.AlwaysOn() package; or `local (<why>)`. A site of kind
// (b) needs goaffected.RuntimeEdges()[<x>] to list the file's package.
func TestOutsideReadsAreWatched(t *testing.T) {
	t.Parallel()
	m := testFiles(t)
	rows := map[string][]string{}
	for _, ws := range goaffected.WatchedScripts() {
		rows[ws.Prefix] = append(rows[ws.Prefix], ws.Packages...)
	}
	for _, rel := range m.sortedFiles() {
		f := m.files[rel]
		pkg := pkgOf(rel)
		comments := commentLines(m.fset, f)
		for _, s := range sites(m.fset, f) {
			where := rel + ":" + strconv.Itoa(s.line)
			if s.kind == 'b' {
				if s.pkg != pkg && !slices.Contains(goaffected.RuntimeEdges()[s.pkg], pkg) {
					t.Errorf("%s: %s builds %s at test time, but goaffected.RuntimeEdges()[%q] does not list %s", where, s.what, s.pkg, s.pkg, pkg)
				}
				continue
			}
			list, found := "", false
			for _, line := range []int{s.line, s.line - 1} {
				for _, c := range comments[line] {
					if l, ok := directive(c, "affected"); ok {
						list, found = l, true
					}
				}
				if found {
					break
				}
			}
			if !found {
				t.Errorf("%s: %s may read outside %s; say what covers it in a \"// affected: <list>\" comment on its line or the line above (a goaffected.WatchedScripts() prefix that lists %s, module (<folder> <TestName>), or local (<why>))", where, s.what, pkg, pkg)
				continue
			}
			if why := checkAffected(m, list, pkg, rows); why != "" {
				t.Errorf("%s: %s: the \"// affected: %s\" comment %s", where, s.what, list, why)
			}
		}
	}
}

// checkAffected returns why an affected list does not cover a read from package pkg ("" when it does).
func checkAffected(m module, list, pkg string, rows map[string][]string) string {
	if why, ok := wrapped(list, "local"); ok {
		if why == "" {
			return "gives no reason inside local (...)"
		}
		return ""
	}
	if inner, ok := wrapped(list, "module"); ok {
		f := strings.Fields(inner)
		if len(f) != 2 {
			return "must read module (<folder> <TestName>)"
		}
		if !slices.Contains(goaffected.AlwaysOn(), f[0]) {
			return "names " + f[0] + ", which is not an always-run package (goaffected.AlwaysOn())"
		}
		if !definesTest(m, f[0], f[1]) {
			return "names " + f[1] + ", which is no test of " + f[0]
		}
		return ""
	}
	for _, p := range strings.Split(list, ",") {
		p = strings.TrimSpace(p)
		pkgs, ok := rows[p]
		if !ok {
			return "names " + p + ", which is no goaffected.WatchedScripts() row"
		}
		if !slices.Contains(pkgs, pkg) {
			return "names the row " + p + ", which does not list " + pkg
		}
	}
	return ""
}

// wrapped reads "<word> (<inner>)" and returns the trimmed inner text.
func wrapped(list, word string) (string, bool) {
	rest, ok := strings.CutPrefix(list, word)
	if !ok {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "(") || !strings.HasSuffix(rest, ")") {
		return "", false
	}
	return strings.TrimSpace(rest[1 : len(rest)-1]), true
}

// definesTest reports whether a test file of the module folder pkg defines the test name.
func definesTest(m module, pkg, name string) bool {
	for rel, f := range m.files {
		if pkgOf(rel) != pkg {
			continue
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && isTestFunc(fn) && fn.Name.Name == name {
				return true
			}
		}
	}
	return false
}

// sites lists the outside-read sites of f.
func sites(fset *token.FileSet, f *ast.File) []site {
	names := map[string]string{} // the file's name for each import of interest -> its path
	for _, ip := range []string{"os", "path", "path/filepath", "os/exec", "runtime"} {
		if n := importName(f, ip); n != "" && n != "_" {
			names[n] = ip
		}
	}
	var out []site
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || names[id.Name] == "" {
			return true
		}
		fn := names[id.Name] + "." + sel.Sel.Name
		line := fset.Position(call.Pos()).Line
		what := id.Name + "." + sel.Sel.Name
		switch fn {
		case "os.Getwd", "runtime.Caller":
			out = append(out, site{line: line, kind: 'c', what: what})
			return true
		case "path/filepath.Abs":
			out = append(out, site{line: line, kind: 'c', what: what})
			return true
		case "os/exec.Command", "os/exec.CommandContext":
			for _, a := range call.Args {
				s, ok := literal(a)
				if !ok {
					continue
				}
				if s == "--show-toplevel" {
					out = append(out, site{line: line, kind: 'c', what: what + " --show-toplevel"})
				}
				for _, root := range []string{"./cmd/", "./internal/"} {
					if rest, ok := strings.CutPrefix(s, root); ok && rest != "" {
						out = append(out, site{line: line, kind: 'b', pkg: strings.TrimSuffix(strings.TrimPrefix(s, "./"), "/"), what: what + " " + s})
					}
				}
			}
			return true
		case "os.ReadFile", "os.Open", "os.Stat", "os.Lstat", "os.ReadDir":
			if climbs(call.Args) > 0 {
				out = append(out, site{line: line, kind: 'a', what: what})
			}
			return true
		case "path/filepath.Join", "path.Join":
			n := climbs(call.Args)
			if n == 0 {
				return true
			}
			if _, first := literal(call.Args[0]); !first && n < 3 {
				return true // a fixture climbing out of its own folder
			}
			out = append(out, site{line: line, kind: 'a', what: what})
			return true
		}
		return true
	})
	return out
}

// climbs is the longest run of consecutive string-literal arguments that are ".." or start with "../" (0 when none is).
func climbs(args []ast.Expr) int {
	best, run := 0, 0
	for _, a := range args {
		s, ok := literal(a)
		if ok && (s == ".." || strings.HasPrefix(s, "../")) {
			run++
			best = max(best, run)
			continue
		}
		run = 0
	}
	return best
}

// literal is the value of a string literal.
func literal(e ast.Expr) (string, bool) {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(bl.Value)
	return s, err == nil
}
