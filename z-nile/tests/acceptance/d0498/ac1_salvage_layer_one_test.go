package d0498_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0498Top(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("D0498_TOP"); top != "" {
		return top
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(d0498GitBin(t), "rev-parse", "--show-toplevel")
	cmd.Dir = wd
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func d0498BuildOrFindZN(t *testing.T, top string, base string) string {
	t.Helper()
	if bin := os.Getenv("D0498_ZN_BIN"); bin != "" {
		return bin
	}
	bin := filepath.Join(base, "zn")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/zn")
	cmd.Dir = filepath.Join(top, "z-nile", "go")
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/zn: %v\n%s", err, out)
	}
	return bin
}

func d0498Write(t *testing.T, root, rel, body string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func d0498Run(t *testing.T, dir, bin string, env []string, args ...string) (int, string, string) {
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
			t.Fatalf("exec %s %v: %v", bin, args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func d0498Must(t *testing.T, dir, bin string, env []string, args ...string) string {
	t.Helper()
	code, out, errOut := d0498Run(t, dir, bin, env, args...)
	if code != 0 {
		t.Fatalf("%s %v failed (code=%d)\nstdout:\n%s\nstderr:\n%s", bin, args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func d0498Git(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	return d0498Must(t, dir, d0498GitBin(t), env, args...)
}

func d0498GitBin(t *testing.T) string {
	t.Helper()
	if rg := os.Getenv("ZN_REAL_GIT"); rg != "" {
		return rg
	}
	for _, dir := range filepath.SplitList(d0498CleanPath(os.Getenv("PATH"))) {
		cand := filepath.Join(dir, "git")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	t.Fatal("could not locate real git binary")
	return ""
}

func d0498IssueDoc(id, raft string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: %s module
slug: %s
raft: %s
depends_on: []
emergent: false
design: ready
risk: normal
size: 100
created: 2026-12-01
status: prepared-quiet-copper-falcon
---

# %s: module

## Problem
%s module is missing.

## Solution
Add pickman/src/%s.luau.

## Design
Export "%s" from pickman/src/%s.luau.

## Regression guard
Overrides: none

## Acceptance criteria
- AC1: %s module exists

## Verification log
`, id, id, id, raft, id, id, id, id, id, id)
}

func d0498IssueCheck(id string) string {
	return fmt.Sprintf(`#!/usr/bin/env bash
check() { shift; "$@"; }
finish() { exit 0; }
d="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
while [[ "$d" != "/" && ! -d "$d/pickman" ]]; do d="$(dirname "$d")"; done
check "AC1: %s module exists" grep -qF 'return "%s-impl"' "$d/pickman/src/%s.luau"
finish
`, id, id, id)
}

func d0498RaftDoc(id string, issues []string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: raft %s
slug: raft-%s
single: false
issues: [%s]
design: ready
created: 2026-12-01
status: prepared-quiet-copper-falcon
---

# %s: raft %s

## Order & dependencies
%s
`, id, id, id, strings.Join(issues, ", "), id, id, strings.Join(issues, "\n"))
}

func d0498CopyDir(t *testing.T, srcRoot, dstRoot, rel string) {
	t.Helper()
	srcDir := filepath.Join(srcRoot, filepath.FromSlash(rel))
	if err := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		sub, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		d0498Write(t, dstRoot, filepath.ToSlash(sub), string(body), info.Mode().Perm())
		return nil
	}); err != nil {
		t.Fatalf("copy %s: %v", rel, err)
	}
}

func d0498CleanPath(p string) string {
	suffix := string(filepath.Separator) + filepath.Join("z-nile", "bin")
	exact := filepath.Join("z-nile", "bin")
	var out []string
	for _, dir := range filepath.SplitList(p) {
		clean := filepath.Clean(dir)
		if clean == exact || strings.HasSuffix(clean, suffix) {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// TestD0498AC1_SalvageLayerOneBehindMain verifies the black-box salvage contract when the target
// raft's finished layer 1 sits behind origin/main:
//  1. Salvage classifies layer 1 as finished instead of refusing it as unfinished, and salvages
//     eligible layer 2 on top of layer 1's tip.
//  2. Re-running salvage once both layers are finished (with layer 1 still behind origin/main)
//     reports all eligible layers already finished with exit code 0.
func TestD0498AC1_SalvageLayerOneBehindMain(t *testing.T) {
	top := d0498Top(t)
	base := t.TempDir()
	zn := d0498BuildOrFindZN(t, top, base)

	home := filepath.Join(base, "home")
	tmp := filepath.Join(base, "tmp")
	bin := filepath.Join(base, "bin")
	bare := filepath.Join(base, "origin.git")
	repo := filepath.Join(base, "repo")
	for _, d := range []string{home, tmp, bin, bare, repo} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d0498Write(t, bin, "gh", "#!/bin/sh\nif [ \"$1\" = \"pr\" ] && [ \"$2\" = \"create\" ]; then\n  echo \"https://github.com/x/y/pull/1\"\nfi\nexit 0\n", 0o755)

	env := []string{
		"PATH=" + bin + string(filepath.ListSeparator) + d0498CleanPath(os.Getenv("PATH")),
		"HOME=" + home,
		"TMPDIR=" + tmp,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=d0498-test",
		"GIT_AUTHOR_EMAIL=d0498-test@example.invalid",
		"GIT_COMMITTER_NAME=d0498-test",
		"GIT_COMMITTER_EMAIL=d0498-test@example.invalid",
		"ZN_LIVE=off",
		"ZN_TEST_POOL=off",
		"PICKMAN_FENCE_SPECS=1",
		"PICKMAN_PUBLISH=1",
	}

	raftCheck := "#!/usr/bin/env bash\ncheck() { shift; \"$@\"; }\nfinish() { exit 0; }\ncheck \"RC0: ok\" true\nfinish\n"

	d0498Git(t, bare, env, "init", "-q", "--bare", "-b", "main")
	d0498Git(t, repo, env, "init", "-q", "-b", "main")
	d0498Git(t, repo, env, "remote", "add", "origin", bare)

	d0498Write(t, repo, ".gitignore", ".cache/\n.worktree/\n.trackers/**/prompt.md\n", 0o644)
	d0498Write(t, repo, "z-nile/projects.toml", "retired = [\"tracker\"]\n\n[[project]]\nname = \"pickman\"\nroot = \".trackers/pickman\"\n", 0o644)
	d0498Write(t, repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n", 0o644)
	d0498CopyDir(t, top, repo, "z-nile/lib")
	d0498CopyDir(t, top, repo, "z-nile/templates")
	d0498Write(t, repo, ".trackers/next", "issue 100 quiet-otter-silver\nraft 100 quiet-otter-silver\n", 0o644)
	d0498Write(t, repo, "pickman/architecture.md", "# arch\n", 0o644)
	for _, id := range []string{"c0010", "c0011", "c0012"} {
		d0498Write(t, repo, fmt.Sprintf(".trackers/pickman/issues/%s/%s.md", id, id), d0498IssueDoc(id, "R0050"), 0o644)
		d0498Write(t, repo, fmt.Sprintf(".trackers/pickman/issues/%s/check.sh", id), d0498IssueCheck(id), 0o755)
		d0498Write(t, repo, fmt.Sprintf(".trackers/pickman/issues/%s/acceptance/.gitkeep", id), "", 0o644)
	}
	d0498Write(t, repo, ".trackers/pickman/rafts/R0050/R0050.md", d0498RaftDoc("R0050", []string{"c0010", "c0011", "c0012"}), 0o644)
	d0498Write(t, repo, ".trackers/pickman/rafts/R0050/check.sh", raftCheck, 0o755)

	d0498Git(t, repo, env, "add", "-A")
	d0498Git(t, repo, env, "commit", "-qm", "seed R0050")
	d0498Git(t, repo, env, "push", "-q", "-u", "origin", "main")

	// Build and finish all 3 layers of R0050, then raise-stop R0050 on c0011.
	t.Log("step: ready R0050")
	d0498Must(t, repo, zn, env, "ready", "R0050")
	wt50 := d0498Must(t, repo, zn, env, "worktree", "R0050")
	for _, id := range []string{"c0010", "c0011", "c0012"} {
		t.Logf("step: R0050 layer %s", id)
		d0498Must(t, wt50, zn, env, "start", "R0050")
		d0498Write(t, wt50, fmt.Sprintf("pickman/src/%s.luau", id), fmt.Sprintf("--!strict\nreturn \"%s-impl\"\n", id), 0o644)
		d0498Git(t, wt50, env, "add", "-A")
		d0498Git(t, wt50, env, "commit", "-qm", id+" impl")
		d0498Must(t, wt50, zn, env, "finish", id)
	}
	d0498Write(t, wt50, ".trackers/pickman/rafts/active/R0050/final-review-001.md",
		"# Review 1: R0050 (final mode)\n\nVerdict: changes\nLevel: c0011 risky\n", 0o644)
	d0498Git(t, wt50, env, "add", "-A")
	d0498Git(t, wt50, env, "commit", "-qm", "R0050 final review")
	d0498Git(t, wt50, env, "push", "-q")
	t.Log("step: stop R0050")
	d0498Must(t, repo, zn, env, "stop", "R0050")

	// Raft the unraised siblings c0010 and c0012 into R0051 and ready it.
	t.Log("step: raft & ready R0051")
	wtRaft := d0498Must(t, repo, zn, env, "worktree", "raft-r0051")
	d0498Write(t, wtRaft, ".trackers/pickman/rafts/R0051/R0051.md", d0498RaftDoc("R0051", []string{"c0010", "c0012"}), 0o644)
	d0498Write(t, wtRaft, ".trackers/pickman/rafts/R0051/check.sh", raftCheck, 0o755)
	for _, id := range []string{"c0010", "c0012"} {
		p := filepath.Join(wtRaft, ".trackers", "pickman", "issues", id, id+".md")
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			t.Fatal(rerr)
		}
		updated := strings.Replace(string(raw), "\nraft:\n", "\nraft: R0051\n", 1)
		updated = strings.Replace(updated, "\nraft: \n", "\nraft: R0051\n", 1)
		if err := os.WriteFile(p, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d0498Git(t, wtRaft, env, "add", "-A")
	d0498Git(t, wtRaft, env, "commit", "-qm", "tracker: raft R0051")
	d0498Git(t, wtRaft, env, "push", "-q", "origin", "HEAD:main")
	d0498Must(t, repo, zn, env, "sync")
	d0498Must(t, repo, zn, env, "ready", "R0051")

	// Build and finish R0051 layer 1 (c0010) and push it to origin.
	t.Log("step: finish R0051/1/c0010")
	wt51 := d0498Must(t, repo, zn, env, "worktree", "R0051")
	d0498Must(t, wt51, zn, env, "start", "R0051")
	d0498Write(t, wt51, "pickman/src/c0010.luau", "--!strict\nreturn \"c0010-impl\"\n", 0o644)
	d0498Git(t, wt51, env, "add", "-A")
	d0498Git(t, wt51, env, "commit", "-qm", "c0010 impl")
	d0498Must(t, wt51, zn, env, "finish", "c0010")
	layer1Tip := d0498Git(t, wt51, env, "rev-parse", "R0051/1/c0010")

	// Advance origin/main with an unrelated commit so R0051/1/c0010 sits behind main.
	t.Log("step: advance main")
	wtMainMove := d0498Must(t, repo, zn, env, "worktree", "advance-main")
	d0498Write(t, wtMainMove, "unrelated.txt", "main moved forward\n", 0o644)
	d0498Git(t, wtMainMove, env, "add", "unrelated.txt")
	d0498Git(t, wtMainMove, env, "commit", "-qm", "advance main past layer 1 fork")
	d0498Git(t, wtMainMove, env, "push", "-q", "origin", "HEAD:main")
	d0498Must(t, repo, zn, env, "sync")

	// 1. Salvage must classify R0051/1/c0010 as finished and salvage layer 2 onto layer 1's tip.
	t.Log("step: salvage R0051 --from R0050")
	code, out, errOut := d0498Run(t, wt51, zn, env, "salvage", "R0051", "--from", "R0050")
	if code != 0 {
		t.Fatalf("salvage behind main failed (code=%d)\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if !strings.Contains(out, "R0051/2/c0012") || !strings.Contains(out, "salvaged 1 layer(s) into R0051 from R0050") {
		t.Fatalf("unexpected salvage stdout:\n%s\nstderr:\n%s", out, errOut)
	}
	layer2Parent := d0498Git(t, wt51, env, "rev-parse", "R0051/2/c0012^")
	if layer2Parent != layer1Tip {
		t.Fatalf("expected R0051/2/c0012 parent %s (layer 1 tip), got %s", layer1Tip, layer2Parent)
	}
	if _, err := os.Stat(filepath.Join(wt51, "pickman", "src", "c0012.luau")); err != nil {
		t.Fatalf("expected salvaged c0012.luau on R0051/2/c0012: %v", err)
	}

	// 2. Re-running salvage when all eligible layers are finished (layer 1 still behind main) is a clean no-op.
	code2, out2, errOut2 := d0498Run(t, wt51, zn, env, "salvage", "R0051", "--from", "R0050")
	if code2 != 0 || !strings.Contains(out2, "already finished") {
		t.Fatalf("rerun salvage failed (code=%d)\nstdout:\n%s\nstderr:\n%s", code2, out2, errOut2)
	}
}
