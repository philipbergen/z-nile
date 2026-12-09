package gitx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cleanTestPath() string {
	var kept []string
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.Clean(seg), string(filepath.Separator)+"z-nile"+string(filepath.Separator)+"bin") || filepath.Clean(seg) == "z-nile/bin" {
			continue
		}
		kept = append(kept, seg)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func TestRunEnvAndPlumbingCommitEnvIsolateProcessEnv(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	other := t.TempDir()

	if _, _, err := Run(ctx, dir, nil, "init", "-q", "-b", "main"); err != nil {
		t.Fatalf("init dir: %v", err)
	}
	if _, _, err := Run(ctx, other, nil, "init", "-q", "-b", "main"); err != nil {
		t.Fatalf("init other: %v", err)
	}

	// Hostile process env pointing GIT_DIR at other repo; explicit clean env must ignore it.
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)

	cleanEnv := []string{
		"PATH=" + cleanTestPath(),
		"HOME=" + t.TempDir(),
	}
	sha, err := PlumbingCommit(ctx, dir, []TreeChange{
		{Path: "hello.txt", Content: []byte("world\n"), Mode: "100644"},
	}, CommitOptions{
		Message:     "isolated commit",
		AuthorName:  "Env Tester",
		AuthorEmail: "env@example.invalid",
		UpdateRef:   "refs/heads/main",
		Env:         cleanEnv,
	})
	if err != nil {
		t.Fatalf("PlumbingCommit with clean Env failed: %v", err)
	}
	out, _, err := RunEnv(ctx, dir, cleanEnv, nil, "show", sha+":hello.txt")
	if err != nil || out != "world\n" {
		t.Fatalf("expected hello.txt in dir, got %q (err=%v)", out, err)
	}
	if _, _, err := RunEnv(ctx, other, cleanEnv, nil, "rev-parse", "--verify", "refs/heads/main"); err == nil {
		t.Fatalf("expected other repo to stay empty, but refs/heads/main exists")
	}
	if _, _, err := RunEnv(ctx, dir, []string{"PATH="}, nil, "status"); err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Fatalf("expected empty PATH lookup error, got %v", err)
	}
}
