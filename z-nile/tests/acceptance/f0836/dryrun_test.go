package approve_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/query"
	"znile/internal/projects"
	"znile/internal/store"
)

const (
	f0836RootRel = ".trackers/z-nile"
	f0836CheckSh = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
)

var f0836Hex64 = regexp.MustCompile(`[0-9a-f]{64}`)

type f0836Res struct {
	code   int
	stdout string
	stderr string
}

func f0836Bin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("ZN_F0836_BIN")
	if bin == "" {
		t.Fatal("ZN_F0836_BIN is not set")
	}
	return bin
}

func f0836Top(t *testing.T) string {
	t.Helper()
	top := os.Getenv("ZN_F0836_TOP")
	if top == "" {
		t.Fatal("ZN_F0836_TOP is not set")
	}
	return top
}

func f0836RealGit() string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		norm := filepath.ToSlash(dir)
		if strings.HasSuffix(norm, "/z-nile/bin") || norm == "z-nile/bin" {
			continue
		}
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "/usr/bin/git"
}

func f0836CleanEnv(base []string) []string {
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if k == "ZN_DISPATCH" ||
			strings.HasPrefix(k, "ZN_DISPATCH_") ||
			k == "ZN_PUBLISH_BROKER" ||
			k == "ZN_STAGE_DIR" ||
			k == "ZN_APPROVE_SESSION" ||
			k == "ZN_APPROVE_IN" ||
			k == "ZN_APPROVE_RUN" ||
			k == "ZN_LIVE" ||
			k == "ZN_TOP" ||
			k == "ZN_CWD" ||
			k == "ZN_CHECKOUT" ||
			k == "PICKMAN_PUBLISH" ||
			k == "CLAUDECODE" ||
			k == "CLAUDE_CODE_SESSION_ID" ||
			k == "ANTIGRAVITY_AGENT" ||
			k == "XDG_CONFIG_HOME" ||
			strings.HasPrefix(k, "GIT_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "ZN_LIVE=off", "GOTELEMETRY=off")
}

func f0836WithEnv(base []string, k, v string) []string {
	prefix := k + "="
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return append(out, prefix+v)
}

func f0836Write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func f0836WriteExec(t *testing.T, path, body string) {
	t.Helper()
	f0836Write(t, path, body)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
}

func f0836Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(f0836RealGit(), args...)
	cmd.Dir = dir
	cmd.Env = f0836CleanEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func f0836Run(dir string, env []string, stdin, bin string, args ...string) f0836Res {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return f0836Res{code: code, stdout: out.String(), stderr: errBuf.String()}
}

func f0836IssueDoc(id, slug, raft, design, approval, problem string) string {
	appLine := ""
	if approval != "" {
		appLine = "approval: " + approval + "\n"
	}
	status := "prepared-quiet-copper-falcon"
	if design != "ready" {
		status = "new-quiet-copper-falcon"
	} else if raft != "" {
		status = "active-quiet-copper-falcon"
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Fixture %s
slug: %s
raft: %s
depends_on: []
emergent: false
design: %s
risk: normal
%screated: 2026-12-27
idea: challenged
status: %s
---

# %s: Fixture

## Problem
- %s

## Solution
- Fixture solution for %s.

## Design
- Fixture design for %s.

### Touched modules
- %s

## Acceptance criteria
### Checked
- AC1: %s works

## Test plan
Mutants: mutants.md
`, id, id, slug, raft, design, appLine, status, id, problem, id, id, "`z-nile/go/internal/cmd/approve/dryrun.go`", id)
}

func f0836ExplainerHTML(hash string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="zn-contract" content="%s">
<title>Fixture explainer</title>
</head>
<body>
<header class="hero"><h1>Fixture</h1></header>
<section id="idea"><h2>The idea</h2><p>Plain summary.</p></section>
<section id="before"><h2>Before</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect x="2" y="2" width="40" height="36"/><text x="22" y="22">Old</text></svg></section>
<section id="changes"><h2>What changes where</h2><code class="path">z-nile/go/internal/cmd/approve/dryrun.go</code></section>
<section id="after"><h2>After</h2><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 40"><rect x="52" y="2" width="40" height="36"/><text x="72" y="22">New</text></svg></section>
<section id="choices"><h2>Choices</h2><div class="choice"><h3>Keep read-only</h3><ul class="pros"><li>No mutations.</li></ul><ul class="cons"><li>Owner runs real approve.</li></ul></div></section>
</body>
</html>
`, hash)
}

func f0836ContractHash(t *testing.T, repoRoot, id string, state store.State) string {
	t.Helper()
	reg, err := projects.Load(repoRoot)
	if err != nil {
		t.Fatalf("projects.Load(%s): %v", repoRoot, err)
	}
	dir := store.DirFor(store.KindIssue, state, id, f0836RootRel)
	item := store.Item{ID: id, Kind: store.KindIssue, State: state, Dir: dir, Doc: dir + "/" + id + ".md", Root: f0836RootRel}
	parts, _, err := query.CollectContract(repoRoot, reg, item)
	if err != nil {
		t.Fatalf("CollectContract(%s): %v", id, err)
	}
	return query.HashContract(parts)
}

func f0836WriteApproval(t *testing.T, repoRoot, id string, state store.State, when, who string) string {
	t.Helper()
	reg, err := projects.Load(repoRoot)
	if err != nil {
		t.Fatalf("projects.Load(%s): %v", repoRoot, err)
	}
	dir := store.DirFor(store.KindIssue, state, id, f0836RootRel)
	item := store.Item{ID: id, Kind: store.KindIssue, State: state, Dir: dir, Doc: dir + "/" + id + ".md", Root: f0836RootRel}
	parts, _, err := query.CollectContract(repoRoot, reg, item)
	if err != nil {
		t.Fatalf("CollectContract(%s): %v", id, err)
	}
	row := query.ApprovalRow{When: when, Who: who, Hash: query.HashContract(parts), Parts: query.PartHashes(parts)}
	text, err := query.RenderApproval([]query.ApprovalRow{row})
	if err != nil {
		t.Fatalf("RenderApproval(%s): %v", id, err)
	}
	f0836Write(t, filepath.Join(repoRoot, dir, "approval.md"), text)
	return row.Hash
}

type f0836Fixture struct {
	base    string
	origin  string
	main    string
	other   string
	openLog string
	env     []string
	zn      string
}

func f0836NewFixture(t *testing.T) *f0836Fixture {
	t.Helper()
	base := t.TempDir()
	stubDir := filepath.Join(base, "bin")
	openLog := filepath.Join(base, "open.log")
	stub := fmt.Sprintf("#!/usr/bin/env bash\necho \"$*\" >> %q\nexit 0\n", openLog)
	f0836WriteExec(t, filepath.Join(stubDir, "open"), stub)
	f0836WriteExec(t, filepath.Join(stubDir, "xdg-open"), stub)

	env := f0836CleanEnv(os.Environ())
	env = f0836WithEnv(env, "PATH", stubDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	f := &f0836Fixture{
		base:    base,
		origin:  filepath.Join(base, "origin.git"),
		main:    filepath.Join(base, "main"),
		other:   filepath.Join(base, "other"),
		openLog: openLog,
		env:     env,
		zn:      f0836Bin(t),
	}
	if err := os.MkdirAll(f.main, 0o755); err != nil {
		t.Fatal(err)
	}
	f0836Git(t, base, "init", "-q", "--bare", "-b", "main", f.origin)
	f0836Git(t, f.main, "init", "-q", "-b", "main")
	f0836Git(t, f.main, "config", "user.name", "Owner")
	f0836Git(t, f.main, "config", "user.email", "owner@example.invalid")
	f0836Git(t, f.main, "remote", "add", "origin", f.origin)
	f0836Write(t, filepath.Join(f.main, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f0836Write(t, filepath.Join(f.main, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	f0836Write(t, filepath.Join(f.main, ".trackers", "next"), "issue 50 seed-word\nraft 20 seed-raft\n")
	f0836Write(t, filepath.Join(f.main, "z-nile", "go", "internal", "cmd", "approve", "dryrun.go"), "package approve\n")
	f0836Git(t, f.main, "add", ".")
	f0836Git(t, f.main, "commit", "-q", "-m", "seed")
	f0836Git(t, f.main, "push", "-q", "-u", "origin", "main")
	f0836Git(t, base, "clone", "-q", f.origin, f.other)
	f0836Git(t, f.other, "config", "user.name", "Owner")
	f0836Git(t, f.other, "config", "user.email", "owner@example.invalid")
	return f
}

func f0836SeedBacklog(t *testing.T, repoDir, id, slug, design, problem string) string {
	t.Helper()
	dir := filepath.Join(repoDir, f0836RootRel, "issues", id)
	f0836Write(t, filepath.Join(dir, id+".md"), f0836IssueDoc(id, slug, "", design, "", problem))
	f0836Write(t, filepath.Join(dir, "check.sh"), f0836CheckSh)
	hash := f0836ContractHash(t, repoDir, id, store.StateBacklog)
	f0836Write(t, filepath.Join(dir, "explainer.html"), f0836ExplainerHTML(hash))
	return hash
}

func f0836CommitPushMain(t *testing.T, dir, msg string) string {
	t.Helper()
	f0836Git(t, dir, "add", "-A")
	f0836Git(t, dir, "commit", "-q", "-m", msg)
	f0836Git(t, dir, "push", "-q", "origin", "main")
	return f0836Git(t, dir, "rev-parse", "HEAD")
}

func f0836Snapshot(t *testing.T, dir string) string {
	t.Helper()
	status := f0836Git(t, dir, "status", "--porcelain")
	head := f0836Git(t, dir, "rev-parse", "HEAD")
	refs := f0836Git(t, dir, "show-ref")
	fetchHead := "<missing>"
	if raw, err := os.ReadFile(filepath.Join(dir, ".git", "FETCH_HEAD")); err == nil {
		fetchHead = string(raw)
	}
	return fmt.Sprintf("STATUS:\n%s\nHEAD:%s\nREFS:\n%s\nFETCH_HEAD:\n%s", status, head, refs, fetchHead)
}

func f0836AssertNoBrowser(t *testing.T, openLog string) {
	t.Helper()
	if raw, err := os.ReadFile(openLog); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		t.Fatalf("dry-run must never launch a browser, open stub recorded: %q", string(raw))
	}
}

func f0836SeedActive(t *testing.T, f *f0836Fixture, raft, id, slug, approval string, withLocalWT bool) (wt string, layer string, hash string) {
	t.Helper()
	rdir := filepath.Join(f.main, f0836RootRel, "rafts", "active", raft)
	f0836Write(t, filepath.Join(rdir, raft+".md"), fmt.Sprintf("---\nid: %s\ntype: chore\ntitle: Raft %s\nslug: %s-raft\nissues: [%s]\nstatus: active-quiet-copper-falcon\ndesign: ready\ncreated: 2026-12-27\n---\n\n# %s\n\n## Order & dependencies\n%s\n", raft, raft, slug, id, raft, id))
	f0836Write(t, filepath.Join(rdir, "check.sh"), f0836CheckSh)
	idir := filepath.Join(f.main, f0836RootRel, "issues", "active", id)
	f0836Write(t, filepath.Join(idir, id+".md"), f0836IssueDoc(id, slug, raft, "ready", approval, "Active problem "+id+"."))
	f0836Write(t, filepath.Join(idir, "check.sh"), f0836CheckSh)
	f0836Write(t, filepath.Join(idir, "acceptance", "sample.txt"), "initial\n")
	hash = f0836ContractHash(t, f.main, id, store.StateActive)
	f0836Write(t, filepath.Join(idir, "explainer.html"), f0836ExplainerHTML(hash))
	f0836CommitPushMain(t, f.main, "seed "+raft)

	layer = raft + "/1/" + id
	if withLocalWT {
		wt = filepath.Join(f.main, ".worktree", raft)
		f0836Git(t, f.main, "worktree", "add", "-q", "-b", layer, wt, "origin/main")
		f0836Write(t, filepath.Join(wt, "work-"+id+".txt"), "impl\n")
		f0836Git(t, wt, "add", ".")
		f0836Git(t, wt, "commit", "-q", "-m", id+": impl")
		f0836Git(t, wt, "push", "-q", "-u", "origin", layer)
		return wt, layer, hash
	}
	f0836Git(t, f.other, "fetch", "-q", "origin", "main")
	f0836Git(t, f.other, "checkout", "-q", "-B", layer, "origin/main")
	f0836Write(t, filepath.Join(f.other, "work-"+id+".txt"), "impl\n")
	f0836Git(t, f.other, "add", ".")
	f0836Git(t, f.other, "commit", "-q", "-m", id+": impl")
	f0836Git(t, f.other, "push", "-q", "origin", layer)
	f0836Git(t, f.main, "fetch", "-q", "origin", "refs/heads/"+layer+":refs/remotes/origin/"+layer)
	return "", layer, hash
}

func TestF0836AC1_DryRunPassAndZeroMutation(t *testing.T) {
	t.Parallel()
	f := f0836NewFixture(t)

	// 1. Backlog origin/main target passes with zero mutation and prints exact command.
	f0836SeedBacklog(t, f.main, "c0010", "main-item", "ready", "Main item problem.")
	f0836CommitPushMain(t, f.main, "prep c0010")
	before := f0836Snapshot(t, f.main)
	res := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0010")
	if res.code != 0 {
		t.Fatalf("main dry-run failed (%d): stdout=%q stderr=%q", res.code, res.stdout, res.stderr)
	}
	if !strings.Contains(res.stdout, "run: zn approve c0010") {
		t.Fatalf("main dry-run missing exact command in stdout: %q", res.stdout)
	}
	if after := f0836Snapshot(t, f.main); after != before {
		t.Fatalf("main dry-run mutated repo:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
	}
	f0836AssertNoBrowser(t, f.openLog)

	// 2. Prep worktree target passes and prints exact command with zero mutation.
	f0836SeedBacklog(t, f.main, "c0011", "wt-item", "draft", "Worktree item stub.")
	f0836CommitPushMain(t, f.main, "stub c0011")
	wt := filepath.Join(f.main, ".worktree", "prep-wt-item")
	f0836Git(t, f.main, "worktree", "add", "-q", "-b", "prep-wt-item", wt, "origin/main")
	f0836SeedBacklog(t, wt, "c0011", "wt-item", "ready", "Worktree item problem.")
	f0836Git(t, wt, "add", ".")
	f0836Git(t, wt, "commit", "-q", "-m", "prep c0011")
	f0836Git(t, wt, "push", "-q", "-u", "origin", "prep-wt-item")
	beforeWT := f0836Snapshot(t, wt)
	resWT := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0011")
	if resWT.code != 0 || !strings.Contains(resWT.stdout, "run: zn approve c0011") {
		t.Fatalf("worktree dry-run = (%d, %q, %q), want 0 with run: zn approve c0011", resWT.code, resWT.stdout, resWT.stderr)
	}
	if afterWT := f0836Snapshot(t, wt); afterWT != beforeWT {
		t.Fatalf("worktree dry-run mutated worktree:\nBEFORE:\n%s\nAFTER:\n%s", beforeWT, afterWT)
	}

	// 3. Already-approved target exits 0 with no approval action required.
	f0836SeedBacklog(t, f.main, "c0012", "done-item", "ready", "Already approved.")
	f0836WriteApproval(t, f.main, "c0012", store.StateBacklog, "2026-12-27T10:00:00Z", "Owner")
	f0836CommitPushMain(t, f.main, "approve c0012")
	resDone := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0012")
	if resDone.code != 0 || !strings.Contains(resDone.stdout, "already approved") || !strings.Contains(resDone.stdout, "run: none (already approved)") || strings.Contains(resDone.stdout, "run: zn approve") {
		t.Fatalf("already-approved dry-run = (%d, %q, %q), want 0 with run: none (already approved) and no run: zn approve line", resDone.code, resDone.stdout, resDone.stderr)
	}

	// 4. pending-main target prints --publish command and leaves ref untouched.
	f0836SeedBacklog(t, f.main, "c0013", "pending-item", "ready", "Pending item.")
	f0836CommitPushMain(t, f.main, "prep c0013")
	mainSHA := f0836Git(t, f.main, "rev-parse", "origin/main")
	f0836Git(t, f.main, "update-ref", "refs/zn/pending-approve/c0013", mainSHA)
	// Build a commit under refs/zn/pending-approve/c0013 holding approval.md.
	pendWT := filepath.Join(f.base, "pend-work")
	f0836Git(t, f.main, "worktree", "add", "-q", "--detach", pendWT, "origin/main")
	f0836WriteApproval(t, pendWT, "c0013", store.StateBacklog, "2026-12-27T10:00:00Z", "Owner")
	f0836Git(t, pendWT, "add", ".")
	f0836Git(t, pendWT, "commit", "-q", "-m", "tracker: approve c0013")
	pendSHA := f0836Git(t, pendWT, "rev-parse", "HEAD")
	f0836Git(t, f.main, "update-ref", "refs/zn/pending-approve/c0013", pendSHA)
	f0836Git(t, f.main, "worktree", "remove", "--force", pendWT)
	beforePend := f0836Snapshot(t, f.main)
	resPend := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0013")
	if resPend.code != 0 || !strings.Contains(resPend.stdout, "run: zn approve c0013 --publish") {
		t.Fatalf("pending-main dry-run = (%d, %q, %q), want 0 with run: zn approve c0013 --publish", resPend.code, resPend.stdout, resPend.stderr)
	}
	if afterPend := f0836Snapshot(t, f.main); afterPend != beforePend {
		t.Fatalf("pending-main dry-run mutated repo")
	}

	// 5. origin-layer target (no local raft worktree) passes read-only.
	f0836SeedActive(t, f, "R0010", "c0014", "origin-layer-item", "pre-code", false)
	beforeOL := f0836Snapshot(t, f.main)
	resOL := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0014")
	if resOL.code != 0 || !strings.Contains(resOL.stdout, "run: zn approve c0014") {
		t.Fatalf("origin-layer dry-run = (%d, %q, %q), want 0 with run: zn approve c0014", resOL.code, resOL.stdout, resOL.stderr)
	}
	if afterOL := f0836Snapshot(t, f.main); afterOL != beforeOL {
		t.Fatalf("origin-layer dry-run mutated repo")
	}
	f0836AssertNoBrowser(t, f.openLog)
}

func TestF0836AC2_DryRunReportsBlockersReadOnly(t *testing.T) {
	t.Parallel()
	f := f0836NewFixture(t)

	// Non-ready design on origin/main.
	f0836SeedBacklog(t, f.main, "c0020", "draft-item", "draft", "Draft.")
	f0836CommitPushMain(t, f.main, "draft c0020")
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0020"); r.code == 0 || !strings.Contains(r.stderr, "not design: ready") {
		t.Fatalf("draft dry-run = (%d, %q, %q), want non-zero mentioning not design: ready", r.code, r.stdout, r.stderr)
	}

	// Missing/stale explainer.html.
	f0836SeedBacklog(t, f.main, "c0021", "bad-explainer", "ready", "Explainer.")
	f0836Write(t, filepath.Join(f.main, f0836RootRel, "issues", "c0021", "explainer.html"), f0836ExplainerHTML(strings.Repeat("0", 64)))
	f0836CommitPushMain(t, f.main, "bad explainer c0021")
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0021"); r.code == 0 || !strings.Contains(strings.ToLower(r.stderr), "explainer") {
		t.Fatalf("bad explainer dry-run = (%d, %q, %q), want non-zero mentioning explainer", r.code, r.stdout, r.stderr)
	}

	// Missing git config user.name.
	f0836SeedBacklog(t, f.main, "c0022", "no-user", "ready", "No user.")
	f0836CommitPushMain(t, f.main, "prep c0022")
	noUserDir := filepath.Join(f.base, "no-user")
	f0836Git(t, f.base, "clone", "-q", f.origin, noUserDir)
	noUserEnv := f0836WithEnv(f.env, "GIT_CONFIG_NOSYSTEM", "1")
	noUserEnv = f0836WithEnv(noUserEnv, "GIT_CONFIG_GLOBAL", "/dev/null")
	noUserEnv = f0836WithEnv(noUserEnv, "XDG_CONFIG_HOME", filepath.Join(f.base, "empty-xdg"))
	noUserEnv = f0836WithEnv(noUserEnv, "HOME", filepath.Join(f.base, "empty-home"))
	if r := f0836Run(noUserDir, noUserEnv, "", f.zn, "approve", "--dry-run", "c0022"); r.code == 0 || !strings.Contains(r.stderr, "user.name") {
		t.Fatalf("missing user.name dry-run = (%d, %q, %q), want non-zero mentioning user.name", r.code, r.stdout, r.stderr)
	}

	// Uncommitted contract edit in prep worktree.
	wt := filepath.Join(f.main, ".worktree", "prep-dirty-item")
	f0836Git(t, f.main, "worktree", "add", "-q", "-b", "prep-dirty-item", wt, "origin/main")
	f0836SeedBacklog(t, wt, "c0023", "dirty-item", "ready", "Dirty.")
	f0836Git(t, wt, "add", ".")
	f0836Git(t, wt, "commit", "-q", "-m", "prep c0023")
	f0836Write(t, filepath.Join(wt, f0836RootRel, "issues", "c0023", "c0023.md"), f0836IssueDoc("c0023", "dirty-item", "", "ready", "", "Dirty edited."))
	if r := f0836Run(wt, f.env, "", f.zn, "approve", "--dry-run", "c0023"); r.code == 0 || !strings.Contains(r.stderr, "commit the contract first") {
		t.Fatalf("dirty contract dry-run = (%d, %q, %q), want non-zero mentioning commit the contract first", r.code, r.stdout, r.stderr)
	}
	f0836Git(t, wt, "checkout", "--", ".")

	// Unparseable approval.md in prep worktree.
	f0836Write(t, filepath.Join(wt, f0836RootRel, "issues", "c0023", "approval.md"), "not valid tsv\n")
	if r := f0836Run(wt, f.env, "", f.zn, "approve", "--dry-run", "c0023"); r.code == 0 || !strings.Contains(r.stderr, "does not parse") {
		t.Fatalf("bad approval.md dry-run = (%d, %q, %q), want non-zero mentioning does not parse", r.code, r.stdout, r.stderr)
	}
	_ = os.Remove(filepath.Join(wt, f0836RootRel, "issues", "c0023", "approval.md"))

	// Active raft worktree: wrong branch and dirty tree.
	rwt, layer, _ := f0836SeedActive(t, f, "R0011", "c0024", "active-dirty", "pre-code", true)
	f0836Write(t, filepath.Join(rwt, "uncommitted.txt"), "x\n")
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0024"); r.code == 0 || !strings.Contains(r.stderr, "uncommitted changes") {
		t.Fatalf("dirty active raft dry-run = (%d, %q, %q), want non-zero mentioning uncommitted changes", r.code, r.stdout, r.stderr)
	}
	_ = os.Remove(filepath.Join(rwt, "uncommitted.txt"))
	f0836Git(t, rwt, "checkout", "-q", "--detach", layer)
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0024"); r.code == 0 || !strings.Contains(r.stderr, layer) {
		t.Fatalf("detached active raft dry-run = (%d, %q, %q), want non-zero naming %s", r.code, r.stdout, r.stderr, layer)
	}
	f0836Git(t, rwt, "checkout", "-q", layer)

	// Staged-only prep.
	stageDir := filepath.Join(f.main, ".cache", "plumbing", "c0025")
	stageItemDir := filepath.Join(stageDir, f0836RootRel, "issues", "c0025")
	f0836Write(t, filepath.Join(stageItemDir, "c0025.md"), f0836IssueDoc("c0025", "staged-item", "", "ready", "", "Staged."))
	f0836Write(t, filepath.Join(stageItemDir, "check.sh"), f0836CheckSh)
	f0836Write(t, filepath.Join(stageDir, ".zn-stage.json"), fmt.Sprintf(`{"version":1,"kind":"prep","id":"c0025","base_sha":"%s","root":"%s","item_dir":"%s/issues/c0025","stage_ref":"refs/zn/stage/c0025","created_at":"2026-12-27T00:00:00Z"}`, f0836Git(t, f.main, "rev-parse", "origin/main"), f0836RootRel, f0836RootRel))
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0025"); r.code == 0 || !strings.Contains(r.stderr, "zn publish --prep c0025") {
		t.Fatalf("staged-only dry-run = (%d, %q, %q), want non-zero naming zn publish --prep c0025", r.code, r.stdout, r.stderr)
	}

	// Missing check.sh.
	missingChkDir := filepath.Join(f.main, f0836RootRel, "issues", "c0026")
	f0836Write(t, filepath.Join(missingChkDir, "c0026.md"), f0836IssueDoc("c0026", "no-check", "", "ready", "", "No check."))
	f0836CommitPushMain(t, f.main, "no check c0026")
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0026"); r.code == 0 || !strings.Contains(r.stderr, "no check.sh") {
		t.Fatalf("missing check.sh dry-run = (%d, %q, %q), want non-zero mentioning no check.sh", r.code, r.stdout, r.stderr)
	}

	// Unruled ## Open to the human bullet.
	openDir := filepath.Join(f.main, f0836RootRel, "issues", "c0027")
	f0836Write(t, filepath.Join(openDir, "c0027.md"), f0836IssueDoc("c0027", "open-bullet", "", "ready", "", "Open.")+"\n## Open to the human\n- F1: Needs ruling. Answer: pending. Decision: pick option.\n")
	f0836Write(t, filepath.Join(openDir, "check.sh"), f0836CheckSh)
	f0836CommitPushMain(t, f.main, "open bullet c0027")
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0027"); r.code == 0 || !strings.Contains(r.stderr, "Open to the human") {
		t.Fatalf("open bullet dry-run = (%d, %q, %q), want non-zero mentioning Open to the human", r.code, r.stdout, r.stderr)
	}

	// Open rework on origin/main (valid trackerfmt rework.md with real 5-section designHash).
	reworkDir := filepath.Join(f.main, f0836RootRel, "issues", "c0028")
	f0836SeedBacklog(t, f.main, "c0028", "rework-item", "ready", "Rework.")
	reworkReg, rerr := projects.Load(f.main)
	if rerr != nil {
		t.Fatalf("projects.Load(rework): %v", rerr)
	}
	reworkItem := store.Item{ID: "c0028", Kind: store.KindIssue, State: store.StateBacklog, Dir: f0836RootRel + "/issues/c0028", Doc: f0836RootRel + "/issues/c0028/c0028.md", Root: f0836RootRel}
	_, designParts, _, derr := query.CollectContracts(f.main, reworkReg, reworkItem)
	if derr != nil || designParts == nil {
		t.Fatalf("CollectContracts(c0028): err=%v", derr)
	}
	designHash := query.HashContract(designParts)
	f0836Write(t, filepath.Join(reworkDir, "rework.md"), fmt.Sprintf("# rework\n\n## W1 (design, 2026-12-27T10:00:00Z)\n- guess: none\n- rejected: %s\n- owner: fix it\n", designHash))
	f0836CommitPushMain(t, f.main, "rework c0028")
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0028"); r.code == 0 || !strings.Contains(r.stderr, "rework W1 (design) is still open") {
		t.Fatalf("open rework dry-run = (%d, %q, %q), want non-zero mentioning rework W1 (design) is still open", r.code, r.stdout, r.stderr)
	}

	// Behind/non-fast-forward local prep branch.
	ffWT := filepath.Join(f.main, ".worktree", "prep-ff-item")
	f0836Git(t, f.main, "worktree", "add", "-q", "-b", "prep-ff-item", ffWT, "origin/main")
	f0836SeedBacklog(t, ffWT, "c0029", "ff-item", "ready", "FF.")
	f0836Git(t, ffWT, "add", ".")
	f0836Git(t, ffWT, "commit", "-q", "-m", "prep c0029")
	f0836Git(t, ffWT, "push", "-q", "-u", "origin", "prep-ff-item")
	f0836Git(t, f.other, "fetch", "-q", "origin", "prep-ff-item")
	f0836Git(t, f.other, "checkout", "-q", "-B", "prep-ff-item", "origin/prep-ff-item")
	f0836Write(t, filepath.Join(f.other, "remote-ff.txt"), "ahead\n")
	f0836Git(t, f.other, "add", "remote-ff.txt")
	f0836Git(t, f.other, "commit", "-q", "-m", "remote ahead on prep-ff-item")
	f0836Git(t, f.other, "push", "-q", "origin", "prep-ff-item")
	if r := f0836Run(ffWT, f.env, "", f.zn, "approve", "--dry-run", "c0029"); r.code == 0 || (!strings.Contains(strings.ToLower(r.stderr), "drift") && !strings.Contains(strings.ToLower(r.stderr), "behind") && !strings.Contains(strings.ToLower(r.stderr), "non-fast-forward")) {
		t.Fatalf("remote branch drift dry-run = (%d, %q, %q), want non-zero mentioning drift/behind/non-fast-forward", r.code, r.stdout, r.stderr)
	}
	f0836Git(t, ffWT, "fetch", "-q", "origin", "prep-ff-item")
	if r := f0836Run(ffWT, f.env, "", f.zn, "approve", "--dry-run", "c0029"); r.code == 0 || (!strings.Contains(strings.ToLower(r.stderr), "behind") && !strings.Contains(strings.ToLower(r.stderr), "non-fast-forward")) {
		t.Fatalf("behind local branch dry-run = (%d, %q, %q), want non-zero mentioning behind/non-fast-forward", r.code, r.stdout, r.stderr)
	}

	// Higher remote layer on origin-layer target.
	_, _, _ = f0836SeedActive(t, f, "R0014", "c0034", "higher-layer", "pre-code", false)
	higherLayer := "R0014/2/c0035"
	f0836Git(t, f.other, "fetch", "-q", "origin", "main")
	f0836Git(t, f.other, "checkout", "-q", "-B", higherLayer, "origin/main")
	f0836Write(t, filepath.Join(f.other, "higher.txt"), "top\n")
	f0836Git(t, f.other, "add", "higher.txt")
	f0836Git(t, f.other, "commit", "-q", "-m", "c0035: higher")
	f0836Git(t, f.other, "push", "-q", "origin", higherLayer)
	if r := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0034"); r.code == 0 || !strings.Contains(r.stderr, higherLayer) {
		t.Fatalf("higher remote layer dry-run = (%d, %q, %q), want non-zero naming %s", r.code, r.stdout, r.stderr, higherLayer)
	}

	// Compaction staleness (.trackers/compaction.txt differs from origin/main) and remote drift on origin/main.
	f0836Git(t, f.other, "fetch", "-q", "origin", "main")
	f0836Git(t, f.other, "checkout", "-q", "main")
	f0836Git(t, f.other, "merge", "-q", "--ff-only", "origin/main")
	f0836Write(t, filepath.Join(f.other, ".trackers", "compaction.txt"), "# compact\n")
	f0836CommitPushMain(t, f.other, "compact advance")
	localOriginMainBefore := f0836Git(t, f.main, "rev-parse", "origin/main")
	rDrift := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0022")
	if rDrift.code == 0 || !strings.Contains(strings.ToLower(rDrift.stderr), "remote drift") {
		t.Fatalf("remote drift dry-run = (%d, %q, %q), want non-zero mentioning remote drift", rDrift.code, rDrift.stdout, rDrift.stderr)
	}
	if localOriginMainAfter := f0836Git(t, f.main, "rev-parse", "origin/main"); localOriginMainAfter != localOriginMainBefore {
		t.Fatalf("dry-run updated local origin/main ref (%s -> %s)", localOriginMainBefore, localOriginMainAfter)
	}
	f0836Git(t, f.main, "fetch", "-q", "origin", "main")
	if rComp := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0022"); rComp.code == 0 || !strings.Contains(strings.ToLower(rComp.stderr), "compaction") {
		t.Fatalf("compaction stale dry-run = (%d, %q, %q), want non-zero mentioning compaction", rComp.code, rComp.stdout, rComp.stderr)
	}
}

func TestF0836AC3_ActiveResolutionPostApprovalAndBatch(t *testing.T) {
	t.Parallel()
	f := f0836NewFixture(t)

	// Active issue with approval: both on a built layer without post-code provenance must report action: approve (not already approved).
	wt, layer, _ := f0836SeedActive(t, f, "R0012", "c0030", "both-item", "both", true)
	f0836WriteApproval(t, wt, "c0030", store.StateActive, "2026-12-27T09:00:00Z", "Owner")
	f0836Git(t, wt, "add", ".")
	f0836Git(t, wt, "commit", "-q", "-m", "tracker: approve c0030")
	// Edit non-.spec.luau acceptance file after approval.md to trigger commit-order PostApprovalEdits too.
	f0836Write(t, filepath.Join(wt, f0836RootRel, "issues", "active", "c0030", "acceptance", "sample.txt"), "edited-after-approval\n")
	f0836Git(t, wt, "add", ".")
	f0836Git(t, wt, "commit", "-q", "-m", "adapt acceptance after approval")
	f0836Git(t, wt, "push", "-q", "origin", layer)
	rActive := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0030")
	if rActive.code != 0 || !strings.Contains(rActive.stdout, "run: zn approve c0030") || !strings.Contains(rActive.stdout, "post-approval-edits") || !strings.Contains(rActive.stdout, "post-code") {
		t.Fatalf("active both+PostApprovalEdits dry-run = (%d, %q, %q), want 0 with run:, post-approval-edits, and post-code", rActive.code, rActive.stdout, rActive.stderr)
	}

	// Active issue with no local worktree and no origin layer branch fails cleanly.
	rdir := filepath.Join(f.main, f0836RootRel, "rafts", "active", "R0013")
	f0836Write(t, filepath.Join(rdir, "R0013.md"), "---\nid: R0013\ntype: chore\ntitle: Missing\nslug: missing-r0013\nissues: [c0031]\nstatus: active-a-b-c\ndesign: ready\ncreated: 2026-12-27\n---\n")
	f0836Write(t, filepath.Join(rdir, "check.sh"), f0836CheckSh)
	idir := filepath.Join(f.main, f0836RootRel, "issues", "active", "c0031")
	f0836Write(t, filepath.Join(idir, "c0031.md"), f0836IssueDoc("c0031", "missing-wt", "R0013", "ready", "pre-code", "Missing wt."))
	f0836Write(t, filepath.Join(idir, "check.sh"), f0836CheckSh)
	f0836CommitPushMain(t, f.main, "seed R0013")
	rMiss := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0031")
	if rMiss.code == 0 || !strings.Contains(rMiss.stderr, "no worktree of R0013") {
		t.Fatalf("missing active worktree dry-run = (%d, %q, %q), want non-zero mentioning no worktree of R0013", rMiss.code, rMiss.stdout, rMiss.stderr)
	}

	// Batch dry-run with mixed valid + invalid reports failure without stopping at the first ID, and refuses bad flag combos/scopes.
	f0836SeedBacklog(t, f.main, "c0032", "batch-ok", "ready", "Batch ok.")
	f0836SeedBacklog(t, f.main, "c0033", "batch-draft", "draft", "Batch draft.")
	f0836CommitPushMain(t, f.main, "seed batch")
	rBatchBad := f0836Run(f.main, f.env, "", f.zn, "approve", "--dry-run", "c0033", "c0031")
	if rBatchBad.code == 0 || !strings.Contains(rBatchBad.stderr, "c0033") || !strings.Contains(rBatchBad.stderr, "c0031") {
		t.Fatalf("batch failure dry-run = (%d, %q, %q), want non-zero reporting both c0033 and c0031", rBatchBad.code, rBatchBad.stdout, rBatchBad.stderr)
	}
	for _, bad := range [][]string{
		{"approve", "--dry-run", "--check", "c0032"},
		{"approve", "--dry-run", "--publish", "c0032"},
		{"approve", "--dry-run", "R0012"},
		{"approve", "--dry-run", "--queue"},
	} {
		if r := f0836Run(f.main, f.env, "", f.zn, bad...); r.code == 0 {
			t.Errorf("expected refusal for %v, got exit 0 stdout=%q", bad, r.stdout)
		}
	}
}

func TestF0836AC4_GuardsAllowDryRunBlockMutating(t *testing.T) {
	t.Parallel()
	f := f0836NewFixture(t)
	f0836SeedBacklog(t, f.main, "c0040", "guard-item", "ready", "Guard test.")
	f0836CommitPushMain(t, f.main, "seed c0040")

	// zn approve --dry-run succeeds under ZN_DISPATCH=1, ZN_APPROVE_SESSION, CLAUDECODE, ANTIGRAVITY_AGENT, and non-TTY.
	agentEnv := f0836WithEnv(f.env, "ZN_DISPATCH", "1")
	agentEnv = f0836WithEnv(agentEnv, "ZN_APPROVE_SESSION", "20261227T000000Z-abcd")
	agentEnv = f0836WithEnv(agentEnv, "CLAUDECODE", "1")
	agentEnv = f0836WithEnv(agentEnv, "ANTIGRAVITY_AGENT", "1")
	if r := f0836Run(f.main, agentEnv, "", f.zn, "approve", "--dry-run", "c0040"); r.code != 0 {
		t.Fatalf("dry-run refused under agent/dispatch env (%d): stdout=%q stderr=%q", r.code, r.stdout, r.stderr)
	}
	// Real mutating zn approve remains strictly refused under agent/dispatch env.
	if r := f0836Run(f.main, agentEnv, "", f.zn, "approve", "c0040"); r.code == 0 {
		t.Fatalf("mutating zn approve unexpectedly succeeded under agent/dispatch env")
	}

	// PreToolUse guard (zn guard-bash) allows --dry-run and refuses mutating/bypass spellings.
	call := func(cmd string) string {
		return fmt.Sprintf(`{"tool_name":"Bash","cwd":%q,"tool_input":{"command":%q}}`, f.main, cmd)
	}
	guardEnv := f0836WithEnv(f.env, "ZN_CHECKOUT", f.main)
	for _, allow := range []string{
		"zn approve --dry-run c0040",
		"zn approve c0040 c0041 --dry-run",
		"zn run --time 60 -- zn approve --dry-run c0040",
	} {
		if r := f0836Run(f.main, guardEnv, call(allow), f.zn, "guard-bash"); r.code != 0 {
			t.Errorf("guard-bash refused %q (code=%d stderr=%q), want 0", allow, r.code, r.stderr)
		}
	}
	for _, block := range []string{
		"zn approve c0040",
		"zn approve --dry-run --publish c0040",
		"zn approve --dry-run --apply 20261227T000000Z-abcd",
		"zn approve c0040 --note --dry-run",
		"zn approve c0040 -- --dry-run",
		"unset CLAUDECODE; zn approve --dry-run c0040",
	} {
		if r := f0836Run(f.main, guardEnv, call(block), f.zn, "guard-bash"); r.code == 0 {
			t.Errorf("guard-bash allowed %q, want refusal (exit 2)", block)
		}
	}
}

func TestF0836AC5_DocsAndHelp(t *testing.T) {
	t.Parallel()
	top := f0836Top(t)
	f := f0836NewFixture(t)

	for _, rel := range []string{
		"AGENTS.md",
		"z-nile/skills/zz-rules/SKILL.md",
		"z-nile/skills/z-approve/SKILL.md",
	} {
		raw, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(raw)
		if !strings.Contains(text, "zn approve --dry-run") {
			t.Errorf("%s missing requirement for `zn approve --dry-run`", rel)
		}
		if !strings.Contains(strings.ToLower(text), "exit 0") && !strings.Contains(strings.ToLower(text), "exit `0`") {
			t.Errorf("%s missing requirement to observe exit 0", rel)
		}
	}

	h := f0836Run(f.main, f.env, "", f.zn, "approve", "--help")
	if h.code != 0 || !strings.Contains(h.stdout, "--dry-run") {
		t.Fatalf("approve --help = (%d, %q, %q), want 0 mentioning --dry-run", h.code, h.stdout, h.stderr)
	}
	th := f0836Run(f.main, f.env, "", f.zn, "--help")
	if th.code != 0 || !strings.Contains(th.stdout, "--dry-run") {
		t.Fatalf("zn --help = (%d, %q, %q), want 0 mentioning --dry-run", th.code, th.stdout, th.stderr)
	}
	_ = f0836Hex64
}
