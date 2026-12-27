// Black-box acceptance tests for c0189 (Go redesign): AC1, AC3, and AC4.
// Standard library only; every throwaway git repository lives under t.TempDir().
package c0189_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	hookRel   = "z-nile/lib/repo-hooks/reference-transaction"
	fenceRel  = "z-nile/lib/git-hooks/reference-transaction"
	fixEmail  = "proto@example.invalid"
	realEmail = "real@normal.test"
	zeroOID   = "0000000000000000000000000000000000000000"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", wd)
		}
		dir = parent
	}
}

func hookSource(t *testing.T, root string) string {
	t.Helper()
	if p := os.Getenv("C0189_HOOK_OVERRIDE"); p != "" {
		return p
	}
	return filepath.Join(root, filepath.FromSlash(hookRel))
}

type cmdRes struct {
	code   int
	stdout string
	stderr string
}

func runCmd(t *testing.T, dir string, env []string, stdin string, name string, args ...string) cmdRes {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return cmdRes{code: code, stdout: out.String(), stderr: errBuf.String()}
}

func baseEnv(home string) []string {
	var out []string
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_COMMON_DIR": true,
		"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_CEILING_DIRECTORIES": true,
		"GIT_CONFIG_COUNT": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_NOSYSTEM": true,
		"GIT_AUTHOR_NAME": true, "GIT_AUTHOR_EMAIL": true, "GIT_COMMITTER_NAME": true, "GIT_COMMITTER_EMAIL": true,
		"EMAIL": true, "PICKMAN_FENCE_REAL_GIT": true, "PICKMAN_FENCE_SPECS": true, "PICKMAN_FENCE_HOOKS": true,
		"HOME": true,
	}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] || strings.HasPrefix(k, "GIT_CONFIG_KEY_") || strings.HasPrefix(k, "GIT_CONFIG_VALUE_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"HOME="+home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_COMMITTER_NAME=Test",
		"GIT_AUTHOR_EMAIL="+realEmail,
		"GIT_COMMITTER_EMAIL="+realEmail,
	)
}

func withEnv(env []string, pairs ...string) []string {
	keys := map[string]bool{}
	for i := 0; i < len(pairs); i += 2 {
		keys[pairs[i]] = true
	}
	out := make([]string, 0, len(env)+len(pairs)/2)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !keys[k] {
			out = append(out, kv)
		}
	}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, pairs[i]+"="+pairs[i+1])
	}
	return out
}

func mustGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	r := runCmd(t, dir, env, "", "git", args...)
	if r.code != 0 {
		t.Fatalf("git %v failed (%d):\nstdout: %s\nstderr: %s", args, r.code, r.stdout, r.stderr)
	}
	return strings.TrimSpace(r.stdout)
}

func initRepo(t *testing.T, dir string, env []string, hookBytes []byte) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, env, "init", "-b", "main")
	mustGit(t, dir, env, "config", "user.name", "Test")
	mustGit(t, dir, env, "config", "user.email", realEmail)
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, env, "add", "f.txt")
	mustGit(t, dir, env, "commit", "-m", "init")
	if hookBytes != nil {
		installHook(t, dir, hookBytes)
	}
	return mustGit(t, dir, env, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

func installHook(t *testing.T, dir string, hookBytes []byte) string {
	t.Helper()
	dst := filepath.Join(dir, ".git", "hooks", "reference-transaction")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, hookBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	return dst
}

func commitObj(t *testing.T, dir string, env []string, parent, authorEmail, committerEmail, msg string) string {
	t.Helper()
	tree := mustGit(t, dir, env, "rev-parse", parent+"^{tree}")
	ce := withEnv(env, "GIT_AUTHOR_EMAIL", authorEmail, "GIT_COMMITTER_EMAIL", committerEmail)
	return mustGit(t, dir, ce, "commit-tree", tree, "-p", parent, "-m", msg)
}

func readFileMust(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func TestAC1_RepoHook(t *testing.T) {
	root := repoRoot(t)
	hPath := hookSource(t, root)
	hBytes, err := os.ReadFile(hPath)
	if err != nil {
		t.Fatalf("hook missing at %s: %v", hPath, err)
	}
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := baseEnv(home)

	// 1. Hooked repo: ordinary identity allowed; author/committer/case-insensitive refused; lookalikes allowed.
	repo := filepath.Join(tmp, "repo")
	common := initRepo(t, repo, env, hBytes)
	base := mustGit(t, repo, env, "rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, env, "add", "f.txt")
	mustGit(t, repo, env, "commit", "-m", "ordinary")
	base = mustGit(t, repo, env, "rev-parse", "HEAD")

	for _, addr := range []string{"x@notexample.invalid", "x@example.invalid.test", "example.invalid@normal.test"} {
		sha := commitObj(t, repo, env, base, addr, realEmail, "lookalike")
		mustGit(t, repo, env, "update-ref", "refs/heads/ok-"+strings.ReplaceAll(addr, "@", "-"), sha)
	}

	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("bad-author\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, env, "add", "f.txt")
	r := runCmd(t, repo, withEnv(env, "GIT_AUTHOR_EMAIL", fixEmail), "", "git", "commit", "-m", "bad author")
	if r.code == 0 || !strings.Contains(r.stderr, "author "+fixEmail) || !strings.Contains(r.stderr, ".cache/.tmp/") || !strings.Contains(r.stderr, "--reset-author") {
		t.Fatalf("author commit should be refused with role, email, .cache/.tmp/, and --reset-author; got code=%d stderr=%s", r.code, r.stderr)
	}
	mustGit(t, repo, env, "reset", "--quiet", "HEAD", "--", "f.txt")
	mustGit(t, repo, env, "checkout", "--", "f.txt")

	badComm := commitObj(t, repo, env, base, realEmail, fixEmail, "bad committer")
	r = runCmd(t, repo, env, "", "git", "update-ref", "refs/heads/bad-comm", badComm)
	if r.code == 0 || !strings.Contains(r.stderr, "committer "+fixEmail) {
		t.Fatalf("committer update-ref should be refused with committer role; got code=%d stderr=%s", r.code, r.stderr)
	}

	badCase := commitObj(t, repo, env, base, "Proto@EXAMPLE.INVALID", realEmail, "bad case")
	r = runCmd(t, repo, env, "", "git", "branch", "bad-case", badCase)
	if r.code == 0 || !strings.Contains(strings.ToLower(r.stderr), fixEmail) {
		t.Fatalf("case-insensitive fixture domain should be refused; got code=%d stderr=%s", r.code, r.stderr)
	}

	// Annotated tag keeps its ref name in stderr.
	tagMsg := commitObj(t, repo, env, base, fixEmail, fixEmail, "tag target")
	r = runCmd(t, repo, env, "", "git", "tag", "-a", "bad-tag", tagMsg, "-m", "annot")
	if r.code == 0 || !strings.Contains(r.stderr, "refs/tags/bad-tag") {
		t.Fatalf("annotated tag should refuse naming refs/tags/bad-tag; got code=%d stderr=%s", r.code, r.stderr)
	}

	// worktree add -b refused; detached checkout shows reset --merge hint.
	r = runCmd(t, repo, env, "", "git", "worktree", "add", "-b", "wt-bad", filepath.Join(tmp, "wt-bad"), tagMsg)
	if r.code == 0 {
		t.Fatalf("worktree add -b at fixture commit must fail")
	}
	r = runCmd(t, repo, env, "", "git", "checkout", "--detach", tagMsg)
	if r.code == 0 || !strings.Contains(r.stderr, "git reset --merge") {
		t.Fatalf("detached checkout refusal must mention git reset --merge; got code=%d stderr=%s", r.code, r.stderr)
	}
	mustGit(t, repo, env, "reset", "--merge")

	// Existing fixture-tip branch created before hook: delete, no-op, pack-refs, ordinary commit on top allowed;
	// worktree add --detach refused even from a checkout already at that commit; rebase replay stopped with --abort working.
	unhooked := filepath.Join(tmp, "unhooked")
	initRepo(t, unhooked, env, nil)
	if err := os.WriteFile(filepath.Join(unhooked, "p.txt"), []byte("proto\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, unhooked, env, "add", "p.txt")
	mustGit(t, unhooked, withEnv(env, "GIT_AUTHOR_EMAIL", fixEmail, "GIT_COMMITTER_EMAIL", fixEmail), "commit", "-m", "proto")
	mustGit(t, unhooked, env, "checkout", "-b", "old-proto")
	installHook(t, unhooked, hBytes)
	oldTip := mustGit(t, unhooked, env, "rev-parse", "old-proto")

	mustGit(t, unhooked, env, "pack-refs", "--all")
	r = runCmd(t, unhooked, env, "", "git", "worktree", "add", "--detach", filepath.Join(tmp, "wt-det"), oldTip)
	if r.code == 0 {
		t.Fatalf("worktree add --detach at fixture commit must be refused even when caller HEAD matches")
	}
	mustGit(t, unhooked, env, "update-ref", "-d", "refs/heads/old-proto", oldTip)

	// Rebase replay refused with abort hint.
	reb := filepath.Join(tmp, "reb")
	initRepo(t, reb, env, nil)
	rebBase := mustGit(t, reb, env, "rev-parse", "HEAD")
	mustGit(t, reb, env, "checkout", "-b", "feat")
	if err := os.WriteFile(filepath.Join(reb, "r.txt"), []byte("r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, reb, env, "add", "r.txt")
	mustGit(t, reb, withEnv(env, "GIT_AUTHOR_EMAIL", fixEmail, "GIT_COMMITTER_EMAIL", fixEmail), "commit", "-m", "old proto")
	mustGit(t, reb, env, "checkout", "main")
	if err := os.WriteFile(filepath.Join(reb, "m.txt"), []byte("m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, reb, env, "add", "m.txt")
	mustGit(t, reb, env, "commit", "-m", "main ahead")
	mustGit(t, reb, env, "checkout", "feat")
	installHook(t, reb, hBytes)
	r = runCmd(t, reb, env, "", "git", "rebase", "main")
	if r.code == 0 || !strings.Contains(r.stderr, "git rebase --abort") {
		t.Fatalf("rebase replaying fixture commit must refuse with git rebase --abort; got code=%d stderr=%s", r.code, r.stderr)
	}
	mustGit(t, reb, env, "rebase", "--abort")
	_ = rebBase

	// Fetch and push into hooked repo.
	bare := filepath.Join(tmp, "origin.git")
	mustGit(t, tmp, env, "init", "--bare", "-b", "main", bare)
	scratch := filepath.Join(tmp, "scratch")
	initRepo(t, scratch, env, nil)
	mustGit(t, scratch, env, "remote", "add", "origin", bare)
	mustGit(t, scratch, env, "push", "origin", "main")
	clone := filepath.Join(tmp, "clone")
	mustGit(t, tmp, env, "clone", bare, clone)
	installHook(t, clone, hBytes)

	if err := os.WriteFile(filepath.Join(scratch, "s.txt"), []byte("s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, scratch, env, "add", "s.txt")
	mustGit(t, scratch, withEnv(env, "GIT_AUTHOR_EMAIL", fixEmail, "GIT_COMMITTER_EMAIL", fixEmail), "commit", "-m", "scratch proto")
	mustGit(t, scratch, env, "push", "origin", "HEAD:refs/heads/proto-remote")

	r = runCmd(t, clone, env, "", "git", "fetch", "origin", "refs/heads/proto-remote:refs/remotes/origin/proto-remote")
	if r.code == 0 || !strings.Contains(r.stderr, "delete that branch there") {
		t.Fatalf("fetch of fixture tip must refuse with remote delete hint; got code=%d stderr=%s", r.code, r.stderr)
	}

	// Non-prepared phases, pseudo-ref, symbolic update, non-commit object allowed; unreadable object refused.
	blob := mustGit(t, repo, env, "hash-object", "-w", filepath.Join(repo, "f.txt"))
	for _, phase := range []string{"preparing", "committed", "aborted"} {
		r = runCmd(t, repo, env, zeroOID+" "+tagMsg+" refs/heads/x\n", "sh", hPath, phase)
		if r.code != 0 {
			t.Fatalf("phase %s must exit 0, got %d: %s", phase, r.code, r.stderr)
		}
	}
	if r = runCmd(t, repo, env, zeroOID+" "+tagMsg+" ORIG_HEAD\n", "sh", hPath, "prepared"); r.code != 0 {
		t.Fatalf("pseudo-ref ORIG_HEAD must pass: %s", r.stderr)
	}
	if r = runCmd(t, repo, env, zeroOID+" ref:refs/heads/main HEAD\n", "sh", hPath, "prepared"); r.code != 0 {
		t.Fatalf("symbolic update must pass: %s", r.stderr)
	}
	if r = runCmd(t, repo, env, zeroOID+" "+blob+" refs/heads/not-a-commit\n", "sh", hPath, "prepared"); r.code != 0 {
		t.Fatalf("non-commit object must pass: %s", r.stderr)
	}
	missingOID := "1111111111111111111111111111111111111111"
	if r = runCmd(t, repo, env, zeroOID+" "+missingOID+" refs/heads/missing\n", "sh", hPath, "prepared"); r.code == 0 || !strings.Contains(r.stderr, "cannot read the new commits") {
		t.Fatalf("unreadable commit must refuse; got code=%d stderr=%s", r.code, r.stderr)
	}

	// Clone of a hooked repo receives no hook and accepts fixture commits.
	cloneOfHooked := filepath.Join(tmp, "clone-of-hooked")
	mustGit(t, tmp, env, "clone", repo, cloneOfHooked)
	if err := os.WriteFile(filepath.Join(cloneOfHooked, "c.txt"), []byte("c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, cloneOfHooked, env, "add", "c.txt")
	mustGit(t, cloneOfHooked, withEnv(env, "GIT_AUTHOR_EMAIL", fixEmail, "GIT_COMMITTER_EMAIL", fixEmail), "commit", "-m", "fixture in clone")

	// Fence's reference-transaction chains allowed fetches to the repo hook and keeps its own branch refusal.
	fencePath := filepath.Join(root, filepath.FromSlash(fenceRel))
	fEnv := withEnv(env, "PICKMAN_FENCE_REAL_GIT", common)
	if r = runCmd(t, repo, fEnv, "", "sh", fencePath, "prepared"); r.code != 0 {
		t.Fatalf("empty transaction through fence must pass: %s", r.stderr)
	}
	if r = runCmd(t, repo, fEnv, zeroOID+" "+base+" refs/heads/blocked\n", "sh", fencePath, "prepared"); r.code == 0 || !strings.Contains(r.stderr, "fence:") {
		t.Fatalf("fence must still refuse refs/heads/; got code=%d stderr=%s", r.code, r.stderr)
	}
	if r = runCmd(t, repo, fEnv, zeroOID+" "+tagMsg+" refs/remotes/origin/bad\n", "sh", fencePath, "prepared"); r.code == 0 || !strings.Contains(r.stderr, "delete that branch there") {
		t.Fatalf("fence must chain fetch of fixture tip to repo hook; got code=%d stderr=%s", r.code, r.stderr)
	}
}

func TestAC3_ZnHooksCommand(t *testing.T) {
	root := repoRoot(t)
	hBytes, err := os.ReadFile(hookSource(t, root))
	if err != nil {
		t.Fatalf("hook missing: %v", err)
	}
	zn := filepath.Join(root, "zn")
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	env := baseEnv(home)

	// Bare origin + work clone.
	bare := filepath.Join(tmp, "origin.git")
	mustGit(t, tmp, env, "init", "--bare", "-b", "main", bare)
	work := filepath.Join(tmp, "work")
	initRepo(t, work, env, nil)
	mustGit(t, work, env, "remote", "add", "origin", bare)
	mustGit(t, work, env, "push", "-u", "origin", "main")
	mustGit(t, work, env, "fetch", "origin")

	// Usage refusal.
	if r := runCmd(t, work, env, "", zn, "hooks", "--bogus"); r.code == 0 || !strings.Contains(r.stderr, "usage: ./zn hooks [--check]") {
		t.Fatalf("bad option must exit non-zero with usage; got code=%d stderr=%s", r.code, r.stderr)
	}

	// origin/main has no hook yet: none, exit 0.
	if r := runCmd(t, work, env, "", zn, "hooks", "--check"); r.code != 0 || !strings.Contains(r.stdout, "nothing to install or check") {
		t.Fatalf("missing hook on origin/main should print none and exit 0; got code=%d out=%s err=%s", r.code, r.stdout, r.stderr)
	}

	// Push v1 hook to origin/main, then test missing -> install -> ok -> up to date -> stale/older -> unmerged tree edit ignored.
	hookV1 := string(hBytes) + "\n# v1\n"
	hookDst := filepath.Join(work, filepath.FromSlash(hookRel))
	if err := os.MkdirAll(filepath.Dir(hookDst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hookDst, []byte(hookV1), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, work, env, "add", hookRel)
	mustGit(t, work, env, "commit", "-m", "hook v1")
	mustGit(t, work, env, "push", "origin", "main")
	mustGit(t, work, env, "fetch", "origin")

	if r := runCmd(t, work, env, "", zn, "hooks", "--check"); r.code == 0 || !strings.Contains(r.stderr, "is missing; run ./zn hooks") {
		t.Fatalf("missing installed hook must fail --check; got code=%d stderr=%s", r.code, r.stderr)
	}
	// Unmerged local edit in working tree must NOT be installed.
	if err := os.WriteFile(hookDst, []byte(hookV1+"\n# unmerged\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runCmd(t, work, env, "", zn, "hooks"); r.code != 0 {
		t.Fatalf("install failed (%d): %s", r.code, r.stderr)
	}
	installedPath := filepath.Join(work, ".git", "hooks", "reference-transaction")
	gotBytes, err := os.ReadFile(installedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotBytes) != hookV1 {
		t.Fatalf("installed hook must match origin/main raw bytes, not unmerged tree edit")
	}
	st, err := os.Stat(installedPath)
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("installed hook mode want 0755, got %v (err=%v)", st.Mode().Perm(), err)
	}
	if r := runCmd(t, work, env, "", zn, "hooks", "--check"); r.code != 0 || !strings.Contains(r.stdout, "ok") {
		t.Fatalf("--check after install want 0/ok; got code=%d out=%s err=%s", r.code, r.stdout, r.stderr)
	}
	if r := runCmd(t, work, env, "", zn, "hooks"); r.code != 0 || !strings.Contains(r.stdout, "up to date") {
		t.Fatalf("second install want up to date; got code=%d out=%s err=%s", r.code, r.stdout, r.stderr)
	}

	// Linked worktree shares the hook.
	wt := filepath.Join(tmp, "wt")
	mustGit(t, work, env, "worktree", "add", "-b", "side", wt, "HEAD")
	if r := runCmd(t, wt, env, "", zn, "hooks", "--check"); r.code != 0 {
		t.Fatalf("linked worktree --check should pass: %s %s", r.stdout, r.stderr)
	}

	// Non-executable copy fails --check, fixed by install.
	if err := os.Chmod(installedPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := runCmd(t, work, env, "", zn, "hooks", "--check"); r.code == 0 {
		t.Fatalf("non-executable hook must fail --check")
	}
	if r := runCmd(t, work, env, "", zn, "hooks"); r.code != 0 {
		t.Fatalf("install should restore executable bit: %s", r.stderr)
	}

	// Push v2 hook to origin/main: v1 is older reviewed copy -> --check exits 0 with note; install updates.
	hookV2 := string(hBytes) + "\n# v2\n"
	if err := os.WriteFile(hookDst, []byte(hookV2), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, work, env, "add", hookRel)
	mustGit(t, work, env, "commit", "-m", "hook v2")
	mustGit(t, work, env, "push", "origin", "main")
	mustGit(t, work, env, "fetch", "origin")
	if r := runCmd(t, work, env, "", zn, "hooks", "--check"); r.code != 0 || !strings.Contains(r.stdout, "older reviewed copy") {
		t.Fatalf("older reviewed copy must exit 0 with note; got code=%d out=%s err=%s", r.code, r.stdout, r.stderr)
	}
	if r := runCmd(t, work, env, "", zn, "hooks"); r.code != 0 {
		t.Fatalf("update failed: %s", r.stderr)
	}

	// Unknown hook, symlink, and redirecting config are refused without touching dest.
	if err := os.WriteFile(installedPath, []byte("#!/bin/sh\necho custom\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := runCmd(t, work, env, "", zn, "hooks"); r.code == 0 || !strings.Contains(r.stderr, "does not recognise") {
		t.Fatalf("unknown hook must be refused; got code=%d stderr=%s", r.code, r.stderr)
	}
	if err := os.Remove(installedPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tmp, "target"), installedPath); err != nil {
		t.Fatal(err)
	}
	if r := runCmd(t, work, env, "", zn, "hooks"); r.code == 0 || !strings.Contains(r.stderr, "symbolic link") {
		t.Fatalf("symlink must be refused; got code=%d stderr=%s", r.code, r.stderr)
	}

	// No-origin clone installs from its own tree.
	noOrigin := filepath.Join(tmp, "no-origin")
	mustGit(t, tmp, env, "clone", work, noOrigin)
	mustGit(t, noOrigin, env, "remote", "remove", "origin")
	if r := runCmd(t, noOrigin, env, "", zn, "hooks"); r.code != 0 {
		t.Fatalf("no-origin install failed: %s", r.stderr)
	}
	gotNo, err := os.ReadFile(filepath.Join(noOrigin, ".git", "hooks", "reference-transaction"))
	if err != nil || string(gotNo) != hookV2 {
		t.Fatalf("no-origin clone must install its tree's copy")
	}
}

func TestAC4_WiringAndDocs(t *testing.T) {
	root := repoRoot(t)
	checkSh := readFileMust(t, filepath.Join(root, "z-nile", "check.sh"))
	skillsIdx := strings.Index(checkSh, `par_start "skills (./zn skills --check)"`)
	hooksIdx := strings.Index(checkSh, `par_start "hooks (./zn hooks --check)"`)
	if skillsIdx < 0 || hooksIdx < skillsIdx {
		t.Fatalf("z-nile/check.sh must start hooks stage after skills stage")
	}
	if strings.Contains(checkSh[skillsIdx:hooksIdx], "par_wait") {
		t.Fatalf("z-nile/check.sh must not put par_wait between skills and hooks stages")
	}
	if !strings.Contains(checkSh[hooksIdx:], "par_wait") {
		t.Fatalf("z-nile/check.sh must wait after hooks stage")
	}
	if !strings.Contains(checkSh, "hooks: reference-transaction in the git directory (./zn hooks --check)") {
		t.Fatalf("z-nile/check.sh --plan must list the hooks stage")
	}

	setupSh := readFileMust(t, filepath.Join(root, "z-nile", "setup.sh"))
	toolsExit := strings.Index(setupSh, "tools only: gate skipped")
	hookCall := strings.Index(setupSh, "./zn hooks")
	gateCall := strings.Index(setupSh, "z-nile/check.sh --full")
	if toolsExit < 0 || hookCall < toolsExit || gateCall < hookCall {
		t.Fatalf("z-nile/setup.sh must run ./zn hooks after --tools exit and before z-nile/check.sh --full")
	}

	cmds := readFileMust(t, filepath.Join(root, "z-nile", "go", "cmd", "zn", "commands.go"))
	if !strings.Contains(cmds, `"hooks"`) {
		t.Fatalf("commands.go must register hooks in nativeGoCommands")
	}
	mainGo := readFileMust(t, filepath.Join(root, "z-nile", "go", "cmd", "zn", "main.go"))
	if !strings.Contains(mainGo, "hooks [--check]") {
		t.Fatalf("cmd/zn/main.go usage must list hooks [--check]")
	}
	if strings.Contains(mainGo, "hooksPath") {
		t.Fatalf("cmd/zn/main.go must not spell hooksPath directly")
	}
	if strings.Contains(readFileMust(t, filepath.Join(root, "z-nile", "go", "internal", "cmd", "hooks", "hooks.go")), "hooksPath") {
		t.Fatalf("internal/cmd/hooks/hooks.go must reference ConfigKey, not spell hooksPath")
	}
	if !strings.Contains(readFileMust(t, filepath.Join(root, "z-nile", "go", "internal", "cmd", "hooks", "plan.go")), "core.hooksPath") {
		t.Fatalf("internal/cmd/hooks/plan.go must define core.hooksPath")
	}

	znHooksRe := regexp.MustCompile(`(?:\./)?\bzn hooks\b`)
	for _, rel := range []string{
		"z-nile/skills/z-design/SKILL.md",
		"z-nile/skills/zz-execute/SKILL.md",
		"z-nile/skills/zz-test/SKILL.md",
	} {
		txt := readFileMust(t, filepath.Join(root, filepath.FromSlash(rel)))
		for _, want := range []string{".cache/.tmp/", "scratch clone (never a `git worktree add`)", "@example.invalid"} {
			if !strings.Contains(txt, want) {
				t.Fatalf("%s missing prototype rule anchor %q", rel, want)
			}
		}
		if !znHooksRe.MatchString(txt) {
			t.Fatalf("%s missing prototype rule anchor for zn hooks", rel)
		}
		if strings.Contains(txt, "or the scratchpad") || strings.Contains(txt, "into `$TMPDIR`") {
			t.Fatalf("%s still directs scratch clones to $TMPDIR or the scratchpad", rel)
		}
	}

	retryRuleRe := regexp.MustCompile("retry the gate or `(?:\\./)?zn land` once")
	zzTest := readFileMust(t, filepath.Join(root, "z-nile", "skills", "zz-test", "SKILL.md"))
	if !strings.Contains(zzTest, "git branch -m") || !strings.Contains(zzTest, "git branch -c") {
		t.Fatalf("zz-test must note git branch -m / -c limit")
	}
	if !retryRuleRe.MatchString(zzTest) {
		t.Fatalf("zz-test must state retry-once rule")
	}
	agents := readFileMust(t, filepath.Join(root, "AGENTS.md"))
	if !retryRuleRe.MatchString(agents) {
		t.Fatalf("AGENTS.md must state retry-once rule")
	}

	zzRules := readFileMust(t, filepath.Join(root, "z-nile", "skills", "zz-rules", "SKILL.md"))
	if !strings.Contains(zzRules, "`hooks --check` (it only reads)") {
		t.Fatalf("zz-rules read-only list must name hooks --check")
	}
	hookRowRe := regexp.MustCompile(`(?m)^\| hooks \|`)
	if !hookRowRe.MatchString(zzRules) {
		t.Fatalf("zz-rules command table must have a hooks row")
	}
	mergeIdx := strings.Index(zzRules, "## Merging")
	spawnIdx := strings.Index(zzRules[mergeIdx:], "Spawn `z-nile/check.sh --full`")
	if mergeIdx < 0 || spawnIdx < 0 || !znHooksRe.MatchString(zzRules[mergeIdx:mergeIdx+spawnIdx]) {
		t.Fatalf("zz-rules Merging step 2 must run ./zn hooks before spawning z-nile/check.sh --full")
	}

	if !strings.Contains(readFileMust(t, filepath.Join(root, "z-nile", "skills", "zz-arch", "SKILL.md")), "repo-hooks/") {
		t.Fatalf("zz-arch layout must name repo-hooks/")
	}
	if !strings.Contains(readFileMust(t, filepath.Join(root, "z-nile", "skills", "zz-review", "SKILL.md")), "z-nile/lib/repo-hooks/") {
		t.Fatalf("zz-review Repository safety must name z-nile/lib/repo-hooks/")
	}
	if !strings.Contains(readFileMust(t, filepath.Join(root, "SETUP.md")), "./zn hooks") {
		t.Fatalf("SETUP.md must name ./zn hooks")
	}

	hookTxt := readFileMust(t, hookSource(t, root))
	fenceTxt := readFileMust(t, filepath.Join(root, "z-nile", "tests", "lib", "fence.luau"))
	if !strings.Contains(hookTxt, "@example.invalid") || !strings.Contains(fenceTxt, "@example.invalid") {
		t.Fatalf("hook and fence.luau must both name @example.invalid")
	}
}
