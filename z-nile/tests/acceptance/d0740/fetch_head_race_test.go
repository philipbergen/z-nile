package d0740_test

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	znOnce     sync.Once
	znBuildDir string
	znBinPath  string
	znBuildErr error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if znBuildDir != "" {
		_ = os.RemoveAll(znBuildDir)
	}
	os.Exit(code)
}

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("D0740_TOP"); top != "" {
		return top
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate z-nile/projects.toml above %s", dir)
		}
		dir = parent
	}
}

func znBinary(t *testing.T) string {
	t.Helper()
	znOnce.Do(func() {
		dir, err := os.MkdirTemp("", "d0740-zn-*")
		if err != nil {
			znBuildErr = err
			return
		}
		znBuildDir = dir
		znBinPath = filepath.Join(dir, "zn")
		top := repoTop(t)
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", znBinPath, "./cmd/zn")
		cmd.Dir = filepath.Join(top, "z-nile", "go")
		cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			znBuildErr = fmt.Errorf("go build ./cmd/zn: %w\n%s", err, out)
		}
	})
	if znBuildErr != nil {
		t.Fatal(znBuildErr)
	}
	return znBinPath
}

func realGit(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat("/usr/bin/git"); err == nil {
		return "/usr/bin/git"
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git not found: %v", err)
	}
	return p
}

type fixture struct {
	t        *testing.T
	gitPath  string
	base     string
	origin   string
	main     string
	other    string
	env      []string
	mainSHA  string
	spendSHA string
}

func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.Command(f.gitPath, args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, out.String(), errBuf.String())
	}
	return strings.TrimSpace(out.String())
}

func (f *fixture) write(path, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) runZN(dir string, args ...string) (int, string, string) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, znBinary(f.t), args...)
	cmd.Dir = dir
	cmd.Env = f.env
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("zn %v failed to run: %v", args, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func (f *fixture) poisonFetchHead() {
	f.t.Helper()
	f.write(
		filepath.Join(f.main, ".git", "FETCH_HEAD"),
		fmt.Sprintf("%s\t\tbranch 'main' of %s\n%s\t\t'refs/zn/state/spend' of %s\n", f.mainSHA, f.origin, f.spendSHA, f.origin),
	)
}

func (f *fixture) enableMultiBranchPullFailure() {
	f.t.Helper()
	f.git(f.main, "config", "--add", "remote.origin.fetch", "+refs/zn/state/spend:refs/zn/remote/origin/state/spend")
	f.git(f.main, "config", "--add", "branch.main.merge", "refs/zn/state/spend")
	f.poisonFetchHead()
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	gitPath := realGit(t)
	env := []string{
		"PATH=" + filepath.Dir(gitPath) + ":/usr/bin:/bin",
		"HOME=" + home,
		"TMPDIR=" + base,
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1",
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
		"ZN_DISPATCH=",
		"ZN_FRONT_DOOR=",
		"PICKMAN_PUBLISH=1",
	}
	f := &fixture{
		t:       t,
		gitPath: gitPath,
		base:    base,
		origin:  filepath.Join(base, "origin.git"),
		main:    filepath.Join(base, "main"),
		other:   filepath.Join(base, "other"),
		env:     env,
	}
	f.git(base, "init", "-q", "--bare", "-b", "main", "origin.git")
	f.git(base, "init", "-q", "-b", "main", "main")
	f.git(f.main, "remote", "add", "origin", f.origin)

	f.write(filepath.Join(f.main, "z-nile", "projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write(filepath.Join(f.main, "z-nile", "settings.toml"), "[tracker]\nmode = \"in-repo\"\n")
	f.write(filepath.Join(f.main, ".gitignore"), ".cache/\n**/prompt.md\n")
	f.write(filepath.Join(f.main, ".trackers", "next"), "issue 10 alpha-beta-gamma\nraft 5 alpha-beta-gamma\n")
	f.write(filepath.Join(f.main, ".trackers", "z-nile", "issues", "c0002", "c0002.md"), `---
id: c0002
type: chore
title: Prepared sample
slug: prepared-sample
raft: R0001
depends_on: []
risk: easy
design: ready
status: prepared-alpha-beta-gamma
---

# c0002: Prepared sample

## Problem
- Sample prepared issue.

## Solution
- Minimal sample fix.

## Design
### Short note
Problem: sample
Change: sample
Files: `+"`z-nile/README.md`"+`
Test: `+"`tests/meta/bound-every-probe.spec.luau`"+`
Risk: low

## Regression guard
Overrides: none

## Acceptance criteria
- AC1: `+"`tests/meta/bound-every-probe.spec.luau`"+`
`)
	f.write(filepath.Join(f.main, ".trackers", "z-nile", "issues", "c0002", "check.sh"), "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\n")
	f.write(filepath.Join(f.main, ".trackers", "z-nile", "rafts", "R0001", "R0001.md"), `---
id: R0001
type: chore
title: Sample raft
slug: sample-raft
issues: [c0002]
design: ready
status: prepared-alpha-beta-gamma
---

# R0001: Sample raft

## Theme
Sample raft for acceptance test.
`)
	f.write(filepath.Join(f.main, ".trackers", "z-nile", "rafts", "R0001", "check.sh"), "#!/usr/bin/env bash\ncheck \"RC0: ok\" true\nfinish\n")
	f.write(filepath.Join(f.main, ".trackers", "z-nile", "issues", "c0003", "c0003.md"), "---\nid: c0003\ntype: chore\ntitle: Removed\nslug: removed\nstatus: new\ndesign: draft\n---\n")
	top := repoTop(t)
	for _, rel := range []string{
		"z-nile/templates/prompt.md",
		"z-nile/templates/raft/doc.md",
		"z-nile/templates/raft/check.sh",
		"z-nile/lib/fence.sh",
	} {
		data, rerr := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatalf("read %s: %v", rel, rerr)
		}
		dst := filepath.Join(f.main, filepath.FromSlash(rel))
		f.write(dst, string(data))
		if strings.HasSuffix(rel, ".sh") {
			_ = os.Chmod(dst, 0o755)
		}
	}
	f.write(filepath.Join(f.main, "z-nile", "README.md"), "# z-nile\n")
	f.git(f.main, "add", "-A")
	f.git(f.main, "commit", "-qm", "seed")
	f.git(f.main, "push", "-q", "-u", "origin", "main")

	f.git(base, "clone", "-q", f.origin, f.other)
	f.git(f.other, "checkout", "-q", "--orphan", "spend")
	f.git(f.other, "rm", "-rfq", ".")
	f.write(filepath.Join(f.other, "spend.tsv"), "2026-12-22\tc0002\n")
	f.git(f.other, "add", "spend.tsv")
	f.git(f.other, "commit", "-qm", "spend seed")
	f.git(f.other, "push", "-q", "origin", "HEAD:refs/zn/state/spend")
	f.spendSHA = f.git(f.origin, "rev-parse", "refs/zn/state/spend")

	f.git(f.other, "checkout", "-q", "main")
	f.git(f.other, "rm", "-rq", ".trackers/z-nile/issues/c0003")
	f.write(filepath.Join(f.other, "note.txt"), "advanced\n")
	f.git(f.other, "add", "-A")
	f.git(f.other, "commit", "-qm", "advance main")
	f.git(f.other, "push", "-q", "origin", "main")
	f.mainSHA = f.git(f.origin, "rev-parse", "refs/heads/main")

	// Leave an ignored file in removed c0003 folder so SweepStale is exercised.
	f.write(filepath.Join(f.main, ".trackers", "z-nile", "issues", "c0003", "prompt.md"), "ignored\n")
	return f
}

func startFetchRace(ctx context.Context, f *fixture) (*sync.WaitGroup, *atomic.Int64) {
	var wg sync.WaitGroup
	var fetches atomic.Int64
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			if ctx.Err() != nil {
				return
			}
			cmd := exec.CommandContext(ctx, f.gitPath, "fetch", "--quiet", "origin", "+refs/zn/state/spend:refs/zn/remote/origin/state/spend")
			cmd.Dir = f.main
			cmd.Env = f.env
			_ = cmd.Run()
			_ = os.WriteFile(
				filepath.Join(f.main, ".git", "FETCH_HEAD"),
				[]byte(fmt.Sprintf("%s\t\tbranch 'main' of %s\n%s\t\t'refs/zn/state/spend' of %s\n", f.mainSHA, f.origin, f.spendSHA, f.origin)),
				0o644,
			)
			fetches.Add(1)
		}
	}()
	return &wg, &fetches
}

func TestD0740AC1_SyncWithMultiRefFetchHeadAndConcurrentFetches(t *testing.T) {
	f := newFixture(t)
	f.enableMultiBranchPullFailure()

	raceCtx, stopRace := context.WithCancel(context.Background())
	wg, fetches := startFetchRace(raceCtx, f)
	defer func() {
		stopRace()
		wg.Wait()
	}()

	code, out, errOut := f.runZN(f.main, "sync", "--sync-board")
	stopRace()
	wg.Wait()

	if strings.Contains(out+errOut, "Cannot fast-forward to multiple branches") {
		t.Fatalf("sync hit multi-branch FETCH_HEAD error (exit %d):\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if code != 0 {
		t.Fatalf("sync --sync-board failed (exit %d, fetches=%d):\nstdout: %s\nstderr: %s", code, fetches.Load(), out, errOut)
	}
	if got := f.git(f.main, "rev-parse", "HEAD"); got != f.mainSHA {
		t.Fatalf("HEAD = %s, want origin/main %s", got, f.mainSHA)
	}
	if _, err := os.Stat(filepath.Join(f.main, "note.txt")); err != nil {
		t.Fatalf("expected note.txt after fast-forward: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.main, ".trackers", "z-nile", "issues", "c0003")); !os.IsNotExist(err) {
		t.Fatalf("expected stale c0003 folder to be swept, stat err=%v", err)
	}
}

func TestD0740AC2_ReadyWithMultiRefFetchHead(t *testing.T) {
	f := newFixture(t)
	f.enableMultiBranchPullFailure()

	raceCtx, stopRace := context.WithCancel(context.Background())
	wg, _ := startFetchRace(raceCtx, f)
	defer func() {
		stopRace()
		wg.Wait()
	}()

	code, out, errOut := f.runZN(f.main, "ready", "R0001")
	stopRace()
	wg.Wait()

	if strings.Contains(out+errOut, "Cannot fast-forward to multiple branches") {
		t.Fatalf("ready hit multi-branch FETCH_HEAD error (exit %d):\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if code != 0 {
		t.Fatalf("ready R0001 failed (exit %d):\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(f.main, "note.txt")); err != nil {
		t.Fatalf("expected main checkout fast-forwarded to include note.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.main, ".trackers", "z-nile", "issues", "active", "c0002", "c0002.md")); err != nil {
		t.Fatalf("expected c0002 in active/ after ready: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.main, ".trackers", "z-nile", "rafts", "active", "R0001", "R0001.md")); err != nil {
		t.Fatalf("expected R0001 in active/ after ready: %v", err)
	}
}

func TestD0740AC3_ConcurrentSyncSerializesAndLockFailsClosedOnSymlink(t *testing.T) {
	f := newFixture(t)
	f.enableMultiBranchPullFailure()

	raceCtx, stopRace := context.WithCancel(context.Background())
	raceWG, _ := startFetchRace(raceCtx, f)
	defer func() {
		stopRace()
		raceWG.Wait()
	}()

	type result struct {
		code   int
		out    string
		errOut string
	}
	const workers = 4
	results := make([]result, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			c, o, e := f.runZN(f.main, "sync", "--sync-board")
			results[idx] = result{code: c, out: o, errOut: e}
		}(i)
	}
	wg.Wait()
	stopRace()
	raceWG.Wait()

	for i, r := range results {
		if strings.Contains(r.out+r.errOut, "Cannot fast-forward to multiple branches") {
			t.Fatalf("worker %d hit multi-branch FETCH_HEAD error:\nstdout: %s\nstderr: %s", i, r.out, r.errOut)
		}
		if r.code != 0 {
			t.Fatalf("worker %d sync failed (exit %d):\nstdout: %s\nstderr: %s", i, r.code, r.out, r.errOut)
		}
	}
	if got := f.git(f.main, "rev-parse", "HEAD"); got != f.mainSHA {
		t.Fatalf("HEAD = %s, want origin/main %s", got, f.mainSHA)
	}
	if _, err := os.Stat(filepath.Join(f.main, ".git", "index.lock")); !os.IsNotExist(err) {
		t.Fatalf("stray .git/index.lock remained: %v", err)
	}
	lockPath := filepath.Join(f.main, ".cache", "main-sync.lock")
	info, err := os.Lstat(lockPath)
	if err != nil {
		t.Fatalf("expected %s to exist after serialized sync: %v", lockPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		t.Fatalf("expected %s to be a regular file, got mode %v", lockPath, info.Mode())
	}

	// Symlink at .cache/main-sync.lock must fail closed without following the symlink or advancing HEAD.
	f.git(f.main, "reset", "-q", "--hard", "HEAD~1")
	before := f.git(f.main, "rev-parse", "HEAD")
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(f.base, "symtarget")
	f.write(target, "untouched\n")
	if err := os.Symlink(target, lockPath); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := f.runZN(f.main, "sync", "--sync-board")
	if code == 0 {
		t.Fatalf("expected symlinked main-sync.lock to fail closed, got exit 0 (stdout=%q stderr=%q)", out, errOut)
	}
	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != "untouched\n" {
		t.Fatalf("symlink target modified: err=%v content=%q", err, raw)
	}
	if after := f.git(f.main, "rev-parse", "HEAD"); after != before {
		t.Fatalf("HEAD advanced despite symlinked lock: %s -> %s", before, after)
	}
}

func TestD0740AC4_NoBareGitPullInMainCheckoutPaths(t *testing.T) {
	top := repoTop(t)
	cmdDir := filepath.Join(top, "z-nile", "go", "internal", "cmd")
	fset := token.NewFileSet()
	err := filepath.WalkDir(cmdDir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return werr
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "GitRun", "MustGit", "TryGit", "Git":
			default:
				return true
			}
			for _, arg := range call.Args {
				lit, ok := arg.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				if lit.Value == `"pull"` {
					pos := fset.Position(lit.Pos())
					t.Errorf("bare git \"pull\" found at %s:%d", pos.Filename, pos.Line)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	stophelper, err := os.ReadFile(filepath.Join(cmdDir, "stateutil", "stophelper.go"))
	if err != nil {
		t.Fatal(err)
	}
	shText := string(stophelper)
	for _, want := range []string{
		"main-sync.lock",
		"+refs/heads/main:refs/remotes/origin/main",
		`"merge", "--ff-only", "--quiet", "refs/remotes/origin/main"`,
	} {
		if !strings.Contains(shText, want) {
			t.Errorf("stateutil/stophelper.go missing %q", want)
		}
	}

	doneBytes, err := os.ReadFile(filepath.Join(cmdDir, "done", "done.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !funcCalls(t, filepath.Join(cmdDir, "done", "done.go"), doneBytes, "afterLanding", "PullMain") {
		t.Errorf("done/done.go afterLanding must delegate to PullMain")
	}

	syncBytes, err := os.ReadFile(filepath.Join(cmdDir, "sync", "sync.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !funcCalls(t, filepath.Join(cmdDir, "sync", "sync.go"), syncBytes, "bring", "PullMain") {
		t.Errorf("sync/sync.go bring must delegate to PullMain")
	}
	if strings.Contains(string(syncBytes), `"fetch", "--quiet", "origin", "main"`) {
		t.Errorf("sync/sync.go must not run unlocked fetch --quiet origin main; use locked explicit refspec fetch")
	}
}

func funcCalls(t *testing.T, name string, src []byte, fnName, calleeName string) bool {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != fnName || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				if fun.Name == calleeName {
					found = true
				}
			case *ast.SelectorExpr:
				if fun.Sel.Name == calleeName {
					found = true
				}
			}
			return true
		})
	}
	return found
}
