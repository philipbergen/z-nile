package c0139_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	builtZN   string
	buildErr  error
	buildDir  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func znBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		goDir := os.Getenv("C0139_GO_DIR")
		if goDir == "" {
			wd, err := os.Getwd()
			if err != nil {
				buildErr = fmt.Errorf("getwd: %w", err)
				return
			}
			goDir = wd
		}
		dir, err := os.MkdirTemp("", "c0139-zn-*")
		if err != nil {
			buildErr = fmt.Errorf("mkdirtemp: %w", err)
			return
		}
		buildDir = dir
		bin := filepath.Join(dir, "zn")
		cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
		cmd.Dir = goDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildErr = fmt.Errorf("go build ./cmd/zn: %v\n%s", err, string(out))
			return
		}
		builtZN = bin
	})
	if buildErr != nil {
		t.Fatalf("build zn: %v", buildErr)
	}
	return builtZN
}

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func cleanEnv(extra ...string) []string {
	drop := map[string]bool{
		"GIT_DIR":                          true,
		"GIT_WORK_TREE":                    true,
		"GIT_COMMON_DIR":                   true,
		"GIT_INDEX_FILE":                   true,
		"GIT_OBJECT_DIRECTORY":             true,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
		"GIT_CEILING_DIRECTORIES":          true,
		"ZN_LAUNCHER_TOP":                  true,
		"ZN_TOP":                           true,
		"ZN_CWD":                           true,
		"ZN_DISPATCH":                      true,
		"ZN_PUBLISH_BROKER":                true,
		"ZN_SPEC_TRACE":                    true,
		"ZN_STAGE_DIR":                     true,
		"ZN_STAGE_ROOT":                    true,
		"ZN_LIVE":                          true,
		"PICKMAN_PUBLISH":                  true,
	}
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	out = append(out, "ZN_LIVE=off", "PICKMAN_PUBLISH=0", "GIT_TERMINAL_PROMPT=0")
	out = append(out, extra...)
	return out
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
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
			t.Fatalf("run %s %v: %v", name, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func mustGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	code, out, errOut := runCmd(t, dir, env, "git", args...)
	if code != 0 {
		t.Fatalf("git %v failed (%d)\nstdout: %s\nstderr: %s", args, code, out, errOut)
	}
	return out
}

func newTrackerRepo(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	env := cleanEnv()
	mustGit(t, dir, env, "init", "-q", "-b", "main")
	mustGit(t, dir, env, "config", "user.email", "c0139@example.invalid")
	mustGit(t, dir, env, "config", "user.name", "c0139 Fixture")
	writeFixtureFile(t, dir, "z-nile/projects.toml", `[[project]]
name = "z-nile"
root = ".trackers/z-nile"

[[project]]
name = "pickman"
root = ".trackers/pickman"
`)
	writeFixtureFile(t, dir, ".trackers/next", "issue 20 clear-sky\nraft 10 clear-sky\n")
	writeFixtureFile(t, dir, ".trackers/z-nile/issues/c0010/c0010.md", `---
id: c0010
type: chore
title: Clean issue
slug: clean-issue
depends_on: []
emergent: false
design: draft
created: 2026-12-26
status: new-a-b-c
---

# c0010: Clean issue

## Problem
Clean fixture issue.
`)
	writeFixtureFile(t, dir, ".trackers/pickman/issues/c0011/c0011.md", `---
id: c0011
type: chore
title: Pickman issue
slug: pickman-issue
depends_on: []
emergent: false
design: draft
created: 2026-12-26
status: new-d-e-f
---

# c0011: Pickman issue

## Problem
Clean pickman fixture issue.
`)
	writeFixtureFile(t, dir, "z-nile/skills/demo/SKILL.md", "---\nname: demo\ndescription: demo skill\n---\n\n# demo\n")
	writeFixtureFile(t, dir, "z-nile/templates/issue/doc.md", "---\nid: {{ID}}\ntype: {{TYPE}}\ntitle: {{TITLE}}\nslug: {{SLUG}}\nraft: {{RAFT}}\ndepends_on: []\nemergent: {{EMERGENT}}\ndesign: draft\ncreated: {{DATE}}\nstatus: {{STATUS}}\n---\n\n# {{ID}}: {{TITLE}}\n\n## Problem\n{{DESC}}\n")
	writeFixtureFile(t, dir, "z-nile/templates/issue/check.sh", "#!/usr/bin/env bash\n")
	mustGit(t, dir, env, "add", ".")
	mustGit(t, dir, env, "commit", "-q", "-m", "init fixture")
	return dir, env
}

func makeConflictText() string {
	return "before\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> other\nafter\n"
}

func isConflictRefusal(stderr string) bool {
	low := strings.ToLower(stderr)
	return strings.Contains(low, "conflict") || strings.Contains(low, "unmerged")
}

func TestC0139AC1_MarkerRecognition(t *testing.T) {
	t.Parallel()
	zn := znBinary(t)

	cases := []struct {
		name     string
		body     string
		wantHit  bool
		wantLine string
	}{
		{
			name:     "whole conflict at line starts",
			body:     makeConflictText(),
			wantHit:  true,
			wantLine: "2",
		},
		{
			name:    "lone opener without closer",
			body:    "ok\n<<<<<<< HEAD\nours\n",
			wantHit: false,
		},
		{
			name:    "closer before opener",
			body:    ">>>>>>> other\nmiddle\n<<<<<<< HEAD\n",
			wantHit: false,
		},
		{
			name:    "indented markers",
			body:    "  <<<<<<< HEAD\n  ours\n  >>>>>>> other\n",
			wantHit: false,
		},
		{
			name:    "inline markers",
			body:    "quote `<<<<<<< HEAD` and `>>>>>>> other`\n",
			wantHit: false,
		},
		{
			name:    "markdown equals underline",
			body:    "Heading\n=======\n\nBody text.\n",
			wantHit: false,
		},
		{
			name:    "opener without trailing space",
			body:    "<<<<<<<\nours\n>>>>>>> other\n",
			wantHit: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, env := newTrackerRepo(t)
			rel := ".trackers/z-nile/issues/c0010/notes.md"
			writeFixtureFile(t, dir, rel, tc.body)
			mustGit(t, dir, env, "add", rel)
			mustGit(t, dir, env, "commit", "-q", "-m", "add notes")

			code, stdout, stderr := runCmd(t, dir, env, zn, "audit")
			hasCode := strings.Contains(stdout, "conflict-markers")
			if tc.wantHit {
				if code != 1 || !hasCode {
					t.Fatalf("expected conflict-markers audit error (exit 1), got exit=%d\nstdout=%s\nstderr=%s", code, stdout, stderr)
				}
				if !strings.Contains(stdout, rel) || !strings.Contains(stdout, tc.wantLine) {
					t.Fatalf("expected path %q and line %q in audit output:\n%s", rel, tc.wantLine, stdout)
				}
			} else if code != 0 || hasCode {
				t.Fatalf("expected clean audit (exit 0, no conflict-markers), got exit=%d\nstdout=%s\nstderr=%s", code, stdout, stderr)
			}
		})
	}
}

func TestC0139AC2_ZnDispatchRefusesConflictsAndAllowsReadOnly(t *testing.T) {
	t.Parallel()
	zn := znBinary(t)

	t.Run("unmerged paths refuse writing commands and allow read-only commands", func(t *testing.T) {
		t.Parallel()
		dir, env := newTrackerRepo(t)
		target := ".trackers/z-nile/issues/c0010/c0010.md"
		mustGit(t, dir, env, "checkout", "-q", "-b", "branch-b")
		writeFixtureFile(t, dir, target, "---\nid: c0010\ntype: chore\ntitle: Branch B\nslug: clean-issue\nstatus: new-a-b-c\n---\n\n# b\n")
		mustGit(t, dir, env, "add", target)
		mustGit(t, dir, env, "commit", "-q", "-m", "branch b")
		mustGit(t, dir, env, "checkout", "-q", "main")
		writeFixtureFile(t, dir, target, "---\nid: c0010\ntype: chore\ntitle: Main A\nslug: clean-issue\nstatus: new-a-b-c\n---\n\n# a\n")
		mustGit(t, dir, env, "add", target)
		mustGit(t, dir, env, "commit", "-q", "-m", "main a")
		mCode, _, _ := runCmd(t, dir, env, "git", "merge", "branch-b")
		if mCode == 0 {
			t.Fatalf("expected merge conflict in fixture")
		}

		writeCmds := [][]string{
			{"new", "issue", "c", "blocked", "--project", "z-nile"},
			{"status", "c0010", "prepared"},
			{"raft-plan", "--apply"},
			{"skills"},
			{"check", "c0010"},
			{"decision", "none", "c0010"},
			{"restack", "R0001", "--continue"},
		}
		for _, args := range writeCmds {
			code, _, stderr := runCmd(t, dir, env, zn, args...)
			if code == 0 || !isConflictRefusal(stderr) || !strings.Contains(stderr, target) {
				t.Fatalf("zn %v should refuse unmerged %s; got exit=%d stderr=%q", args, target, code, stderr)
			}
		}

		readCmds := [][]string{
			{"list"},
			{"find", "c0010"},
			{"audit"},
			{"lessons", "--tags"},
			{"raft-plan"},
			{"skills", "--check"},
			{"decision", "show", "c0010"},
		}
		for _, args := range readCmds {
			_, _, stderr := runCmd(t, dir, env, zn, args...)
			if isConflictRefusal(stderr) && strings.Contains(stderr, "resolve with plain git") {
				t.Fatalf("conflict-OK command zn %v was refused by conflict guard: %q", args, stderr)
			}
		}

		// status read form must not be refused by the conflict guard (origin-absent error is fine).
		_, _, sErr := runCmd(t, dir, env, zn, "status", "c0010")
		if strings.Contains(sErr, "resolve with plain git") {
			t.Fatalf("status read form was refused by conflict guard: %q", sErr)
		}
		_, _, sListErr := runCmd(t, dir, env, zn, "status")
		if strings.Contains(sListErr, "resolve with plain git") {
			t.Fatalf("status list form was refused by conflict guard: %q", sListErr)
		}

		// Verify no new issue was created while conflicted.
		if _, err := os.Stat(filepath.Join(dir, ".trackers/z-nile/issues/c0020")); !os.IsNotExist(err) {
			t.Fatalf("writing command created an item while conflicted")
		}
	})

	t.Run("working-file whole conflicts under either root or skills folder refuse", func(t *testing.T) {
		t.Parallel()
		places := []struct {
			name  string
			rel   string
			stage bool
		}{
			{"z-nile root unstaged", ".trackers/z-nile/issues/c0010/bad.md", false},
			{"pickman root staged", ".trackers/pickman/issues/c0011/bad.md", true},
			{"skills folder untracked", "z-nile/skills/demo/bad.md", false},
		}
		for _, pl := range places {
			t.Run(pl.name, func(t *testing.T) {
				t.Parallel()
				dir, env := newTrackerRepo(t)
				writeFixtureFile(t, dir, pl.rel, makeConflictText())
				if pl.stage {
					mustGit(t, dir, env, "add", pl.rel)
				}
				code, _, stderr := runCmd(t, dir, env, zn, "new", "issue", "c", "blocked", "--project", "z-nile")
				if code == 0 || !strings.Contains(stderr, pl.rel+":2") || !strings.Contains(stderr, "resolve with plain git") {
					t.Fatalf("expected refusal naming %s:2 and recovery, got exit=%d stderr=%q", pl.rel, code, stderr)
				}
				// Ensure nothing was created on disk.
				if _, err := os.Stat(filepath.Join(dir, ".trackers/z-nile/issues/c0020")); !os.IsNotExist(err) {
					t.Fatalf("new issue wrote files despite conflict at %s", pl.rel)
				}
			})
		}
	})

	t.Run("unreadable registry and broken checkout refuse; non-git dir skips", func(t *testing.T) {
		t.Parallel()
		// Unreadable/malformed registry fails closed.
		dir, env := newTrackerRepo(t)
		writeFixtureFile(t, dir, "z-nile/projects.toml", "not valid toml = [\n")
		code, _, stderr := runCmd(t, dir, env, zn, "new", "issue", "c", "blocked", "--project", "z-nile")
		if code == 0 || !strings.Contains(stderr, "projects.toml") {
			t.Fatalf("expected refusal naming projects.toml, got exit=%d stderr=%q", code, stderr)
		}

		// Corrupt HEAD inside a repo with .git fails closed.
		badGit, badEnv := newTrackerRepo(t)
		writeFixtureFile(t, badGit, ".git/HEAD", "corrupt head\n")
		code, _, stderr = runCmd(t, badGit, badEnv, zn, "skills")
		if code == 0 || !strings.Contains(stderr, "git") {
			t.Fatalf("expected refusal on corrupt HEAD, got exit=%d stderr=%q", code, stderr)
		}

		// Inherited GIT_DIR pointing nowhere refuses (never treated as outside a repo).
		redDir, redEnv := newTrackerRepo(t)
		redEnv = append(redEnv, "GIT_DIR="+filepath.Join(t.TempDir(), "missing.git"))
		code, _, stderr = runCmd(t, redDir, redEnv, zn, "skills")
		if code == 0 || strings.TrimSpace(stderr) == "" {
			t.Fatalf("expected refusal with redirected GIT_DIR, got exit=%d stderr=%q", code, stderr)
		}

		// Plain directory with no .git and no inherited git location variables skips conflict guard.
		plain := t.TempDir()
		writeFixtureFile(t, plain, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		writeFixtureFile(t, plain, ".trackers/z-nile/issues/c0010/bad.md", makeConflictText())
		_, _, stderr = runCmd(t, plain, cleanEnv(), zn, "migrate")
		if strings.Contains(stderr, "resolve with plain git") {
			t.Fatalf("plain non-git directory should skip conflict guard, got stderr=%q", stderr)
		}
	})
}

func TestC0139AC3_AuditReportsCommittedConflictMarkers(t *testing.T) {
	t.Parallel()
	zn := znBinary(t)

	dir, env := newTrackerRepo(t)
	// Clean repo has no conflict-markers error.
	code, stdout, stderr := runCmd(t, dir, env, zn, "audit")
	if code != 0 || strings.Contains(stdout, "conflict-markers") {
		t.Fatalf("expected clean audit (exit 0), got exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Add committed whole conflict under a project root and under a skills folder.
	rootHit := ".trackers/pickman/issues/c0011/conflict.md"
	skillHit := "z-nile/skills/demo/conflict.md"
	writeFixtureFile(t, dir, rootHit, "line 1\nline 2\n"+makeConflictText())
	writeFixtureFile(t, dir, skillHit, makeConflictText())
	mustGit(t, dir, env, "add", rootHit, skillHit)
	mustGit(t, dir, env, "commit", "-q", "-m", "commit conflicts")

	code, stdout, stderr = runCmd(t, dir, env, zn, "audit")
	if code != 1 {
		t.Fatalf("expected audit exit 1 with conflict markers, got %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"error conflict-markers " + rootHit,
		"line 4",
		"error conflict-markers " + skillHit,
		"line 2",
		"resolve with plain git",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected %q in audit stdout:\n%s", want, stdout)
		}
	}

	// Non-git directory skips conflict scan cleanly.
	plain := t.TempDir()
	writeFixtureFile(t, plain, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFixtureFile(t, plain, ".trackers/next", "issue 10 clear-sky\nraft 10 clear-sky\n")
	writeFixtureFile(t, plain, ".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\nslug: plain\nstatus: new\n---\n# plain\n")
	writeFixtureFile(t, plain, ".trackers/z-nile/issues/c0010/notes.md", makeConflictText())
	code, stdout, stderr = runCmd(t, plain, cleanEnv("ZN_LAUNCHER_TOP="+plain), zn, "audit")
	if code != 0 || strings.Contains(stdout, "conflict-markers") {
		t.Fatalf("expected non-git audit to skip conflict scan (exit 0), got exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}
