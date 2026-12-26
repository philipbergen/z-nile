package d0768_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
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
	if top := os.Getenv("D0768_TOP"); top != "" {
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
		dir, err := os.MkdirTemp("", "d0768-zn-*")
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
	if z := os.Getenv("ZN_REAL_GIT"); z != "" {
		if st, err := os.Stat(z); err == nil && !st.IsDir() {
			return z
		}
	}
	if runtime.GOOS == "darwin" {
		for _, c := range []string{
			"/Library/Developer/CommandLineTools/usr/bin/git",
			"/Applications/Xcode.app/Contents/Developer/usr/bin/git",
			"/opt/homebrew/bin/git",
			"/usr/local/bin/git",
		} {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
		}
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git not found: %v", err)
	}
	return p
}

func gitEnv(base string, gitBin string) []string {
	home := filepath.Join(base, "home")
	_ = os.MkdirAll(home, 0o755)
	env := []string{
		"PATH=" + filepath.Dir(gitBin) + string(os.PathListSeparator) + "/usr/bin:/bin",
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=Tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
		"GIT_OPTIONAL_LOCKS=0",
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_FENCE_SPECS=1",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"ZN_REAL_GIT=" + gitBin,
	}
	if td := os.Getenv("TMPDIR"); td != "" {
		env = append(env, "TMPDIR="+td)
	}
	return env
}

func runCmd(t *testing.T, dir string, env []string, bin string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("%s %v failed to start: %v", bin, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func mustCmd(t *testing.T, dir string, env []string, bin string, args ...string) string {
	t.Helper()
	stdout, stderr, code := runCmd(t, dir, env, bin, args...)
	if code != 0 {
		t.Fatalf("%s %v in %s exited %d\nstdout:\n%s\nstderr:\n%s", bin, args, dir, code, stdout, stderr)
	}
	return strings.TrimSpace(stdout)
}

func writeFile(t *testing.T, root, rel, content string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func contractBody(lines []string, heading string) string {
	target := "## " + heading
	start := -1
	for i, l := range lines {
		if l == target {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	var out []string
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			break
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

func readContractHeads(t *testing.T) []string {
	t.Helper()
	p := filepath.Join(repoTop(t), "z-nile", "go", "internal", "trackerfmt", "contract.go")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read contract.go: %v", err)
	}
	re := regexp.MustCompile(`contractHeads\s*=\s*\[\]string\{([^}]+)\}`)
	m := re.FindStringSubmatch(string(data))
	if len(m) < 2 {
		t.Fatalf("contractHeads declaration not found in %s", p)
	}
	quoted := regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1)
	heads := make([]string, 0, len(quoted))
	for _, q := range quoted {
		heads = append(heads, q[1])
	}
	if len(heads) == 0 {
		t.Fatalf("contractHeads list is empty in %s", p)
	}
	return heads
}

func approvalRow(t *testing.T, doc, checkSh string) string {
	norm := func(s string) string {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		return s
	}
	canonCheck := norm(checkSh)
	for _, pair := range [][2]string{
		{"/issues/active/", "/issues/"},
		{"/issues/done/", "/issues/"},
		{"/rafts/active/", "/rafts/"},
		{"/rafts/done/", "/rafts/"},
	} {
		canonCheck = strings.ReplaceAll(canonCheck, pair[0], pair[1])
	}
	lines := strings.Split(norm(doc), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	heads := readContractHeads(t)
	chunks := make([]string, 0, len(heads))
	for _, h := range heads {
		chunks = append(chunks, "## "+h+"\n"+contractBody(lines, h))
	}
	design := norm(strings.Join(chunks, "\n"))
	parts := map[string]string{
		"design":   design,
		"check.sh": canonCheck,
	}
	names := []string{"design", "check.sh"}
	hChunks := make([]string, 0, len(names))
	for _, n := range names {
		hChunks = append(hChunks, fmt.Sprintf("%s\n%d\n%s", n, len(parts[n]), parts[n]))
	}
	hash := sha256Hex(strings.Join(hChunks, "\n"))
	cell := "design=" + sha256Hex(design) + ";check.sh=" + sha256Hex(canonCheck)
	return "# approval\nwhen\twho\thash\tparts\n2026-12-24T00:00:00Z\ttester\t" + hash + "\t" + cell + "\n"
}

func issueText(id, raft, deps, risk string) string {
	depStr := ""
	if deps != "" {
		depStr = deps
	}
	return fmt.Sprintf(`---
id: %s
type: chore
title: Item %s
slug: item-%s
raft: %s
depends_on: [%s]
emergent: false
design: ready
risk: %s
created: 2026-12-24
idea: challenged
status: prepared-a-b-c
---

# %s: Item %s

## Problem
- P.

## Solution
- S.

## Design
### Short note
- Problem: P.
- Change: C.
- Files: `+"`z-nile/a.txt`"+`
- Test: `+"`check.sh`"+`
- Risk: Low.

## Regression guard
Overrides: none

## Test plan
- check.sh :: AC1 -> AC1

## Acceptance criteria
### Checked
- AC1: ok
`, id, id, id, raft, depStr, risk, id, id)
}

func raftText(id, issueID string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Raft %s
slug: raft-%s
issues: [%s]
design: ready
risk: normal
created: 2026-12-24
status: prepared-a-b-c
---

# %s: Raft %s
`, id, id, id, issueID, id, id)
}

type doneFixture struct {
	base   string
	origin string
	main   string
	other  string
	gitBin string
	znBin  string
	env    []string
}

func newDoneFixture(t *testing.T, markerPath string, includeBaseRaft bool) *doneFixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitBin := realGit(t)
	znBin := znBinary(t)
	env := gitEnv(base, gitBin)
	env = append(env, "D0768_CHECK_MARKER="+markerPath)

	origin := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	otherDir := filepath.Join(base, "other")

	mustCmd(t, base, env, gitBin, "init", "--bare", "-q", "-b", "main", origin)
	mustCmd(t, base, env, gitBin, "init", "-q", "-b", "main", mainDir)
	mustCmd(t, mainDir, env, gitBin, "config", "user.name", "Tester")
	mustCmd(t, mainDir, env, gitBin, "config", "user.email", "tester@example.invalid")
	mustCmd(t, mainDir, env, gitBin, "remote", "add", "origin", origin)

	writeFile(t, mainDir, ".gitignore", ".cache/\n.worktree/\n.trackers/**/prompt.md\n", 0o644)
	writeFile(t, mainDir, ".trackers/next", "issue 100 alpha\nraft 100 beta\n", 0o644)
	writeFile(t, mainDir, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n", 0o644)
	writeFile(t, mainDir, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	writeFile(t, mainDir, "z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n", 0o755)
	writeFile(t, mainDir, "z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck() { echo \"PASS  $1\"; }\nfinish() { exit 0; }\n", 0o755)
	writeFile(t, mainDir, "z-nile/templates/prompt.md", "# Prompt\n", 0o644)
	writeFile(t, mainDir, "z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
	writeFile(t, mainDir, "z-nile/clash.txt", "base\n", 0o644)

	raftCheck := "#!/usr/bin/env bash\ncheck() { shift; \"$@\"; }\necho ran >> \"$D0768_CHECK_MARKER\"\ncheck \"RC1: ok\" true\n"
	issueCheck := "#!/usr/bin/env bash\ncheck() { shift; \"$@\"; }\ncheck \"AC1: ok\" true\n"
	writeFile(t, mainDir, ".trackers/z-nile/rafts/R0010/R0010.md", raftText("R0010", "c0010"), 0o644)
	writeFile(t, mainDir, ".trackers/z-nile/rafts/R0010/check.sh", raftCheck, 0o755)
	deps := ""
	if includeBaseRaft {
		deps = "c0009"
		writeFile(t, mainDir, ".trackers/z-nile/rafts/R0009/R0009.md", raftText("R0009", "c0009"), 0o644)
		writeFile(t, mainDir, ".trackers/z-nile/rafts/R0009/check.sh", issueCheck, 0o755)
		writeFile(t, mainDir, ".trackers/z-nile/issues/c0009/c0009.md", issueText("c0009", "R0009", "", "normal"), 0o644)
		writeFile(t, mainDir, ".trackers/z-nile/issues/c0009/check.sh", issueCheck, 0o755)
		writeFile(t, mainDir, ".trackers/z-nile/issues/c0009/acceptance/.gitkeep", "", 0o644)
	}
	c10Doc := issueText("c0010", "R0010", deps, "normal")
	writeFile(t, mainDir, ".trackers/z-nile/issues/c0010/c0010.md", c10Doc, 0o644)
	writeFile(t, mainDir, ".trackers/z-nile/issues/c0010/check.sh", issueCheck, 0o755)
	if includeBaseRaft {
		writeFile(t, mainDir, ".trackers/z-nile/issues/c0010/approval.md", approvalRow(t, c10Doc, issueCheck), 0o644)
	}

	mustCmd(t, mainDir, env, gitBin, "add", "-A")
	mustCmd(t, mainDir, env, gitBin, "commit", "-qm", "seed")
	mustCmd(t, mainDir, env, gitBin, "push", "-q", "-u", "origin", "main")
	mustCmd(t, base, env, gitBin, "clone", "-q", origin, otherDir)
	mustCmd(t, otherDir, env, gitBin, "config", "user.name", "Other")
	mustCmd(t, otherDir, env, gitBin, "config", "user.email", "other@example.invalid")

	return &doneFixture{
		base:   base,
		origin: origin,
		main:   mainDir,
		other:  otherDir,
		gitBin: gitBin,
		znBin:  znBin,
		env:    env,
	}
}

func (f *doneFixture) pushMainConflict(t *testing.T, rel, body string) string {
	t.Helper()
	mustCmd(t, f.other, f.env, f.gitBin, "pull", "-q", "origin", "main")
	writeFile(t, f.other, rel, body, 0o644)
	mustCmd(t, f.other, f.env, f.gitBin, "add", rel)
	mustCmd(t, f.other, f.env, f.gitBin, "commit", "-qm", "elsewhere: conflict "+rel)
	mustCmd(t, f.other, f.env, f.gitBin, "push", "-q", "origin", "HEAD:main")
	return mustCmd(t, f.other, f.env, f.gitBin, "rev-parse", "HEAD")
}

func (f *doneFixture) buildFinishedLayer(t *testing.T, raftID, issueID, rel, body string) string {
	t.Helper()
	wt := mustCmd(t, f.main, f.env, f.znBin, "worktree", raftID)
	mustCmd(t, wt, f.env, f.znBin, "start", raftID)
	writeFile(t, wt, rel, body, 0o644)
	writeFile(t, wt, ".trackers/z-nile/rafts/active/"+raftID+"/final-review-001.md", "# Final Review 001\n\nVerdict: approve\n", 0o644)
	mustCmd(t, wt, f.env, f.gitBin, "add", "-A")
	mustCmd(t, wt, f.env, f.gitBin, "commit", "-qm", issueID+" work")
	mustCmd(t, wt, f.env, f.znBin, "finish", issueID)
	return wt
}

func TestD0768AC1_DoneRefusesOriginMainConflictBeforeCheck(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "check-ran")
	f := newDoneFixture(t, marker, false)
	mustCmd(t, f.main, f.env, f.znBin, "ready", "R0010")
	wt := f.buildFinishedLayer(t, "R0010", "c0010", "z-nile/clash.txt", "layer\n")
	originBefore := f.pushMainConflict(t, "z-nile/clash.txt", "main\n")
	mustCmd(t, wt, f.env, f.gitBin, "fetch", "-q", "origin")

	stdout, stderr, code := runCmd(t, wt, f.env, f.znBin, "done", "R0010")
	if code == 0 {
		t.Fatalf("expected ./zn done R0010 to refuse conflict with origin/main\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	want := "R0010/1/c0010 does not merge onto main: ./zn restack R0010"
	if !strings.Contains(stderr, want) {
		t.Fatalf("expected stderr to contain %q, got:\nstdout:\n%s\nstderr:\n%s", want, stdout, stderr)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("expected ./zn done to refuse conflict BEFORE running check.sh, but marker %s was written", marker)
	}
	originAfter := mustCmd(t, f.origin, f.env, f.gitBin, "rev-parse", "refs/heads/main")
	if originAfter != originBefore {
		t.Fatalf("origin/main moved on refused done: before=%s after=%s", originBefore, originAfter)
	}
}

func TestD0768AC2_DoneOnBaseKeepsNotLandedRefusal(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "check-ran")
	f := newDoneFixture(t, marker, true)
	mustCmd(t, f.main, f.env, f.znBin, "ready", "R0009")
	_ = f.buildFinishedLayer(t, "R0009", "c0009", "z-nile/base.txt", "from-base\n")
	mustCmd(t, f.main, f.env, f.znBin, "ready", "R0010", "--on", "R0009")
	wt := f.buildFinishedLayer(t, "R0010", "c0010", "z-nile/clash.txt", "from-top\n")
	_ = f.pushMainConflict(t, "z-nile/clash.txt", "from-main\n")
	mustCmd(t, wt, f.env, f.gitBin, "fetch", "-q", "origin")

	stdout, stderr, code := runCmd(t, wt, f.env, f.znBin, "done", "R0010")
	if code == 0 {
		t.Fatalf("expected ./zn done R0010 to refuse unlanded base R0009\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	want := "R0010 is built on R0009, which has not landed"
	if !strings.Contains(stderr, want) {
		t.Fatalf("expected stderr to contain %q, got:\nstdout:\n%s\nstderr:\n%s", want, stdout, stderr)
	}
	if strings.Contains(stderr, "does not merge onto main") {
		t.Fatalf("unexpected main conflict refusal for --on stack:\n%s", stderr)
	}
}

func TestD0768AC3_BusTestIgnoresWrapperGitShim(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	gitBin := realGit(t)
	shimDir := filepath.Join(t.TempDir(), "z-nile", "bin")
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shimGit := filepath.Join(shimDir, "git")
	if err := os.WriteFile(shimGit, []byte("#!/bin/sh\necho \"wrapper-git-shim-invoked: $*\" >&2\nexit 99\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "ZN_REAL_GIT=") || strings.HasPrefix(kv, "GOTELEMETRY=") {
			continue
		}
		env = append(env, kv)
	}
	pathVal := shimDir + string(os.PathListSeparator) + "/usr/bin:/bin"
	env = append(env, "PATH="+pathVal, "ZN_REAL_GIT="+gitBin, "GOTELEMETRY=off")

	cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestWriteBusSpendAndRowsForItemOffMain$", "./internal/cmd/spendutil")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("TestWriteBusSpendAndRowsForItemOffMain failed under z-nile/bin/git wrapper shim: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "--- PASS: TestWriteBusSpendAndRowsForItemOffMain") {
		t.Fatalf("expected TestWriteBusSpendAndRowsForItemOffMain to pass, got:\n%s", string(out))
	}
}
