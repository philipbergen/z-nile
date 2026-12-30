package trackerindex_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/statebus"
	"znile/internal/trackerindex"
)

type d0860Fixture struct {
	t       *testing.T
	origin  string
	repo    string
	gitDir  string
	log     string
	realGit string
	env     []string
	idx     *trackerindex.Index
}

func newD0860Fixture(t *testing.T) *d0860Fixture {
	t.Helper()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	shimDir := filepath.Join(tmp, "shim")
	logFile := filepath.Join(tmp, "git-log-calls.txt")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			cand := filepath.Join(dir, "git")
			if strings.HasSuffix(filepath.ToSlash(cand), "/z-nile/bin/git") {
				continue
			}
			if st, serr := os.Stat(cand); serr == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				realGit = cand
				break
			}
		}
	}
	if realGit == "" {
		var err error
		realGit, err = exec.LookPath("git")
		if err != nil {
			t.Fatalf("lookpath git: %v", err)
		}
	}
	shim := filepath.Join(shimDir, "git")
	script := fmt.Sprintf(`#!/bin/sh
is_log=0
has_fmt=0
range=""
for a in "$@"; do
  case "$a" in
    log) is_log=1 ;;
    --format=%%s) has_fmt=1 ;;
    *..*) range="$a" ;;
  esac
done
if [ "$is_log" -eq 1 ] && [ "$has_fmt" -eq 1 ]; then
  printf '%%s\n' "$range" >> %q
fi
exec %q "$@"
`, logFile, realGit)
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	baseEnv := make([]string, 0, len(os.Environ())+4)
	origPath := ""
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ZN_REAL_GIT=") {
			continue
		}
		if strings.HasPrefix(kv, "PATH=") {
			origPath = strings.TrimPrefix(kv, "PATH=")
			continue
		}
		baseEnv = append(baseEnv, kv)
	}
	if origPath == "" {
		origPath = "/usr/bin:/bin"
	}
	env := append(baseEnv,
		"PATH="+shimDir+string(os.PathListSeparator)+origPath,
		"GIT_AUTHOR_NAME=D0860 Tester",
		"GIT_AUTHOR_EMAIL=d0860@example.invalid",
		"GIT_COMMITTER_NAME=D0860 Tester",
		"GIT_COMMITTER_EMAIL=d0860@example.invalid",
	)

	f := &d0860Fixture{
		t:       t,
		origin:  origin,
		repo:    repo,
		gitDir:  filepath.Join(repo, ".git"),
		log:     logFile,
		realGit: realGit,
		env:     env,
	}
	f.git(tmp, "init", "-q", "--bare", "-b", "main", origin)
	f.git(tmp, "clone", "-q", origin, repo)
	f.write("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	f.write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI.\"\n")
	f.write("README.md", "seed\n")
	return f
}

func (f *d0860Fixture) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.realGit, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *d0860Fixture) write(rel, body string) {
	f.t.Helper()
	p := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *d0860Fixture) remove(rel string) {
	f.t.Helper()
	if err := os.RemoveAll(filepath.Join(f.repo, filepath.FromSlash(rel))); err != nil {
		f.t.Fatal(err)
	}
}

func (f *d0860Fixture) issueDoc(id, raft, where string) string {
	status := "prepared-a-b-c"
	switch where {
	case "active":
		status = "active-a-b-c"
	case "done":
		status = "done-a-b-c"
	}
	return fmt.Sprintf(
		"---\nid: %s\ntype: feature\ntitle: Issue %s\nslug: issue-%s\nraft: %s\ndepends_on: []\ntributary: ui\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-30\nstatus: %s\n---\n\n# %s\n",
		id, id, id, raft, status, id,
	)
}

func (f *d0860Fixture) raftDoc(raftID, member, where string) string {
	status := "prepared-a-b-c"
	switch where {
	case "active":
		status = "active-a-b-c"
	case "done":
		status = "done-a-b-c"
	}
	return fmt.Sprintf(
		"---\nid: %s\ntype: feature\ntitle: Raft %s\nslug: raft-%s\nissues: [%s]\ndepends_on: []\ntributary: ui\nrisk: normal\ndesign: ready\ncreated: 2026-12-30\nstatus: %s\n---\n\n# %s\n",
		raftID, raftID, raftID, member, status, raftID,
	)
}

func (f *d0860Fixture) putRaftAndIssue(raftID, issueID, where string) {
	f.t.Helper()
	sub := ""
	if where == "active" || where == "done" {
		sub = where + "/"
	}
	f.write(".trackers/z-nile/issues/"+sub+issueID+"/"+issueID+".md", f.issueDoc(issueID, raftID, where))
	f.write(".trackers/z-nile/rafts/"+sub+raftID+"/"+raftID+".md", f.raftDoc(raftID, issueID, where))
}

func (f *d0860Fixture) commitMain(msg string) string {
	f.t.Helper()
	f.git(f.repo, "add", "-A")
	f.git(f.repo, "commit", "-qm", msg)
	f.git(f.repo, "push", "-q", "origin", "main")
	return f.git(f.repo, "rev-parse", "HEAD")
}

func (f *d0860Fixture) createBranchCommit(branch, baseRef, file, msg string) string {
	f.t.Helper()
	f.git(f.repo, "checkout", "-q", "-B", branch, baseRef)
	f.write(file, msg+"\n")
	f.git(f.repo, "add", file)
	f.git(f.repo, "commit", "-qm", msg)
	sha := f.git(f.repo, "rev-parse", "HEAD")
	f.git(f.repo, "checkout", "-q", "main")
	return sha
}

func (f *d0860Fixture) newIndex() *trackerindex.Index {
	now := time.Unix(1_798_000_000, 0)
	f.idx = trackerindex.New(trackerindex.Config{
		RepoRoot:        f.repo,
		GitCommonDir:    f.gitDir,
		Env:             f.env,
		Bus:             &statebus.Bus{RepoRoot: f.repo, Env: f.env},
		LostAfter:       900 * time.Second,
		LostRemoveAfter: 1800 * time.Second,
		Clock:           func() time.Time { return now },
	})
	return f.idx
}

func (f *d0860Fixture) resetLog() {
	f.t.Helper()
	_ = os.Remove(f.log)
}

func (f *d0860Fixture) logCalls() []string {
	f.t.Helper()
	raw, err := os.ReadFile(f.log)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		f.t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func TestD0860AC1_LayerBuiltSkipsNonActiveRaftsAndKeepsBranchLinks(t *testing.T) {
	t.Parallel()
	f := newD0860Fixture(t)
	f.putRaftAndIssue("R0001", "f0001", "active")
	f.putRaftAndIssue("R0002", "f0002", "done")
	f.putRaftAndIssue("R0004", "f0004", "backlog")
	f.commitMain("seed rafts")

	f.createBranchCommit("R0001/1/f0001", "origin/main", "active.txt", "f0001: implement active")
	f.createBranchCommit("R0002/1/f0002", "origin/main", "done.txt", "f0002: implement done")
	f.createBranchCommit("R0003/1/f0003", "origin/main", "hist.txt", "f0003: historical untracked")
	f.createBranchCommit("R0004/1/f0004", "origin/main", "backlog.txt", "f0004: backlog branch")

	idx := f.newIndex()
	f.resetLog()
	snap, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("idx.Get failed: %v", err)
	}
	calls := f.logCalls()
	if len(calls) != 1 {
		t.Fatalf("expected exactly 1 git log --format=%%s call (active raft R0001 only), got %d: %v", len(calls), calls)
	}
	if !snap.Items["f0001"].Built {
		t.Fatalf("active issue f0001 Built = false, want true")
	}
	if snap.Items["f0002"].Built {
		t.Fatalf("done issue f0002 Built = true, want false")
	}
	if snap.Items["f0004"].Built {
		t.Fatalf("backlog issue f0004 Built = true, want false")
	}
	if got := snap.Items["f0001"].Links.Branch; got != "R0001/1/f0001" {
		t.Fatalf("f0001 Links.Branch = %q, want R0001/1/f0001", got)
	}
	if got := snap.Items["f0002"].Links.Branch; got != "R0002/1/f0002" {
		t.Fatalf("f0002 Links.Branch = %q, want R0002/1/f0002", got)
	}
}

func TestD0860AC2_LayerBuiltCachesByPrevAndBranchSHA(t *testing.T) {
	t.Parallel()
	f := newD0860Fixture(t)
	f.write(".trackers/z-nile/issues/active/f0001/f0001.md", f.issueDoc("f0001", "R0001", "active"))
	f.write(".trackers/z-nile/issues/active/f0002/f0002.md", f.issueDoc("f0002", "R0001", "active"))
	f.write(".trackers/z-nile/rafts/active/R0001/R0001.md",
		"---\nid: R0001\ntype: feature\ntitle: Raft R0001\nslug: raft-r0001\nissues: [f0001, f0002]\ndepends_on: []\ntributary: ui\nrisk: normal\ndesign: ready\ncreated: 2026-12-30\nstatus: active-a-b-c\n---\n\n# R0001\n")
	f.putRaftAndIssue("R0002", "f0003", "active")
	f.commitMain("seed two active rafts")

	f.createBranchCommit("R0001/1/f0001", "origin/main", "s1.txt", "tracker: start R0001/1/f0001")
	f.createBranchCommit("R0001/2/f0002", "R0001/1/f0001", "s2.txt", "f0002: build layer 2")
	f.createBranchCommit("R0002/1/f0003", "origin/main", "s3.txt", "f0003: build r0002")

	idx := f.newIndex()
	f.resetLog()
	snap1, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("cold Get failed: %v", err)
	}
	if got := len(f.logCalls()); got != 3 {
		t.Fatalf("cold Get git log calls = %d (%v), want 3", got, f.logCalls())
	}
	if snap1.Items["f0001"].Built || !snap1.Items["f0002"].Built || !snap1.Items["f0003"].Built {
		t.Fatalf("cold Built flags mismatch: f0001=%v f0002=%v f0003=%v",
			snap1.Items["f0001"].Built, snap1.Items["f0002"].Built, snap1.Items["f0003"].Built)
	}

	// 1. Unrelated ref update changes RefsSig -> 0 git log calls.
	f.git(f.repo, "branch", "prep-unrelated", "origin/main")
	f.resetLog()
	snap2, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("unrelated ref Get failed: %v", err)
	}
	if calls := f.logCalls(); len(calls) != 0 {
		t.Fatalf("unrelated RefsSig update spawned %d git log calls (%v), want 0", len(calls), calls)
	}
	if snap2.Items["f0001"].Built || !snap2.Items["f0002"].Built || !snap2.Items["f0003"].Built {
		t.Fatalf("Built flags drifted after unrelated ref: f0001=%v f0002=%v f0003=%v",
			snap2.Items["f0001"].Built, snap2.Items["f0002"].Built, snap2.Items["f0003"].Built)
	}

	// 2. Pack all refs, then update R0002/1/f0003 as a loose ref -> only 1 git log call.
	f.git(f.repo, "pack-refs", "--all", "--prune")
	f.createBranchCommit("R0002/1/f0003", "R0002/1/f0003", "s3b.txt", "f0003: follow-up commit")
	f.resetLog()
	snap3, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("active branch update Get failed: %v", err)
	}
	if calls := f.logCalls(); len(calls) != 1 {
		t.Fatalf("single active layer update spawned %d git log calls (%v), want 1", len(calls), calls)
	}
	if snap3.Items["f0001"].Built || !snap3.Items["f0002"].Built || !snap3.Items["f0003"].Built {
		t.Fatalf("Built flags mismatch after R0002 update: f0001=%v f0002=%v f0003=%v",
			snap3.Items["f0001"].Built, snap3.Items["f0002"].Built, snap3.Items["f0003"].Built)
	}

	// 3. Advance origin/main -> only the two pos==1 layers recompute; pos==2 stays cached.
	f.write("README.md", "updated main\n")
	f.commitMain("advance main")
	f.resetLog()
	snap4, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("origin/main advance Get failed: %v", err)
	}
	if calls := f.logCalls(); len(calls) != 2 {
		t.Fatalf("origin/main advance spawned %d git log calls (%v), want 2 (pos==1 layers only)", len(calls), calls)
	}
	if snap4.Items["f0001"].Built || !snap4.Items["f0002"].Built || !snap4.Items["f0003"].Built {
		t.Fatalf("Built flags mismatch after origin/main advance: f0001=%v f0002=%v f0003=%v",
			snap4.Items["f0001"].Built, snap4.Items["f0002"].Built, snap4.Items["f0003"].Built)
	}
}

func TestD0860AC3_LayerBuiltUpdatesOnRaftLifecycleTransitions(t *testing.T) {
	t.Parallel()
	f := newD0860Fixture(t)
	f.putRaftAndIssue("R0001", "f0001", "backlog")
	f.commitMain("seed backlog raft")
	f.createBranchCommit("R0001/1/f0001", "origin/main", "impl.txt", "f0001: prebuilt branch")

	idx := f.newIndex()
	f.resetLog()
	snap1, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("backlog Get failed: %v", err)
	}
	if calls := f.logCalls(); len(calls) != 0 {
		t.Fatalf("backlog raft spawned %d git log calls (%v), want 0", len(calls), calls)
	}
	if snap1.Items["f0001"].Built {
		t.Fatalf("backlog f0001 Built = true, want false")
	}
	if got := snap1.Items["f0001"].Links.Branch; got != "R0001/1/f0001" {
		t.Fatalf("backlog Links.Branch = %q, want R0001/1/f0001", got)
	}

	// Move backlog -> active without touching R0001/1/f0001.
	f.remove(".trackers/z-nile/issues/f0001")
	f.remove(".trackers/z-nile/rafts/R0001")
	f.putRaftAndIssue("R0001", "f0001", "active")
	f.commitMain("activate R0001")
	f.resetLog()
	snap2, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("active Get failed: %v", err)
	}
	if calls := f.logCalls(); len(calls) != 1 {
		t.Fatalf("activated raft spawned %d git log calls (%v), want 1", len(calls), calls)
	}
	if !snap2.Items["f0001"].Built {
		t.Fatalf("active f0001 Built = false, want true")
	}

	// Move active -> done without touching R0001/1/f0001.
	f.remove(".trackers/z-nile/issues/active/f0001")
	f.remove(".trackers/z-nile/rafts/active/R0001")
	f.putRaftAndIssue("R0001", "f0001", "done")
	f.commitMain("complete R0001")
	f.resetLog()
	snap3, _, err := idx.Get(context.Background())
	if err != nil {
		t.Fatalf("done Get failed: %v", err)
	}
	if calls := f.logCalls(); len(calls) != 0 {
		t.Fatalf("done raft spawned %d git log calls (%v), want 0", len(calls), calls)
	}
	if snap3.Items["f0001"].Built {
		t.Fatalf("done f0001 Built = true, want false")
	}
	if got := snap3.Items["f0001"].Links.Branch; got != "R0001/1/f0001" {
		t.Fatalf("done Links.Branch = %q, want R0001/1/f0001", got)
	}
}
