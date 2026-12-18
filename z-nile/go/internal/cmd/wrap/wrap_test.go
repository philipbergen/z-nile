package wrap

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
)

// result is one wrapped call: its exit code and what it printed.
type result struct {
	code           int
	stdout, stderr string
}

// wrap runs `zn wrap -- <args...>` with dir as the caller's working directory.
func wrap(t *testing.T, dir string, env []string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RelCwd:  dir,
		Environ: env,
		Stdin:   strings.NewReader(""),
		Stdout:  &out,
		Stderr:  &errb,
	}, append([]string{"--"}, args...))
	return result{code: code, stdout: out.String(), stderr: errb.String()}
}

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const registry = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
const item = ".trackers/z-nile/issues/c0010/c0010.md"

// fixture is the c0117 specs' repository: a bare origin whose main holds a registry and one tracker item, and a clone.
type fixture struct {
	t                  *testing.T
	env                []string
	repo, origin, base string
	start              string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := tempDir(t)
	f := &fixture{t: t, base: base, repo: filepath.Join(base, "repo"), origin: filepath.Join(base, "origin.git")}
	f.env = gittest.Env(t, "ZN_REAL_GIT="+gittest.RealGit(t), "ZN_P=push")
	f.git(base, "init", "-q", "-b", "main", f.repo)
	f.git(base, "init", "-q", "--bare", "-b", "main", f.origin)
	write(t, filepath.Join(f.repo, "z-nile", "projects.toml"), registry)
	write(t, filepath.Join(f.repo, filepath.FromSlash(item)), "one\n")
	f.git(f.repo, "add", "-A")
	f.git(f.repo, "commit", "-q", "-m", "seed")
	f.git(f.repo, "remote", "add", "origin", f.origin)
	f.git(f.repo, "push", "-q", "origin", "main")
	f.start = f.git(f.repo, "rev-parse", "HEAD")
	return f
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	return gittest.Run(f.t, dir, f.env, args...)
}

func (f *fixture) originMain() string { return f.git(f.origin, "rev-parse", "main") }

// commitItem writes text to the tracker item and commits it.
func (f *fixture) commitItem(text, subject string) {
	f.t.Helper()
	write(f.t, filepath.Join(f.repo, filepath.FromSlash(item)), text)
	f.git(f.repo, "commit", "-q", "-am", subject)
}

func (f *fixture) privateRefs() string {
	f.t.Helper()
	return f.git(f.repo, "for-each-ref", "refs/zn-wrap")
}

func TestUsageAndTheRealToolUnknown(t *testing.T) {
	t.Parallel()
	env := gittest.Env(t)
	for _, args := range [][]string{{}, {"hg", "status"}} {
		r := wrap(t, "", env, args...)
		if r.code != 2 || r.stderr != "usage: zn wrap -- git|gh <args...>\n" {
			t.Fatalf("wrap %q = %+v", args, r)
		}
	}
	// without a leading -- the tool still reads
	var errb bytes.Buffer
	code := Run(context.Background(), guardutil.Env{Environ: gittest.Env(t, "ZN_REAL_GH="), Stderr: &errb}, []string{"gh", "pr", "list"})
	if code != 2 || errb.String() != "gh (z-nile wrapper): the real gh is not known (run under ./zn dispatch)\n" {
		t.Fatalf("gh without ZN_REAL_GH = %d %q", code, errb.String())
	}
	r := wrap(t, "", gittest.Env(t, "ZN_REAL_GIT="), "git", "status")
	if r.code != 2 || r.stderr != "git (z-nile wrapper): the real git is not known (run under ./zn dispatch)\n" {
		t.Fatalf("git without ZN_REAL_GIT = %+v", r)
	}
}

func TestGitPassesThroughInTheCallersDirectory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := wrap(t, f.repo, f.env, "git", "rev-parse", "--show-toplevel")
	if r.code != 0 || strings.TrimSpace(r.stdout) != f.repo {
		t.Fatalf("rev-parse = %+v", r)
	}
	if r := wrap(t, f.repo, f.env, "git", "rev-parse", "--verify", "-q", "nope"); r.code != 1 {
		t.Fatalf("a failing git's exit code = %+v", r)
	}
	// an alias that is not a push runs as itself
	f.git(f.repo, "config", "alias.st", "status --short")
	if r := wrap(t, f.repo, f.env, "git", "st"); r.code != 0 {
		t.Fatalf("git st = %+v", r)
	}
}

func TestGitShellAliasRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.git(f.repo, "config", "alias.sh", "!echo ran > ran.txt")
	r := wrap(t, f.repo, f.env, "git", "sh")
	if r.code != 1 || r.stderr != "git (z-nile wrapper): a shell alias (sh) is refused under the dispatcher\n" {
		t.Fatalf("shell alias = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(f.repo, "ran.txt")); !os.IsNotExist(err) {
		t.Fatalf("the shell alias ran: %v", err)
	}
	// a shell alias reached through another alias
	f.git(f.repo, "config", "alias.outer", "sh")
	if r := wrap(t, f.repo, f.env, "git", "outer"); r.code != 1 || !strings.Contains(r.stderr, "a shell alias (sh) is refused") {
		t.Fatalf("nested shell alias = %+v", r)
	}
}

func TestGitPlumbingRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := wrap(t, f.repo, f.env, "git", "send-pack", "origin")
	if r.code != 1 || r.stderr != "git (z-nile wrapper): git send-pack is refused under the dispatcher: push with git push\n" {
		t.Fatalf("send-pack = %+v", r)
	}
	// through an alias, and an alias of an alias
	f.git(f.repo, "config", "alias.sp", "send-pack")
	f.git(f.repo, "config", "alias.sp2", "sp")
	for _, args := range [][]string{{"git", "sp", "origin"}, {"git", "sp2", "origin"}, {"git", "-c", "alias.hp=http-push", "hp", "x"}, {"git", "receive-pack", "."}} {
		if r := wrap(t, f.repo, f.env, args...); r.code != 1 || !strings.Contains(r.stderr, "is refused under the dispatcher: push with git push") {
			t.Fatalf("%q = %+v", args, r)
		}
	}
}

// c0117 wrapper.spec: z-nile/bin/git refuses every way of putting the branch's code on main.
func TestGitRefusesEveryWayOfPuttingCodeOnMain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.git(f.repo, "checkout", "-q", "-b", "feat")
	write(t, filepath.Join(f.repo, "code.lua"), "return 1\n")
	f.git(f.repo, "add", "code.lua")
	f.git(f.repo, "commit", "-q", "-m", "code")
	// a local main at the code commit, for the matching-refspec forms
	f.git(f.repo, "branch", "-f", "main", "HEAD")
	f.git(f.repo, "config", "alias.pp", "push")
	f.git(f.repo, "config", "alias.p1", "p2")
	f.git(f.repo, "config", "alias.p2", "push")
	forms := [][]string{
		{"push", "origin", "HEAD:main"},
		{"push", "origin", "HEAD:refs/heads/main"},
		{"push", "--force-with-lease", "origin", "HEAD:main"},
		{"--git-dir", ".git", "push", "origin", "HEAD:main"},
		{"--work-tree", ".", "push", "origin", "HEAD:main"},
		{"-c", "alias.p=push", "p", "origin", "HEAD:main"},
		{"--config-env=alias.p=ZN_P", "p", "origin", "HEAD:main"},
		{"push", "origin", "HEAD:heads/main"},
		{"push", "origin", "refs/heads/feat*:refs/heads/main*"},
		{"push", "origin", ":"},
		{"-c", "push.default=matching", "push", "origin"},
		{"-c", "remote.origin.push=refs/heads/feat:refs/heads/main", "push", "origin"},
		{"send-pack", f.origin, "feat:main"},
		{"pp", "origin", "HEAD:main"},
		{"p1", "origin", "HEAD:main"},
		{"push", "--all", "origin"},
		{"push", "--mirror", "origin"},
	}
	for _, form := range forms {
		r := wrap(t, f.repo, f.env, append([]string{"git"}, form...)...)
		if f.originMain() != f.start {
			f.git(f.origin, "update-ref", "refs/heads/main", f.start)
			t.Fatalf("moved main: git %q (%d) %s", form, r.code, r.stderr)
		}
		if r.code != 1 {
			t.Fatalf("git %q = %+v, want refused", form, r)
		}
		if !strings.Contains(r.stderr, "code.lua is not tracker state") && !strings.Contains(r.stderr, "send-pack is refused") {
			t.Fatalf("git %q refused for another reason: %s", form, r.stderr)
		}
	}
	direct := wrap(t, f.repo, f.env, "git", "push", "origin", "HEAD:main")
	want := "git (z-nile wrapper): git push to main refused: code.lua is not tracker state (not under a project root's folder or .trackers/next) (open a pull request; only ./zn publishes to main)\n"
	if direct.stderr != want {
		t.Fatalf("refusal = %q, want %q", direct.stderr, want)
	}
	// a rewritten tracking ref widens nothing: the base is a fresh fetch
	if r := wrap(t, f.repo, f.env, "git", "update-ref", "refs/remotes/origin/main", "HEAD"); r.code != 0 {
		t.Fatalf("update-ref = %+v", r)
	}
	if r := wrap(t, f.repo, f.env, "git", "push", "origin", "HEAD:main"); r.code != 1 {
		t.Fatalf("push after a rewritten tracking ref = %+v", r)
	}
	if f.originMain() != f.start {
		t.Fatal("main moved")
	}
	if refs := f.privateRefs(); refs != "" {
		t.Fatalf("private refs left behind: %s", refs)
	}
	// a remote git cannot reach: its dry run never finishes
	r := wrap(t, f.repo, f.env, "git", "push", "nowhere", "HEAD:main")
	if r.code != 1 || !strings.HasPrefix(r.stderr, "git (z-nile wrapper): git push refused: its dry run did not finish (") {
		t.Fatalf("unreachable remote = %+v", r)
	}
}

// c0117 wrapper-guards.spec (F3): z-nile/bin/git refuses every rewind of main, a tracker-only tail included.
func TestGitRefusesEveryRewindOfMain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// main moves on: another terminal's tracker commit
	f.commitItem("two\n", "tracker two")
	f.git(f.repo, "push", "-q", "origin", "main")
	moved := f.originMain()
	// a rewind with a tracker-only commit on top
	f.git(f.repo, "checkout", "-q", "-B", "tail", f.start)
	f.commitItem("three\n", "tracker three, off the old main")
	forms := [][]string{
		{"push", "--force", "origin", f.start + ":refs/heads/main"},
		{"push", "origin", "+" + f.start + ":refs/heads/main"},
		{"push", "--force-with-lease", "origin", f.start + ":main"},
		{"push", "-f", "origin", "tail:main"},
		{"push", "--force", "origin", "tail:refs/heads/main"},
		{"push", "origin", ":main"},
		{"push", "--delete", "origin", "main"},
	}
	for _, form := range forms {
		r := wrap(t, f.repo, f.env, append([]string{"git"}, form...)...)
		if f.originMain() != moved {
			f.git(f.origin, "update-ref", "refs/heads/main", moved)
			t.Fatalf("rewound main: git %q (%d) %s", form, r.code, r.stderr)
		}
		if r.code != 1 {
			t.Fatalf("git %q = %+v, want refused", form, r)
		}
		if !strings.Contains(r.stderr, "would rewrite main (a forced update)") && !strings.Contains(r.stderr, "would delete main") {
			t.Fatalf("git %q refused for another reason: %s", form, r.stderr)
		}
	}
	forced := wrap(t, f.repo, f.env, "git", "push", "-f", "origin", "tail:main")
	if forced.stderr != "git (z-nile wrapper): git push would rewrite main (a forced update): main only moves forward\n" {
		t.Fatalf("forced refusal = %q", forced.stderr)
	}
	deleted := wrap(t, f.repo, f.env, "git", "push", "--delete", "origin", "main")
	if deleted.stderr != "git (z-nile wrapper): git push would delete main\n" {
		t.Fatalf("delete refusal = %q", deleted.stderr)
	}
	// a non-forced push of the tail is no fast-forward of the fresh main
	f.git(f.repo, "fetch", "-q", "origin")
	notFF := wrap(t, f.repo, f.env, "git", "push", "origin", "tail:main")
	if notFF.code != 1 || f.originMain() != moved {
		t.Fatalf("non-fast-forward = %+v", notFF)
	}
	// a fast-forward of main with tracker state still passes, quiet
	f.git(f.repo, "checkout", "-q", "-B", "forward", moved)
	f.commitItem("four\n", "tracker four")
	r := wrap(t, f.repo, f.env, "git", "push", "-q", "origin", "HEAD:main")
	if r.code != 0 {
		t.Fatalf("tracker fast-forward = %+v", r)
	}
	if f.originMain() != f.git(f.repo, "rev-parse", "HEAD") {
		t.Fatal("main did not move")
	}
	if refs := f.privateRefs(); refs != "" {
		t.Fatalf("private refs left behind: %s", refs)
	}
}

// c0117 wrapper.spec: z-nile/bin/git lets tracker state reach main and a branch reach its own name.
func TestGitLetsTrackerStateReachMainAndABranchItsName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.git(f.repo, "checkout", "-q", "-b", "feat")
	write(t, filepath.Join(f.repo, "code.lua"), "return 1\n")
	f.git(f.repo, "add", "code.lua")
	f.git(f.repo, "commit", "-q", "-m", "code")
	f.git(f.repo, "checkout", "-q", "-B", "tracker", f.start)
	f.commitItem("two\n", "tracker")
	if r := wrap(t, f.repo, f.env, "git", "push", "-q", "origin", "HEAD:main"); r.code != 0 {
		t.Fatalf("tracker push = %+v", r)
	}
	if got := f.git(f.origin, "show", "main:"+item); got != "two" {
		t.Fatalf("origin's item = %q", got)
	}
	if r := wrap(t, f.repo, f.env, "git", "push", "-q", "origin", "feat:refs/heads/R0010-x"); r.code != 0 {
		t.Fatalf("feature branch push = %+v", r)
	}
	if got := f.git(f.origin, "rev-parse", "R0010-x"); got != f.git(f.repo, "rev-parse", "feat") {
		t.Fatalf("origin's R0010-x = %s", got)
	}
	// a root only the working tree's registry names widens nothing: the registry is the fresh main's
	f.git(f.repo, "checkout", "-q", "-B", "widen", "tracker")
	write(t, filepath.Join(f.repo, "x", ".tracker", "run.luau"), "return 1\n")
	f.git(f.repo, "add", "x")
	f.git(f.repo, "commit", "-q", "-m", "code under a root only the working tree names")
	write(t, filepath.Join(f.repo, "z-nile", "projects.toml"), registry+"\n[[project]]\nname = \"x\"\nroot = \"x/.tracker\"\n")
	widened := wrap(t, f.repo, f.env, "git", "push", "-q", "origin", "HEAD:main")
	if widened.code != 1 || !strings.Contains(widened.stderr, "x/.tracker/run.luau is not tracker state") {
		t.Fatalf("widened = %+v", widened)
	}
	if refs := f.privateRefs(); refs != "" {
		t.Fatalf("private refs left behind: %s", refs)
	}
}

// fakeGH writes a fake real gh into dir: `alias list` prints aliases; anything else is logged, with `pr list` exiting 7.
func fakeGH(t *testing.T, dir, aliases string) (gh, log string) {
	t.Helper()
	gh, log = filepath.Join(dir, "bin", "gh"), filepath.Join(dir, "gh.log")
	script := "#!/bin/sh\nif [ \"$1\" = alias ] && [ \"$2\" = list ]; then printf '%s' '" + aliases + "'; exit 0; fi\n" +
		"echo \"gh $*\" >> \"" + log + "\"\nif [ \"$1\" = pr ] && [ \"$2\" = list ]; then exit 7; fi\necho out\n"
	write(t, gh, script)
	if err := os.Chmod(gh, 0o755); err != nil {
		t.Fatal(err)
	}
	return gh, log
}

// c0117 wrapper.spec and wrapper-guards.spec (F4): z-nile/bin/gh refuses a merge and API writes before the real gh runs,
// and passes the skills' commands.
func TestGHRefusesMergesAndWritesBeforeTheRealGHRuns(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	gh, log := fakeGH(t, dir, "m: pr merge\n")
	env := gittest.Env(t, "ZN_REAL_GH="+gh)
	forms := [][]string{
		{"pr", "merge", "5", "--squash"},
		{"pr", "merge", "1"},
		{"-R", "o/r", "pr", "merge", "5"},
		{"m", "5"},
		{"api", "-XPUT", "repos/o/r/pulls/5/merge"},
		{"api", "graphql", "-f", "query=mutation{x}"},
		{"api", "--jq", "repos/o/r/issues/1/comments", "-X", "POST", "repos/o/r/merges", "-f", "base=main", "-f", "head=feat"},
		{"api", "-H", "repos/o/r/issues/1/comments", "--method", "POST", "repos/o/r/merges"},
		{"api", "--jq=.x", "-XPOST", "repos/o/r/merges", "-f", "base=main"},
		{"api", "--frobnicate", "repos/o/r/issues/1/comments", "-f", "body=x"},
		{"api", "repos/o/r?/issues/1/comments", "-f", "body=x"},
		{"api", "repos/o#/r/pulls/1/comments", "-f", "body=x"},
		{"api", "graphql", "-F", "query=@q.graphql"},
		{"api", "graphql", "--input", "body.json"},
		{"api", "graphql", "-f", "query={viewer{login}}", "-F", "owner=@-"},
	}
	for _, form := range forms {
		if r := wrap(t, dir, env, append([]string{"gh"}, form...)...); r.code != 1 || !strings.HasPrefix(r.stderr, "gh (z-nile wrapper): ") {
			t.Fatalf("gh %q = %+v, want refused", form, r)
		}
	}
	merge := wrap(t, dir, env, "gh", "pr", "merge", "1")
	if merge.stderr != "gh (z-nile wrapper): gh pr merge is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)\n" {
		t.Fatalf("merge refusal = %q", merge.stderr)
	}
	mutation := wrap(t, dir, env, "gh", "api", "graphql", "-f", "query=mutation{x}")
	if mutation.stderr != "gh (z-nile wrapper): gh api graphql mutations are refused under the dispatcher\n" {
		t.Fatalf("mutation refusal = %q", mutation.stderr)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("the real gh ran for a refused form: %v", err)
	}
	if r := wrap(t, dir, env, "gh", "pr", "create", "--draft"); r.code != 0 || r.stdout != "out\n" {
		t.Fatalf("pr create = %+v", r)
	}
	text, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != "gh pr create --draft\n" {
		t.Fatalf("log = %q", text)
	}
}

func TestGHPassesTheSkillsCommands(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	gh, log := fakeGH(t, dir, "")
	env := gittest.Env(t, "ZN_REAL_GH="+gh)
	passed := [][]string{
		{"pr", "view", "1"},
		{"pr", "comment", "5", "--body", "x"},
		{"api", "--jq", ".title", "repos/o/r/pulls/1"},
		{"api", "-X", "POST", "repos/o/r/issues/1/comments", "-f", "body=x"},
		{"api", "repos/{owner}/{repo}/issues/1/comments", "-f", "body=x"},
		{"api", "graphql", "-f", "query={viewer{login}}"},
	}
	for _, form := range passed {
		if r := wrap(t, dir, env, append([]string{"gh"}, form...)...); r.code != 0 || r.stderr != "" {
			t.Fatalf("gh %q = %+v", form, r)
		}
	}
	text, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"gh pr view 1\n", "gh api --jq .title repos/o/r/pulls/1\n", "gh api repos/{owner}/{repo}/issues/1/comments -f body=x\n"} {
		if !strings.Contains(string(text), line) {
			t.Fatalf("log lacks %q:\n%s", line, text)
		}
	}
	// the real gh's exit code is the wrapper's
	if r := wrap(t, dir, env, "gh", "pr", "list"); r.code != 7 {
		t.Fatalf("pr list = %+v, want exit 7", r)
	}
	// a shell alias in gh's own list is refused
	shell, _ := fakeGH(t, tempDir(t), "x: !echo hi\n")
	if r := wrap(t, dir, gittest.Env(t, "ZN_REAL_GH="+shell), "gh", "x"); r.code != 1 || r.stderr != "gh (z-nile wrapper): gh ! is not a dispatched agent's (the dispatcher merges; zz-rules, Dispatch)\n" {
		t.Fatalf("gh shell alias = %+v", r)
	}
}

func TestRefusesWrapperRealTool(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	znBin := filepath.Join(dir, "z-nile", "bin")
	if err := os.MkdirAll(znBin, 0o755); err != nil {
		t.Fatal(err)
	}
	wrapGit := filepath.Join(znBin, "git")
	wrapGh := filepath.Join(znBin, "gh")
	write(t, wrapGit, "#!/usr/bin/env bash\necho 'git (z-nile wrapper)'\n")
	write(t, wrapGh, "#!/usr/bin/env bash\necho 'gh (z-nile wrapper)'\n")
	symGit := filepath.Join(dir, "sym-git")
	if err := os.Symlink(wrapGit, symGit); err != nil {
		t.Fatal(err)
	}
	loopA := filepath.Join(dir, "loop-a")
	loopB := filepath.Join(dir, "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(dir, "copied-wrap")
	write(t, copied, "#!/usr/bin/env bash\necho 'git (z-nile wrapper)'\n")

	for _, bad := range []string{"git", wrapGit, wrapGh, symGit, copied, loopA, "./z-nile/bin/git", filepath.Join(dir, "missing", "Z-Nile", "Bin", "GIT")} {
		r := wrap(t, dir, gittest.Env(t, "ZN_REAL_GIT="+bad), "git", "--version")
		if r.code != 2 || !strings.Contains(r.stderr, "ZN_REAL_GIT") || !strings.Contains(r.stderr, "refusing to recurse") {
			t.Fatalf("wrap git with ZN_REAL_GIT=%q = %+v", bad, r)
		}
	}
	for _, bad := range []string{"gh", wrapGh, wrapGit, symGit, copied, loopA, "./z-nile/bin/gh", filepath.Join(dir, "missing", "Z-Nile", "Bin", "GH")} {
		r := wrap(t, dir, gittest.Env(t, "ZN_REAL_GH="+bad), "gh", "pr", "list")
		if r.code != 2 || !strings.Contains(r.stderr, "ZN_REAL_GH") || !strings.Contains(r.stderr, "refusing to recurse") {
			t.Fatalf("wrap gh with ZN_REAL_GH=%q = %+v", bad, r)
		}
	}
}
