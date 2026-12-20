package reachcheck

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

const registry = "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n\n" +
	"[[project]]\nname = \"artillery\"\nroot = \".trackers/artillery\"\n\n" +
	"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"

// req is a spec that requires target (spelled so this file holds no literal require of an engine alias).
func req(target string) string {
	return "--!strict\nlocal _ = req" + "uire(\"" + target + "\")\nreturn {}\n"
}

// cleanTree is a cut-over checkout: a registry, homes with live specs, a project's own scripts and a done record.
func cleanTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, "z-nile/projects.toml", registry)
	put(t, root, "z-nile/tests/lib/t.luau", "--!strict\nreturn {}\n")
	put(t, root, "z-nile/tests/tooling/clean.spec.luau", req("@tests/lib/t"))
	put(t, root, "artillery/tests/meta/clean.spec.luau", req("@tests/lib/t"))
	put(t, root, "pickman/scripts/lib/beta.luau", "--!strict\nreturn {}\n")
	put(t, root, "pickman/.luaurc", "{ \"aliases\": { \"scripts\": \"./scripts\" } }\n")
	put(t, root, "pickman/tests/a.spec.luau", "-- local _ = req"+"uire(\"@znile/engine/old\")\nlocal s = req"+"uire(\"@scripts/lib/beta\") -- a home.s own scripts\nreturn s\n")
	put(t, root, ".trackers/z-nile/issues/done/c0455/experiments/prune-test.spec.luau", req("@znile/engine/lessons"))
	return root
}

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := guardutil.Env{RepoRoot: root, Environ: os.Environ(), Stdout: &out, Stderr: &errOut}
	return Run(context.Background(), env, args), out.String(), errOut.String()
}

func TestCleanTreePassesAndDoneIsExempt(t *testing.T) {
	t.Parallel()
	root := cleanTree(t)
	problems, err := CheckRoot(root)
	if err != nil || len(problems) != 0 {
		t.Fatalf("clean tree: %v %v", problems, err)
	}
	for _, args := range [][]string{nil, {"--base", "HEAD"}, {"--", "--root", root}} {
		if code, out, errOut := run(t, root, args...); code != 0 || out != "" || errOut != "" {
			t.Errorf("%v: exit %d %q %q", args, code, out, errOut)
		}
	}
}

func TestEveryRuleFailsClosedNamingThePath(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ rel, text string }{
		{"z-nile/engine/main.luau", "return 1\n"},               // rule 1
		{"z-nile/engine/cmd/deep.luau", "return 1\n"},           // rule 1, nested
		{"z-nile/lib/graph.luau", "return 1\n"},                 // rule 2
		{"scripts/tracker/store.luau", "return 1\n"},            // rule 3
		{"z-nile/lib/bounded.pl", "#!/usr/bin/env perl\n"},      // rule 4
		{"z-nile/roots.luau", "return 1\n"},                     // rule 5
		{"z-nile/local-limit.luau", "return 1\n"},               // rule 5
		{"z-nile/watch-trace.luau", "return 1\n"},               // rule 5
		{"z-nile/settings.luau", "return 1\n"},                  // rule 5
		{"z-nile/go/cmd/zn/lune.sum", "darwin-aarch64 bin 0\n"}, // rule 6
		{"z-nile/go/internal/payload/payload.go", "package payload\n"},
		{"z-nile/go/cmd/znpack/main.go", "package main\n"},
		{"z-nile/go/internal/lunepin/lunepin.go", "package lunepin\n"},
		{"z-nile/tests/tooling/bad.spec.luau", req("@znile/engine/lessons")}, // rule 7
		{"z-nile/tests/lib/bad.luau", req("@znile/lib/graph")},               // rule 7
		{"artillery/tests/meta/bad.spec.luau", req("@znile/lib/graph")},      // rule 7, a game home
		{"pickman/tests/bad.spec.luau", "local x = \"@znile/engine/x\"\n"},   // rule 7, any literal
		{"z-nile/tests/tooling/scripts.spec.luau", req("@scripts/lib/beta")}, // rule 7, root scripts
	} {
		root := cleanTree(t)
		put(t, root, c.rel, c.text)
		code, _, errOut := run(t, root)
		named := c.rel
		for _, pack := range LunePackaging {
			if strings.HasPrefix(c.rel, pack+"/") {
				named = pack // a packaging folder is named as a whole
			}
		}
		if code != 1 || !strings.Contains(errOut, named+": ") {
			t.Errorf("%s: exit %d, stderr %q", c.rel, code, errOut)
		}
	}
}

// A folder the walk cannot follow fails closed too: a symlinked z-nile/engine (or lib, scripts, a home's tests) to a
// folder of Luau, and a folder it cannot read, each name their path (R0319 final-review-001 F5).
func TestALinkOrAnUnreadableFolderFailsClosed(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{"z-nile/engine", "z-nile/lib", "scripts", "pickman/tests"} {
		root := cleanTree(t)
		_ = os.RemoveAll(filepath.Join(root, filepath.FromSlash(dir)))
		put(t, root, "elsewhere/main.luau", "return 1\n")
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(dir))), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "elsewhere"), filepath.Join(root, filepath.FromSlash(dir))); err != nil {
			t.Fatal(err)
		}
		if code, _, errOut := run(t, root); code != 1 || !strings.Contains(errOut, dir+": ") {
			t.Errorf("a symlinked %s: exit %d, stderr %q", dir, code, errOut)
		}
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode-000 folder") // the fixture's refusal needs a user the mode binds
	}
	root := cleanTree(t)
	put(t, root, "z-nile/engine/sub/main.luau", "return 1\n")
	sub := filepath.Join(root, "z-nile", "engine", "sub")
	if err := os.Chmod(sub, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })
	if code, _, errOut := run(t, root); code != 1 || !strings.Contains(errOut, "z-nile/engine/sub: ") {
		t.Errorf("an unreadable folder: exit %d, stderr %q", code, errOut)
	}
}

func TestRegistryAndFlags(t *testing.T) {
	t.Parallel()
	empty := t.TempDir()
	if code, _, errOut := run(t, empty); code != 1 || !strings.Contains(errOut, "projects.toml") {
		t.Errorf("no registry: exit %d %q", code, errOut)
	}
	root := cleanTree(t)
	put(t, root, "z-nile/projects.toml", "broken [\n")
	if code, _, errOut := run(t, root); code != 1 || errOut == "" {
		t.Errorf("unreadable registry: exit %d %q", code, errOut)
	}
	for _, args := range [][]string{{"--base"}, {"--root"}, {"--no-such-flag"}, {"x"}} {
		if code, _, errOut := run(t, root, args...); code != 2 || errOut == "" {
			t.Errorf("%v: exit %d %q", args, code, errOut)
		}
	}
}
