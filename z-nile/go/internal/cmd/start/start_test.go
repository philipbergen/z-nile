package start

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestStartUsageAndIssueRejection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001", "c0001.md"), []byte("---\nid: c0001\nslug: demo\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: dir, Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), env, nil); code == 0 {
		t.Fatal("expected usage failure with no args")
	}
	errBuf.Reset()
	if code := Run(context.Background(), env, []string{"c0001"}); code == 0 {
		t.Fatal("expected refusal when starting an issue")
	}
	if !strings.Contains(errBuf.String(), "only rafts are started") {
		t.Fatalf("unexpected stderr: %q", errBuf.String())
	}
}
