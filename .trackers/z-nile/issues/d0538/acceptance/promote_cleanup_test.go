package d0538_acceptance_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	builtZN   string
	buildErr  error
)

func buildZN(t *testing.T) string {
	t.Helper()
	top := os.Getenv("D0538_TOP")
	if top == "" {
		t.Fatal("D0538_TOP is not set")
	}
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "d0538-zn-")
		if err != nil {
			buildErr = err
			return
		}
		out := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", out, "./cmd/zn")
		cmd.Dir = filepath.Join(top, "z-nile", "go")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			buildErr = &buildFailure{err: err, stderr: stderr.String()}
			return
		}
		builtZN = out
	})
	if buildErr != nil {
		t.Fatalf("failed to build zn: %v", buildErr)
	}
	return builtZN
}

type buildFailure struct {
	err    error
	stderr string
}

func (e *buildFailure) Error() string {
	return e.err.Error() + ": " + e.stderr
}

func realGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	for _, dir := range filepath.SplitList(cleanPath()) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("could not locate real git binary on PATH")
	return ""
}

func cleanPath() string {
	var kept []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		norm := filepath.ToSlash(filepath.Clean(dir))
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		kept = append(kept, dir)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func cleanEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	tmp := filepath.Join(t.TempDir(), "tmp")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"GOTMPDIR=" + tmp,
		"PATH=" + cleanPath(),
		"GIT_AUTHOR_NAME=d0538-test",
		"GIT_AUTHOR_EMAIL=d0538@example.invalid",
		"GIT_COMMITTER_NAME=d0538-test",
		"GIT_COMMITTER_EMAIL=d0538@example.invalid",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_DISPATCH=1",
		"AC_LIST=",
	}
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		env = append(env, "ZN_REAL_GIT="+g)
	}
	return append(env, extra...)
}

func withPrependedPath(env []string, dir string) []string {
	out := make([]string, len(env))
	copy(out, env)
	for i, kv := range out {
		if strings.HasPrefix(kv, "PATH=") {
			out[i] = "PATH=" + dir + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
			return out
		}
	}
	return append(out, "PATH="+dir)
}

func writeFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func gitRun(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(realGit(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %v failed: %v\nstdout=%s\nstderr=%s", args, err, stdout.String(), stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}

const cleanCheckScript = `#!/usr/bin/env bash
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
check "AC1: ok" true
finish
`

const minimalSpec = "--!strict\nlocal ok: boolean = true\nreturn ok\n"

func setupPromoteFixture(t *testing.T, env []string) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, env, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "tests", "meta", "architecture.spec.luau"), "--!strict\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "next"),
		"issue 10 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0001", "c0001.md"),
		"---\nid: c0001\ntype: chore\ntitle: Demo\nslug: demo\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-21\nstatus: prepared-a-b-c\n---\n\n# c0001\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0001", "acceptance", "smoke.spec.luau"),
		minimalSpec, 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0001", "check.sh"),
		cleanCheckScript, 0o755)
	gitRun(t, repo, env, "add", "-A")
	gitRun(t, repo, env, "commit", "-qm", "init")
	return repo
}

func setupCommitFixture(t *testing.T, env []string) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, env, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	writeFile(t, filepath.Join(repo, "z-nile", "settings.toml"),
		"[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "next"),
		"issue 10 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "rafts", "active", "R0001", "R0001.md"),
		"---\nid: R0001\nslug: sample-raft\nstatus: active\nissues: [c0001]\n---\n\n# R0001\n\n## Order & dependencies\n1. c0001\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "active", "c0001", "c0001.md"),
		"---\nid: c0001\ntype: chore\nslug: active-issue\nstatus: active\nraft: R0001\ntitle: active issue\n---\n\n# c0001\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0002", "c0002.md"),
		"---\nid: c0002\ntype: chore\nslug: backlog-issue\nstatus: prepared-a-b-c\nraft:\ntitle: backlog issue\n---\n\n# c0002\n", 0o644)
	writeFile(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "c0003", "c0003.md"),
		"---\nid: c0003\ntype: chore\nslug: done-issue\nstatus: done\nraft: R0000\ntitle: done issue\n---\n\n# c0003\n", 0o644)
	writeFile(t, filepath.Join(repo, "app.txt"), "v1\n", 0o644)
	gitRun(t, repo, env, "add", "-A")
	gitRun(t, repo, env, "commit", "-qm", "init")
	gitRun(t, repo, env, "checkout", "-q", "-b", "R0001/1/c0001")
	return repo
}

func runZN(ctx context.Context, zn, dir string, env []string, args ...string) (stdout, stderr string, code int, err error) {
	cmd := exec.CommandContext(ctx, zn, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			return outBuf.String(), errBuf.String(), exitErr.ExitCode(), nil
		}
		return outBuf.String(), errBuf.String(), -1, runErr
	}
	return outBuf.String(), errBuf.String(), 0, nil
}

func TestD0538AC1_PromoteCheckCleansUpOnSIGTERM(t *testing.T) {
	zn := buildZN(t)
	env := cleanEnv(t)
	repo := setupPromoteFixture(t, env)
	binDir := filepath.Join(t.TempDir(), "bin")
	marker := filepath.Join(t.TempDir(), "copied.ready")
	promotedRel := "z-nile/tests/" + "acceptance/c0001"
	promotedAbs := filepath.Join(repo, filepath.FromSlash(promotedRel))
	stubLSP := `#!/usr/bin/env bash
set -eu
if [[ ! -f "$EXPECTED_SPEC" ]]; then
  echo "expected promoted spec missing: $EXPECTED_SPEC" >&2
  exit 2
fi
echo ready > "$READY_MARKER"
exec sleep 30
`
	writeFile(t, filepath.Join(binDir, "luau-lsp"), stubLSP, 0o755)
	runEnv := append(withPrependedPath(env, binDir),
		"EXPECTED_SPEC="+filepath.Join(promotedAbs, "smoke.spec.luau"),
		"READY_MARKER="+marker,
	)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, zn, "promote-check", "c0001")
	cmd.Dir = repo
	cmd.Env = runEnv
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start promote-check: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
			t.Fatalf("timed out waiting for promoted copy marker\nstdout=%s\nstderr=%s", outBuf.String(), errBuf.String())
		}
		time.Sleep(25 * time.Millisecond)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal SIGTERM: %v", err)
	}
	waitErr := cmd.Wait()
	if _, err := os.Stat(promotedAbs); !os.IsNotExist(err) {
		t.Fatalf("promoted acceptance directory was left behind after SIGTERM: %s (stat err=%v; waitErr=%v)", promotedAbs, err, waitErr)
	}
	if waitErr == nil {
		t.Fatalf("expected non-zero exit after SIGTERM\nstdout=%s\nstderr=%s", outBuf.String(), errBuf.String())
	}
	if exitErr, ok := waitErr.(*exec.ExitError); !ok || exitErr.ExitCode() != 143 {
		t.Fatalf("expected exit code 143 (128+SIGTERM), got %v\nstdout=%s\nstderr=%s", waitErr, outBuf.String(), errBuf.String())
	}

	// Next uninterrupted promote-check must copy the spec again (not skip due to leftover dir).
	writeFile(t, filepath.Join(binDir, "luau-lsp"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	stdout, stderr, code, err := runZN(ctx, zn, repo, withPrependedPath(env, binDir), "promote-check", "c0001")
	if err != nil || code != 0 {
		t.Fatalf("follow-up promote-check failed: code=%d err=%v\nstdout=%s\nstderr=%s", code, err, stdout, stderr)
	}
	if !strings.Contains(stdout, "copied 1 acceptance specs") {
		t.Fatalf("follow-up promote-check did not copy 1 spec:\nstdout=%s\nstderr=%s", stdout, stderr)
	}
	if _, err := os.Stat(promotedAbs); !os.IsNotExist(err) {
		t.Fatalf("promoted acceptance directory left after follow-up promote-check: %s", promotedAbs)
	}
}

func TestD0538AC2_CommitRejectsLeftoverPromotedCopies(t *testing.T) {
	zn := buildZN(t)
	env := cleanEnv(t)
	repo := setupCommitFixture(t, env)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	baseHEAD := gitRun(t, repo, env, "rev-parse", "HEAD")

	// 1. Untracked leftover for active issue c0001 must be refused before staging.
	activeRel := "z-nile/tests/" + "acceptance/c0001"
	activeFile := filepath.Join(repo, filepath.FromSlash(activeRel), "smoke.spec.luau")
	writeFile(t, activeFile, minimalSpec, 0o644)
	stdout, stderr, code, err := runZN(ctx, zn, repo, env, "commit", "-m", "c0001: stray untracked")
	if err != nil || code == 0 {
		t.Fatalf("expected commit refusal for untracked %s, got code=%d err=%v\nstdout=%s\nstderr=%s", activeRel, code, err, stdout, stderr)
	}
	if !strings.Contains(stderr, activeRel) {
		t.Fatalf("refusal stderr must name %s, got:\n%s", activeRel, stderr)
	}
	if got := gitRun(t, repo, env, "rev-parse", "HEAD"); got != baseHEAD {
		t.Fatalf("HEAD moved on refused commit: %s -> %s", baseHEAD, got)
	}
	if staged := gitRun(t, repo, env, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("refused commit staged files early: %q", staged)
	}

	// 2. Staged leftover for backlog issue c0002 must also be refused.
	if err := os.RemoveAll(filepath.Join(repo, filepath.FromSlash(activeRel))); err != nil {
		t.Fatal(err)
	}
	backlogRel := "z-nile/tests/" + "acceptance/c0002"
	backlogFile := filepath.Join(repo, filepath.FromSlash(backlogRel), "smoke.spec.luau")
	writeFile(t, backlogFile, minimalSpec, 0o644)
	gitRun(t, repo, env, "add", filepath.ToSlash(filepath.Join(backlogRel, "smoke.spec.luau")))
	stdout, stderr, code, err = runZN(ctx, zn, repo, env, "commit", "-m", "c0001: stray staged")
	if err != nil || code == 0 {
		t.Fatalf("expected commit refusal for staged %s, got code=%d err=%v\nstdout=%s\nstderr=%s", backlogRel, code, err, stdout, stderr)
	}
	if !strings.Contains(stderr, backlogRel) {
		t.Fatalf("refusal stderr must name %s, got:\n%s", backlogRel, stderr)
	}
	if got := gitRun(t, repo, env, "rev-parse", "HEAD"); got != baseHEAD {
		t.Fatalf("HEAD moved on refused staged commit: %s -> %s", baseHEAD, got)
	}
	gitRun(t, repo, env, "reset", "-q", "HEAD")
	if err := os.RemoveAll(filepath.Join(repo, filepath.FromSlash(backlogRel))); err != nil {
		t.Fatal(err)
	}

	// 3. Wrong project home for c0001 (pickman instead of z-nile) must not be falsely rejected.
	wrongHomeRel := "pickman/tests/" + "acceptance/c0001/note.txt"
	writeFile(t, filepath.Join(repo, filepath.FromSlash(wrongHomeRel)), "other\n", 0o644)

	// 4. Adding under done issue c0003's promoted dir must be allowed.
	doneRel := "z-nile/tests/" + "acceptance/c0003/note.txt"
	writeFile(t, filepath.Join(repo, filepath.FromSlash(doneRel)), "done-ok\n", 0o644)

	// 5. Commit with both allowed additions succeeds.
	stdout, stderr, code, err = runZN(ctx, zn, repo, env, "commit", "-m", "c0001: allowed paths")
	if err != nil || code != 0 {
		t.Fatalf("expected commit to allow done/wrong-home paths, got code=%d err=%v\nstdout=%s\nstderr=%s", code, err, stdout, stderr)
	}

	// 6. Deleting a committed copy under an active issue's promoted dir must be allowed.
	writeFile(t, activeFile, minimalSpec, 0o644)
	gitRun(t, repo, env, "add", filepath.ToSlash(filepath.Join(activeRel, "smoke.spec.luau")))
	gitRun(t, repo, env, "commit", "-qm", "seed stray committed copy")
	gitRun(t, repo, env, "rm", "-q", filepath.ToSlash(filepath.Join(activeRel, "smoke.spec.luau")))
	stdout, stderr, code, err = runZN(ctx, zn, repo, env, "commit", "-m", "c0001: remove stray copy")
	if err != nil || code != 0 {
		t.Fatalf("expected commit to allow deletion of stray copy, got code=%d err=%v\nstdout=%s\nstderr=%s", code, err, stdout, stderr)
	}
}

func TestD0538AC3_UninterruptedPromoteCheckPreservesTrackedDest(t *testing.T) {
	zn := buildZN(t)
	env := cleanEnv(t)
	repo := setupPromoteFixture(t, env)
	binDir := filepath.Join(t.TempDir(), "bin")
	writeFile(t, filepath.Join(binDir, "luau-lsp"), "#!/usr/bin/env bash\nexit 0\n", 0o755)
	runEnv := withPrependedPath(env, binDir)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	promotedRel := "z-nile/tests/" + "acceptance/c0001"
	promotedAbs := filepath.Join(repo, filepath.FromSlash(promotedRel))

	// Normal uninterrupted run copies 1 spec, passes, and removes its transient copy.
	stdout, stderr, code, err := runZN(ctx, zn, repo, runEnv, "promote-check", "c0001")
	if err != nil || code != 0 {
		t.Fatalf("normal promote-check failed: code=%d err=%v\nstdout=%s\nstderr=%s", code, err, stdout, stderr)
	}
	if !strings.Contains(stdout, "copied 1 acceptance specs") || !strings.Contains(stdout, "promote-check OK") {
		t.Fatalf("unexpected promote-check output:\nstdout=%s\nstderr=%s", stdout, stderr)
	}
	if _, err := os.Stat(promotedAbs); !os.IsNotExist(err) {
		t.Fatalf("transient promoted copy left behind after normal run: %s", promotedAbs)
	}

	// Pre-existing tracked directory must never be deleted by withPromotedCopies cleanup.
	trackedFile := filepath.Join(promotedAbs, "keep.spec.luau")
	writeFile(t, trackedFile, minimalSpec, 0o644)
	gitRun(t, repo, env, "add", filepath.ToSlash(filepath.Join(promotedRel, "keep.spec.luau")))
	gitRun(t, repo, env, "commit", "-qm", "pre-existing tracked dest")

	stdout, stderr, code, err = runZN(ctx, zn, repo, runEnv, "promote-check", "c0001")
	if err != nil || code != 0 {
		t.Fatalf("promote-check with tracked dest failed: code=%d err=%v\nstdout=%s\nstderr=%s", code, err, stdout, stderr)
	}
	if _, err := os.Stat(trackedFile); err != nil {
		t.Fatalf("pre-existing tracked file was deleted by promote-check: %s (%v)", trackedFile, err)
	}
}
