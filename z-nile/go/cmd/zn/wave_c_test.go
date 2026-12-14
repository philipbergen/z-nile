package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/payload"
)

func packWaveCPayload(t *testing.T, luneScript string) payload.Payload {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	files := []string{
		"z-nile/engine/main.luau",
		"z-nile/lib/placeholder.txt",
		"z-nile/vendor/placeholder.txt",
		"z-nile/templates/placeholder.txt",
		"z-nile/roots.luau",
		"z-nile/affected.luau",
	}
	for _, name := range files {
		body := "-- placeholder\n"
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	lune := []byte(luneScript)
	tarBytes := b.Bytes()
	return payload.Payload{Lune: lune, Tar: tarBytes, ID: payload.ID(lune, tarBytes)}
}

func setupWaveCRepo(t *testing.T) string {
	t.Helper()
	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	gitOut(t, repo, "config", "user.name", "wavec-test")
	gitOut(t, repo, "config", "user.email", "wavec-test@example.invalid")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "engine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "engine", "main.luau"), []byte("--!strict\n"), 0o644); err != nil {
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
		childCalled := false
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) {
			childCalled = true
			return 0, nil
		}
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
		if childCalled || len(f.execs) != 0 {
			t.Errorf("%v: expected native Go dispatch (child=%v execs=%d)", tc.args, childCalled, len(f.execs))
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
	for _, d := range []string{subDir, otherDir, filepath.Join(repoDir, "z-nile", "engine")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repoDir, "z-nile", "engine", "main.luau"), []byte("--!strict\n"), 0o644); err != nil {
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
		if emb {
			p := packWaveCPayload(t, "#!/bin/sh\nexit 97\n")
			f.d.embedded = func() (payload.Payload, bool) { return p, true }
		}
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

func TestWaveCEmbeddedLunePath(t *testing.T) {
	t.Parallel()
	repo := setupWaveCRepo(t)
	marker := filepath.Join(resolved(t), "lune-invoked.txt")
	pay := packWaveCPayload(t, "#!/bin/sh\necho embedded-lune > "+marker+"\nexit 0\n")

	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "active", "c0001")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "c0001.md"), []byte("---\nid: c0001\nslug: sample\nstatus: active\n---\n# c0001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "check.sh"), []byte("#!/usr/bin/env bash\nlune --version\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "add c0001")

	cacheDir := filepath.Join(resolved(t), "cache")
	// 1. Pure-Go command must NOT extract payload.
	fPure := newFake(t, false)
	fPure.d.embedded = func() (payload.Payload, bool) { return pay, true }
	fPure.d.cwd = func() (string, error) { return repo, nil }
	fPure.d.env = append(fPure.d.env, "ZN_LIVE=off", "ZN_CACHE="+cacheDir)
	_ = run([]string{"focus"}, fPure.d)
	if _, err := os.Stat(filepath.Join(cacheDir, "zn")); err == nil {
		t.Fatalf("pure-Go command focus extracted payload into %s", cacheDir)
	}

	// 2. Lune-spawning command (`check`) MUST extract payload and prepend bin/lune on PATH.
	fCheck := newFake(t, false)
	fCheck.d.embedded = func() (payload.Payload, bool) { return pay, true }
	fCheck.d.cwd = func() (string, error) { return repo, nil }
	fCheck.d.env = append(fCheck.d.env, "ZN_LIVE=off", "ZN_CACHE="+cacheDir)
	code := run([]string{"check", "c0001"}, fCheck.d)
	if code != 0 {
		t.Fatalf("check c0001 with embedded lune failed: code=%d stdout=%q stderr=%q", code, fCheck.out.String(), fCheck.errOut.String())
	}
	raw, err := os.ReadFile(marker)
	if err != nil || strings.TrimSpace(string(raw)) != "embedded-lune" {
		t.Fatalf("expected embedded lune to be invoked via prepended PATH, got err=%v raw=%q", err, string(raw))
	}
}
