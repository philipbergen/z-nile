package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupWaveCRepo(t *testing.T) string {
	t.Helper()
	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	gitOut(t, repo, "config", "user.name", "wavec-test")
	gitOut(t, repo, "config", "user.email", "wavec-test@example.invalid")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "go", "cmd", "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(repo, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "init")
	return repo
}

func TestWaveC(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	traceDir := filepath.Join(resolved(t), ".cache", "spec-trace", "wavec")
	if err := os.MkdirAll(traceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{[]string{"worktree"}, 1, "", "usage: worktree"},
		{[]string{"worktree-prune"}, 0, "", ""},
		{[]string{"focus"}, 1, "", "usage: focus"},
		{[]string{"check"}, 1, "", "usage: check"},
		{[]string{"promote-check"}, 1, "", "usage: promote-check"},
		{[]string{"ready"}, 1, "", "usage: ready"},
		{[]string{"stop"}, 1, "", "usage: stop"},
		{[]string{"start"}, 1, "", "usage: start"},
		{[]string{"commit"}, 1, "", "usage: commit"},
		{[]string{"finish"}, 1, "", "usage: finish"},
		{[]string{"restack"}, 1, "", "usage: restack"},
		{[]string{"salvage"}, 1, "", "usage: salvage"},
		{[]string{"done"}, 1, "", "usage: done"},
	}
	for _, tc := range cases {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return repo, nil }
		f.d.env = append(f.d.env, "ZN_SPEC_TRACE="+traceDir, "ZN_LIVE=off")
		var lowered []uint64
		f.d.lowerCPU = func(lim uint64) { lowered = append(lowered, lim) }

		code := run(tc.args, f.d)
		if code != tc.wantCode {
			t.Errorf("%v: exit=%d want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, f.out.String(), f.errOut.String())
		}
		if tc.wantOut != "" && !strings.Contains(f.out.String(), tc.wantOut) {
			t.Errorf("%v: stdout=%q missing %q", tc.args, f.out.String(), tc.wantOut)
		}
		if tc.wantErr != "" && !strings.Contains(f.errOut.String(), tc.wantErr) {
			t.Errorf("%v: stderr=%q missing %q", tc.args, f.errOut.String(), tc.wantErr)
		}
		if len(f.execs) != 0 {
			t.Errorf("%v: expected native Go dispatch (execs=%d)", tc.args, len(f.execs))
		}
		if len(lowered) != 1 {
			t.Errorf("%v: lowerCPU calls=%d, want 1", tc.args, len(lowered))
		}
	}
	for _, tc := range cases {
		if _, err := os.Stat(filepath.Join(traceDir, tc.args[0])); err != nil {
			t.Errorf("ZN_SPEC_TRACE missing trace entry %q: %v", tc.args[0], err)
		}
	}
}

func TestWaveCGuardRepoRoot(t *testing.T) {
	t.Parallel()
	base := resolved(t)
	repoDir := filepath.Join(base, "repo")
	subDir := filepath.Join(repoDir, "sub")
	otherDir := filepath.Join(base, "other")
	for _, d := range []string{subDir, otherDir, filepath.Join(repoDir, "z-nile", "go", "cmd", "zn")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repoDir, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repoDir, "init", "-q", "-b", "main")
	gitOut(t, otherDir, "init", "-q", "-b", "main")
	if err := os.WriteFile(
		filepath.Join(repoDir, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	guarded := []string{
		"worktree", "worktree-prune", "focus", "check",
		"ready", "stop", "start", "commit", "finish", "restack", "salvage", "done",
	}
	for _, name := range guarded {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return subDir, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off", "GIT_DIR="+filepath.Join(otherDir, ".git"))
		code := run([]string{name}, f.d)
		if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run:") {
			t.Errorf("guarded %s with foreign GIT_DIR: code=%d stderr=%q", name, code, f.errOut.String())
		}
	}

	// promote-check is READ_ONLY and exempt from GuardRepoRoot.
	f := newFake(t, false)
	f.d.cwd = func() (string, error) { return subDir, nil }
	f.d.env = append(f.d.env, "ZN_LIVE=off", "GIT_DIR="+filepath.Join(otherDir, ".git"))
	code := run([]string{"promote-check"}, f.d)
	if code != 1 || !strings.Contains(f.errOut.String(), "usage: promote-check") {
		t.Errorf("READ_ONLY promote-check with foreign GIT_DIR: code=%d stderr=%q", code, f.errOut.String())
	}
}

func TestWaveCHostRefusal(t *testing.T) {
	t.Parallel()
	allCmds := []string{
		"worktree", "worktree-prune", "focus", "check", "promote-check",
		"ready", "stop", "start", "commit", "finish", "restack", "salvage", "done",
	}
	for _, emb := range []bool{false, true} {
		f, _, _ := initedHost(t)
		standalone := emb
		f.d.hasAssets = func() bool { return standalone }
		for _, name := range allCmds {
			f.out.Reset()
			f.errOut.Reset()
			code := run([]string{name}, f.d)
			if code != exitRefused || !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
				t.Errorf("embedded=%v host %s: code=%d stderr=%q", emb, name, code, f.errOut.String())
			}
		}
	}
}

func TestWaveCDoneRefresh(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	raftDir := filepath.Join(repo, ".trackers", "z-nile", "rafts", "active", "R0001")
	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "active", "c0001")
	if err := os.MkdirAll(raftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "R0001.md"), []byte("---\nid: R0001\nslug: sample-raft\nstatus: active\nissues: [c0001]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raftDir, "check.sh"), []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: sample\nstatus: active\nraft: R0001\ntitle: sample\n---\n# c0001\n\n## Problem\nSample problem.\n\n## Solution\nSample solution.\n\n## Acceptance criteria\n- AC1: sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("#!/usr/bin/env bash\ncheck \"AC1\" true\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "tracker: ready R0001")

	gitOut(t, repo, "checkout", "-q", "-b", "R0001/1/c0001")
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "sample.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "c0001: sample")
	finishSHA := gitOut(t, repo, "rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(raftDir, "final-review-001.md"), []byte("Verdict: approve\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	docRef := ".trackers/z-nile/issues/active/c0001/c0001.md:10"
	testRef := ".trackers/z-nile/issues/active/c0001/check.sh:2"
	traceBody := "# Trace: R0001\n\nCommit: " + finishSHA + "\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0001:P1: Sample problem. | " + docRef + " | " + testRef + " | z-nile/sample.txt:1 |\n| c0001:S1: Sample solution. | " + docRef + " | " + testRef + " | z-nile/sample.txt:1 |\n| c0001:AC1: sample | " + docRef + " | " + testRef + " | z-nile/sample.txt:1 |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/sample.txt | c0001:P1, c0001:S1, c0001:AC1 |\n"
	if err := os.WriteFile(filepath.Join(raftDir, "trace.md"), []byte(traceBody), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "R0001: final-review-001 and trace")

	refreshChecked := 0
	f := newFake(t, false)
	f.d.cwd = func() (string, error) { return repo, nil }
	f.d.env = append(f.d.env, "ZN_LIVE=off", "PICKMAN_FENCE_SPECS=1")
	f.d.originZnileCommit = func(string) string {
		refreshChecked++
		return ""
	}
	code := run([]string{"done", "R0001"}, f.d)
	if code != 0 {
		t.Fatalf("done R0001 failed: code=%d stdout=%q stderr=%q", code, f.out.String(), f.errOut.String())
	}
	if refreshChecked != 1 {
		t.Fatalf("expected refreshAfterExit0 to run once on done exit 0, got %d", refreshChecked)
	}
	if !strings.Contains(f.out.String(), "landed R0001") {
		t.Fatalf("unexpected stdout: %q", f.out.String())
	}

	// Non-zero done exit must NOT trigger refreshAfterExit0.
	refreshChecked = 0
	f.out.Reset()
	f.errOut.Reset()
	code = run([]string{"done"}, f.d)
	if code == 0 || refreshChecked != 0 {
		t.Fatalf("expected non-zero exit with 0 refresh calls, got code=%d refresh=%d", code, refreshChecked)
	}
}

// c0524: a command extracts nothing to the cache folder, in a standalone zn too.
func TestWaveCExtractsNothing(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	cacheDir := filepath.Join(resolved(t), "cache")
	f := newFake(t, true)
	f.d.cwd = func() (string, error) { return repo, nil }
	f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_CACHE="+cacheDir)
	_ = run([]string{"focus"}, f.d)
	if _, err := os.Stat(cacheDir); err == nil {
		t.Fatalf("focus wrote the cache folder %s", cacheDir)
	}
}
