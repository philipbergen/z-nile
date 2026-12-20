// d0696 AC3: end-to-end `zn land --prep` on a fixture repository with a failing `tar` stub and a `git` spy on PATH
// passes audit and lands on origin/main with zero git archive, zero git init, zero git add, and zero tar invocations,
// and still refuses a staged prep that introduces an audit error.
// SEQUESTERED: check.sh runs it as a command-line test from z-nile/go with D0696_TOP set.
package d0696_ac3_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0696Run(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), string(out)
		}
		t.Fatalf("%s %v failed to start: %v\n%s", name, args, err, out)
	}
	return 0, string(out)
}

func d0696BuildZn(t *testing.T) string {
	t.Helper()
	top := os.Getenv("D0696_TOP")
	if top == "" {
		t.Fatal("D0696_TOP is not set")
	}
	bin := filepath.Join(t.TempDir(), "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/zn failed: %v\n%s", err, out)
	}
	return bin
}

func d0696RealGit(t *testing.T) string {
	t.Helper()
	if g := os.Getenv("ZN_REAL_GIT"); g != "" {
		return g
	}
	g, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("LookPath(git): %v", err)
	}
	return g
}

func d0696SetupFixture(t *testing.T) (mainDir, originDir string, baseEnv []string) {
	t.Helper()
	realGit := d0696RealGit(t)
	root := t.TempDir()
	originDir = filepath.Join(root, "origin.git")
	mainDir = filepath.Join(root, "main")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	baseEnv = []string{
		"PATH=" + filepath.Dir(realGit) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.invalid",
		"ZN_LAUNCHER_TOP=" + mainDir,
		"ZN_CALLER_CWD=" + mainDir,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
		"PICKMAN_LAND_GATE=true",
	}
	if code, out := d0696Run(t, root, baseEnv, realGit, "init", "--bare", "-q", "-b", "main", originDir); code != 0 {
		t.Fatalf("init bare origin: %s", out)
	}
	if code, out := d0696Run(t, root, baseEnv, realGit, "clone", "-q", originDir, mainDir); code != 0 {
		t.Fatalf("clone main: %s", out)
	}
	// lessons_harvest is suspended here so this test isolates stagegate.Audit; lessonsAdded's separate export is out of scope for d0696.
	files := map[string]string{
		"z-nile/projects.toml": `[[project]]
name = "z-nile"
root = ".trackers/z-nile"
`,
		"z-nile/settings.toml": `[tracker]
mode = "in-repo"

[gate]
lessons_harvest = "suspended"
`,
		".trackers/next": "issue 100 clear-sky\nraft 100 clear-sky\n",
		".trackers/z-nile/issues/c0010/c0010.md": `---
id: c0010
type: chore
title: First chore
slug: first-chore
raft: 
depends_on: []
tributary: gate
emergent: false
design: draft
risk: easy
created: 2026-12-19
idea: challenged
status: new-amber-sunny-crimson
---

# c0010: First chore

## Problem
- The first chore is missing.

## Solution
- Add the first chore.

## Design
### Short note
- Problem: the first chore is missing.
- Change: add the first chore.
- Files: ` + "`z-nile/go/example.go`" + `
- Test: ` + "`tests/example.spec.luau`" + `
- Risk: low.

## Regression guard
Overrides: none

## Acceptance criteria
### Checked
- AC1: ` + "`tests/example.spec.luau`" + `

## Open to the human
none
`,
		".trackers/z-nile/issues/c0010/check.sh": `#!/usr/bin/env bash
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
check "AC1: example" test -f tests/example.spec.luau
finish
`,
		"z-nile/tests/example.spec.luau":                   "--!strict\n",
		".trackers/z-nile/issues/c0010/idea-review-001.md": "# Idea review 001\n\n## Findings\n\n- F1: none\n\n## Verdict\n\napprove\n",
		".trackers/z-nile/issues/c0010/idea-refute-001.md": "# Idea refute 001\n\n- F1: revised\n",
	}
	for rel, content := range files {
		abs := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(rel, ".sh") {
			mode = 0o755
		}
		if err := os.WriteFile(abs, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	top := os.Getenv("D0696_TOP")
	for _, rel := range []string{"z-nile/lib/fence.sh", "z-nile/lib/ac.sh", "z-nile/lib/scratch.sh"} {
		src, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		dst := filepath.Join(mainDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, src, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if code, out := d0696Run(t, mainDir, baseEnv, realGit, "add", "-A"); code != 0 {
		t.Fatalf("git add: %s", out)
	}
	if code, out := d0696Run(t, mainDir, baseEnv, realGit, "commit", "-q", "-m", "tracker: new c0010"); code != 0 {
		t.Fatalf("git commit: %s", out)
	}
	if code, out := d0696Run(t, mainDir, baseEnv, realGit, "push", "-q", "-u", "origin", "main"); code != 0 {
		t.Fatalf("git push: %s", out)
	}
	return mainDir, originDir, baseEnv
}

func d0696WithSpy(t *testing.T, baseEnv []string) ([]string, string) {
	t.Helper()
	realGit := d0696RealGit(t)
	spyBin := t.TempDir()
	logFile := filepath.Join(spyBin, "git.log")
	gitSpy := `#!/usr/bin/env bash
printf '%s\n' "$*" >> "` + logFile + `"
exec "` + realGit + `" "$@"
`
	tarStub := `#!/usr/bin/env bash
echo "tar stub must not be called: $*" >&2
exit 99
`
	if err := os.WriteFile(filepath.Join(spyBin, "git"), []byte(gitSpy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spyBin, "tar"), []byte(tarStub), 0o755); err != nil {
		t.Fatal(err)
	}
	env := make([]string, 0, len(baseEnv))
	for _, kv := range baseEnv {
		if strings.HasPrefix(kv, "PATH=") {
			env = append(env, "PATH="+spyBin+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
		} else {
			env = append(env, kv)
		}
	}
	return env, logFile
}

func d0696GitSubcommand(fields []string) string {
	for i := 0; i < len(fields); i++ {
		arg := fields[i]
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
		if arg == "--" {
			return ""
		}
		switch arg {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env":
			i++
		}
	}
	return ""
}

func d0696AssertNoForbiddenGit(t *testing.T, label, logFile string) {
	t.Helper()
	rawLog, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("%s: read spy log: %v", label, err)
	}
	for _, line := range strings.Split(string(rawLog), "\n") {
		switch d0696GitSubcommand(strings.Fields(line)) {
		case "archive", "init", "add":
			t.Fatalf("%s: land --prep ran forbidden git subcommand %q (log:\n%s)", label, line, string(rawLog))
		}
	}
}

func TestD0696AC3_LandPrepNoExportAndRefusesAuditError(t *testing.T) {
	t.Parallel()
	zn := d0696BuildZn(t)

	// 1. Clean staged prep lands with zero git archive / init / add / tar calls.
	mainDir, originDir, baseEnv := d0696SetupFixture(t)
	if code, out := d0696Run(t, mainDir, baseEnv, zn, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("status preparing: exit %d\n%s", code, out)
	}
	if code, out := d0696Run(t, mainDir, baseEnv, zn, "stage", "c0010", "--kind", "prep"); code != 0 {
		t.Fatalf("stage: exit %d\n%s", code, out)
	}
	docPath := filepath.Join(mainDir, ".cache", "plumbing", "c0010", ".trackers", "z-nile", "issues", "c0010", "c0010.md")
	rawDoc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(strings.Replace(string(rawDoc), "design: draft", "design: ready", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := d0696Run(t, mainDir, baseEnv, zn, "status", "c0010", "prepared"); code != 0 {
		t.Fatalf("status prepared: exit %d\n%s", code, out)
	}

	spyEnv, logFile := d0696WithSpy(t, baseEnv)
	if code, out := d0696Run(t, mainDir, spyEnv, zn, "land", "--prep", "c0010"); code != 0 {
		t.Fatalf("land --prep failed (exit %d):\n%s", code, out)
	}
	d0696AssertNoForbiddenGit(t, "clean", logFile)
	if _, err := os.Stat(filepath.Join(mainDir, ".cache", "plumbing", "c0010")); !os.IsNotExist(err) {
		t.Fatalf("land --prep left stage directory behind: %v", err)
	}
	if code, out := d0696Run(t, originDir, baseEnv, d0696RealGit(t), "show", "main:.trackers/z-nile/issues/c0010/c0010.md"); code != 0 || !strings.Contains(out, "design: ready") {
		t.Fatalf("origin main missing landed design: ready (exit %d):\n%s", code, out)
	}

	// 2. Staged prep introducing an audit error (removed slug:) is refused without moving origin/main.
	badMain, badOrigin, badEnv := d0696SetupFixture(t)
	_, before := d0696Run(t, badOrigin, badEnv, d0696RealGit(t), "rev-parse", "main")
	if code, out := d0696Run(t, badMain, badEnv, zn, "status", "c0010", "preparing"); code != 0 {
		t.Fatalf("bad status preparing: exit %d\n%s", code, out)
	}
	if code, out := d0696Run(t, badMain, badEnv, zn, "stage", "c0010", "--kind", "prep"); code != 0 {
		t.Fatalf("bad stage: exit %d\n%s", code, out)
	}
	badDocPath := filepath.Join(badMain, ".cache", "plumbing", "c0010", ".trackers", "z-nile", "issues", "c0010", "c0010.md")
	badRaw, err := os.ReadFile(badDocPath)
	if err != nil {
		t.Fatal(err)
	}
	badUpdated := strings.Replace(string(badRaw), "design: draft", "design: ready", 1)
	badUpdated = strings.Replace(badUpdated, "slug: first-chore\n", "slug: first-chore\nfixes: [c9999]\n", 1)
	if err := os.WriteFile(badDocPath, []byte(badUpdated), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := d0696Run(t, badMain, badEnv, zn, "status", "c0010", "prepared"); code != 0 {
		t.Fatalf("bad status prepared: exit %d\n%s", code, out)
	}
	badSpyEnv, badLogFile := d0696WithSpy(t, badEnv)
	code, out := d0696Run(t, badMain, badSpyEnv, zn, "land", "--prep", "c0010")
	if code == 0 || !strings.Contains(out, "its merge would add an audit error:") {
		t.Fatalf("expected audit refusal for unknown-fixes, got exit %d:\n%s", code, out)
	}
	d0696AssertNoForbiddenGit(t, "refused", badLogFile)
	_, after := d0696Run(t, badOrigin, badEnv, d0696RealGit(t), "rev-parse", "main")
	if strings.TrimSpace(before) != strings.TrimSpace(after) {
		t.Fatalf("refused land --prep moved origin/main from %s to %s", before, after)
	}
}
