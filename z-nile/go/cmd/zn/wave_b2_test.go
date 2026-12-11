package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/payload"
)

func setupWaveB2Repo(t *testing.T) string {
	t.Helper()
	repo := resolved(t)
	gitOut(t, repo, "init", "-q", "-b", "main")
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
	issueDir := filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(issueDir, "c0010.md"),
		[]byte("---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# c0010\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "tracker: new c0010 one")
	return repo
}

func TestWaveB2(t *testing.T) {
	t.Parallel()
	repo := setupWaveB2Repo(t)

	t.Run("payloadless_local_dispatch_all_5", func(t *testing.T) {
		traceDir := filepath.Join(resolved(t), ".cache", "spec-trace", "waveb2")
		if err := os.MkdirAll(traceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			args     []string
			wantCode int
			wantOut  string
			wantErr  string
		}{
			{[]string{"metrics"}, 0, "Cost per issue", ""},
			{[]string{"who", "c0010"}, 0, "idea", ""},
			{[]string{"record", "--id", "c0010", "--phase", "test", "--wall", "0.25"}, 0, "measure.tsv", ""},
			{[]string{"provenance", "record", "c0010", "confirmed"}, 1, "", "origin remote"},
			{[]string{"spend", "c0010", "--phase", "prep"}, 1, "", "origin remote"},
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
		for _, name := range []string{"metrics", "who", "record", "provenance", "spend"} {
			if _, err := os.Stat(filepath.Join(traceDir, name)); err != nil {
				t.Errorf("ZN_SPEC_TRACE missing trace entry %q: %v", name, err)
			}
		}
	})

	t.Run("spec_trace_invalid_exits_2", func(t *testing.T) {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return repo, nil }
		f.d.env = append(f.d.env, "ZN_SPEC_TRACE=relative/bad.log")
		if code := run([]string{"metrics"}, f.d); code != 2 {
			t.Fatalf("invalid ZN_SPEC_TRACE: exit %d, want 2 (stderr=%q)", code, f.errOut.String())
		}
	})
}

func TestWaveB2GuardRepoRoot(t *testing.T) {
	t.Parallel()
	base := resolved(t)
	repoDir := filepath.Join(base, "repo")
	subDir := filepath.Join(repoDir, "sub")
	otherDir := filepath.Join(base, "other")
	sandboxDir := filepath.Join(base, "nogit")
	for _, d := range []string{subDir, otherDir, filepath.Join(repoDir, "z-nile"), filepath.Join(sandboxDir, "z-nile")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitOut(t, repoDir, "init", "-q", "-b", "main")
	gitOut(t, otherDir, "init", "-q", "-b", "main")
	proj := []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	if err := os.WriteFile(filepath.Join(repoDir, "z-nile", "projects.toml"), proj, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sandboxDir, "z-nile", "projects.toml"), proj, 0o644); err != nil {
		t.Fatal(err)
	}

	// Foreign GIT_DIR refused on provenance, who, record, spend.
	for _, args := range [][]string{
		{"provenance", "record", "c0010", "confirmed"},
		{"who", "c0010"},
		{"record", "--id", "c0010", "--phase", "test"},
		{"spend", "c0010", "--phase", "prep"},
	} {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return subDir, nil }
		f.d.env = append(f.d.env, "GIT_DIR="+filepath.Join(otherDir, ".git"), "ZN_LIVE=off")
		code := run(args, f.d)
		if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run") {
			t.Errorf("%v with foreign GIT_DIR: exit=%d stderr=%q, want exit 1 refusing to run", args, code, f.errOut.String())
		}
		if len(f.execs) != 0 {
			t.Errorf("%v unexpectedly invoked exec (%d)", args, len(f.execs))
		}
	}

	// Bare repo (missing working-tree .git) refused on provenance, who, record, spend, while metrics is exempt (READ_ONLY).
	bareRepo := filepath.Join(base, "bare")
	if err := os.MkdirAll(filepath.Join(bareRepo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, bareRepo, "init", "-q", "--bare", "-b", "main")
	if err := os.WriteFile(filepath.Join(bareRepo, "z-nile", "projects.toml"), proj, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"provenance", "record", "c0010", "confirmed"},
		{"who", "c0010"},
		{"record", "--id", "c0010", "--phase", "test"},
		{"spend", "c0010", "--phase", "prep"},
	} {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return bareRepo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off")
		code := run(args, f.d)
		if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run") {
			t.Errorf("%v in bare repo: exit=%d stderr=%q, want exit 1 refusing to run", args, code, f.errOut.String())
		}
	}
	fMet := newFake(t, false)
	fMet.d.cwd = func() (string, error) { return sandboxDir, nil }
	// Inherited ZN_TOP pointing at a real git repo must not leak into a .git-less sandbox.
	fMet.d.env = append(fMet.d.env, "ZN_LIVE=off", "ZN_TOP="+repoDir)
	if code := run([]string{"metrics"}, fMet.d); code != 0 {
		t.Fatalf("metrics in .git-less sandbox: exit=%d stderr=%q, want 0", code, fMet.errOut.String())
	}
	if !strings.Contains(fMet.out.String(), "no readable git history here:") {
		t.Fatalf("metrics in .git-less sandbox leaked inherited ZN_TOP; stdout=%q", fMet.out.String())
	}
}

func TestWaveB2HostRefusal(t *testing.T) {
	t.Parallel()
	for _, withPayload := range []bool{true, false} {
		f, _, _ := initedHost(t)
		if !withPayload {
			f.d.embedded = func() (payload.Payload, bool) { return payload.Payload{}, false }
		}
		starts := 0
		f.d.exec = func(string, []string, []string) error { starts++; return nil }
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
		for _, args := range [][]string{
			{"provenance", "record", "f0001", "confirmed"},
			{"who", "f0001"},
			{"record", "--id", "f0001", "--phase", "test"},
			{"spend", "f0001", "--phase", "prep"},
			{"metrics"},
		} {
			f.out.Reset()
			f.errOut.Reset()
			if code := run(args, f.d); code != exitRefused {
				t.Errorf("withPayload=%v host %v: exit=%d, want %d (stderr=%q)", withPayload, args, code, exitRefused, f.errOut.String())
			}
		}
		if starts != 0 {
			t.Fatalf("withPayload=%v host refusals started child engine %d times", withPayload, starts)
		}
	}
}

// TestWaveB2GitlessTrackerRefused pins a designed difference from the Luau form (c0552 review 001 F3): in a folder git
// cannot place that holds a .trackers, the front door's host.Locate refuses metrics, who and record with exit 4, where
// the Luau form reads the tracker. The guard fails closed; the Luau specs that run these commands in such a sandbox
// are rebuilt at the switch (c0524).
func TestWaveB2GitlessTrackerRefused(t *testing.T) {
	t.Parallel()
	sandbox := filepath.Join(resolved(t), "nogit")
	issueDir := filepath.Join(sandbox, ".trackers", "z-nile", "issues", "done", "f0030")
	for _, d := range []string{filepath.Join(sandbox, "z-nile"), issueDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(sandbox, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "f0030.md"),
		[]byte("---\nid: f0030\ntype: feature\ntitle: F\nslug: f\ncreated: 2026-10-05\nstatus: done-a-b-c\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"metrics", "f0030"},
		{"who", "f0030"},
		{"record", "--id", "f0030", "--phase", "test"},
	} {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return sandbox, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off")
		code := run(args, f.d)
		if code != exitRefused || !strings.Contains(f.errOut.String(), "git cannot say which repository") ||
			!strings.Contains(f.errOut.String(), "holds a .trackers") {
			t.Errorf("%v in a .git-less .trackers folder: exit=%d stderr=%q, want %d from host.Locate", args, code, f.errOut.String(), exitRefused)
		}
		if len(f.execs) != 0 {
			t.Errorf("%v unexpectedly invoked exec (%d)", args, len(f.execs))
		}
	}
}
