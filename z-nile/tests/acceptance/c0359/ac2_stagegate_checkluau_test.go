// c0359 AC2: stagegate.CheckLuau checks every added/modified .luau entry with stylua --check and selene --quiet,
// skipping deleted and non-.luau entries, refusing formatting diffs, selene errors, and warning-only selene findings,
// failing closed on unreadable blobs or missing stylua/selene, and stagegate.Gate.static delegates to CheckLuau.
// SEQUESTERED: check.sh runs it in a throwaway copy of z-nile/go under internal/cmd/stagegate.
package stagegate

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
	"znile/internal/projects"
	"znile/internal/trackerstate"
)

func c0359WriteBlob(t *testing.T, repo, rel, content string) string {
	t.Helper()
	sgWrite(t, repo, rel, content)
	sgGit(t, repo, "add", rel)
	return sgGit(t, repo, "hash-object", "-w", rel)
}

func c0359EnvWithout(base []string, dropKeys ...string) []string {
	out := make([]string, 0, len(base))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, d := range dropKeys {
			if k == d {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

func TestC0359AC2_CheckLuau(t *testing.T) {
	t.Parallel()
	repo, baseSHA := sgSeed(t)
	sgWrite(t, repo, "z-nile/settings.toml", "[gate]\nlessons_harvest = \"suspended\"\n")
	baseSHA = sgCommit(t, repo, "suspend harvest in fixture")
	sgGit(t, repo, "update-ref", "refs/remotes/origin/main", baseSHA)
	env := gittest.Env(t)
	ctx := context.Background()

	cleanBlob := c0359WriteBlob(t, repo, ".trackers/z-nile/issues/c0010/acceptance/clean.spec.luau", "--!strict\nlocal _ = 1\n")
	badFmtBlob := c0359WriteBlob(t, repo, ".trackers/z-nile/issues/c0010/acceptance/fmt.spec.luau", "local _=1\n")
	warnBlob := c0359WriteBlob(t, repo, ".trackers/z-nile/issues/c0010/acceptance/warn.spec.luau", "--!strict\nlocal a = 1\nlocal function f()\n\tlocal a = 2\n\treturn a\nend\nreturn f, a\n")
	errBlob := c0359WriteBlob(t, repo, ".trackers/z-nile/issues/c0010/acceptance/err.spec.luau", "--!strict\nlocal unused = 1\n")

	// Clean, deleted, and non-.luau entries pass.
	why, err := CheckLuau(ctx, repo, env, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/clean.spec.luau", NewBlob: cleanBlob},
		{Status: "D", Path: ".trackers/z-nile/issues/c0010/acceptance/old.spec.luau", NewBlob: strings.Repeat("0", 40)},
		{Status: "M", Path: ".trackers/z-nile/issues/c0010/c0010.md", NewBlob: cleanBlob},
	})
	if err != nil || why != "" {
		t.Fatalf("clean/deleted/non-luau: why=%q err=%v, want empty", why, err)
	}

	// Unformatted .luau refused naming path and stylua.
	why, err = CheckLuau(ctx, repo, env, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/fmt.spec.luau", NewBlob: badFmtBlob},
	})
	if err != nil || !strings.Contains(why, "fmt.spec.luau") || !strings.Contains(why, "stylua") {
		t.Fatalf("unformatted: why=%q err=%v, want path and stylua", why, err)
	}

	// Selene warning-only (shadowing) refused naming path and selene.
	why, err = CheckLuau(ctx, repo, env, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/warn.spec.luau", NewBlob: warnBlob},
	})
	if err != nil || !strings.Contains(why, "warn.spec.luau") || !strings.Contains(why, "selene") {
		t.Fatalf("selene warning: why=%q err=%v, want path and selene", why, err)
	}

	// Selene error (unused_variable) refused naming path and selene.
	why, err = CheckLuau(ctx, repo, env, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/err.spec.luau", NewBlob: errBlob},
	})
	if err != nil || !strings.Contains(why, "err.spec.luau") || !strings.Contains(why, "selene") {
		t.Fatalf("selene error: why=%q err=%v, want path and selene", why, err)
	}

	// Unreadable blob fails closed.
	why, err = CheckLuau(ctx, repo, env, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/missing.spec.luau", NewBlob: strings.Repeat("f", 40)},
	})
	if err != nil || !strings.Contains(why, "missing.spec.luau") {
		t.Fatalf("unreadable blob: why=%q err=%v, want path refusal", why, err)
	}

	realGit := gittest.RealGit(t)

	// Missing stylua (with real git present) fails closed naming stylua.
	noStyluaBin := filepath.Join(t.TempDir(), "no-stylua")
	if err := os.MkdirAll(noStyluaBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realGit, filepath.Join(noStyluaBin, "git")); err != nil {
		t.Fatal(err)
	}
	noStyluaEnv := append(c0359EnvWithout(env, "PATH", "HOME", "ROKIT_ROOT"), "PATH="+noStyluaBin, "HOME="+noStyluaBin)
	why, err = CheckLuau(ctx, repo, noStyluaEnv, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/clean.spec.luau", NewBlob: cleanBlob},
	})
	if err != nil || !strings.Contains(why, "stylua") {
		t.Fatalf("missing stylua: why=%q err=%v, want fail-closed stylua refusal", why, err)
	}

	// Missing selene (with real git and passing stylua stub present) fails closed naming selene.
	noSeleneBin := filepath.Join(t.TempDir(), "no-selene")
	if err := os.MkdirAll(noSeleneBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realGit, filepath.Join(noSeleneBin, "git")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noSeleneBin, "stylua"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	noSeleneEnv := append(c0359EnvWithout(env, "PATH", "HOME", "ROKIT_ROOT"), "PATH="+noSeleneBin, "HOME="+noSeleneBin)
	why, err = CheckLuau(ctx, repo, noSeleneEnv, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/clean.spec.luau", NewBlob: cleanBlob},
	})
	if err != nil || !strings.Contains(why, "selene") {
		t.Fatalf("missing selene: why=%q err=%v, want fail-closed selene refusal", why, err)
	}

	// Functional delegation check on Gate.static.
	g := Gate{Ctx: ctx, Dir: repo, Env: env, Main: baseSHA, Merged: baseSHA}
	why, err = g.static(projects.Registry{}, nil, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/clean.spec.luau", NewBlob: cleanBlob},
	})
	if err != nil || why != "" {
		t.Fatalf("Gate.static clean: why=%q err=%v, want empty", why, err)
	}
	why, err = g.static(projects.Registry{}, nil, []trackerstate.Entry{
		{Status: "A", Path: ".trackers/z-nile/issues/c0010/acceptance/fmt.spec.luau", NewBlob: badFmtBlob},
	})
	if err != nil || !strings.Contains(why, "fmt.spec.luau") || !strings.Contains(why, "stylua") {
		t.Fatalf("Gate.static unformatted: why=%q err=%v, want path and stylua", why, err)
	}

	// AST delegation check: Gate.static calls CheckLuau and no function other than CheckLuau invokes stylua/selene.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "stagegate.go", nil, 0)
	if err != nil {
		t.Fatalf("parse stagegate.go: %v", err)
	}
	staticCallsCheckLuau := false
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if fn.Name.Name == "static" {
				if call, ok := n.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "CheckLuau" {
						staticCallsCheckLuau = true
					}
				}
			}
			if fn.Name.Name != "CheckLuau" {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if lit.Value == `"stylua"` || lit.Value == `"selene"` {
						t.Errorf("stagegate.go func %s invokes %s directly outside CheckLuau", fn.Name.Name, lit.Value)
					}
				}
			}
			return true
		})
	}
	if !staticCallsCheckLuau {
		t.Error("stagegate.go (Gate).static does not call CheckLuau")
	}
}
