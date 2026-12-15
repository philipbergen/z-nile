package watchcheck

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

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

func runWatchCheck(t *testing.T, root string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Stdout: &out, Stderr: &errOut}, nil)
	return code, out.String(), errOut.String()
}

func TestWatchCheckRefusalsAndPass(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	// Missing projects.toml fails closed with exit 1.
	if code, _, errOut := runWatchCheck(t, root); code != 1 || errOut == "" {
		t.Errorf("missing projects.toml: exit %d stderr %q", code, errOut)
	}

	// Malformed projects.toml fails closed with exit 1.
	put(t, root, "z-nile/projects.toml", "broken [\n")
	if code, _, errOut := runWatchCheck(t, root); code != 1 || errOut == "" {
		t.Errorf("malformed projects.toml: exit %d stderr %q", code, errOut)
	}

	// Missing watch file for a spec fails closed with exit 1.
	put(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	put(t, root, "z-nile/lib/a.luau", "return 1\n")
	put(t, root, "z-nile/tests/tooling/a.spec.luau", "return {}\n")
	if code, _, errOut := runWatchCheck(t, root); code != 1 || !strings.Contains(errOut, "has no watch file") {
		t.Errorf("missing watch file: exit %d stderr %q", code, errOut)
	}

	// Sound watch file exits 0 with empty output.
	put(t, root, "z-nile/tests/tooling/a.watch.txt", "z-nile/lib/a.luau\n")
	if code, out, errOut := runWatchCheck(t, root); code != 0 || out != "" || errOut != "" {
		t.Errorf("sound watch file: exit %d out %q err %q", code, out, errOut)
	}
}
