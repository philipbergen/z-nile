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

func TestWaveA2QueryCommandsNativeWithoutPayload(t *testing.T) {
	t.Parallel()

	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(repo, "z-nile", "engine"), 0o755)
	os.WriteFile(filepath.Join(repo, "z-nile", "engine", "main.luau"), []byte("--!strict\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010"), 0o755)
	os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		[]byte("---\nid: c0010\ntype: chore\ntitle: Solo item\nslug: solo-item\nraft:\ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n# c0010\n\n### Touched modules\n- `z-nile/a`\n\n## Acceptance criteria\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "rafts", "R0010"), 0o755)
	os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"),
		[]byte("---\nid: R0010\ntype: chore\ntitle: Sample raft\nslug: sample-raft\nissues: []\ndesign: ready\n---\n\n# R0010\n"), 0o644)
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "seed")

	cases := []struct {
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{[]string{"find", "c0010"}, 0, ".trackers/z-nile/issues/c0010", ""},
		{[]string{"members", "R0010"}, 0, "", ""},
		{[]string{"list"}, 0, "c0010  backlog", ""},
		{[]string{"stamp", "new"}, 0, "new-", ""},
		{[]string{"guesses", "c0010"}, 0, "c0010: 0 guesses, not approved", ""},
		{[]string{"prompt", "R0010"}, 1, "", "R0010 is not readied"},
		{[]string{"raft-plan"}, 0, "skip c0010: no default raft", ""},
		{[]string{"rounds", "c0010"}, 0, "c0010 design: no review yet", ""},
		{[]string{"workstreams", "R0010"}, 0, "raft R0010: 0 issues", ""},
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
			t.Errorf("%v: unexpectedly invoked exec/child: execs=%v child=%v", tc.args, f.execs, childCalled)
		}
		if _, err := os.Stat(filepath.Join(homeOf(f), ".cache")); err == nil {
			t.Errorf("%v: extracted payload cache", tc.args)
		}
		if len(lowered) != 1 || lowered[0] != 1800 {
			t.Errorf("%v: lowerCPU=%v, want [1800]", tc.args, lowered)
		}
	}

	// ZN_ENGINE_CPU override is honored for native query commands
	fCPU := newFake(t, false)
	fCPU.d.cwd = func() (string, error) { return repo, nil }
	fCPU.d.env = append(fCPU.d.env, "ZN_ENGINE_CPU=420")
	var gotLim uint64
	fCPU.d.lowerCPU = func(lim uint64) { gotLim = lim }
	if code := run([]string{"stamp", "new"}, fCPU.d); code != 0 || gotLim != 420 {
		t.Fatalf("ZN_ENGINE_CPU=420: code=%d lim=%d", code, gotLim)
	}
}

func TestWaveA2HostRefusalAndNativeHostExecution(t *testing.T) {
	t.Parallel()

	// 1. Disallowed Wave A2 commands are refused with exitRefused (4) in a host repository with and without payload.
	for _, embedded := range []bool{true, false} {
		fHost, hostDir, _ := initedHost(t)
		f := newFake(t, embedded)
		f.d.env = fHost.d.env
		f.d.cwd = func() (string, error) { return hostDir, nil }
		for _, args := range [][]string{
			{"members", "R0001"},
			{"stamp", "new"},
			{"prompt", "R0001"},
			{"raft-plan"},
			{"rounds", "f0001"},
			{"workstreams", "R0001"},
		} {
			f.out.Reset()
			f.errOut.Reset()
			code := run(args, f.d)
			if code != exitRefused {
				t.Errorf("embedded=%v %v: exit=%d, want %d (stderr=%q)", embedded, args, code, exitRefused, f.errOut.String())
			}
			if !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
				t.Errorf("embedded=%v %v: stderr=%q missing refusal", embedded, args, f.errOut.String())
			}
			if len(f.execs) != 0 {
				t.Errorf("embedded=%v %v: called exec %v", embedded, args, f.execs)
			}
		}
	}

	// 2. Host-allowed find, list, guesses run natively in Go inside runNativeInTracker without calling d.child or lune.
	fHost, hostDir, bare := initedHost(t)
	pushToTracker(t, bare, map[string]*string{
		".trackers/up/issues/f0001/f0001.md": text("---\nid: f0001\ntype: feature\ntitle: Native host\nslug: native-host\nraft:\ndepends_on: []\ndesign: draft\n---\n\n# f0001\n"),
	}, nil)

	// Build a minimal fake payload in memory (no real Lune or git ls-files needed; decoy lune exits 99 if executed).
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	for _, name := range []string{
		"z-nile/engine/.keep",
		"z-nile/lib/.keep",
		"z-nile/vendor/.keep",
		"z-nile/templates/.keep",
		"z-nile/roots.luau",
		"z-nile/affected.luau",
	} {
		body := []byte("-- stub\n")
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	decoyLune := []byte("#!/bin/sh\nexit 99\n")
	fakePayload := payload.New(decoyLune, tarBuf.Bytes(), "kind bin\n")

	f := newFake(t, true)
	f.d.embedded = func() (payload.Payload, bool) { return fakePayload, true }
	f.d.env = fHost.d.env
	f.d.cwd = func() (string, error) { return hostDir, nil }
	childCalls := 0
	f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) {
		childCalls++
		return 0, nil
	}
	for _, tc := range []struct {
		args    []string
		wantSub string
	}{
		{[]string{"list"}, "f0001"},
		{[]string{"find", "f0001"}, filepath.Join(hostDir, ".trackers", ".worktree", "zn", ".trackers", "up", "issues", "f0001")},
		{[]string{"guesses", "f0001"}, "f0001: 0 guesses, not approved"},
	} {
		f.out.Reset()
		f.errOut.Reset()
		if code := run(tc.args, f.d); code != 0 {
			t.Fatalf("host native %v: exit=%d stderr=%q", tc.args, code, f.errOut.String())
		}
		if !strings.Contains(f.out.String(), tc.wantSub) {
			t.Fatalf("host native %v: stdout=%q missing %q", tc.args, f.out.String(), tc.wantSub)
		}
		if childCalls != 0 {
			t.Fatalf("host native %v invoked d.child (%d times)", tc.args, childCalls)
		}
	}

	// 3. Malformed host z-nile/projects.toml producing ESC control bytes in its error is escaped via host.TerminalSafe.
	pushToTracker(t, bare, map[string]*string{
		"z-nile/projects.toml": text("retired = [\"\\u001b]0;pwned\\u0007\"]\n\n[[project]]\nname = \"up\"\nroot = \".trackers/up\"\n"),
	}, nil)
	f.out.Reset()
	f.errOut.Reset()
	code := run([]string{"list"}, f.d)
	if code != exitRefused {
		t.Fatalf("malformed host projects.toml: exit=%d, want %d (stderr=%q)", code, exitRefused, f.errOut.String())
	}
	if strings.ContainsAny(f.errOut.String(), "\x1b\x07") {
		t.Fatalf("raw control bytes in registry error: %q", f.errOut.String())
	}
	if !strings.Contains(f.errOut.String(), "projects.toml") || !strings.Contains(f.errOut.String(), `\x1b`) {
		t.Fatalf("unexpected registry error: %q", f.errOut.String())
	}
}
