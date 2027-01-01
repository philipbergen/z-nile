package approve_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/approve"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
)

func d0880CleanEnv(t *testing.T) []string {
	t.Helper()
	vars := []string{
		"ZN_CLI=",
		"ZN_DISPATCH=",
		"ZN_PUBLISH_BROKER=",
		"PICKMAN_PUBLISH=",
		"ZN_APPROVE_IN=",
		"ZN_APPROVE_RUN=",
		"ZN_APPROVE_SESSION=",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
	}
	for _, marker := range stateutil.AgentMarkers {
		vars = append(vars, marker+"=")
	}
	return gittest.Env(t, vars...)
}

func d0880ExplainerHTML(t *testing.T, id, doc, checkText string) string {
	t.Helper()
	parts, err := query.BuildContract(doc, checkText, nil, "")
	if err != nil {
		t.Fatalf("BuildContract(%s): %v", id, err)
	}
	hash := query.HashContract(parts)
	return `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="` + hash + `"><title>` + id + `</title></head><body>
<section id="idea"><p>Test explainer for ` + id + `.</p></section>
<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>
<section id="changes"><p>No touched modules.</p></section>
<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>
<section id="choices"><div class="choice"><ul class="pros"><li>ok</li></ul><ul class="cons"><li>none</li></ul></div></section>
</body></html>`
}

type d0880Fixture struct {
	t      *testing.T
	main   string
	wt     string
	wtGit  string
	env    []string
	prov01 string
}

func d0880SeedWorktree(t *testing.T, seedExistingApprovalFor02 bool) *d0880Fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mainDir := filepath.Join(base, "main")
	wtDir := filepath.Join(base, "wt-approve")
	env := d0880CleanEnv(t)

	git := func(dir string, args ...string) string {
		t.Helper()
		return strings.TrimSpace(gittest.Run(t, dir, env, args...))
	}
	write := func(dir, rel, content string, mode os.FileMode) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}

	git(base, "init", "-q", "-b", "main", mainDir)
	git(mainDir, "config", "user.name", gittest.Name)
	git(mainDir, "config", "user.email", gittest.Email)

	write(mainDir, "z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n", 0o644)
	checkText := "#!/usr/bin/env bash\nexit 0\n"
	prov01 := "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:" + gittest.Name + " | - |\n"

	for _, tc := range []struct {
		id   string
		slug string
	}{
		{"c0001", "one"},
		{"c0002", "two"},
	} {
		dir := ".trackers/demo/issues/" + tc.id
		doc := "---\nid: " + tc.id + "\ntype: chore\ntitle: Title " + tc.id + "\nslug: " + tc.slug + "\ndesign: ready\nrisk: normal\n---\n\n# " + tc.id + "\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
		write(mainDir, dir+"/"+tc.id+".md", doc, 0o644)
		write(mainDir, dir+"/check.sh", checkText, 0o755)
		write(mainDir, dir+"/explainer.html", d0880ExplainerHTML(t, tc.id, doc, checkText), 0o644)
	}
	// c0001 has a pre-existing provenance.md (no approval.md); c0002 has neither unless requested.
	write(mainDir, ".trackers/demo/issues/c0001/provenance.md", prov01, 0o644)
	if seedExistingApprovalFor02 {
		oldDoc := "---\nid: c0002\ntype: chore\ntitle: Title c0002\nslug: two\ndesign: ready\nrisk: normal\n---\n\n# c0002\n\n## Problem\nOld.\n\n## Solution\nS.\n\n## Acceptance criteria\n- AC1: ok\n\n## Open to the human\nnone\n"
		oldParts, err := query.BuildContract(oldDoc, checkText, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		oldHash := query.HashContract(oldParts)
		oldEncoded, err := query.EncodePartHashes(query.PartHashes(oldParts))
		if err != nil {
			t.Fatal(err)
		}
		write(mainDir, ".trackers/demo/issues/c0002/approval.md", "# approval\nwhen\twho\thash\tparts\n2026-12-01T00:00:00Z\thuman:"+gittest.Name+"\t"+oldHash+"\t"+oldEncoded+"\n", 0o644)
	}
	git(mainDir, "add", "-A")
	git(mainDir, "commit", "-q", "-m", "seed")
	git(mainDir, "worktree", "add", "-q", "-b", "prep-d0880-test", wtDir, "HEAD")
	wtGit := git(wtDir, "rev-parse", "--absolute-git-dir")

	return &d0880Fixture{
		t:      t,
		main:   mainDir,
		wt:     wtDir,
		wtGit:  wtGit,
		env:    env,
		prov01: prov01,
	}
}

func (f *d0880Fixture) git(args ...string) string {
	f.t.Helper()
	return strings.TrimSpace(gittest.Run(f.t, f.wt, f.env, args...))
}

func (f *d0880Fixture) approve(ids ...string) (int, string, string) {
	f.t.Helper()
	var stdout, stderr bytes.Buffer
	env := guardutil.Env{
		RepoRoot: f.wt,
		Environ:  f.env,
		Stdout:   &stdout,
		Stderr:   &stderr,
	}
	code := approve.RunWithOptions(context.Background(), env, ids, approve.Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		OpenPage:     func(string) error { return nil },
	})
	return code, stdout.String(), stderr.String()
}

func d0880InstallTransientLockShim(t *testing.T, f *d0880Fixture) (addHitsPath, commitHitsPath string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	shimDir := t.TempDir()
	addHitsPath = filepath.Join(shimDir, "add.hits")
	commitHitsPath = filepath.Join(shimDir, "commit.hits")
	lockPath := filepath.Join(f.wtGit, "index.lock")

	script := `#!/bin/sh
real_git="` + realGit + `"
lock_path="` + lockPath + `"
add_hits="` + addHitsPath + `"
commit_hits="` + commitHitsPath + `"

subcmd=""
skip_next=0
for arg in "$@"; do
  if [ "$skip_next" -eq 1 ]; then
    skip_next=0
    continue
  fi
  case "$arg" in
    -C|-c|--git-dir|--work-tree|--namespace|--super-prefix|--config-env)
      skip_next=1
      ;;
    -*)
      ;;
    *)
      subcmd="$arg"
      break
      ;;
  esac
done

inject_once() {
  hit_file="$1"
  shift
  if [ ! -f "$hit_file" ]; then
    printf '1\n' > "$hit_file"
    : > "$lock_path"
    "$real_git" "$@"
    rc=$?
    rm -f "$lock_path"
    exit "$rc"
  fi
}

case "$subcmd" in
  add)
    inject_once "$add_hits" "$@"
    ;;
  commit)
    inject_once "$commit_hits" "$@"
    ;;
esac

exec "$real_git" "$@"
`
	shimPath := filepath.Join(shimDir, "git")
	if err := os.WriteFile(shimPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write git shim: %v", err)
	}
	updated := make([]string, 0, len(f.env)+1)
	foundPath := false
	for _, kv := range f.env {
		if strings.HasPrefix(kv, "PATH=") {
			updated = append(updated, "PATH="+shimDir+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
			foundPath = true
		} else {
			updated = append(updated, kv)
		}
	}
	if !foundPath {
		updated = append(updated, "PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	f.env = updated
	return addHitsPath, commitHitsPath
}

func TestD0880AC1_TransientIndexLockRetry(t *testing.T) {
	t.Parallel()

	t.Run("single issue retries transient index.lock in work.record", func(t *testing.T) {
		t.Parallel()
		f := d0880SeedWorktree(t, false)
		addHits, commitHits := d0880InstallTransientLockShim(t, f)

		code, out, errOut := f.approve("c0001")
		if code != 0 {
			t.Fatalf("expected exit 0 after transient index.lock clears, got %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		if _, err := os.Stat(addHits); err != nil {
			t.Fatalf("expected git add to hit injected index.lock at least once, stat err=%v", err)
		}
		if _, err := os.Stat(commitHits); err != nil {
			t.Fatalf("expected git commit to hit injected index.lock at least once, stat err=%v", err)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after approval, got:\n%s", st)
		}
		if subj := f.git("log", "-1", "--format=%s"); subj != "tracker: approve c0001" {
			t.Fatalf("unexpected commit subject: %q", subj)
		}
	})

	t.Run("batch approves retry transient index.lock in commitWorktreeBatch", func(t *testing.T) {
		t.Parallel()
		f := d0880SeedWorktree(t, false)
		addHits, commitHits := d0880InstallTransientLockShim(t, f)

		code, out, errOut := f.approve("c0001", "c0002")
		if code != 0 {
			t.Fatalf("expected exit 0 after transient index.lock clears in batch, got %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		if _, err := os.Stat(addHits); err != nil {
			t.Fatalf("expected batch git add to hit injected index.lock at least once, stat err=%v", err)
		}
		if _, err := os.Stat(commitHits); err != nil {
			t.Fatalf("expected batch git commit to hit injected index.lock at least once, stat err=%v", err)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after batch approval, got:\n%s", st)
		}
		if subj := f.git("log", "-1", "--format=%s"); subj != "tracker: approve c0001 c0002" {
			t.Fatalf("unexpected batch commit subject: %q", subj)
		}
	})
}

func TestD0880AC2_StaleIndexLockRollback(t *testing.T) {
	t.Parallel()

	t.Run("single issue rolls back files and preserves stale index.lock", func(t *testing.T) {
		t.Parallel()
		f := d0880SeedWorktree(t, false)
		lock := filepath.Join(f.wtGit, "index.lock")
		if err := os.WriteFile(lock, []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}

		code, out, errOut := f.approve("c0001")
		if code == 0 {
			t.Fatalf("expected non-zero exit with persistent index.lock, got 0\nstdout:\n%s", out)
		}
		if !strings.Contains(strings.ToLower(errOut), "index.lock") {
			t.Fatalf("expected stderr to mention index.lock, got:\n%s", errOut)
		}
		// Non-goal: never delete, steal, or overwrite index.lock.
		lockBytes, err := os.ReadFile(lock)
		if err != nil || string(lockBytes) != "stale" {
			t.Fatalf("expected stale index.lock to remain untouched, got bytes=%q err=%v", string(lockBytes), err)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after rollback, got:\n%s", st)
		}
		if _, err := os.Stat(filepath.Join(f.wt, ".trackers/demo/issues/c0001/approval.md")); !os.IsNotExist(err) {
			t.Fatalf("expected newly created approval.md to be removed on rollback, err=%v", err)
		}
		gotProv, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0001/provenance.md"))
		if err != nil || string(gotProv) != f.prov01 {
			t.Fatalf("expected provenance.md restored to original bytes, got %q err=%v", string(gotProv), err)
		}
		// A subsequent approve immediately succeeds without dirty-worktree errors.
		if code2, out2, errOut2 := f.approve("c0001"); code2 != 0 {
			t.Fatalf("expected follow-up approve to succeed after lock removal, got %d\nstdout:\n%s\nstderr:\n%s", code2, out2, errOut2)
		}
	})

	t.Run("batch rolls back existing and new files and preserves stale index.lock", func(t *testing.T) {
		t.Parallel()
		f := d0880SeedWorktree(t, true)
		origApp02, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0002/approval.md"))
		if err != nil {
			t.Fatal(err)
		}
		lock := filepath.Join(f.wtGit, "index.lock")
		if err := os.WriteFile(lock, []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}

		code, out, errOut := f.approve("c0001", "c0002")
		if code == 0 {
			t.Fatalf("expected non-zero exit with persistent index.lock in batch, got 0\nstdout:\n%s", out)
		}
		if !strings.Contains(strings.ToLower(errOut), "index.lock") {
			t.Fatalf("expected stderr to mention index.lock, got:\n%s", errOut)
		}
		lockBytes, err := os.ReadFile(lock)
		if err != nil || string(lockBytes) != "stale" {
			t.Fatalf("expected stale index.lock to remain untouched, got bytes=%q err=%v", string(lockBytes), err)
		}
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after batch rollback, got:\n%s", st)
		}
		if _, err := os.Stat(filepath.Join(f.wt, ".trackers/demo/issues/c0001/approval.md")); !os.IsNotExist(err) {
			t.Fatalf("expected c0001 approval.md removed on rollback, err=%v", err)
		}
		if _, err := os.Stat(filepath.Join(f.wt, ".trackers/demo/issues/c0002/provenance.md")); !os.IsNotExist(err) {
			t.Fatalf("expected c0002 provenance.md removed on rollback, err=%v", err)
		}
		gotProv01, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0001/provenance.md"))
		if err != nil || string(gotProv01) != f.prov01 {
			t.Fatalf("expected c0001 provenance.md restored, got %q err=%v", string(gotProv01), err)
		}
		gotApp02, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0002/approval.md"))
		if err != nil || string(gotApp02) != string(origApp02) {
			t.Fatalf("expected c0002 approval.md restored, got %q err=%v", string(gotApp02), err)
		}
		if code2, out2, errOut2 := f.approve("c0001", "c0002"); code2 != 0 {
			t.Fatalf("expected follow-up batch approve to succeed after lock removal, got %d\nstdout:\n%s\nstderr:\n%s", code2, out2, errOut2)
		}
	})
}

func TestD0880AC3_CommitFailureUnstagesAndRollsBack(t *testing.T) {
	t.Parallel()

	installFailingHook := func(t *testing.T, f *d0880Fixture) string {
		t.Helper()
		hooksDir := filepath.Join(filepath.Dir(f.main), "hooks")
		if err := os.MkdirAll(hooksDir, 0o755); err != nil {
			t.Fatal(err)
		}
		hookPath := filepath.Join(hooksDir, "pre-commit")
		if err := os.WriteFile(hookPath, []byte("#!/bin/sh\necho 'simulated commit failure' >&2\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.git("config", "core.hooksPath", hooksDir)
		return hookPath
	}

	t.Run("single issue unstages and restores files when git commit fails", func(t *testing.T) {
		t.Parallel()
		f := d0880SeedWorktree(t, false)
		hookPath := installFailingHook(t, f)

		code, out, _ := f.approve("c0001")
		if code == 0 {
			t.Fatalf("expected non-zero exit when pre-commit hook fails, got 0\nstdout:\n%s", out)
		}
		if cached := f.git("diff", "--cached", "--name-only"); cached != "" {
			t.Fatalf("expected staged paths to be unstaged after commit failure, got:\n%s", cached)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after commit failure rollback, got:\n%s", st)
		}
		if _, err := os.Stat(filepath.Join(f.wt, ".trackers/demo/issues/c0001/approval.md")); !os.IsNotExist(err) {
			t.Fatalf("expected newly created approval.md removed on commit rollback, err=%v", err)
		}
		gotProv, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0001/provenance.md"))
		if err != nil || string(gotProv) != f.prov01 {
			t.Fatalf("expected provenance.md restored on commit rollback, got %q err=%v", string(gotProv), err)
		}

		if err := os.Remove(hookPath); err != nil {
			t.Fatal(err)
		}
		if code2, out2, errOut2 := f.approve("c0001"); code2 != 0 {
			t.Fatalf("expected follow-up approve to succeed after hook removed, got %d\nstdout:\n%s\nstderr:\n%s", code2, out2, errOut2)
		}
	})

	t.Run("batch unstages and restores files when git commit fails", func(t *testing.T) {
		t.Parallel()
		f := d0880SeedWorktree(t, true)
		origApp02, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0002/approval.md"))
		if err != nil {
			t.Fatal(err)
		}
		hookPath := installFailingHook(t, f)

		code, out, _ := f.approve("c0001", "c0002")
		if code == 0 {
			t.Fatalf("expected non-zero exit when pre-commit hook fails in batch, got 0\nstdout:\n%s", out)
		}
		if cached := f.git("diff", "--cached", "--name-only"); cached != "" {
			t.Fatalf("expected staged paths to be unstaged after batch commit failure, got:\n%s", cached)
		}
		if st := f.git("status", "--porcelain"); st != "" {
			t.Fatalf("expected clean worktree after batch commit failure rollback, got:\n%s", st)
		}
		gotApp02, err := os.ReadFile(filepath.Join(f.wt, ".trackers/demo/issues/c0002/approval.md"))
		if err != nil || string(gotApp02) != string(origApp02) {
			t.Fatalf("expected c0002 approval.md restored on batch commit rollback, got %q err=%v", string(gotApp02), err)
		}

		if err := os.Remove(hookPath); err != nil {
			t.Fatal(err)
		}
		if code2, out2, errOut2 := f.approve("c0001", "c0002"); code2 != 0 {
			t.Fatalf("expected follow-up batch approve to succeed after hook removed, got %d\nstdout:\n%s\nstderr:\n%s", code2, out2, errOut2)
		}
	})
}
