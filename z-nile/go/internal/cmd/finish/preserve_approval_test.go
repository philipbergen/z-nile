package finish

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/store"
)

func writeValidApproval(t *testing.T, root string) string {
	t.Helper()
	tr, err := store.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	it, err := tr.Get("c0001")
	if err != nil {
		t.Fatal(err)
	}
	parts, _, err := query.CollectContract(root, tr.Registry, *it)
	if err != nil {
		t.Fatal(err)
	}
	ph := query.PartHashes(parts)
	row := "2026-12-01T00:00:00Z\tPat\t" + query.HashContract(parts) + "\tdesign=" + ph["design"] + ";check.sh=" + ph["check.sh"] + "\n"
	appFile := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0001", "approval.md")
	if err := os.WriteFile(appFile, []byte("# approval\nwhen\twho\thash\tparts\n"+row), 0o644); err != nil {
		t.Fatal(err)
	}
	return appFile
}

func TestFinishPreservesApprovalCommit(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	ctx := context.Background()

	issueDir := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0001")
	accDir := filepath.Join(issueDir, "acceptance")
	if err := os.MkdirAll(accDir, 0o755); err != nil {
		t.Fatal(err)
	}
	accFile := filepath.Join(accDir, "a_test.go")
	if err := os.WriteFile(accFile, []byte("package acc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", accFile)
	gitRun(t, root, "commit", "-m", "c0001: adapt acceptance test")

	appFile := writeValidApproval(t, root)
	gitRun(t, root, "add", appFile)
	gitRun(t, root, "commit", "-m", "tracker: approve c0001")

	// Non-acceptance edit after approval (like R0517's conflicts_test.go fix).
	if err := os.WriteFile(filepath.Join(root, "work.txt"), []byte("hello\nworld\nfix\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", "work.txt")
	gitRun(t, root, "commit", "-m", "R0001: non-acceptance fix")

	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"})
	if code != 0 {
		t.Fatalf("finish failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	if count := gitRun(t, root, "rev-list", "--count", "main..HEAD"); count != "2" {
		t.Fatalf("expected 2 commits above main (layer + preserved approval), got %s:\n%s", count, gitRun(t, root, "log", "--oneline", "main..HEAD"))
	}
	if subj := gitRun(t, root, "log", "-1", "--format=%s"); subj != "tracker: approve c0001" {
		t.Fatalf("expected trailing commit 'tracker: approve c0001', got %q", subj)
	}
	if files := gitRun(t, root, "show", "--name-only", "--format=", "HEAD"); files != ".trackers/pickman/issues/active/c0001/approval.md" {
		t.Fatalf("expected trailing commit to touch only approval.md, got %q", files)
	}
	prevFiles := gitRun(t, root, "show", "--name-only", "--format=", "HEAD~1")
	if strings.Contains(prevFiles, "approval.md") {
		t.Fatalf("expected squashed layer commit not to contain approval.md, got %q", prevFiles)
	}
}

func TestFinishDoesNotReplayStaleApprovalWhenAcceptanceChanged(t *testing.T) {
	t.Parallel()
	root, env := setupFinishFixture(t, "#!/usr/bin/env bash\nexit 0\n")
	ctx := context.Background()

	issueDir := filepath.Join(root, ".trackers", "pickman", "issues", "active", "c0001")
	accDir := filepath.Join(issueDir, "acceptance")
	if err := os.MkdirAll(accDir, 0o755); err != nil {
		t.Fatal(err)
	}
	accFile := filepath.Join(accDir, "a_test.go")
	if err := os.WriteFile(accFile, []byte("package acc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", accFile)
	gitRun(t, root, "commit", "-m", "c0001: adapt acceptance test")

	appFile := writeValidApproval(t, root)
	gitRun(t, root, "add", appFile)
	gitRun(t, root, "commit", "-m", "tracker: approve c0001")

	// Edit acceptance/ AFTER approval -> approval is genuinely stale, must NOT be replayed.
	if err := os.WriteFile(accFile, []byte("package acc\n// edited after approval\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "add", accFile)
	gitRun(t, root, "commit", "-m", "c0001: edit acceptance after approval")

	var out, errBuf bytes.Buffer
	code := Run(ctx, guardutil.Env{RepoRoot: root, Environ: env, Stdout: &out, Stderr: &errBuf}, []string{"c0001"})
	if code != 0 {
		t.Fatalf("finish failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	if count := gitRun(t, root, "rev-list", "--count", "main..HEAD"); count != "1" {
		t.Fatalf("expected 1 squashed commit when acceptance changed after approval, got %s:\n%s", count, gitRun(t, root, "log", "--oneline", "main..HEAD"))
	}
}
