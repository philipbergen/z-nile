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
	return PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

// serial: changes the process's environment (t.Setenv)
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

func TestDarwinGitPureRules(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	usrBin := filepath.Join(tmp, "usr", "bin")
	cltBin := filepath.Join(tmp, "clt", "usr", "bin")
	xcodeBin := filepath.Join(tmp, "xcode", "usr", "bin")
	for _, d := range []string{usrBin, cltBin, xcodeBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(path, body string, mode os.FileMode) string {
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	shim1 := mk(filepath.Join(usrBin, "git"), "#!/bin/sh\n# libxcselect.dylib\n", 0o755)
	shim2 := mk(filepath.Join(tmp, "shim2"), "#!/bin/sh\n# com.apple.dt.xcode_select.tool-shim\n", 0o755)
	oversize := mk(filepath.Join(tmp, "big"), "#!/bin/sh\n# libxcselect.dylib\n"+strings.Repeat("x", maxXcrunShimBytes), 0o755)
	nonExec := mk(filepath.Join(tmp, "noexec"), "#!/bin/sh\n# libxcselect.dylib\n", 0o644)
	emptyFile := mk(filepath.Join(tmp, "empty"), "", 0o755)
	nonShim := mk(filepath.Join(tmp, "plain"), "#!/bin/sh\necho git\n", 0o755)
	cand1 := mk(filepath.Join(cltBin, "git"), "#!/bin/sh\necho clt\n", 0o755)
	cand2 := mk(filepath.Join(xcodeBin, "git"), "#!/bin/sh\necho xcode\n", 0o755)

	if !IsXcrunGitShim(shim1) || !IsXcrunGitShim(shim2) {
		t.Fatal("expected both shim markers to match")
	}
	for _, no := range []string{"", tmp, oversize, nonExec, emptyFile, nonShim, cand1, filepath.Join(tmp, "missing")} {
		if IsXcrunGitShim(no) {
			t.Errorf("IsXcrunGitShim(%q) = true, want false", no)
		}
	}

	cands := []string{cand1, cand2}
	if got := preferRealGit("darwin", shim1, shim1, cands); got != cand1 {
		t.Fatalf("preferRealGit(darwin shim) = %q, want %q", got, cand1)
	}
	if got := preferRealGit("darwin", shim1, shim1, []string{filepath.Join(tmp, "no/git"), cand2}); got != cand2 {
		t.Fatalf("preferRealGit(fallback cand2) = %q, want %q", got, cand2)
	}
	if got := preferRealGit("linux", shim1, shim1, cands); got != shim1 {
		t.Fatalf("preferRealGit(linux) = %q, want unchanged", got)
	}
	if got := preferRealGit("darwin", nonShim, nonShim, cands); got != nonShim {
		t.Fatalf("preferRealGit(nonShim) = %q, want unchanged", got)
	}
	if got := preferRealGit("darwin", "/opt/homebrew/bin/git", shim1, cands); got != "/opt/homebrew/bin/git" {
		t.Fatalf("preferRealGit(custom) = %q, want unchanged", got)
	}

	if got := preferRealGitPath("darwin", "/opt/hb:"+usrBin+":/bin", shim1, cands); got != "/opt/hb:"+cltBin+":"+usrBin+":/bin" {
		t.Fatalf("preferRealGitPath(insert) = %q", got)
	}
	if got := preferRealGitPath("darwin", "/tmp/only:/bin", shim1, cands); got != "/tmp/only:/bin" {
		t.Fatalf("preferRealGitPath(no usrBin) = %q", got)
	}
	if got := preferRealGitPath("darwin", xcodeBin+":"+usrBin+":/bin", shim1, cands); got != xcodeBin+":"+usrBin+":/bin" {
		t.Fatalf("preferRealGitPath(xcode already ahead) = %q", got)
	}
	if got := preferRealGitPath("darwin", usrBin+":"+cltBin+":/bin", shim1, cands); got != cltBin+":"+usrBin+":/bin" {
		t.Fatalf("preferRealGitPath(dedup after) = %q", got)
	}
	if got := preferRealGitPath("linux", usrBin+":/bin", shim1, cands); got != usrBin+":/bin" {
		t.Fatalf("preferRealGitPath(linux) = %q", got)
	}
}
