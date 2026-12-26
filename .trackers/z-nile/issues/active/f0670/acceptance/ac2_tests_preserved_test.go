// f0670 AC2: no test function in the five targeted packages (cmd/zn, internal/cmd/dispatch, internal/host,
// internal/cmd/done, internal/cmd/proofcache) is removed or newly placed behind a build tag compared to the merge base.
package f0670

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var ac2Packages = []string{
	"cmd/zn",
	"internal/cmd/dispatch",
	"internal/host",
	"internal/cmd/done",
	"internal/cmd/proofcache",
}

func ac2Top(t *testing.T) string {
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

func ac2Base(t *testing.T, top string) string {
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

// ac2HasBuildConstraint reports whether f has a //go:build or // +build directive in its header comments.
func ac2HasBuildConstraint(f *ast.File, fset *token.FileSet) bool {
	pkgLine := fset.Position(f.Package).Line
	for _, cg := range f.Comments {
		if fset.Position(cg.End()).Line >= pkgLine {
			continue
		}
		for _, c := range cg.List {
			txt := strings.TrimSpace(c.Text)
			if strings.HasPrefix(txt, "//go:build ") || strings.HasPrefix(txt, "// +build ") || strings.HasPrefix(txt, "//+build ") {
				return true
			}
		}
	}
	return false
}

// ac2ScanDir parses every *_test.go file directly inside dir and returns declared Test function names and files with build constraints.
func ac2ScanDir(t *testing.T, dir string) (tests map[string]bool, tagged map[string]bool) {
	t.Helper()
	tests = map[string]bool{}
	tagged = map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, full, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", full, err)
		}
		if ac2HasBuildConstraint(f, fset) {
			tagged[e.Name()] = true
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			rest := fn.Name.Name[len("Test"):]
			if rest != "" && rest[0] >= 'a' && rest[0] <= 'z' {
				continue
			}
			tests[fn.Name.Name] = true
		}
	}
	return tests, tagged
}

// ac2ScanGitRev reads *_test.go files for pkg at base commit using git ls-tree / git show.
func ac2ScanGitRev(t *testing.T, top, base, pkg string) (tests map[string]bool, tagged map[string]bool) {
	t.Helper()
	tests = map[string]bool{}
	tagged = map[string]bool{}
	treePath := "z-nile/go/" + pkg
	cmd := exec.Command("git", "-C", top, "ls-tree", "--name-only", base, treePath+"/")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-tree %s %s/: %v", base, treePath, err)
	}
	fset := token.NewFileSet()
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" || !strings.HasSuffix(line, "_test.go") {
			continue
		}
		show := exec.Command("git", "-C", top, "show", base+":"+line)
		var buf bytes.Buffer
		show.Stdout = &buf
		if err := show.Run(); err != nil {
			t.Fatalf("git show %s:%s: %v", base, line, err)
		}
		f, err := parser.ParseFile(fset, line, buf.Bytes(), parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s:%s: %v", base, line, err)
		}
		name := filepath.Base(line)
		if ac2HasBuildConstraint(f, fset) {
			tagged[name] = true
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			rest := fn.Name.Name[len("Test"):]
			if rest != "" && rest[0] >= 'a' && rest[0] <= 'z' {
				continue
			}
			tests[fn.Name.Name] = true
		}
	}
	return tests, tagged
}

func TestF0670AC2_FivePackagesPreserveTestsAndNoBuildTags(t *testing.T) {
	t.Parallel()
	top := ac2Top(t)
	base := ac2Base(t, top)
	goRoot := filepath.Join(top, "z-nile", "go")

	var missing []string
	var newTags []string
	for _, pkg := range ac2Packages {
		dir := filepath.Join(goRoot, filepath.FromSlash(pkg))
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Fatalf("package directory missing: %s", dir)
		}
		baseTests, baseTagged := ac2ScanGitRev(t, top, base, pkg)
		headTests, headTagged := ac2ScanDir(t, dir)
		for name := range baseTests {
			if !headTests[name] {
				missing = append(missing, pkg+"::"+name)
			}
		}
		for file := range headTagged {
			if !baseTagged[file] {
				newTags = append(newTags, pkg+"/"+file)
			}
		}
	}
	sort.Strings(missing)
	sort.Strings(newTags)
	if len(missing) > 0 {
		t.Errorf("test functions missing compared to %s: %s", base, strings.Join(missing, ", "))
	}
	if len(newTags) > 0 {
		t.Errorf("test files with newly added build constraints compared to %s: %s", base, strings.Join(newTags, ", "))
	}
}
