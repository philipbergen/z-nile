package f0566_acceptance_test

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

func goRootAC1(t *testing.T) string {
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

func runGoAC1(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s failed (%v):\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func TestAC1_QueueFactsClaimClassificationAndGoHygiene(t *testing.T) {
	goRoot := goRootAC1(t)

	// 1. gofmt -l, go vet ./..., stdlib-only go.mod
	fmtCmd := exec.Command("gofmt", "-l", ".")
	fmtCmd.Dir = goRoot
	out, err := fmtCmd.Output()
	if err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	runGoAC1(t, goRoot, "vet", "./...")

	goMod, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("z-nile/go/go.mod must stay stdlib-only, found: %s", line)
		}
	}

	// 2. Required new Go files exist, obey exported doc comments (zz-arch Rule 2), and contain zero .luau/lunepin/perl refs
	requiredNew := []string{
		"internal/cmd/work/queuefacts.go",
		"internal/cmd/livefacts/queuefacts.go",
		"internal/web/queue.go",
		"internal/web/trail.go",
	}
	fset := token.NewFileSet()
	for _, rel := range requiredNew {
		full := filepath.Join(goRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("missing required Go file %s: %v", rel, err)
		}
		src := string(raw)
		for _, banned := range []string{"lunepin", ".luau", "perl", "os.Chdir"} {
			if strings.Contains(src, banned) {
				t.Errorf("%s must not reference %q", rel, banned)
			}
		}
		fileAST, err := parser.ParseFile(fset, full, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range fileAST.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: exported func/method %s lacks doc comment (zz-arch Rule 2)", rel, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					switch s := sp.(type) {
					case *ast.TypeSpec:
						if s.Name.IsExported() && s.Doc == nil && d.Doc == nil {
							t.Errorf("%s: exported type %s lacks doc comment (zz-arch Rule 2)", rel, s.Name.Name)
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if name.IsExported() && s.Doc == nil && d.Doc == nil {
								t.Errorf("%s: exported value %s lacks doc comment (zz-arch Rule 2)", rel, name.Name)
							}
						}
					}
				}
			}
		}
	}

	// 3. Pure queuefacts.go has zero os/os/exec/net/http imports; internal/web/{queue,trail}.go have zero os/exec or internal/cmd imports
	checkNoImports := func(rel string, banned []string) {
		full := filepath.Join(goRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		fileAST, err := parser.ParseFile(fset, full, raw, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, imp := range fileAST.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			for _, b := range banned {
				if p == b || strings.HasPrefix(p, b+"/") {
					t.Errorf("%s must not import %q", rel, p)
				}
			}
		}
	}
	checkNoImports("internal/cmd/work/queuefacts.go", []string{"os", "os/exec", "net/http"})
	checkNoImports("internal/web/queue.go", []string{"os/exec", "znile/internal/cmd"})
	checkNoImports("internal/web/trail.go", []string{"os/exec", "znile/internal/cmd"})

	// 4. Integration hooks across work, livefacts, release, boundcmd, live, web, and livecmd
	checkContains := func(rel string, needles ...string) {
		full := filepath.Join(goRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		src := string(raw)
		for _, n := range needles {
			if !strings.Contains(src, n) {
				t.Errorf("%s missing expected integration hook %q", rel, n)
			}
		}
	}
	checkContains("internal/cmd/work/queuefacts.go", "ClassifyClaim", "BuildQueueFacts", "QueueFactsVersion")
	checkContains("internal/cmd/livefacts/queuefacts.go", "RefreshQueue", "queue.json")
	checkContains("internal/cmd/release/release.go", "--owner-release")
	checkContains("internal/boundcmd/boundcmd.go", "--owner-release")
	checkContains("internal/live/ops.go", `"pause"`, `"resume"`)
	checkContains("internal/web/web.go", "QueuePath", "DispatchDir", "Silent", "Paused")
	checkContains("internal/web/approvals.go", "/api/queue", "/api/claims/release", "/api/workers/spawn", "/api/run/control")
	checkContains("internal/web/queue.go", "O_NOFOLLOW", "O_NONBLOCK", "/api/queue")
	checkContains("internal/web/trail.go", "O_NOFOLLOW", "O_NONBLOCK", "trail.log")
	checkContains("internal/web/actions.go", "ReleaseClaim", "SpawnWorker", "RunControl")
	checkContains("internal/livecmd/appd.go", "queue.json", "DispatchDir")
	checkContains("internal/livecmd/engine.go", "ReleaseClaim", "SpawnWorker", "RunControl", "Setsid", "worker-spawn.log")

	// 5. Run Go unit suites across all touched packages
	runGoAC1(t, goRoot, "test", "-count=1",
		"./internal/cmd/work",
		"./internal/cmd/livefacts",
		"./internal/cmd/release",
		"./internal/boundcmd",
		"./internal/live",
		"./internal/web",
		"./internal/livecmd",
	)
}
