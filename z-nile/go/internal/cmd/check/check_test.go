package check

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

func setupCheckRepo(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	issueDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "c0001")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: demo\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCheckRunsAndPreservesExit75AndRefusesACList(t *testing.T) {
	dir := setupCheckRepo(t, "#!/usr/bin/env bash\necho ok\nexit 0\n")
	var out, errBuf bytes.Buffer
	env := guardutil.Env{RepoRoot: dir, Environ: gittest.Env(t), Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), env, []string{"c0001"}); code != 0 {
		t.Fatalf("expected exit 0, got %d (%s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "=== c0001 check.sh") {
		t.Fatalf("missing header in %q", out.String())
	}

	// AC_LIST refused.
	envList := guardutil.Env{RepoRoot: dir, Environ: deliveryutil.WithEnvOverride(gittest.Env(t), "AC_LIST", "1"), Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), envList, []string{"c0001"}); code != 1 {
		t.Fatalf("expected exit 1 with AC_LIST=1, got %d", code)
	}

	// Exit 75 preserved.
	dir75 := setupCheckRepo(t, "#!/usr/bin/env bash\nexit 75\n")
	errBuf.Reset()
	env75 := guardutil.Env{RepoRoot: dir75, Environ: gittest.Env(t), Stdout: &out, Stderr: &errBuf}
	if code := Run(context.Background(), env75, []string{"c0001"}); code != deliveryutil.ExitNotStarted {
		t.Fatalf("expected exit 75 preserved, got %d", code)
	}
	// F1 (final-review-001): the not-started line sh.exitIfNotStarted prints, once.
	if got := errBuf.String(); !strings.HasSuffix(got, deliveryutil.NotStartedMessage+"\n") || strings.Count(got, "the gate did not start") != 1 {
		t.Fatalf("exit 75 must say the gate did not start, once: %q", got)
	}
}
