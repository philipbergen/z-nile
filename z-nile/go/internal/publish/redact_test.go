package publish

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gitx"
)

func cleanTestPath() string {
	var kept []string
	for _, seg := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.Clean(seg), string(filepath.Separator)+"z-nile"+string(filepath.Separator)+"bin") || filepath.Clean(seg) == "z-nile/bin" {
			continue
		}
		kept = append(kept, seg)
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func TestRedactAndRemoteWords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	baseEnv := []string{"PATH=" + cleanTestPath(), "HOME=" + t.TempDir()}
	if _, _, err := gitx.RunEnv(ctx, dir, baseEnv, nil, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gitx.RunEnv(ctx, dir, baseEnv, nil, "remote", "add", "origin", "https://alice@example.invalid/org/tracker.git"); err != nil {
		t.Fatal(err)
	}

	raw := "fatal: Authentication failed for 'https://alice@example.invalid/org/tracker.git/' (also https://example.invalid/org/tracker)"
	// Without ZN_FRONT_DOOR=1, text stays untouched.
	if got := RemoteWords(ctx, dir, baseEnv, raw); got != raw {
		t.Fatalf("without ZN_FRONT_DOOR=1 expected unchanged, got %q", got)
	}

	fdEnv := append(append([]string{}, baseEnv...), "ZN_FRONT_DOOR=1")
	redacted := RemoteWords(ctx, dir, fdEnv, raw)
	if strings.Contains(redacted, "example.invalid") {
		t.Fatalf("expected URL redacted, got %q", redacted)
	}
	if !strings.Contains(redacted, "<the tracker's address>") {
		t.Fatalf("expected placeholder, got %q", redacted)
	}
	if strings.Contains(redacted, "ssh-add") {
		t.Fatalf("did not expect login hint without ZN_NO_TERMINAL=1: %q", redacted)
	}

	noTermEnv := append(append([]string{}, fdEnv...), "ZN_NO_TERMINAL=1")
	withHint := RemoteWords(ctx, dir, noTermEnv, raw)
	if !strings.Contains(withHint, "zn has no terminal") || !strings.Contains(withHint, "ssh-add") {
		t.Fatalf("expected login hint under ZN_NO_TERMINAL=1, got %q", withHint)
	}
}

// serial: changes the process's environment (t.Setenv)
func TestCommitEnvIgnoresProcessBrokerEnv(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	bare := filepath.Join(root, "origin.git")
	work := filepath.Join(root, "work")
	cleanEnv := []string{"PATH=" + cleanTestPath(), "HOME=" + t.TempDir()}
	if _, _, err := gitx.RunEnv(ctx, root, cleanEnv, nil, "init", "-q", "--bare", "-b", "main", bare); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gitx.RunEnv(ctx, root, cleanEnv, nil, "init", "-q", "-b", "main", work); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gitx.RunEnv(ctx, work, cleanEnv, nil, "remote", "add", "origin", bare); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(work, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(work, ".trackers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".trackers", "next"), []byte("issue 10 alpha-beta\nraft 10 gamma-delta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gitx.RunEnv(ctx, work, cleanEnv, nil, "add", "-A"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gitx.RunEnv(ctx, work, cleanEnv, nil, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-qm", "seed"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gitx.RunEnv(ctx, work, cleanEnv, nil, "push", "-q", "-u", "origin", "main"); err != nil {
		t.Fatal(err)
	}

	// Process sets invalid broker; non-nil opts.Env omits ZN_PUBLISH_BROKER so Commit must push directly.
	t.Setenv("ZN_PUBLISH_BROKER", "/nonexistent/broker/dir")
	res, err := Commit(ctx, work, func(snap Snapshot) ([]Change, error) {
		return []Change{{Path: CounterFile, Content: "issue 11 alpha-gamma\nraft 10 gamma-delta\n"}}, nil
	}, func() string { return "tracker: bump counter" }, Options{
		AuthorName:  "T",
		AuthorEmail: "t@example.invalid",
		Env:         cleanEnv,
	})
	if err != nil {
		t.Fatalf("Commit failed despite clean Env omitting broker: %v", err)
	}
	if res.SHA == "" {
		t.Fatalf("expected non-empty commit SHA")
	}
}
