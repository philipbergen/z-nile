package f0482_acceptance_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func goModuleRoot(t *testing.T) string {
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

func runGoCmd(t *testing.T, dir string, args ...string) string {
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

func TestAC1_SharedAgentEnvTTYQuestionsAndGoHygiene(t *testing.T) {
	goRoot := goModuleRoot(t)

	// 1. gofmt -l . and go vet ./... and stdlib-only go.mod
	fmtCmd := exec.Command("gofmt", "-l", ".")
	fmtCmd.Dir = goRoot
	out, err := fmtCmd.Output()
	if err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	runGoCmd(t, goRoot, "vet", "./...")

	goMod, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("z-nile/go/go.mod must stay stdlib-only, found: %s", line)
		}
	}

	// 2. New packages internal/agentenv, internal/tty, internal/questions exist with exported doc comments and zero lunepin/luau refs
	requiredFiles := []string{
		"internal/agentenv/agentenv.go",
		"internal/tty/tty.go",
		"internal/questions/questions.go",
		"internal/livecmd/engine.go",
		"internal/web/actions.go",
	}
	fset := token.NewFileSet()
	for _, rel := range requiredFiles {
		full := filepath.Join(goRoot, filepath.FromSlash(rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("missing required Go file %s: %v", rel, err)
		}
		src := string(raw)
		if strings.Contains(src, "lunepin") || strings.Contains(src, "main.luau") || strings.Contains(src, ".luau") {
			t.Fatalf("%s must contain zero lunepin or .luau references", rel)
		}
		fileAST, err := parser.ParseFile(fset, full, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range fileAST.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: exported func %s lacks doc comment (zz-arch Rule 2)", rel, d.Name.Name)
				}
				if d.Recv != nil && d.Name.IsExported() && d.Doc == nil {
					t.Errorf("%s: exported method %s lacks doc comment (zz-arch Rule 2)", rel, d.Name.Name)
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

	// 3. Single canonical internal/agentenv marker table (including ANTIGRAVITY_CONVERSATION_ID) shared across CLI and daemon
	agBytes, _ := os.ReadFile(filepath.Join(goRoot, "internal", "agentenv", "agentenv.go"))
	agSrc := string(agBytes)
	for _, want := range []string{
		"CLAUDECODE",
		"AI_AGENT",
		"CLAUDE_CODE_SESSION_ID",
		"CURSOR_AGENT",
		"GROK_SESSION_ID",
		"KIMI_SESSION_ID",
		"KIMI_CODE_SESSION_ID",
		"ANTIGRAVITY_AGENT",
		"ANTIGRAVITY_CONVERSATION_ID",
		"ZN_DISPATCH",
		"ZN_APPROVE_SESSION",
	} {
		if !strings.Contains(agSrc, `"`+want+`"`) {
			t.Errorf("internal/agentenv/agentenv.go missing marker %s", want)
		}
	}
	for _, consumer := range []string{
		"internal/livecmd/client.go",
		"internal/cmd/guardutil/sessionread.go",
		"internal/cmd/stateutil/provenance.go",
		"cmd/zn/main.go",
	} {
		b, err := os.ReadFile(filepath.Join(goRoot, filepath.FromSlash(consumer)))
		if err != nil {
			t.Fatalf("read %s: %v", consumer, err)
		}
		if !strings.Contains(string(b), `"znile/internal/agentenv"`) {
			t.Errorf("%s must import znile/internal/agentenv (single canonical marker table)", consumer)
		}
	}

	// 4. Duplicate internal/livecmd/tty*.go removed in favor of internal/tty
	for _, dup := range []string{"internal/livecmd/tty.go", "internal/livecmd/tty_bsd.go", "internal/livecmd/tty_linux.go"} {
		if _, err := os.Stat(filepath.Join(goRoot, filepath.FromSlash(dup))); err == nil {
			t.Errorf("duplicate %s must be removed in favor of internal/tty", dup)
		}
	}
	lcBytes, err := os.ReadFile(filepath.Join(goRoot, "internal", "livecmd", "livecmd.go"))
	if err != nil {
		t.Fatalf("read internal/livecmd/livecmd.go: %v", err)
	}
	if !strings.Contains(string(lcBytes), `"znile/internal/tty"`) {
		t.Errorf("internal/livecmd/livecmd.go must import znile/internal/tty")
	}

	// 5. Verify zero .luau or lunepin imports in any package f0482 owns
	for _, pkgDir := range []string{"internal/agentenv", "internal/tty", "internal/questions", "internal/livecmd", "internal/web"} {
		_ = filepath.WalkDir(filepath.Join(goRoot, filepath.FromSlash(pkgDir)), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
				return err
			}
			b, _ := os.ReadFile(p)
			if strings.Contains(string(b), "znile/internal/lunepin") {
				t.Errorf("%s must not import znile/internal/lunepin", p)
			}
			return nil
		})
	}

	// 6. Run unit tests across the pure/foundation packages f0482 adds or updates
	runGoCmd(t, goRoot, "test", "-count=1",
		"./internal/agentenv",
		"./internal/tty",
		"./internal/questions",
		"./internal/where",
		"./internal/wire",
		"./internal/publish",
		"./internal/boundcmd",
	)
}
