// Package deliverytest builds the throwaway raft repositories the Wave C command tests run on: a bare origin, a main
// clone with one registered project, a claimed raft R0001 holding issue c0001, and (on request) its started layer. Git
// runs under gittest's isolated environment; nothing is written outside the test's own temporary folders.
package deliverytest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/gittest"
)

// Raft, Issue and Layer name the fixture's one raft, its one member and that member's layer branch.
const (
	Raft  = "R0001"
	Issue = "c0001"
	Layer = "R0001/1/c0001"
	Title = "sample layer"
)

// Options shapes the fixture's claim commit.
type Options struct {
	Lands    bool   // the claim commit carries "Lands: approved"
	CheckSh  string // the issue's check.sh body (default: exit 0)
	RaftSh   string // the raft's check.sh body (default: exit 0)
	Guesses  string // the issue's guesses.md, when not empty
	NoOrigin bool   // no origin remote at all
}

// Repo is one fixture: Origin is the bare remote, Main the clone every command runs in.
type Repo struct {
	T      testing.TB
	Origin string
	Main   string
	Env    []string
	Claim  string
}

// IssueBody is c0001.md after its front matter (which ends on line 10): the Problem's one claim is on line 14, the
// Solution's on 17 and AC1 on 22, the lines a trace table cites.
const IssueBody = "# c0001\n\n## Problem\n- Fix the sample.\n\n## Solution\n- Update the sample.\n\n## Acceptance criteria\n\n### Checked\n- AC1: c0001 ok\n"

// IssueDir and RaftDir are the active item folders, relative to the clone.
const (
	IssueDir = ".trackers/pickman/issues/active/c0001"
	RaftDir  = ".trackers/pickman/rafts/active/R0001"
)

// New makes the fixture with R0001 and c0001 claimed (one active- stamp) on origin/main, the clone on main.
func New(t testing.TB, o Options) *Repo {
	t.Helper()
	base := t.TempDir()
	r := &Repo{T: t, Origin: filepath.Join(base, "origin.git"), Main: filepath.Join(base, "main")}
	r.Env = fixtureEnv(t)
	claim, err := cli.CryptoStamp("active")
	if err != nil {
		t.Fatal(err)
	}
	r.Claim = claim
	if err := os.MkdirAll(r.Main, 0o755); err != nil {
		t.Fatal(err)
	}
	r.Git(r.Main, "init", "-q", "-b", "main")
	if o.CheckSh == "" {
		o.CheckSh = "#!/usr/bin/env bash\nexit 0\n"
	}
	if o.RaftSh == "" {
		o.RaftSh = "#!/usr/bin/env bash\nexit 0\n"
	}
	r.Write("z-nile/projects.toml", "[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n")
	r.Write(RaftDir+"/R0001.md", "---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: "+claim+"\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n")
	r.WriteExec(RaftDir+"/check.sh", o.RaftSh)
	r.Write(IssueDir+"/c0001.md", "---\nid: c0001\nslug: sample\ntype: chore\nrisk: normal\ndesign: ready\nstatus: "+claim+"\nraft: R0001\ntitle: "+Title+"\n---\n"+IssueBody)
	r.WriteExec(IssueDir+"/check.sh", o.CheckSh)
	if o.Guesses != "" {
		r.Write(IssueDir+"/guesses.md", o.Guesses)
	}
	r.Git(r.Main, "add", "-A")
	msg := "tracker: ready R0001 sample raft"
	if o.Lands {
		msg += "\n\nLands: approved"
	}
	r.Git(r.Main, "commit", "-q", "-m", msg)
	if !o.NoOrigin {
		r.Git(base, "init", "-q", "--bare", "-b", "main", r.Origin)
		r.Git(r.Main, "remote", "add", "origin", r.Origin)
		r.Git(r.Main, "push", "-q", "-u", "origin", "main")
		// A fetch by a newer git makes refs/remotes/origin/HEAD when it is missing; make it here, so a refusal's
		// snapshot compares the state the command found.
		r.Git(r.Main, "remote", "set-head", "origin", "main")
	}
	return r
}

// StartLayer puts the clone on the layer branch with the empty start commit and one work commit on it.
func (r *Repo) StartLayer() {
	r.T.Helper()
	r.Git(r.Main, "switch", "-q", "-c", Layer)
	r.Git(r.Main, "commit", "-q", "--allow-empty", "-m", "tracker: start R0001 sample raft")
	r.Write("work.txt", "hello\n")
	r.Git(r.Main, "add", "work.txt")
	r.Git(r.Main, "commit", "-q", "-m", "wip")
}

// Commit stages everything in the clone and commits it with msg.
func (r *Repo) Commit(msg string) string {
	r.T.Helper()
	r.Git(r.Main, "add", "-A")
	r.Git(r.Main, "commit", "-q", "-m", msg)
	return r.Git(r.Main, "rev-parse", "HEAD")
}

// Git runs git in dir under the fixture environment and returns its trimmed stdout, failing the test on error.
func (r *Repo) Git(dir string, args ...string) string {
	r.T.Helper()
	out, errOut, err := r.TryGit(dir, args...)
	if err != nil {
		r.T.Fatalf("git %v: %v\n%s%s", args, err, out, errOut)
	}
	return out
}

// TryGit runs git in dir under the fixture environment and returns trimmed stdout, stderr and the error.
func (r *Repo) TryGit(dir string, args ...string) (string, string, error) {
	cmd := exec.Command(gittest.RealGit(r.T), args...)
	cmd.Dir = dir
	cmd.Env = r.Env
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	return strings.TrimSpace(out.String()), errOut.String(), err
}

// Write writes content to rel inside the clone, making its folders.
func (r *Repo) Write(rel, content string) {
	r.T.Helper()
	r.write(rel, content, 0o644)
}

// WriteExec writes an executable file to rel inside the clone.
func (r *Repo) WriteExec(rel, content string) {
	r.T.Helper()
	r.write(rel, content, 0o755)
}

func (r *Repo) write(rel, content string, mode os.FileMode) {
	p := filepath.Join(r.Main, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.T.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		r.T.Fatal(err)
	}
}

// Snapshot is the state a refusal must leave untouched: every ref of the clone and of origin, HEAD and the status.
func (r *Repo) Snapshot() string {
	r.T.Helper()
	refs := r.Git(r.Main, "for-each-ref", "--format=%(refname) %(objectname)")
	head := r.Git(r.Main, "rev-parse", "HEAD")
	branch, _, _ := r.TryGit(r.Main, "branch", "--show-current")
	status := r.Git(r.Main, "status", "--porcelain")
	origin := ""
	if _, err := os.Stat(r.Origin); err == nil {
		origin = r.Git(r.Origin, "for-each-ref", "--format=%(refname) %(objectname)")
	}
	return strings.Join([]string{refs, head, branch, status, origin}, "\n--\n")
}

// fixtureEnv is gittest's environment with the fixture's z-nile settings in place of the session's (gittest.Env drops
// an inherited value of each name it is given) and no ZN_VIA, which a fixture never sets.
func fixtureEnv(t testing.TB) []string {
	out := make([]string, 0)
	for _, kv := range gittest.Env(t, "ZN_LIVE=off", "ZN_DISPATCH=1", "PICKMAN_FENCE_SPECS=1", "ZN_ACTOR=agent:test effort high") {
		if name, _, _ := strings.Cut(kv, "="); name != "ZN_VIA" {
			out = append(out, kv)
		}
	}
	return out
}

// Trace writes the raft's trace.md for the finished commit sha, citing the issue's claims, its check.sh and work.txt.
func (r *Repo) Trace(sha string) {
	r.T.Helper()
	doc, chk := IssueDir+"/c0001.md", IssueDir+"/check.sh"
	r.Write(RaftDir+"/trace.md", "# Trace: R0001\n\nCommit: "+sha+"\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n"+
		"| c0001:P1 | "+doc+":14 | "+chk+":2 | work.txt:1 |\n"+
		"| c0001:S1 | "+doc+":17 | "+chk+":2 | work.txt:1 |\n"+
		"| c0001:AC1 | "+doc+":22 | "+chk+":2 | work.txt:1 |\n"+
		"\n## Source files\n\n| file | claims |\n|---|---|\n| work.txt | c0001:P1, c0001:S1, c0001:AC1 |\n")
}
