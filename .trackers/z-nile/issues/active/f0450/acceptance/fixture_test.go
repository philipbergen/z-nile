package f0450_acceptance_test

// Shared black-box fixture for f0450's acceptance tests: builds ./cmd/zn once per test binary
// (cleaned up in TestMain) and creates throwaway git repositories with a bare origin under
// t.TempDir() (which check.sh points inside z-nile/.cache). Nothing here ever writes to the real
// repository or weakens the outer repository fence.

import (
	"bytes"
	"context"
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
	buildOnce sync.Once
	buildDir  string
	builtZn   string
	buildErr  string
)

// TestMain cleans up the temporary directory holding the compiled zn binary.
func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

// isolatedEnvVars mirrors z-nile/go/internal/gittest/gittest.go so host dispatch, stage,
// override, git, and agent-session variables never leak into fixture subprocesses.
var isolatedEnvVars = []string{
	"ZN_PUBLISH_BROKER", "ZN_PUBLISH_TOKEN", "ZN_DISPATCH", "ZN_DISPATCH_DIR", "ZN_AGENT_GH_TOKEN", "GH_TOKEN", "GITHUB_TOKEN",
	"ZN_CLI", "ZN_DISPATCH_CLI", "ZN_HEADLESS", "ZN_DISPATCH_HOME", "ZN_DISPATCHER_PID", "ZN_VIA",
	"ZN_PROOF_CACHE", "ZN_PROOF_CACHE_DIR", "ZN_STATIC_CACHE", "ZN_STATIC_CACHE_DIR", "ZN_GO_TEST_CACHE", "ZN_LUAU_SPECS",
	"ZN_MUTANTS", "ZN_LESSONS_HARVEST", "ZN_PRE_CODE_APPROVAL", "ZN_STAGE_DIR", "ZN_STAGE_ROOT",
	"ZN_APPROVE_SESSION", "ZN_ACTOR", "ZN_REAL_GIT", "ZN_REAL_GH", "ZN_TOP", "ZN_CWD", "ZN_TRAIN", "ZN_LIVE",
	"CLAUDECODE", "AI_AGENT", "CLAUDE_CODE_SESSION_ID", "CURSOR_AGENT", "GROK_SESSION_ID",
	"KIMI_SESSION_ID", "KIMI_CODE_SESSION_ID", "ANTIGRAVITY_AGENT", "ANTIGRAVITY_CONVERSATION_ID",
	"ANTIGRAVITY_APP_DATA_DIR", "ZN_ACCOUNT",
	"HOME", "XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
}

const (
	projectsTOML = "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"
	nextCounter  = "issue 500 seed\nraft 500 seed\n"
	raftDocTmpl  = "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nsingle: {{SINGLE}}\nissues: [{{ISSUES}}]\ntributary:\ndesign: draft\ncreated: {{DATE}}\n---\n\n# {{ID}}: {{TITLE}}\n\n## Theme\n<!-- t -->\n\n## Order & dependencies\n<!-- o -->\n"
	raftChkTmpl  = "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"RC0: ok\" true\nfinish\n"
	memberChk    = "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	simpleACSh   = "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"AC1: ok\" true\nfinish\n"
	reviewSkill  = "# zz-review\n"
	modelsTOML   = `[dispatch]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[activities.idea]
max_tokens = 100000
all = "light"
[activities.idea-challenge]
max_tokens = 100000
all = "light"
[activities.design]
max_tokens = 100000
all = "heavy"
[activities.design-review]
max_tokens = 100000
all = "heavy"
[activities.raft]
max_tokens = 100000
all = "heavy"
[activities.raft-review]
max_tokens = 100000
all = "heavy"
[activities.code]
max_tokens = 100000
all = "heavy"
[activities.final-review]
max_tokens = 100000
all = "heavy"
[activities.approve]
max_tokens = 100000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`
)

func goModuleRoot(t *testing.T) string {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		cand := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
			return cand
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		for _, cand := range []string{dir, filepath.Join(dir, "go"), filepath.Join(dir, "z-nile", "go")} {
			if _, err := os.Stat(filepath.Join(cand, "go.mod")); err == nil {
				return cand
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	t.Fatalf("cannot locate z-nile/go/go.mod from %s", wd)
	return ""
}

func buildZn(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "f0450-zn-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		buildDir = dir
		bin := filepath.Join(dir, "zn-bin")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
		cmd.Dir = goModuleRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Sprintf("go build ./cmd/zn: %v\n%s", err, out)
			return
		}
		builtZn = bin
	})
	if buildErr != "" {
		t.Fatal(buildErr)
	}
	return builtZn
}

type fixture struct {
	t      *testing.T
	zn     string
	base   string
	home   string
	root   string
	origin string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	zn := buildZn(t)
	base := t.TempDir()
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	home := filepath.Join(base, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	origin := filepath.Join(base, "origin.git")
	root := filepath.Join(base, "repo")
	f := &fixture{t: t, zn: zn, base: base, home: home, root: root, origin: origin}
	f.mustGit(base, "init", "--bare", "-b", "main", origin)
	f.mustGit(base, "init", "-b", "main", root)
	f.mustGit(root, "config", "user.name", "f0450-test")
	f.mustGit(root, "config", "user.email", "f0450@example.invalid")
	f.mustGit(root, "remote", "add", "origin", origin)

	f.write(".gitignore", ".cache/\n.worktree/\n")
	f.write("z-nile/projects.toml", projectsTOML)
	f.write(".trackers/next", nextCounter)
	f.write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"pipeline\"\npurpose = \"Pipeline\"\n")
	f.write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\nluau_specs = \"suspended\"\npre_code_approval = \"off\"\n")
	f.write("z-nile/templates/raft/doc.md", raftDocTmpl)
	f.writeExec("z-nile/templates/raft/check.sh", raftChkTmpl)
	f.write("z-nile/skills/zz-review/SKILL.md", reviewSkill)
	f.write(".models.toml", modelsTOML)
	f.write("z-nile/lib/ac.sh", "#!/usr/bin/env bash\ncheck(){ local l=\"$1\"; shift; \"$@\"; }\nfinish(){ exit 0; }\n")
	f.writeExec("z-nile/lib/fence.sh", "#!/usr/bin/env bash\npickman_guarded() { echo \"unguarded\"; }\n")
	f.writeExec("zn", "#!/usr/bin/env bash\nexec \""+zn+"\" \"$@\"\n")
	f.write("z-nile/templates/prompt.md", "# Prompt {{RAFT_ID}}\n")
	f.write("z-nile/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	f.write("z-nile/go/pkg/sample.go", "package pkg\n\nfunc Value() int {\n\treturn 1\n}\n")
	f.commitAll("seed fixture repo")
	f.mustGit(root, "push", "-u", "origin", "main")
	return f
}

func (f *fixture) write(rel, body string) {
	f.t.Helper()
	f.writeIn(f.root, rel, body)
}

func (f *fixture) writeIn(dir, rel, body string) {
	f.t.Helper()
	f.assertInsideBase(dir)
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", rel, err)
	}
}

func (f *fixture) writeExec(rel, body string) {
	f.t.Helper()
	f.write(rel, body)
	abs := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.Chmod(abs, 0o755); err != nil {
		f.t.Fatalf("chmod %s: %v", rel, err)
	}
}

func (f *fixture) read(rel string) string {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func (f *fixture) commitAll(msg string) string {
	f.t.Helper()
	f.mustGit(f.root, "add", "-A")
	f.mustGit(f.root, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", msg)
	return strings.TrimSpace(f.mustGit(f.root, "rev-parse", "HEAD"))
}

func (f *fixture) pushMain() {
	f.t.Helper()
	f.mustGit(f.root, "push", "origin", "main")
}

func canonicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if real, rerr := filepath.EvalSymlinks(abs); rerr == nil {
		return real, nil
	}
	return abs, nil
}

func (f *fixture) assertInsideBase(dir string) {
	f.t.Helper()
	absDir, err := canonicalPath(dir)
	if err != nil {
		f.t.Fatalf("abs %s: %v", dir, err)
	}
	absBase, err := canonicalPath(f.base)
	if err != nil {
		f.t.Fatalf("abs %s: %v", f.base, err)
	}
	if absDir != absBase && !strings.HasPrefix(absDir, absBase+string(os.PathSeparator)) {
		f.t.Fatalf("refusing to operate outside fixture base %s: %s", absBase, absDir)
	}
}

func (f *fixture) mustGit(dir string, args ...string) string {
	f.t.Helper()
	out, errOut, code := f.git(dir, args...)
	if code != 0 {
		f.t.Fatalf("git %v failed (%d):\nstdout: %s\nstderr: %s", args, code, out, errOut)
	}
	return out
}

func realGitPath() string {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "z-nile/bin") {
			continue
		}
		cand := filepath.Join(p, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return "git"
}

func cleanPATH() string {
	var parts []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "z-nile/bin") {
			continue
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func mergedCeilings(existing, add string) string {
	if existing == "" {
		return add
	}
	for _, part := range strings.Split(existing, string(os.PathListSeparator)) {
		if part == add {
			return existing
		}
	}
	return existing + string(os.PathListSeparator) + add
}

func (f *fixture) isolatedEnv(extra []string) []string {
	drop := make(map[string]bool, len(isolatedEnvVars)+len(extra)+2)
	for _, k := range isolatedEnvVars {
		drop[k] = true
	}
	drop["PATH"] = true
	existingCeil := ""
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "GIT_CEILING_DIRECTORIES" {
			existingCeil = v
		}
	}
	drop["GIT_CEILING_DIRECTORIES"] = true
	for _, kv := range extra {
		k, _, _ := strings.Cut(kv, "=")
		drop[k] = true
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+16)
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	out = append(out,
		"HOME="+f.home,
		"XDG_CONFIG_HOME="+filepath.Join(f.home, ".config"),
		"PATH="+cleanPATH(),
		"GIT_CEILING_DIRECTORIES="+mergedCeilings(existingCeil, f.base),
		"GIT_TERMINAL_PROMPT=0",
	)
	return append(out, extra...)
}

func (f *fixture) git(dir string, args ...string) (string, string, int) {
	f.t.Helper()
	f.assertInsideBase(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, realGitPath(), args...)
	cmd.Dir = dir
	cmd.Env = f.isolatedEnv(nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec git %v: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func (f *fixture) runZn(extraEnv []string, args ...string) (string, string, int) {
	f.t.Helper()
	return f.runZnIn(f.root, extraEnv, args...)
}

func (f *fixture) runZnIn(dir string, extraEnv []string, args ...string) (string, string, int) {
	f.t.Helper()
	f.assertInsideBase(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.zn, args...)
	cmd.Dir = dir
	baseExtra := []string{
		"ZN_GO_BIN=" + f.zn,
		"ZN_PREBUILT_ZN=" + f.zn,
		"ZN_TRAIN=off",
		"ZN_LIVE=off",
		"ZN_PROOF_CACHE=off",
		"ZN_STATIC_CACHE=off",
		"PICKMAN_PUBLISH=1",
		"PICKMAN_WATCH_NET=off",
	}
	baseExtra = append(baseExtra, extraEnv...)
	cmd.Env = f.isolatedEnv(baseExtra)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			f.t.Fatalf("exec zn %v: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func issueDoc(id, iType, title, raft, risk, approval, solution, extraBody string) string {
	if risk == "" {
		risk = "normal"
	}
	if approval == "" {
		approval = "auto"
	}
	return fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
raft: %s
depends_on: []
tributary: pipeline
design: ready
risk: %s
approval: %s
created: 2026-12-21
status: prepared-alpha-bravo-charlie
---

# %s: %s
%s
## Problem
- %s problem statement.

## Solution
%s

## Design
Design for %s.

## Test plan
check.sh :: AC1 -> AC1

Mutants: mutants.md

## Acceptance criteria
- AC1: %s works.

## Open to the human
none
`, id, iType, title, strings.ToLower(id), raft, risk, approval, id, title, extraBody, id, solution, id, id)
}

func lineOf(body, needle string) int {
	for i, line := range strings.Split(body, "\n") {
		if strings.Contains(line, needle) {
			return i + 1
		}
	}
	return 1
}

func raftDoc(id, rType, title, issues, status, closes, extra string) string {
	closesLine := ""
	if closes != "" {
		closesLine = "Closes: " + closes + "\n"
	}
	return fmt.Sprintf(`---
id: %s
type: %s
title: %s
slug: %s
single: true
issues: [%s]
tributary: pipeline
design: ready
layers: reviewed
created: 2026-12-21
status: %s
---

# %s: %s
%s%s
## Theme
Closing raft %s.

## Order & dependencies
%s
`, id, rType, title, strings.ToLower(id), issues, status, id, title, closesLine, extra, id, strings.ReplaceAll(issues, ", ", "\n"))
}
