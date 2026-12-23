package c0747_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
	if top := os.Getenv("C0747_TOP"); top != "" {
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
		dir, err := os.MkdirTemp("", "c0747-zn-*")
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

type traceFixture struct {
	t       *testing.T
	gitPath string
	origin  string
	repo    string
	env     []string
	tick    time.Time
}

func newTraceFixture(t *testing.T) *traceFixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(base, "home")
	tmp := filepath.Join(base, "tmp")
	for _, d := range []string{home, tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitPath := realGit(t)
	origin := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	env := []string{
		"PATH=" + filepath.Dir(gitPath) + ":/usr/bin:/bin",
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Fixture",
		"GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture",
		"GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"GOTELEMETRY=off",
		"ZN_LIVE=off",
		"ZN_MEASURED=1",
		"ZN_DISPATCH=",
		"ZN_FRONT_DOOR=",
	}
	f := &traceFixture{
		t:       t,
		gitPath: gitPath,
		origin:  origin,
		repo:    repo,
		env:     env,
		tick:    time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
	}
	f.git(base, "init", "-q", "--bare", "-b", "main", origin)
	f.git(base, "clone", "-q", origin, repo)
	f.write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	f.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n")
	f.write(".gitignore", ".cache/\n**/prompt.md\n")
	f.write(".trackers/next", "issue 20 alpha-beta-gamma\nraft 20 alpha-beta-gamma\n")
	f.commit("seed projects")
	f.git(repo, "push", "-q", "-u", "origin", "main")
	return f
}

func (f *traceFixture) nextEnv() []string {
	f.tick = f.tick.Add(time.Minute)
	stamp := f.tick.Format(time.RFC3339)
	return append(append([]string(nil), f.env...),
		"GIT_AUTHOR_DATE="+stamp,
		"GIT_COMMITTER_DATE="+stamp,
	)
}

func (f *traceFixture) git(dir string, args ...string) string {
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

func (f *traceFixture) write(rel, body string) {
	f.t.Helper()
	p := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *traceFixture) remove(rel string) {
	f.t.Helper()
	p := filepath.Join(f.repo, filepath.FromSlash(rel))
	if err := os.RemoveAll(p); err != nil {
		f.t.Fatal(err)
	}
}

func (f *traceFixture) commit(msg string) {
	f.t.Helper()
	f.git(f.repo, "add", "-A")
	cmd := exec.Command(f.gitPath, "commit", "-qm", msg)
	cmd.Dir = f.repo
	cmd.Env = f.nextEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("git commit %q failed: %v\n%s", msg, err, out)
	}
}

func (f *traceFixture) pushMain() {
	f.t.Helper()
	f.git(f.repo, "push", "-q", "origin", "main")
}

func (f *traceFixture) readyRaft(raftID, issueID, title, slug, activeDoc string) {
	f.t.Helper()
	f.remove(fmt.Sprintf(".trackers/z-nile/issues/%s", issueID))
	f.write(fmt.Sprintf(".trackers/z-nile/issues/active/%s/%s.md", issueID, issueID), activeDoc)
	f.write(fmt.Sprintf(".trackers/z-nile/issues/active/%s/check.sh", issueID), "check \"AC1: ok\" true\n")
	f.write(fmt.Sprintf(".trackers/z-nile/rafts/active/%s/%s.md", raftID, raftID), fmt.Sprintf(`---
id: %s
type: chore
title: %s
slug: %s
single: true
issues: [%s]
design: ready
created: 2026-12-22
status: active
layers: reviewed
---

# %s: %s

## Order & dependencies
%s
`, raftID, title, slug, issueID, raftID, title, issueID))
	f.commit(fmt.Sprintf("tracker: ready %s %s", raftID, issueID))
	f.pushMain()
}

func (f *traceFixture) finishLayer(raftID, issueID, title, touchFile, touchBody string) {
	f.t.Helper()
	f.git(f.repo, "checkout", "-q", "-b", fmt.Sprintf("%s/1/%s", raftID, issueID))
	f.write(touchFile, touchBody)
	f.commit(fmt.Sprintf("%s: %s", issueID, title))
}

func (f *traceFixture) runTrace(raftID string) (int, string, string) {
	f.t.Helper()
	cmd := exec.Command(znBinary(f.t), "trace", raftID)
	cmd.Dir = f.repo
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
			f.t.Fatalf("exec zn trace %s: %v", raftID, err)
		}
	}
	return code, out.String(), errBuf.String()
}

func issueDoc(id, title, slug, raft, status, problem, solution, ac string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nid: %s\ntype: chore\ntitle: %s\nslug: %s\nraft: %s\ndepends_on: []\ndesign: ready\ncreated: 2026-12-22\nstatus: %s\napproval: auto\n---\n\n", id, title, slug, raft, status)
	fmt.Fprintf(&b, "# %s: %s\n\n", id, title)
	if problem != "" {
		fmt.Fprintf(&b, "## Problem\n%s\n\n", problem)
	}
	if solution != "" {
		fmt.Fprintf(&b, "## Solution\n%s\n\n", solution)
	}
	if ac != "" {
		fmt.Fprintf(&b, "## Acceptance criteria\n\n### Checked\n%s\n", ac)
	}
	return b.String()
}

func TestC0747AC1_EmptyStubFallsBackToEarliestNonEmptyProblem(t *testing.T) {
	t.Parallel()
	f := newTraceFixture(t)
	// Commit 1: empty tracker: new stub (template comment only, matching c0746).
	f.write(".trackers/z-nile/issues/c0010/c0010.md", issueDoc(
		"c0010", "Demo stub", "demo-stub", "", "new-alpha-beta-gamma",
		"<!-- What is wrong or missing, who notices, and why it matters now. -->",
		"<!-- The approach in one paragraph. -->",
		"",
	))
	f.commit("tracker: new c0010 demo-stub")
	// Commit 2: capture commit populates ## Problem and ## Solution.
	f.write(".trackers/z-nile/issues/c0010/c0010.md", issueDoc(
		"c0010", "Demo stub", "demo-stub", "", "new-alpha-beta-gamma",
		"- First non-empty problem.",
		"- First captured solution.",
		"",
	))
	f.commit("c0010: capture demo stub")
	// Commit 3: prep commit edits ## Problem and ## Solution and adds AC1.
	f.write(".trackers/z-nile/issues/c0010/c0010.md", issueDoc(
		"c0010", "Demo stub", "demo-stub", "", "prepared-alpha-beta-gamma",
		"- Later prep-edited problem.",
		"- Later prep solution.",
		"- AC1: ok",
	))
	f.commit("tracker: prep c0010")
	// Commit 4: ready moves issue to active/ (producing a deletion entry for backlog path).
	f.readyRaft("R0010", "c0010", "Demo stub", "demo-stub", issueDoc(
		"c0010", "Demo stub", "demo-stub", "R0010", "active-alpha-beta-gamma",
		"- Later prep-edited problem.",
		"- Later prep solution.",
		"- AC1: ok",
	))
	f.finishLayer("R0010", "c0010", "Demo stub", "z-nile/demo.txt", "ok\n")

	code, stdout, stderr := f.runTrace("R0010")
	if code != 0 {
		t.Fatalf("zn trace R0010 exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "| c0010:P1: First non-empty problem. |") {
		t.Fatalf("expected P1 from earliest non-empty commit, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "| c0010:S1: First captured solution. |") {
		t.Fatalf("expected S1 from earliest non-empty commit, got:\n%s", stdout)
	}
	if strings.Contains(stdout, "Later prep-edited problem") {
		t.Fatalf("trace used prep-edited problem instead of earliest non-empty commit:\n%s", stdout)
	}
}

func TestC0747AC2_RecaptureAndEmptyStubVariants(t *testing.T) {
	t.Parallel()
	t.Run("non-empty recapture wins", func(t *testing.T) {
		t.Parallel()
		f := newTraceFixture(t)
		f.write(".trackers/z-nile/issues/c0011/c0011.md", issueDoc(
			"c0011", "Recap", "recap", "", "new-a-b-c",
			"- Old captured problem.", "- Old solution.", "",
		))
		f.commit("tracker: new c0011 recap-old")
		f.write(".trackers/z-nile/issues/c0011/c0011.md", issueDoc(
			"c0011", "Recap", "recap", "", "new-a-b-c",
			"- Recaptured problem.", "- Recaptured solution.", "",
		))
		f.commit("tracker: new c0011 recap-new")
		f.write(".trackers/z-nile/issues/c0011/c0011.md", issueDoc(
			"c0011", "Recap", "recap", "", "prepared-a-b-c",
			"- Prep problem.", "- Prep solution.", "- AC1: ok",
		))
		f.commit("tracker: prep c0011")
		f.readyRaft("R0011", "c0011", "Recap", "recap", issueDoc(
			"c0011", "Recap", "recap", "R0011", "active-a-b-c",
			"- Prep problem.", "- Prep solution.", "- AC1: ok",
		))
		f.finishLayer("R0011", "c0011", "Recap", "z-nile/recap.txt", "ok\n")

		code, stdout, stderr := f.runTrace("R0011")
		if code != 0 {
			t.Fatalf("zn trace R0011 exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "| c0011:P1: Recaptured problem. |") {
			t.Fatalf("expected newest non-empty recapture problem, got:\n%s", stdout)
		}
	})

	t.Run("post-recapture-stub fill beats older capture", func(t *testing.T) {
		t.Parallel()
		f := newTraceFixture(t)
		f.write(".trackers/z-nile/issues/c0012/c0012.md", issueDoc(
			"c0012", "Refill", "refill", "", "new-a-b-c",
			"- Old problem before stub.", "- Old solution.", "",
		))
		f.commit("tracker: new c0012 refill-old")
		f.write(".trackers/z-nile/issues/c0012/c0012.md", issueDoc(
			"c0012", "Refill", "refill", "", "new-a-b-c",
			"<!-- empty recapture stub -->", "<!-- empty -->", "",
		))
		f.commit("tracker: new c0012 refill-stub")
		f.write(".trackers/z-nile/issues/c0012/c0012.md", issueDoc(
			"c0012", "Refill", "refill", "", "new-a-b-c",
			"- Refilled problem after stub.", "- Refilled solution.", "",
		))
		f.commit("c0012: capture refill")
		f.readyRaft("R0012", "c0012", "Refill", "refill", issueDoc(
			"c0012", "Refill", "refill", "R0012", "active-a-b-c",
			"- Prep problem.", "- Prep solution.", "- AC1: ok",
		))
		f.finishLayer("R0012", "c0012", "Refill", "z-nile/refill.txt", "ok\n")

		code, stdout, stderr := f.runTrace("R0012")
		if code != 0 {
			t.Fatalf("zn trace R0012 exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "| c0012:P1: Refilled problem after stub. |") {
			t.Fatalf("expected post-stub refill problem, got:\n%s", stdout)
		}
	})

	t.Run("skips missing dash and fenced-only stubs", func(t *testing.T) {
		t.Parallel()
		f := newTraceFixture(t)
		f.write(".trackers/z-nile/issues/c0013/c0013.md", issueDoc(
			"c0013", "Variants", "variants", "", "new-a-b-c",
			"", "<!-- empty -->", "",
		))
		f.commit("tracker: new c0013 variants")
		f.write(".trackers/z-nile/issues/c0013/c0013.md", issueDoc(
			"c0013", "Variants", "variants", "", "new-a-b-c",
			"-", "", "",
		))
		f.commit("c0013: dash only")
		f.write(".trackers/z-nile/issues/c0013/c0013.md", issueDoc(
			"c0013", "Variants", "variants", "", "new-a-b-c",
			"```\nfenced text\n```", "", "",
		))
		f.commit("c0013: fenced only")
		f.write(".trackers/z-nile/issues/c0013/c0013.md", issueDoc(
			"c0013", "Variants", "variants", "", "new-a-b-c",
			"- Real problem after stubs.", "- Real solution.", "",
		))
		f.commit("c0013: capture variants")
		f.readyRaft("R0013", "c0013", "Variants", "variants", issueDoc(
			"c0013", "Variants", "variants", "R0013", "active-a-b-c",
			"- Prep problem.", "- Prep solution.", "- AC1: ok",
		))
		f.finishLayer("R0013", "c0013", "Variants", "z-nile/variants.txt", "ok\n")

		code, stdout, stderr := f.runTrace("R0013")
		if code != 0 {
			t.Fatalf("zn trace R0013 exited %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		if !strings.Contains(stdout, "| c0013:P1: Real problem after stubs. |") {
			t.Fatalf("expected real problem after stub variants, got:\n%s", stdout)
		}
	})
}

func TestC0747AC3_NoNonEmptyProblemOnOriginMainFailsClosed(t *testing.T) {
	t.Parallel()
	f := newTraceFixture(t)
	f.write(".trackers/z-nile/issues/c0014/c0014.md", issueDoc(
		"c0014", "Empty", "empty", "", "new-a-b-c",
		"<!-- empty stub -->", "", "",
	))
	f.commit("tracker: new c0014 empty")
	f.readyRaft("R0014", "c0014", "Empty", "empty", issueDoc(
		"c0014", "Empty", "empty", "R0014", "active-a-b-c",
		"<!-- still empty on origin/main -->", "", "- AC1: ok",
	))

	// Branch adds ## Problem locally without pushing to origin/main.
	f.git(f.repo, "checkout", "-q", "-b", "R0014/1/c0014")
	f.write(".trackers/z-nile/issues/active/c0014/c0014.md", issueDoc(
		"c0014", "Empty", "empty", "R0014", "active-a-b-c",
		"- Branch-only problem not on origin/main.", "", "- AC1: ok",
	))
	f.write("z-nile/empty.txt", "ok\n")
	f.commit("c0014: Empty")

	code, stdout, stderr := f.runTrace("R0014")
	if code == 0 {
		t.Fatalf("expected non-zero exit when origin/main has no non-empty ## Problem, got stdout:\n%s", stdout)
	}
	want := "row c0014, claim: ticket c0014 is missing captured ## Problem"
	if !strings.Contains(stderr, want) {
		t.Fatalf("expected stderr to contain %q, got:\n%s", want, stderr)
	}
}
