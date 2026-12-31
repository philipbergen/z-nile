// f0777 AC2: all 15 targeted internal/cmd/* packages reach internal/vcs across their migrated Test* functions (at least
// 1 in single-fixture fold/recombine, at least 2 and >= 50% of git-exercising Test* functions in the other 13), retain
// at least one pure real-git E2E boundary Test* function each, and preserve all existing Test* names with zero new
// build tags across those 15 packages plus internal/gitx, cmd/zn, internal/host, and internal/porttest.
package f0777

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var ac2MigratedPackages = []string{
	"internal/cmd/dispatch",
	"internal/cmd/approve",
	"internal/cmd/done",
	"internal/cmd/land",
	"internal/cmd/salvage",
	"internal/cmd/compact",
	"internal/cmd/sync",
	"internal/cmd/commit",
	"internal/cmd/rework",
	"internal/cmd/work",
	"internal/cmd/fold",
	"internal/cmd/restack",
	"internal/cmd/recombine",
	"internal/cmd/ready",
	"internal/cmd/proofcache",
}

var ac2SingleFixturePackages = map[string]bool{
	"internal/cmd/fold":      true,
	"internal/cmd/recombine": true,
}

var ac2BoundaryPackages = []string{
	"internal/gitx",
	"cmd/zn",
	"internal/host",
	"internal/porttest",
}

func ac2Top(t *testing.T) string {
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

func ac2Base(t *testing.T, top string) string {
	t.Helper()
	if base := os.Getenv("F0777_BASE"); base != "" {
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

type ac2MethodCall struct {
	recvType string // resolved receiver type name when known, "" when unknown
	name     string
}

type ac2FuncInfo struct {
	key            string
	isMethod       bool
	directVCS      bool
	directRealGit  bool
	calledFuncs    map[string]bool
	calledMethods  []ac2MethodCall
	isTopLevelTest bool
}

type ac2Scan struct {
	tests        map[string]bool
	tagged       map[string]bool
	funcs        map[string]*ac2FuncInfo
	funcReturns  map[string]string // top-level func name -> primary local return type name
	methodKeys   map[string][]string
	vcsTests     int
	realGitTests int
}

func newAC2Scan() ac2Scan {
	return ac2Scan{
		tests:       map[string]bool{},
		tagged:      map[string]bool{},
		funcs:       map[string]*ac2FuncInfo{},
		funcReturns: map[string]string{},
		methodKeys:  map[string][]string{},
	}
}

func ac2TypeName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return ac2TypeName(e.X)
	case *ast.IndexExpr:
		return ac2TypeName(e.X)
	case *ast.UnaryExpr:
		return ac2TypeName(e.X)
	case *ast.CompositeLit:
		return ac2TypeName(e.Type)
	default:
		return ""
	}
}

func ac2HasInitStringArg(args []ast.Expr) bool {
	for _, a := range args {
		if lit, ok := a.(*ast.BasicLit); ok && lit.Kind == token.STRING && lit.Value == `"init"` {
			return true
		}
	}
	return false
}

// ac2FuncLitCallsGitRunner reports whether lit invokes cli.GitRun, stateutil.MustGit/TryGit, gitx.Run/RunEnv, or os/exec.Command*.
func ac2FuncLitCallsGitRunner(lit *ast.FuncLit, imports map[string]string) bool {
	if lit == nil || lit.Body == nil {
		return false
	}
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		imp := imports[id.Name]
		switch imp {
		case "znile/internal/cmd/cli":
			if sel.Sel.Name == "GitRun" {
				found = true
				return false
			}
		case "znile/internal/cmd/stateutil":
			if sel.Sel.Name == "MustGit" || sel.Sel.Name == "TryGit" {
				found = true
				return false
			}
		case "znile/internal/gitx":
			if sel.Sel.Name == "Run" || sel.Sel.Name == "RunEnv" {
				found = true
				return false
			}
		case "os/exec":
			if sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func ac2ParseFiles(fset *token.FileSet, files []struct {
	name string
	src  []byte
}, out *ac2Scan) error {
	type parsedFile struct {
		f       *ast.File
		imports map[string]string
	}
	parsed := make([]parsedFile, 0, len(files))

	// Pass 1: parse files, record build tags, imports, and top-level function return types.
	for _, fl := range files {
		f, err := parser.ParseFile(fset, fl.name, fl.src, parser.ParseComments)
		if err != nil {
			return err
		}
		if ac2HasBuildConstraint(f, fset) {
			out.tagged[filepath.Base(fl.name)] = true
		}
		imports := map[string]string{}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			alias := filepath.Base(p)
			if imp.Name != nil && imp.Name.Name != "" {
				alias = imp.Name.Name
			}
			if alias != "_" && alias != "." {
				imports[alias] = p
			}
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			if fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
				if rt := ac2TypeName(fn.Type.Results.List[0].Type); rt != "" {
					out.funcReturns[fn.Name.Name] = rt
				}
			}
		}
		parsed = append(parsed, parsedFile{f: f, imports: imports})
	}

	// Pass 2: build per-function call graphs with typed local receiver bindings and local git-runner closure detection.
	for _, pf := range parsed {
		for _, d := range pf.f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			var key string
			isTest := false
			isMethod := false
			varTypes := map[string]string{}

			if fn.Recv == nil {
				key = "func:" + fn.Name.Name
				if strings.HasPrefix(fn.Name.Name, "Test") {
					rest := fn.Name.Name[len("Test"):]
					if rest == "" || rest[0] < 'a' || rest[0] > 'z' {
						out.tests[fn.Name.Name] = true
						isTest = true
					}
				}
			} else if len(fn.Recv.List) > 0 {
				isMethod = true
				rt := ac2TypeName(fn.Recv.List[0].Type)
				key = "method:" + rt + "." + fn.Name.Name
				out.methodKeys[fn.Name.Name] = append(out.methodKeys[fn.Name.Name], key)
				for _, rn := range fn.Recv.List[0].Names {
					varTypes[rn.Name] = rt
				}
			} else {
				continue
			}
			if fn.Type.Params != nil {
				for _, field := range fn.Type.Params.List {
					if pt := ac2TypeName(field.Type); pt != "" {
						for _, pn := range field.Names {
							varTypes[pn.Name] = pt
						}
					}
				}
			}

			info := &ac2FuncInfo{
				key:            key,
				isMethod:       isMethod,
				calledFuncs:    map[string]bool{},
				isTopLevelTest: isTest,
			}
			out.funcs[key] = info
			if fn.Body == nil {
				continue
			}

			// Collect local variable types and local git-runner closures inside fn.Body.
			gitClosures := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch st := n.(type) {
				case *ast.AssignStmt:
					for i, lhs := range st.Lhs {
						id, ok := lhs.(*ast.Ident)
						if !ok || i >= len(st.Rhs) {
							continue
						}
						switch rhs := st.Rhs[i].(type) {
						case *ast.FuncLit:
							if ac2FuncLitCallsGitRunner(rhs, pf.imports) {
								gitClosures[id.Name] = true
							}
						case *ast.CallExpr:
							if cid, ok := rhs.Fun.(*ast.Ident); ok {
								if rt := out.funcReturns[cid.Name]; rt != "" {
									varTypes[id.Name] = rt
								}
							}
						default:
							if rt := ac2TypeName(rhs); rt != "" {
								varTypes[id.Name] = rt
							}
						}
					}
				case *ast.ValueSpec:
					for i, name := range st.Names {
						if st.Type != nil {
							if rt := ac2TypeName(st.Type); rt != "" {
								varTypes[name.Name] = rt
							}
						}
						if i < len(st.Values) {
							if lit, ok := st.Values[i].(*ast.FuncLit); ok && ac2FuncLitCallsGitRunner(lit, pf.imports) {
								gitClosures[name.Name] = true
							}
						}
					}
				}
				return true
			})

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CompositeLit:
					if sel, ok := node.Type.(*ast.SelectorExpr); ok {
						if id, ok := sel.X.(*ast.Ident); ok && pf.imports[id.Name] == "znile/internal/vcs" && sel.Sel.Name == "Memory" {
							info.directVCS = true
						}
					}
				case *ast.CallExpr:
					switch fun := node.Fun.(type) {
					case *ast.Ident:
						info.calledFuncs[fun.Name] = true
						if gitClosures[fun.Name] && ac2HasInitStringArg(node.Args) {
							info.directRealGit = true
						}
					case *ast.SelectorExpr:
						if id, ok := fun.X.(*ast.Ident); ok {
							if impPath, isImp := pf.imports[id.Name]; isImp {
								switch impPath {
								case "znile/internal/vcs":
									// Instantiate Memory (or top-level WithBackend outside shared fixture methods).
									if fun.Sel.Name == "NewMemory" || (!isMethod && fun.Sel.Name == "WithBackend") {
										info.directVCS = true
									}
								case "znile/internal/cmd/deliverytest":
									switch fun.Sel.Name {
									case "NewMemory":
										info.directVCS = true
									case "New":
										info.directRealGit = true
									}
								case "znile/internal/gittest":
									if fun.Sel.Name == "Run" || fun.Sel.Name == "NewCheckouts" || fun.Sel.Name == "Template" {
										info.directRealGit = true
									}
								case "os/exec":
									if fun.Sel.Name == "Command" || fun.Sel.Name == "CommandContext" {
										info.directRealGit = true
									}
								case "znile/internal/cmd/cli":
									if fun.Sel.Name == "GitRun" && ac2HasInitStringArg(node.Args) {
										info.directRealGit = true
									}
								case "znile/internal/cmd/stateutil":
									if fun.Sel.Name == "MustGit" && ac2HasInitStringArg(node.Args) {
										info.directRealGit = true
									}
								case "znile/internal/gitx":
									if (fun.Sel.Name == "Run" || fun.Sel.Name == "RunEnv") && ac2HasInitStringArg(node.Args) {
										info.directRealGit = true
									}
								}
								return true
							}
							if id.Name == "t" || id.Name == "tb" || id.Name == "b" {
								return true
							}
							info.calledMethods = append(info.calledMethods, ac2MethodCall{
								recvType: varTypes[id.Name],
								name:     fun.Sel.Name,
							})
							return true
						}
						info.calledMethods = append(info.calledMethods, ac2MethodCall{name: fun.Sel.Name})
					}
				}
				return true
			})
		}
	}
	return nil
}

func (s *ac2Scan) computeReachability() {
	for _, fn := range s.funcs {
		if !fn.isTopLevelTest {
			continue
		}
		visited := map[string]bool{}
		queue := []string{fn.key}
		reachesVCS := false
		reachesRealGit := false
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			if visited[cur] {
				continue
			}
			visited[cur] = true
			node := s.funcs[cur]
			if node == nil {
				continue
			}
			if node.directVCS {
				reachesVCS = true
			}
			if node.directRealGit {
				reachesRealGit = true
			}
			for callee := range node.calledFuncs {
				k := "func:" + callee
				if !visited[k] {
					queue = append(queue, k)
				}
			}
			for _, mc := range node.calledMethods {
				if mc.recvType != "" {
					mk := "method:" + mc.recvType + "." + mc.name
					if !visited[mk] {
						queue = append(queue, mk)
					}
					continue
				}
				for _, mk := range s.methodKeys[mc.name] {
					if !visited[mk] {
						queue = append(queue, mk)
					}
				}
			}
		}
		if reachesVCS {
			s.vcsTests++
		} else if reachesRealGit {
			s.realGitTests++
		}
	}
}

func ac2ScanDir(t *testing.T, dir string) ac2Scan {
	t.Helper()
	out := newAC2Scan()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var files []struct {
		name string
		src  []byte
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		src, rerr := os.ReadFile(full)
		if rerr != nil {
			t.Fatalf("read %s: %v", full, rerr)
		}
		files = append(files, struct {
			name string
			src  []byte
		}{name: full, src: src})
	}
	if err := ac2ParseFiles(token.NewFileSet(), files, &out); err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}
	out.computeReachability()
	return out
}

func ac2ScanGitRev(t *testing.T, top, base, pkg string) ac2Scan {
	t.Helper()
	out := newAC2Scan()
	treePath := "z-nile/go/" + pkg
	cmd := exec.Command("git", "-C", top, "ls-tree", "--name-only", base, treePath+"/")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-tree %s %s/: %v", base, treePath, err)
	}
	var paths []string
	var batchIn bytes.Buffer
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" || !strings.HasSuffix(line, "_test.go") {
			continue
		}
		paths = append(paths, line)
		batchIn.WriteString(base + ":" + line + "\n")
	}
	if len(paths) == 0 {
		return out
	}
	cat := exec.Command("git", "-C", top, "cat-file", "--batch")
	cat.Stdin = &batchIn
	batchOut, err := cat.Output()
	if err != nil {
		t.Fatalf("git cat-file --batch for %s:%s/: %v", base, treePath, err)
	}
	rd := bufio.NewReader(bytes.NewReader(batchOut))
	var files []struct {
		name string
		src  []byte
	}
	for _, line := range paths {
		hdr, herr := rd.ReadString('\n')
		if herr != nil {
			t.Fatalf("cat-file header for %s:%s: %v", base, line, herr)
		}
		fields := strings.Fields(strings.TrimSpace(hdr))
		if len(fields) != 3 {
			t.Fatalf("unexpected cat-file header %q for %s:%s", hdr, base, line)
		}
		size, serr := strconv.Atoi(fields[2])
		if serr != nil || size < 0 {
			t.Fatalf("invalid cat-file size in %q for %s:%s", hdr, base, line)
		}
		body := make([]byte, size)
		if _, rerr := io.ReadFull(rd, body); rerr != nil {
			t.Fatalf("cat-file body for %s:%s: %v", base, line, rerr)
		}
		if _, nlErr := rd.ReadByte(); nlErr != nil {
			t.Fatalf("cat-file trailer for %s:%s: %v", base, line, nlErr)
		}
		files = append(files, struct {
			name string
			src  []byte
		}{name: line, src: body})
	}
	if err := ac2ParseFiles(token.NewFileSet(), files, &out); err != nil {
		t.Fatalf("parse %s:%s: %v", base, treePath, err)
	}
	return out
}

func TestF0777AC2_MigratedPackagesAndBoundaryPreservation(t *testing.T) {
	t.Parallel()
	top := ac2Top(t)
	base := ac2Base(t, top)
	goRoot := filepath.Join(top, "z-nile", "go")

	var underMigrated []string
	var missingRealGit []string
	var missingTests []string
	var newTags []string

	checkPreserved := func(pkg string, head ac2Scan) {
		baseScan := ac2ScanGitRev(t, top, base, pkg)
		for name := range baseScan.tests {
			if !head.tests[name] {
				missingTests = append(missingTests, pkg+"::"+name)
			}
		}
		for file := range head.tagged {
			if !baseScan.tagged[file] {
				newTags = append(newTags, pkg+"/"+file)
			}
		}
	}

	for _, pkg := range ac2MigratedPackages {
		dir := filepath.Join(goRoot, filepath.FromSlash(pkg))
		head := ac2ScanDir(t, dir)
		if head.realGitTests < 1 {
			missingRealGit = append(missingRealGit, pkg)
		}
		if ac2SingleFixturePackages[pkg] {
			if head.vcsTests < 1 {
				underMigrated = append(underMigrated, fmt.Sprintf("%s (vcs=%d, want >=1)", pkg, head.vcsTests))
			}
		} else {
			total := head.vcsTests + head.realGitTests
			if head.vcsTests < 2 || head.vcsTests*2 < total {
				underMigrated = append(underMigrated, fmt.Sprintf("%s (vcs=%d, real=%d, want >=2 and >=50%%)", pkg, head.vcsTests, head.realGitTests))
			}
		}
		checkPreserved(pkg, head)
	}

	for _, pkg := range ac2BoundaryPackages {
		dir := filepath.Join(goRoot, filepath.FromSlash(pkg))
		head := ac2ScanDir(t, dir)
		checkPreserved(pkg, head)
	}

	sort.Strings(underMigrated)
	sort.Strings(missingRealGit)
	sort.Strings(missingTests)
	sort.Strings(newTags)

	if len(underMigrated) > 0 {
		t.Errorf("targeted packages insufficiently migrated to internal/vcs: %s", strings.Join(underMigrated, ", "))
	}
	if len(missingRealGit) > 0 {
		t.Errorf("targeted packages missing retained pure real-git E2E boundary Test* functions: %s", strings.Join(missingRealGit, ", "))
	}
	if len(missingTests) > 0 {
		t.Errorf("existing test functions missing compared to %s: %s", base, strings.Join(missingTests, ", "))
	}
	if len(newTags) > 0 {
		t.Errorf("test files newly gated behind build tags compared to %s: %s", base, strings.Join(newTags, ", "))
	}
}
