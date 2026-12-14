package f0598_acceptance_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func repoAndGoRootAC2(t *testing.T) (string, string) {
	t.Helper()
	if root := os.Getenv("ZN_ROOT"); root != "" {
		goRoot := filepath.Join(root, "z-nile", "go")
		if _, err := os.Stat(filepath.Join(goRoot, "go.mod")); err == nil {
			return root, goRoot
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "go", "go.mod")); err == nil {
			return dir, filepath.Join(dir, "z-nile", "go")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	t.Fatalf("cannot locate repo root from %s", wd)
	return "", ""
}

func makeCacheFixtureRootAC2(t *testing.T, repoRoot string) string {
	t.Helper()
	base := filepath.Join(repoRoot, "z-nile", ".cache")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", base, err)
	}
	dir, err := os.MkdirTemp(base, "f0598-ac2-*")
	if err != nil {
		t.Fatalf("mkdtemp under %s: %v", base, err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func buildZnAC2(t *testing.T, goRoot, outDir string) string {
	t.Helper()
	bin := filepath.Join(outDir, "zn-bin")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, "./cmd/zn")
	cmd.Dir = goRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go build ./cmd/zn failed (%v):\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	return bin
}

func cleanPathAC2() string {
	var kept []string
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		clean := filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(clean, "/z-nile/bin") || clean == "z-nile/bin" {
			continue
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

func fixtureEnvAC2(fxRoot, znBin string, extra map[string]string) []string {
	home := filepath.Join(fxRoot, "home")
	_ = os.MkdirAll(home, 0o755)
	out := []string{
		"PATH=" + cleanPathAC2(),
		"HOME=" + home,
		"TMPDIR=" + home,
		"LANG=C",
		"LC_ALL=C",
		"TERM=dumb",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=file",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CEILING_DIRECTORIES=" + fxRoot,
		"ZN_GO_BIN=" + znBin,
		"ZN_PREBUILT_ZN=" + znBin,
		"ZN_LIVE=off",
		"PICKMAN_WATCH_NET=off",
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func runCmdAC2(t *testing.T, dir string, env []string, timeout time.Duration, name string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	resolved := name
	if !strings.Contains(name, "/") {
		for _, kv := range env {
			if pv, ok := strings.CutPrefix(kv, "PATH="); ok {
				for _, d := range filepath.SplitList(pv) {
					cand := filepath.Join(d, name)
					if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
						resolved = cand
						break
					}
				}
				break
			}
		}
	}
	cmd := exec.CommandContext(ctx, resolved, args...)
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
			t.Fatalf("exec %s %v error: %v", name, args, err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func mustGitAC2(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "user.name=f0598-owner", "-c", "user.email=f0598-test@example.invalid"}, args...)
	out, errOut, code := runCmdAC2(t, dir, env, 30*time.Second, "git", full...)
	if code != 0 {
		t.Fatalf("git %v failed (%d):\nstdout:\n%s\nstderr:\n%s", args, code, out, errOut)
	}
	return strings.TrimSpace(out)
}

func sampleDocAC2(id, slug string) string {
	return fmt.Sprintf(`---
id: %s
type: chore
title: Fixture %s
slug: %s
raft: 
depends_on: []
emergent: false
design: ready
risk: normal
created: 2026-12-14
idea: challenged
status: prepared-quiet-copper-falcon
---

# %s: Fixture

## Problem
- Fixture problem for %s.

## Solution
- Fixture solution for %s.

## Design
- Fixture design for %s.

## Acceptance criteria
### Checked
- AC1: %s works

## Test plan
Mutants: mutants.md
`, id, id, slug, id, id, id, id, id)
}

const sampleCheckShAC2 = "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"

func sha256HexAC2(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func normLFAC2(s string) string {
	n := strings.ReplaceAll(s, "\r\n", "\n")
	n = strings.ReplaceAll(n, "\r", "\n")
	if n != "" && !strings.HasSuffix(n, "\n") {
		n += "\n"
	}
	return n
}

func contractDesignAC2(doc string) string {
	norm := normLFAC2(doc)
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	heads := []string{"Problem", "Solution", "Design", "Acceptance criteria", "Test plan"}
	chunks := make([]string, 0, len(heads))
	for _, h := range heads {
		target := "## " + h
		start := -1
		for i, line := range lines {
			if line == target {
				start = i
				break
			}
		}
		var body []string
		if start >= 0 {
			for i := start + 1; i < len(lines); i++ {
				if strings.HasPrefix(lines[i], "## ") {
					break
				}
				body = append(body, lines[i])
			}
		}
		chunks = append(chunks, target+"\n"+strings.Join(body, "\n"))
	}
	return normLFAC2(strings.Join(chunks, "\n"))
}

// writeApprovalAC2 writes a canonical approval.md atomically for a simple design+check.sh contract.
func writeApprovalAC2(t *testing.T, issueDir, docText, checkText string) {
	t.Helper()
	designPart := contractDesignAC2(docText)
	checkPart := normLFAC2(checkText)
	designHash := sha256HexAC2(designPart)
	checkHash := sha256HexAC2(checkPart)
	overallInput := fmt.Sprintf("design\n%d\n%s\ncheck.sh\n%d\n%s", len(designPart), designPart, len(checkPart), checkPart)
	overallHash := sha256HexAC2(overallInput)
	when := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	content := fmt.Sprintf("# approval\nwhen\twho\thash\tparts\n%s\tf0598-owner\t%s\tdesign=%s;check.sh=%s\n", when, overallHash, designHash, checkHash)
	tmp := filepath.Join(issueDir, ".approval.md.tmp")
	dst := filepath.Join(issueDir, "approval.md")
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", tmp, err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		t.Fatalf("rename %s -> %s: %v", tmp, dst, err)
	}
}

func seedIssueAC2(t *testing.T, repoDir, id, slug string) (string, string) {
	t.Helper()
	dir := filepath.Join(repoDir, ".trackers", "z-nile", "issues", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := sampleDocAC2(id, slug)
	if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "check.sh"), []byte(sampleCheckShAC2), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, doc
}

func TestAC2_WaitCLIBoundsLocalWatchAndRemoteFallback(t *testing.T) {
	repoRoot, goRoot := repoAndGoRootAC2(t)
	fxRoot := makeCacheFixtureRootAC2(t, repoRoot)
	znBin := buildZnAC2(t, goRoot, fxRoot)

	originDir := filepath.Join(fxRoot, "origin.git")
	mainDir := filepath.Join(fxRoot, "main")
	otherDir := filepath.Join(fxRoot, "other")
	baseEnv := fixtureEnvAC2(fxRoot, znBin, nil)

	// Initialize bare origin, main checkout, and second clone under .cache/f0598-ac2-*
	if err := os.MkdirAll(originDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, originDir, baseEnv, "init", "--bare", "-q", "-b", "main")
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, mainDir, baseEnv, "init", "-q", "-b", "main")
	mustGitAC2(t, mainDir, baseEnv, "remote", "add", "origin", originDir)
	mustGitAC2(t, mainDir, baseEnv, "config", "user.name", "f0598-owner")
	mustGitAC2(t, mainDir, baseEnv, "config", "user.email", "f0598-test@example.invalid")

	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "projects.toml"), []byte("[[projects]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mainDir, ".trackers", "z-nile", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, ".trackers", "next"), []byte("issue 40 alpha-bravo-charlie\nraft 1 delta-echo-foxtrot\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, doc10 := seedIssueAC2(t, mainDir, "c0010", "first-item")
	_, doc20 := seedIssueAC2(t, mainDir, "c0020", "second-item")
	mustGitAC2(t, mainDir, baseEnv, "add", "z-nile/projects.toml", ".trackers")
	mustGitAC2(t, mainDir, baseEnv, "commit", "-q", "-m", "tracker: seed c0010 c0020")
	mustGitAC2(t, mainDir, baseEnv, "push", "-q", "-u", "origin", "main")

	mustGitAC2(t, fxRoot, baseEnv, "clone", "-q", originDir, otherDir)
	mustGitAC2(t, otherDir, baseEnv, "config", "user.name", "f0598-owner")
	mustGitAC2(t, otherDir, baseEnv, "config", "user.email", "f0598-test@example.invalid")

	// 1. Invalid arguments exit 2; --help exits 0
	badCases := []struct {
		name string
		args []string
	}{
		{"missing time and deadline", []string{"approve", "--wait", "c0010"}},
		{"missing issue ids", []string{"approve", "--wait", "--time", "10"}},
		{"raft id refused", []string{"approve", "--wait", "--time", "10", "R0010"}},
		{"non-issue id refused", []string{"approve", "--wait", "--time", "10", "notanid"}},
		{"zero time", []string{"approve", "--wait", "--time", "0", "c0010"}},
		{"over-cap time", []string{"approve", "--wait", "--time", "129601", "c0010"}},
		{"non-numeric time", []string{"approve", "--wait", "--time", "abc", "c0010"}},
		{"non-numeric deadline", []string{"approve", "--wait", "--deadline", "soon", "c0010"}},
		{"over-horizon deadline", []string{"approve", "--wait", "--deadline", strconv.FormatInt(time.Now().Unix()+129605, 10), "c0010"}},
		{"zero fetch interval", []string{"approve", "--wait", "--time", "10", "--fetch-interval", "0", "c0010"}},
		{"over-cap fetch interval", []string{"approve", "--wait", "--time", "10", "--fetch-interval", "3601", "c0010"}},
		{"duplicate time", []string{"approve", "--wait", "--time", "10", "--time", "20", "c0010"}},
		{"combined with check", []string{"approve", "--wait", "--time", "10", "--check", "c0010"}},
		{"combined with publish", []string{"approve", "--wait", "--time", "10", "--publish", "c0010"}},
		{"combined with apply", []string{"approve", "--wait", "--time", "10", "--apply", "c0010"}},
	}
	for _, tc := range badCases {
		_, stderr, code := runCmdAC2(t, mainDir, baseEnv, 15*time.Second, znBin, tc.args...)
		if code != 2 {
			t.Errorf("%s: got exit %d, want 2 (stderr: %s)", tc.name, code, stderr)
		}
	}
	helpOut, helpErr, helpCode := runCmdAC2(t, mainDir, baseEnv, 15*time.Second, znBin, "approve", "--wait", "--help")
	if helpCode != 0 || !strings.Contains(helpOut, "approve --wait") {
		t.Fatalf("--help got exit %d stdout=%q stderr=%q", helpCode, helpOut, helpErr)
	}

	// 2. ZN_DISPATCH=1 refused with exit 1
	dispEnv := fixtureEnvAC2(fxRoot, znBin, map[string]string{"ZN_DISPATCH": "1"})
	_, dispErr, dispCode := runCmdAC2(t, mainDir, dispEnv, 15*time.Second, znBin, "approve", "--wait", "--time", "10", "c0010")
	if dispCode != 1 || !strings.Contains(dispErr, "ZN_DISPATCH") {
		t.Fatalf("ZN_DISPATCH=1: got exit %d stderr=%q, want exit 1 naming ZN_DISPATCH", dispCode, dispErr)
	}

	// 3. Past deadline exits 3 immediately and prints 'approval monitor: until <epoch>' first (even with agent markers)
	agentEnv := fixtureEnvAC2(fxRoot, znBin, map[string]string{
		"CLAUDECODE":             "1",
		"ANTIGRAVITY_AGENT":      "1",
		"CLAUDE_CODE_SESSION_ID": "sess-1",
	})
	pastDL := strconv.FormatInt(time.Now().Unix()-1, 10)
	pastOut, pastErr, pastCode := runCmdAC2(t, mainDir, agentEnv, 15*time.Second, znBin, "approve", "--wait", "--time", "30", "--deadline", pastDL, "c0010")
	if pastCode != 3 {
		t.Fatalf("past deadline: got exit %d, want 3 (stdout=%q stderr=%q)", pastCode, pastOut, pastErr)
	}
	firstLine := strings.SplitN(strings.TrimRight(pastOut, "\n"), "\n", 2)[0]
	if firstLine != "approval monitor: until "+pastDL {
		t.Fatalf("first stdout line = %q, want %q", firstLine, "approval monitor: until "+pastDL)
	}

	// 4. Outer deadline expiring before arm --time exits 3; arm --time expiring before deadline exits 124
	dlSoon := strconv.FormatInt(time.Now().Unix()+2, 10)
	dlOut, dlErr, dlCode := runCmdAC2(t, mainDir, agentEnv, 15*time.Second, znBin, "approve", "--wait", "--time", "30", "--deadline", dlSoon, "c0010")
	if dlCode != 3 {
		t.Fatalf("expiring deadline: got exit %d, want 3 (stdout=%q stderr=%q)", dlCode, dlOut, dlErr)
	}
	farDL := strconv.FormatInt(time.Now().Unix()+129600, 10)
	armOut, armErr, armCode := runCmdAC2(t, mainDir, agentEnv, 15*time.Second, znBin, "approve", "--wait", "--time", "2", "--deadline", farDL, "c0010")
	if armCode != 124 {
		t.Fatalf("arm timeout: got exit %d, want 124 (stdout=%q stderr=%q)", armCode, armOut, armErr)
	}

	// 5. Non-main prep worktree: never merges origin/main, wakes within 1s of local approval even with --fetch-interval 60
	wtDir := filepath.Join(mainDir, ".worktree", "prep-third-item")
	mustGitAC2(t, mainDir, baseEnv, "worktree", "add", "-q", "-b", "prep-third-item", wtDir, "origin/main")
	wtIssueDir, doc30 := seedIssueAC2(t, wtDir, "c0030", "third-item")
	mustGitAC2(t, wtDir, baseEnv, "add", ".trackers/z-nile/issues/c0030")
	mustGitAC2(t, wtDir, baseEnv, "commit", "-q", "-m", "tracker: prep c0030")
	wtHeadBefore := mustGitAC2(t, wtDir, baseEnv, "rev-parse", "HEAD")

	// Advance origin/main in other clone to prove non-main worktree never merges it
	if err := os.WriteFile(filepath.Join(otherDir, "advance.txt"), []byte("main moved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGitAC2(t, otherDir, baseEnv, "add", "advance.txt")
	mustGitAC2(t, otherDir, baseEnv, "commit", "-q", "-m", "advance main")
	mustGitAC2(t, otherDir, baseEnv, "push", "-q", "origin", "main")

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer waitCancel()
	waitCmd := exec.CommandContext(waitCtx, znBin, "approve", "--wait", "--time", "12", "--deadline", farDL, "--fetch-interval", "60", "c0030")
	waitCmd.Dir = wtDir
	waitCmd.Env = agentEnv
	var waitStdout, waitStderr bytes.Buffer
	waitCmd.Stdout = &waitStdout
	waitCmd.Stderr = &waitStderr
	if err := waitCmd.Start(); err != nil {
		t.Fatalf("start local watch wait: %v", err)
	}
	doneCh := make(chan error, 1)
	go func() { doneCh <- waitCmd.Wait() }()

	time.Sleep(450 * time.Millisecond)
	writeApprovalAC2(t, wtIssueDir, doc30, sampleCheckShAC2)
	approvedAt := time.Now()

	select {
	case err := <-doneCh:
		elapsed := time.Since(approvedAt)
		if err != nil {
			t.Fatalf("local watch wait exited with error (%v) after %v:\nstdout:\n%s\nstderr:\n%s", err, elapsed, waitStdout.String(), waitStderr.String())
		}
		if elapsed >= time.Second {
			t.Fatalf("local approval wakeup took %v, want < 1s", elapsed)
		}
	case <-time.After(10 * time.Second):
		waitCancel()
		t.Fatalf("local watch wait did not wake after approval.md write:\nstdout:\n%s\nstderr:\n%s", waitStdout.String(), waitStderr.String())
	}
	if gotHead := mustGitAC2(t, wtDir, baseEnv, "rev-parse", "HEAD"); gotHead != wtHeadBefore {
		t.Fatalf("non-main worktree HEAD changed from %s to %s (must never merge origin/main)", wtHeadBefore, gotHead)
	}

	// 6. Multi-issue partial approval stays waiting; remote fetch fallback + main-only sync wakes when all pass
	other10Dir := filepath.Join(otherDir, ".trackers", "z-nile", "issues", "c0010")
	writeApprovalAC2(t, other10Dir, doc10, sampleCheckShAC2)
	mustGitAC2(t, otherDir, baseEnv, "add", ".trackers/z-nile/issues/c0010/approval.md")
	mustGitAC2(t, otherDir, baseEnv, "commit", "-q", "-m", "tracker: approve c0010")
	mustGitAC2(t, otherDir, baseEnv, "push", "-q", "origin", "main")

	_, partErr, partCode := runCmdAC2(t, mainDir, agentEnv, 15*time.Second, znBin, "approve", "--wait", "--time", "2", "--deadline", farDL, "--fetch-interval", "1", "c0010", "c0020")
	if partCode != 124 {
		t.Fatalf("partial 1-of-2 approval: got exit %d, want 124 (stderr=%q)", partCode, partErr)
	}
	if _, err := os.Stat(filepath.Join(mainDir, ".trackers", "z-nile", "issues", "c0010", "approval.md")); err != nil {
		t.Fatalf("main did not sync c0010/approval.md from origin/main: %v", err)
	}

	// Start wait on main for c0010 + c0020; push c0020 from separate clone after 500ms so remote fetch must find it
	remCtx, remCancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer remCancel()
	remCmd := exec.CommandContext(remCtx, znBin, "approve", "--wait", "--time", "15", "--deadline", farDL, "--fetch-interval", "1", "c0010", "c0020")
	remCmd.Dir = mainDir
	remCmd.Env = agentEnv
	var remStdout, remStderr bytes.Buffer
	remCmd.Stdout = &remStdout
	remCmd.Stderr = &remStderr
	if err := remCmd.Start(); err != nil {
		t.Fatalf("start remote fallback wait: %v", err)
	}
	remDone := make(chan error, 1)
	go func() { remDone <- remCmd.Wait() }()

	time.Sleep(500 * time.Millisecond)
	other20Dir := filepath.Join(otherDir, ".trackers", "z-nile", "issues", "c0020")
	writeApprovalAC2(t, other20Dir, doc20, sampleCheckShAC2)
	mustGitAC2(t, otherDir, baseEnv, "add", ".trackers/z-nile/issues/c0020/approval.md")
	mustGitAC2(t, otherDir, baseEnv, "commit", "-q", "-m", "tracker: approve c0020")
	mustGitAC2(t, otherDir, baseEnv, "push", "-q", "origin", "main")

	select {
	case err := <-remDone:
		if err != nil {
			t.Fatalf("remote fallback wait failed (%v):\nstdout:\n%s\nstderr:\n%s", err, remStdout.String(), remStderr.String())
		}
	case <-time.After(15 * time.Second):
		remCancel()
		t.Fatalf("remote fallback wait timed out:\nstdout:\n%s\nstderr:\n%s", remStdout.String(), remStderr.String())
	}

	// 7. Already approved locally exits 0 immediately even if origin is unreachable
	mustGitAC2(t, mainDir, baseEnv, "remote", "set-url", "origin", filepath.Join(fxRoot, "missing-origin.git"))
	t0 := time.Now()
	_, immErr, immCode := runCmdAC2(t, mainDir, agentEnv, 10*time.Second, znBin, "approve", "--wait", "--time", "10", "--deadline", farDL, "c0010", "c0020")
	if immCode != 0 {
		t.Fatalf("already-approved local wait failed (%d): %s", immCode, immErr)
	}
	if elapsed := time.Since(t0); elapsed >= 3*time.Second {
		t.Fatalf("already-approved local wait took %v, expected immediate exit", elapsed)
	}
}
