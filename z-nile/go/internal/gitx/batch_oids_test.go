package gitx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func oidTestEnvWithSpy(t *testing.T, realGit, logPath, stdinLog string) []string {
	t.Helper()
	shimDir := t.TempDir()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	script := "#!/usr/bin/env bash\n" +
		"printf '%s\\n' \"$*\" >> " + quote(logPath) + "\n" +
		"cat > " + quote(stdinLog) + "\n" +
		"exec " + quote(realGit) + " \"$@\" < " + quote(stdinLog) + "\n"
	p := filepath.Join(shimDir, "git")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatalf("write spy git: %v", err)
	}
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return env
}

func seedOIDRepo(t *testing.T) (dir string, blob1, blob2, treeOID, commitOID string) {
	t.Helper()
	ctx := context.Background()
	dir = t.TempDir()
	if _, _, err := Run(ctx, dir, nil, "init", "-q", "-b", "main"); err != nil {
		t.Fatalf("init: %v", err)
	}
	b1, err := HashObjectEnv(ctx, dir, nil, []byte("hello world\n"))
	if err != nil {
		t.Fatalf("hash b1: %v", err)
	}
	b2, err := HashObjectEnv(ctx, dir, nil, []byte("second blob\n"))
	if err != nil {
		t.Fatalf("hash b2: %v", err)
	}
	commit, err := PlumbingCommit(ctx, dir, []TreeChange{
		{Path: "a.txt", Content: []byte("hello world\n"), Mode: "100644"},
		{Path: "b.txt", Content: []byte("second blob\n"), Mode: "100644"},
	}, CommitOptions{
		Message:     "seed",
		AuthorName:  "Test",
		AuthorEmail: "test@example.invalid",
		UpdateRef:   "refs/heads/main",
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	tr, _, err := Run(ctx, dir, nil, "rev-parse", commit+"^{tree}")
	if err != nil {
		t.Fatalf("rev-parse tree: %v", err)
	}
	return dir, strings.ToLower(b1), strings.ToLower(b2), strings.ToLower(strings.TrimSpace(tr)), strings.ToLower(commit)
}

func TestBatchReadOIDsEnvEmptyAndInvalidSkipGit(t *testing.T) {
	t.Parallel()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	dir, _, _, _, _ := seedOIDRepo(t)
	logPath := filepath.Join(t.TempDir(), "git.log")
	stdinLog := filepath.Join(t.TempDir(), "stdin.log")
	env := oidTestEnvWithSpy(t, realGit, logPath, stdinLog)

	got, err := BatchReadOIDsEnv(context.Background(), dir, env, nil)
	if err != nil {
		t.Fatalf("empty oids error: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("empty oids got %#v, want empty non-nil map", got)
	}
	if raw, err := os.ReadFile(logPath); err == nil && len(raw) > 0 {
		t.Fatalf("empty oids must not invoke git; saw %q", string(raw))
	}

	invalids := []string{
		"",
		"abc123",
		strings.Repeat("g", 40),
		strings.Repeat("a", 39),
		strings.Repeat("a", 41),
		strings.Repeat("a", 40) + "\n",
		strings.Repeat("a", 40) + "\r",
		strings.Repeat("a", 40) + "\x00",
	}
	for _, bad := range invalids {
		if _, err := BatchReadOIDsEnv(context.Background(), dir, env, []string{bad}); err == nil {
			t.Errorf("expected error for invalid oid %q", bad)
		}
	}
	if raw, err := os.ReadFile(logPath); err == nil && len(raw) > 0 {
		t.Fatalf("invalid oids must not invoke git; saw %q", string(raw))
	}
}

func TestBatchReadOIDsEnvDeduplicatesLowercaseSingleCall(t *testing.T) {
	t.Parallel()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("lookpath git: %v", err)
	}
	dir, b1, b2, _, _ := seedOIDRepo(t)
	logPath := filepath.Join(t.TempDir(), "git.log")
	stdinLog := filepath.Join(t.TempDir(), "stdin.log")
	env := oidTestEnvWithSpy(t, realGit, logPath, stdinLog)

	input := []string{strings.ToUpper(b1), b1, strings.ToUpper(b2), b2, strings.ToUpper(b1)}
	got, err := BatchReadOIDsEnv(context.Background(), dir, env, input)
	if err != nil {
		t.Fatalf("BatchReadOIDsEnv: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if string(got[b1]) != "hello world\n" {
		t.Fatalf("got[b1] = %q, want %q", string(got[b1]), "hello world\n")
	}
	if string(got[b2]) != "second blob\n" {
		t.Fatalf("got[b2] = %q, want %q", string(got[b2]), "second blob\n")
	}

	rawLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("expected git spy log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(rawLog)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 git call, got %d: %v", len(lines), lines)
	}
	if lines[0] != "cat-file --batch --buffer" {
		t.Fatalf("unexpected git args: %q, want %q", lines[0], "cat-file --batch --buffer")
	}

	rawStdin, err := os.ReadFile(stdinLog)
	if err != nil {
		t.Fatalf("expected stdin spy log: %v", err)
	}
	wantStdin := b1 + "\n" + b2 + "\n"
	if string(rawStdin) != wantStdin {
		t.Fatalf("stdin = %q, want %q", string(rawStdin), wantStdin)
	}
}

func TestBatchReadOIDsEnvFailsOnMissingAndNonBlob(t *testing.T) {
	t.Parallel()
	dir, b1, _, treeOID, commitOID := seedOIDRepo(t)
	ctx := context.Background()

	missingOID := strings.Repeat("0", 40)
	if _, err := BatchReadOIDsEnv(ctx, dir, nil, []string{b1, missingOID}); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing oid: got err=%v, want missing error", err)
	}
	if _, err := BatchReadOIDsEnv(ctx, dir, nil, []string{b1, treeOID}); err == nil || !strings.Contains(err.Error(), "blob") {
		t.Fatalf("tree oid: got err=%v, want not-a-blob error", err)
	}
	if _, err := BatchReadOIDsEnv(ctx, dir, nil, []string{commitOID}); err == nil || !strings.Contains(err.Error(), "blob") {
		t.Fatalf("commit oid: got err=%v, want not-a-blob error", err)
	}
}
