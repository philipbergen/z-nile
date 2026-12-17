package roots

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func runRoots(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(context.Background(), guardutil.Env{RepoRoot: root, Stdout: &out, Stderr: &errOut}, args)
	return code, out.String(), errOut.String()
}

func TestRootsRefusalsAndOutput(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	// Missing projects.toml exits 1.
	if code, _, errOut := runRoots(t, root); code != 1 || !strings.Contains(errOut, "z-nile/roots:") {
		t.Errorf("missing projects.toml: exit %d stderr %q", code, errOut)
	}

	// Malformed projects.toml exits 1.
	if err := os.MkdirAll(filepath.Join(root, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z-nile/projects.toml"), []byte("not valid toml [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runRoots(t, root); code != 1 || !strings.Contains(errOut, "z-nile/roots:") {
		t.Errorf("malformed projects.toml: exit %d stderr %q", code, errOut)
	}

	// Valid registry.
	if err := os.WriteFile(filepath.Join(root, "z-nile/projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runRoots(t, root, "--luau-dirs", "unknown"); code != 2 || out != "" || !strings.Contains(errOut, "no project unknown") {
		t.Errorf("--luau-dirs unknown: exit %d out %q err %q", code, out, errOut)
	}
	if code, out, errOut := runRoots(t, root, "--projects"); code != 0 || errOut != "" || strings.TrimSpace(out) != "z-nile\tz-nile\t.trackers/z-nile" {
		t.Errorf("--projects: exit %d out %q err %q", code, out, errOut)
	}
	if code, out, errOut := runRoots(t, root, "--luau-dirs", "z-nile"); code != 0 || errOut != "" || strings.TrimSpace(out) != "z-nile .trackers/z-nile" {
		t.Errorf("--luau-dirs z-nile: exit %d out %q err %q", code, out, errOut)
	}
}
