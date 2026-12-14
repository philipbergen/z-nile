package f0567_acceptance_test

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

func runGoCmdAC1(t *testing.T, dir string, args ...string) string {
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

func TestAC1_WebAuthnPureRulesAndGoHygiene(t *testing.T) {
	goRoot := goModuleRootAC1(t)

	// 1. gofmt -l ., go vet ./..., and stdlib-only go.mod (zz-arch Rule 2).
	fmtCmd := exec.Command("gofmt", "-l", ".")
	fmtCmd.Dir = goRoot
	out, err := fmtCmd.Output()
	if err != nil {
		t.Fatalf("gofmt -l failed: %v", err)
	}
	if trimmed := strings.TrimSpace(string(out)); trimmed != "" {
		t.Fatalf("gofmt -l reported unformatted files:\n%s", trimmed)
	}
	runGoCmdAC1(t, goRoot, "vet", "./...")

	goMod, err := os.ReadFile(filepath.Join(goRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "require") {
			t.Fatalf("z-nile/go/go.mod must remain stdlib-only, found: %s", line)
		}
	}

	// 2. Required new Go files exist, carry exported doc comments, zero .luau/lunepin/perl/os.Chdir, pure imports.
	requiredNew := []string{
		"internal/webauthn/cbor.go",
		"internal/webauthn/cose.go",
		"internal/webauthn/verify.go",
		"internal/webauthn/keys.go",
		"internal/webauthn/challenge.go",
		"internal/cmd/signer/signer.go",
		"internal/web/webauthn.go",
	}
	pureNoOS := map[string]bool{
		"internal/webauthn/cbor.go":   true,
		"internal/webauthn/cose.go":   true,
		"internal/webauthn/verify.go": true,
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
		for _, imp := range fileAST.Imports {
			if strings.HasPrefix(rel, "internal/webauthn/") {
				if strings.Contains(imp.Path.Value, "znile/internal/cmd/") || imp.Path.Value == `"os/exec"` {
					t.Errorf("%s must not import cmd or os/exec, found %s", rel, imp.Path.Value)
				}
				if pureNoOS[rel] && imp.Path.Value == `"os"` {
					t.Errorf("%s must stay pure without os import, found %s", rel, imp.Path.Value)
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
					switch sp := spec.(type) {
					case *ast.TypeSpec:
						if sp.Name.IsExported() && d.Doc == nil && sp.Doc == nil {
							t.Errorf("%s: exported type %s lacks doc comment (zz-arch Rule 2)", rel, sp.Name.Name)
						}
					case *ast.ValueSpec:
						for _, nm := range sp.Names {
							if nm.IsExported() && d.Doc == nil && sp.Doc == nil {
								t.Errorf("%s: exported identifier %s lacks doc comment (zz-arch Rule 2)", rel, nm.Name)
							}
						}
					}
				}
			}
		}
	}

	// 3. Daemon isolation & read-only owner-keys.toml invariant:
	//    - internal/web must never import os/exec or znile/internal/cmd/.
	//    - Neither internal/web nor internal/livecmd may call SaveKeysFile or write owner-keys.toml.
	for _, sub := range []string{"internal/web", "internal/livecmd"} {
		dir := filepath.Join(goRoot, filepath.FromSlash(sub))
		if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return werr
			}
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			src := string(raw)
			rel, _ := filepath.Rel(goRoot, p)
			if strings.Contains(src, "SaveKeysFile") {
				t.Errorf("%s must never call SaveKeysFile (owner-keys.toml is read-only from the daemon)", rel)
			}
			if strings.Contains(src, "FormatKeysTOML") {
				t.Errorf("%s must never format/write owner-keys.toml from the daemon", rel)
			}
			if sub == "internal/web" {
				fileAST, perr := parser.ParseFile(fset, p, raw, 0)
				if perr != nil {
					return perr
				}
				for _, imp := range fileAST.Imports {
					if imp.Path.Value == `"os/exec"` || strings.Contains(imp.Path.Value, "znile/internal/cmd/") {
						t.Errorf("%s must not import %s", rel, imp.Path.Value)
					}
				}
			}
			return nil
		}); err != nil {
			t.Fatalf("walk %s: %v", sub, err)
		}
	}

	// 4. Integration hooks across cmd/zn, boundcmd, web, and livecmd.
	hooks := []struct {
		rel      string
		contains []string
	}{
		{"cmd/zn/commands.go", []string{`"signer"`}},
		{"cmd/zn/main.go", []string{`"signer"`, "signer.Run"}},
		{"cmd/zn/front.go", []string{`"signer"`}},
		{"internal/web/webauthn.go", []string{"DefaultRPID", "LoadKeysFile", "VerifyAssertion", "RecordCounter", "counterMu"}},
		{"internal/web/approvals.go", []string{"/api/webauthn/status", "/api/webauthn/challenge", "WebAuthn"}},
		{"internal/web/actions.go", []string{"WebAuthn", "Signed", "Signer"}},
		{"internal/web/approvals_test.go", []string{"/api/webauthn/status", "/api/webauthn/challenge"}},
		{"internal/livecmd/opts.go", []string{"owner-keys"}},
		{"internal/livecmd/autostart.go", []string{"ZN_OWNER_KEYS_FILE", "--owner-keys"}},
		{"internal/livecmd/serve.go", []string{"owner-keys.toml", "DefaultKeysPath"}},
		{"internal/livecmd/appd.go", []string{"OwnerKeysPath", "CountersPath", "localhost:"}},
		{"internal/boundcmd/boundcmd.go", []string{"signer", "enrol"}},
	}
	for _, h := range hooks {
		full := filepath.Join(goRoot, filepath.FromSlash(h.rel))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("missing expected Go file %s: %v", h.rel, err)
		}
		src := string(raw)
		for _, want := range h.contains {
			if !strings.Contains(src, want) {
				t.Errorf("%s missing expected integration hook %q", h.rel, want)
			}
		}
	}

	// 5. Go unit suites across all touched packages pass cleanly.
	runGoCmdAC1(t, goRoot, "test", "-count=1",
		"./internal/webauthn",
		"./internal/cmd/signer",
		"./internal/boundcmd",
		"./internal/web",
		"./internal/livecmd",
		"./cmd/zn",
	)
}
