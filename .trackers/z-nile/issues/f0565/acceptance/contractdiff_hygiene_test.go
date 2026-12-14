package f0565_acceptance_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func goModuleRootAC1(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func isolatedGoEnvAC1(t *testing.T, goRoot string) []string {
	t.Helper()
	znileHome := filepath.Dir(goRoot)
	cacheRoot := filepath.Join(znileHome, ".cache")
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheRoot, err)
	}
	base, err := os.MkdirTemp(cacheRoot, "f0565-hyg-*")
	if err != nil {
		t.Fatalf("mkdirtemp in %s: %v", cacheRoot, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	home := filepath.Join(base, "home")
	xdgCfg := filepath.Join(base, "xdg-cfg")
	xdgCache := filepath.Join(base, "xdg-cache")
	xdgData := filepath.Join(base, "xdg-data")
	xdgState := filepath.Join(base, "xdg-state")
	ghCfg := filepath.Join(base, "gh")
	tmpDir := filepath.Join(base, "tmp")
	for _, d := range []string{home, xdgCfg, xdgCache, xdgData, xdgState, ghCfg, tmpDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	hooksDir := filepath.Join(znileHome, "lib", "git-hooks")
	if v := os.Getenv("PICKMAN_FENCE_HOOKS"); v != "" {
		hooksDir = v
	}
	drop := map[string]bool{
		"HOME": true, "XDG_CONFIG_HOME": true, "XDG_CACHE_HOME": true,
		"XDG_DATA_HOME": true, "XDG_STATE_HOME": true, "GH_CONFIG_DIR": true,
		"TMPDIR": true, "GIT_CONFIG_COUNT": true,
	}
	out := make([]string, 0, len(os.Environ())+16)
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok || drop[k] || strings.HasPrefix(k, "GIT_CONFIG_KEY_") || strings.HasPrefix(k, "GIT_CONFIG_VALUE_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"HOME="+home,
		"XDG_CONFIG_HOME="+xdgCfg,
		"XDG_CACHE_HOME="+xdgCache,
		"XDG_DATA_HOME="+xdgData,
		"XDG_STATE_HOME="+xdgState,
		"GH_CONFIG_DIR="+ghCfg,
		"TMPDIR="+tmpDir,
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.hooksPath",
		"GIT_CONFIG_VALUE_0="+hooksDir,
	)
	return out
}

func runGoCmdAC1(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s failed (%v):\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func TestAC1_ContractDiffPureFlowFactsAndGoHygiene(t *testing.T) {
	goRoot := goModuleRootAC1(t)
	goEnv := isolatedGoEnvAC1(t, goRoot)

	// 1. gofmt -l ., go vet ./..., and stdlib-only go.mod (zz-arch Rule 2).
	fmtCmd := exec.Command("gofmt", "-l", ".")
	fmtCmd.Dir = goRoot
	fmtCmd.Env = goEnv
	out, err := fmtCmd.Output()
	if err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	runGoCmdAC1(t, goRoot, goEnv, "vet", "./...")

	goMod, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("z-nile/go/go.mod must remain stdlib-only, found: %s", line)
		}
	}

	// 2. Required new Go files exist, carry exported doc comments, zero .luau/lunepin/perl/os.Chdir, pure core imports.
	requiredNew := []string{
		"internal/contractdiff/diff.go",
		"internal/cmd/livefacts/diff.go",
		"internal/cmd/livefacts/flowfacts.go",
		"internal/cmd/item/item.go",
		"internal/cmd/stateutil/raftowner.go",
		"internal/web/flow.go",
		"internal/web/item.go",
	}
	fset := token.NewFileSet()
	for _, rel := range requiredNew {
		full := filepath.Join(goRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("missing required Go file %s: %v", rel, err)
		}
		src := string(raw)
		if strings.Contains(src, ".luau") || strings.Contains(src, "lunepin") {
			t.Fatalf("%s must contain zero .luau or lunepin references", rel)
		}
		if strings.Contains(src, `"perl"`) || strings.Contains(src, "perl -e") {
			t.Fatalf("%s must contain zero perl subprocesses", rel)
		}
		if strings.Contains(src, "os.Chdir") {
			t.Fatalf("%s must not call os.Chdir", rel)
		}
		fileAST, err := parser.ParseFile(fset, full, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		if strings.HasPrefix(rel, "internal/contractdiff/") {
			for _, imp := range fileAST.Imports {
				if strings.Contains(imp.Path.Value, "znile/internal/cmd/") || imp.Path.Value == `"os"` || imp.Path.Value == `"os/exec"` {
					t.Errorf("%s must stay pure without cmd/os/exec imports, found %s", rel, imp.Path.Value)
				}
			}
		}
		if strings.HasPrefix(rel, "internal/web/") {
			for _, imp := range fileAST.Imports {
				if strings.Contains(imp.Path.Value, "znile/internal/cmd/") || imp.Path.Value == `"os/exec"` {
					t.Errorf("%s must respect daemon boundary (no internal/cmd or os/exec), found %s", rel, imp.Path.Value)
				}
			}
		}
		for _, decl := range fileAST.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: exported func/method %s lacks doc comment (zz-arch Rule 2)", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
							t.Errorf("%s: exported type %s lacks doc comment (zz-arch Rule 2)", rel, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if name.IsExported() && d.Doc == nil && s.Doc == nil {
								t.Errorf("%s: exported value %s lacks doc comment (zz-arch Rule 2)", rel, name.Name)
							}
						}
					}
				}
			}
		}
	}

	// 3. Structural hooks across contractdiff, publish, boundcmd, web, livecmd, and cmd/zn.
	hookChecks := []struct {
		rel      string
		contains []string
	}{
		{"internal/contractdiff/diff.go", []string{"MaxDiffLines", "SplitContractSections", "DiffLines", "Compute", "StateNone", "StateUnchanged", "StateChanged", "StateUnknown"}},
		{"internal/publish/guard.go", []string{"ValidateRaftDoc"}},
		{"internal/web/web.go", []string{"FlowPath", "ItemReader", "/api/item/"}},
		{"internal/web/actions.go", []string{"/api/raft", "RaftOp", "RaftReq", "RaftResp"}},
		{"internal/web/approvals.go", []string{"contractdiff.Diff"}},
		{"internal/livecmd/engine.go", []string{"GetItem", "RaftOp", "--owner-raft"}},
		{"internal/livecmd/appd.go", []string{"flow.json"}},
		{"cmd/zn/commands.go", []string{`"item"`}},
	}
	for _, hc := range hookChecks {
		raw, err := os.ReadFile(filepath.Join(goRoot, filepath.FromSlash(hc.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", hc.rel, err)
		}
		src := string(raw)
		for _, needle := range hc.contains {
			if !strings.Contains(src, needle) {
				t.Errorf("%s missing expected f0565 hook %q", hc.rel, needle)
			}
		}
	}

	// 4. Unit suites across all touched Go packages, including TestNoGoSourceRecordsAnApproval.
	pkgs := []string{
		"./internal/contractdiff",
		"./internal/publish",
		"./internal/boundcmd",
		"./internal/dispatch",
		"./internal/modelstep",
		"./internal/cmd/item",
		"./internal/cmd/livefacts",
		"./internal/cmd/stateutil",
		"./internal/cmd/newcmd",
		"./internal/cmd/fold",
		"./internal/cmd/unfold",
		"./internal/cmd/stop",
		"./internal/cmd/status",
		"./internal/cmd/work",
		"./internal/cmd/dispatch",
		"./internal/web",
		"./internal/livecmd",
	}
	args := append([]string{"test", "-count=1"}, pkgs...)
	runGoCmdAC1(t, goRoot, goEnv, args...)
}
