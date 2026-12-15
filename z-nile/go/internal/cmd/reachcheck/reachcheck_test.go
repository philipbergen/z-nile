package reachcheck

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRun(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const registry = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	write("z-nile/projects.toml", registry)
	write("z-nile/tests/meta/a.spec.luau", "req"+"uire(x)")
	write("sub/sound/z-nile/projects.toml", registry)
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"a problem", nil, 1, "z-nile/tests/meta/a.spec.luau: line 1: untraceable dynamic require\n"},
		{"a sound root, from the caller's folder", []string{"--", "--root", "sound"}, 0, ""},
		{"no registry", []string{"--root", "nope"}, 1, "reach-check: no z-nile/projects.toml in nope: the tracker refuses to guess the project roots\n"},
		{"a base without git", []string{"--base", "main"}, 1, "reach-check: cannot read base main: " + root + " is not a git checkout\n"},
		{"no value", []string{"--base"}, 2, usage + "\n"},
		{"unknown", []string{"x"}, 2, "reach-check: unknown argument x\n"},
	} {
		var out, errOut bytes.Buffer
		env := guardutil.Env{RepoRoot: root, RelCwd: "sub", Environ: os.Environ(), Stdout: &out, Stderr: &errOut}
		if code := Run(context.Background(), env, c.args); code != c.code || out.String()+errOut.String() != c.want {
			t.Errorf("%s: %d %q%q", c.name, code, out.String(), errOut.String())
		}
	}
}
