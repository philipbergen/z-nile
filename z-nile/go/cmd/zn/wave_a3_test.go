package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWaveA3(t *testing.T) {
	t.Parallel()

	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(repo, "z-nile", "engine"), 0o755)
	os.WriteFile(filepath.Join(repo, "z-nile", "engine", "main.luau"), []byte("--!strict\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, "z-nile", "skills", "zz-demo"), 0o755)
	os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)
	if err := os.MkdirAll(filepath.Join(repo, ".trackers"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 100 clear-sky\nraft 100 clear-sky\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(repo, "z-nile", "skills", "zz-demo", "SKILL.md"),
		[]byte("---\nname: zz-demo\ndescription: \"Demo\"\n---\n# Demo\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, ".claude", "skills"), 0o755)
	if err := os.Symlink("../../z-nile/skills/zz-demo", filepath.Join(repo, ".claude", "skills", "zz-demo")); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(repo, ".agents"), 0o755)
	os.WriteFile(filepath.Join(repo, ".agents", "skills.json"),
		[]byte("{\n  \"entries\": [\n    { \"path\": \"z-nile/skills\" }\n  ]\n}\n"), 0o644)
	os.WriteFile(filepath.Join(repo, ".models.toml"), []byte(`[clis.claude]
xlight = { model = "claude-haiku-4-5" }
light = { model = "claude-sonnet-4-6" }
heavy = { model = "claude-opus-4-6", effort = "high" }
ultra = { model = "claude-opus-4-6", effort = "max" }

[activities.idea]
all = "light"
max_tokens = 100000
[activities.idea-challenge]
all = "light"
max_tokens = 100000
[activities.design]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.design-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.raft]
all = "light"
max_tokens = 100000
[activities.raft-review]
all = "light"
max_tokens = 100000
[activities.code]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.code-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.final-review]
easy = "light"
normal = "heavy"
risky = "ultra"
max_tokens = 100000
[activities.approve]
all = "light"
max_tokens = 100000
`), 0o644)
	os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010"), 0o755)
	os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "c0010.md"), []byte(`---
id: c0010
type: chore
title: Demo issue
slug: demo-issue
raft: R0010
depends_on: []
risk: normal
design: ready
status: prepared-amber-otter-lynx
---
## Problem
Something broken.

## Acceptance criteria
### Checked
- **AC1**: passes

## Design
### Regression guard
- Overrides: none
`), 0o644)
	os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "check.sh"), []byte("check \"AC1: passes\" true\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "rafts", "R0010"), 0o755)
	os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"), []byte(`---
id: R0010
type: chore
title: Demo raft
slug: demo-raft
issues: [c0010]
status: prepared-amber-otter-lynx
---
## Order & dependencies
1. c0010
`), 0o644)
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "tracker: new c0010")
	gitOut(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")

	cases := []struct {
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{[]string{"audit"}, 0, "audit: 0 errors, 0 warnings", ""},
		{[]string{"skills", "--check"}, 0, "skills: 1 skills, one link each, .agents/skills.json ok", ""},
		{[]string{"doctor", "--parity"}, 1, "OK   parity:skills:", ""},
		{[]string{"model", "code", "--cli", "claude", "--risk", "normal"}, 0, "activity=code level=normal cli=claude", ""},
		{[]string{"capture", "c0010"}, 0, "tracker: new c0010", ""},
		{[]string{"stack", "R0010"}, 0, "1 R0010/1/c0010 c0010 missing -", ""},
		{[]string{"busy"}, 0, "", ""},
		{[]string{"check-design", "c0010"}, 0, "", ""},
		{[]string{"lessons", "--check"}, 0, "lessons: 0 lessons, 0 harvest entries, ok", ""},
		{[]string{"trace", "R0010"}, 1, "", "R0010 has no layers"},
	}

	for _, tc := range cases {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return repo, nil }
		childCalled := false
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) {
			childCalled = true
			return 0, nil
		}
		var lowered []uint64
		f.d.lowerCPU = func(lim uint64) { lowered = append(lowered, lim) }

		code := run(tc.args, f.d)
		if code != tc.wantCode {
			t.Errorf("%v: exit=%d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, f.out.String(), f.errOut.String())
		}
		if tc.wantOut != "" && !strings.Contains(f.out.String(), tc.wantOut) {
			t.Errorf("%v: stdout=%q missing %q", tc.args, f.out.String(), tc.wantOut)
		}
		if tc.wantErr != "" && !strings.Contains(f.errOut.String(), tc.wantErr) {
			t.Errorf("%v: stderr=%q missing %q", tc.args, f.errOut.String(), tc.wantErr)
		}
		if len(f.execs) != 0 || childCalled {
			t.Errorf("%v: unexpectedly invoked exec/child", tc.args)
		}
		if len(lowered) != 1 || lowered[0] != 1800 {
			t.Errorf("%v: lowerCPU=%v, want [1800]", tc.args, lowered)
		}
	}
}

func TestWaveA3GuardRepoRoot(t *testing.T) {
	t.Parallel()

	outer := resolved(t)
	gitOut(t, outer, "init", "-q", "-b", "main")
	nested := resolved(t)
	gitOut(t, nested, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(nested, "z-nile", "engine"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(nested, "z-nile", "engine", "main.luau"), []byte("--!strict\n"), 0o644)
	os.WriteFile(filepath.Join(nested, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)

	// Guarded commands (not READ_ONLY) refuse when GIT_DIR points at outer repo.
	guarded := [][]string{
		{"skills", "--check"},
		{"model", "--can", "--cli", "claude"},
		{"capture", "c0010"},
		{"busy"},
		{"check-design", "c0010"},
		{"lessons", "--check"},
	}
	for _, args := range guarded {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return nested, nil }
		f.d.env = append(f.d.env, "GIT_DIR="+filepath.Join(outer, ".git"))
		code := run(args, f.d)
		if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run:") {
			t.Errorf("guarded %v: exit=%d stderr=%q, want exit 1 with refusing to run", args, code, f.errOut.String())
		}
	}

	// READ_ONLY commands (audit, doctor, stack, trace) are exempt from guardRepoRoot.
	exempt := [][]string{
		{"audit"},
		{"doctor", "--parity"},
		{"stack", "R0010"},
		{"trace", "R0010"},
	}
	for _, args := range exempt {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return nested, nil }
		f.d.env = append(f.d.env, "GIT_DIR="+filepath.Join(outer, ".git"))
		_ = run(args, f.d)
		if strings.Contains(f.errOut.String(), "refusing to run:") {
			t.Errorf("exempt %v unexpectedly refused by guardRepoRoot: stderr=%q", args, f.errOut.String())
		}
	}
}

func TestWaveA3HostRefusal(t *testing.T) {
	t.Parallel()

	for _, embedded := range []bool{true, false} {
		fHost, hostDir, _ := initedHost(t)
		f := newFake(t, embedded)
		f.d.env = fHost.d.env
		f.d.cwd = func() (string, error) { return hostDir, nil }
		for _, args := range [][]string{
			{"skills", "--check"},
			{"doctor"},
			{"model", "code"},
			{"capture", "c0010"},
			{"stack", "R0010"},
			{"busy"},
			{"check-design", "c0010"},
			{"lessons", "--check"},
			{"trace", "R0010"},
		} {
			f.out.Reset()
			f.errOut.Reset()
			code := run(args, f.d)
			if code != exitRefused {
				t.Errorf("embedded=%v %v: exit=%d, want %d (stderr=%q)", embedded, args, code, exitRefused, f.errOut.String())
			}
			if !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
				t.Errorf("embedded=%v %v: stderr=%q missing host refusal", embedded, args, f.errOut.String())
			}
			if len(f.execs) != 0 {
				t.Errorf("embedded=%v %v: unexpectedly called exec %v", embedded, args, f.execs)
			}
		}
	}
}

func TestWaveA3AppendRokitBinForDoctor(t *testing.T) {
	t.Parallel()

	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(repo, "z-nile", "engine"), 0o755)
	os.WriteFile(filepath.Join(repo, "z-nile", "engine", "main.luau"), []byte("--!strict\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "rokit.toml"),
		[]byte("[tools]\nlune = \"lune-org/lune@0.10.4\"\n"), 0o644)

	homeWithRokit := resolved(t)
	rokitBin := filepath.Join(homeWithRokit, ".rokit", "bin")
	if err := os.MkdirAll(rokitBin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"rokit", "lune"} {
		if err := os.WriteFile(filepath.Join(rokitBin, tool), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 1. With PATH excluding ~/.rokit/bin, appendRokitBin supplies ~/.rokit/bin so rokit:tools passes.
	f1 := newFake(t, false)
	f1.d.cwd = func() (string, error) { return repo, nil }
	f1.d.env = []string{"HOME=" + homeWithRokit, "PATH=/usr/bin:/bin", "ZN_LIVE=off"}
	_ = run([]string{"doctor"}, f1.d)
	if !strings.Contains(f1.out.String(), "OK   rokit:tools: rokit and 1 pinned tools on PATH") {
		t.Fatalf("expected rokit:tools OK when HOME/.rokit/bin exists and PATH omits it:\n%s", f1.out.String())
	}

	// 2. With PATH unset in d.env, appendRokitBin still adds PATH=<HOME>/.rokit/bin.
	f2 := newFake(t, false)
	f2.d.cwd = func() (string, error) { return repo, nil }
	f2.d.env = []string{"HOME=" + homeWithRokit, "ZN_LIVE=off"}
	_ = run([]string{"doctor"}, f2.d)
	if !strings.Contains(f2.out.String(), "OK   rokit:tools: rokit and 1 pinned tools on PATH") {
		t.Fatalf("expected rokit:tools OK when PATH is unset in d.env:\n%s", f2.out.String())
	}

	// 3. With a hermetic HOME lacking ~/.rokit/bin, host user's ~/.rokit/bin is not picked up.
	emptyHome := resolved(t)
	f3 := newFake(t, false)
	f3.d.cwd = func() (string, error) { return repo, nil }
	f3.d.env = []string{"HOME=" + emptyHome, "PATH=/usr/bin:/bin", "ZN_LIVE=off"}
	_ = run([]string{"doctor"}, f3.d)
	if !strings.Contains(f3.out.String(), "FAIL rokit:tools:") {
		t.Fatalf("expected rokit:tools FAIL with hermetic HOME lacking .rokit/bin:\n%s", f3.out.String())
	}
}
