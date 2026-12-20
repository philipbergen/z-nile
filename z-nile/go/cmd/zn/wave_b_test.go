package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupWaveBRepo(t *testing.T) (repo, bare string) {
	t.Helper()
	base := resolved(t)
	bare = filepath.Join(base, "bare.git")
	repo = filepath.Join(base, "repo")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, bare, "init", "-q", "--bare", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "go", "cmd", "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "go", "cmd", "zn", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "templates", "issue"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "templates", "raft"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "rafts"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "init", "-q", "-b", "main")
	gitOut(t, repo, "remote", "add", "origin", bare)
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".cache/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(repo, "z-nile", "projects.toml"),
		[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 10 clear-sky\nraft 10 clear-sky\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "issues", ".gitkeep"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "z-nile", "rafts", ".gitkeep"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// Copy real templates and fence.sh from the repository checkout.
	// affected: z-nile/templates, z-nile/lib
	srcRoot, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"issue/doc.md", "issue/check.sh", "raft/doc.md", "raft/check.sh"} {
		raw, err := os.ReadFile(filepath.Join(srcRoot, "templates", rel))
		if err != nil {
			t.Fatalf("read template %s: %v", rel, err)
		}
		if err := os.WriteFile(filepath.Join(repo, "z-nile", "templates", rel), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	fenceRaw, err := os.ReadFile(filepath.Join(srcRoot, "lib", "fence.sh"))
	if err != nil {
		t.Fatalf("read fence.sh: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "lib", "fence.sh"), fenceRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-qm", "init")
	gitOut(t, repo, "push", "-q", "-u", "origin", "main")
	wt := filepath.Join(repo, ".worktree", "wb")
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		t.Fatal(err)
	}
	gitOut(t, repo, "worktree", "add", "-q", "-b", "work-branch", wt, "main")
	return wt, bare
}

func TestWaveB(t *testing.T) {
	t.Parallel()
	repo, _ := setupWaveBRepo(t)

	// serial: its subtests share one repository and its origin: one pushes counter commits and stages files while another fetches and reads the tracker (final-review-001 F3)
	t.Run("payloadless_local_dispatch_all_9", func(t *testing.T) {
		traceDir := filepath.Join(resolved(t), ".cache", "spec-trace", "waveb")
		if err := os.MkdirAll(traceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			args     []string
			wantCode int
			wantOut  string
			wantErr  string
		}{
			{[]string{"new", "issue", "c", "wave-b-one", "--project", "z-nile", "--desc", "first issue"}, 0, "c0010.md", ""},
			{[]string{"status", "c0010"}, 0, "new", ""},
			{[]string{"guess", "c0010", "--step", "design", "--open", "q1", "--chose", "a1", "--why", "because"}, 0, "G1 recorded for c0010", ""},
			{[]string{"close", "c0010", "--reason", "not needed", "--carry"}, 0, "closed c0010 in this tree", ""},
			{[]string{"fold"}, 1, "", "usage: fold"},
			{[]string{"unfold"}, 1, "", "usage: unfold"},
			{[]string{"recombine"}, 1, "", "usage: recombine"},
			{[]string{"release", "R0010"}, 1, "", "R0010"},
			{[]string{"rework", "--help"}, 0, "usage: rework", ""},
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
		for _, name := range []string{"new", "status", "guess", "close", "fold", "unfold", "recombine", "release", "rework"} {
			if _, err := os.Stat(filepath.Join(traceDir, name)); err != nil {
				t.Errorf("ZN_SPEC_TRACE missing trace entry %q: %v", name, err)
			}
		}
	})

	// serial: its subtests share one repository and its origin: one pushes counter commits and stages files while another fetches and reads the tracker (final-review-001 F3)
	t.Run("spec_trace_invalid_exits_2", func(t *testing.T) {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return repo, nil }
		f.d.env = append(f.d.env, "ZN_SPEC_TRACE=relative/bad.log")
		if code := run([]string{"status"}, f.d); code != 2 {
			t.Fatalf("invalid ZN_SPEC_TRACE: exit %d, want 2 (stderr=%q)", code, f.errOut.String())
		}
	})

	// serial: its subtests share one repository and its origin: one pushes counter commits and stages files while another fetches and reads the tracker (final-review-001 F3)
	t.Run("release_github_vs_tracker", func(t *testing.T) {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return repo, nil }
		if code := run([]string{"release", "--dry-run"}, f.d); code != exitRefused {
			t.Fatalf("github release --dry-run in non-checkout: exit %d, want %d (stderr=%q)", code, exitRefused, f.errOut.String())
		}
		f.out.Reset()
		f.errOut.Reset()
		if code := run([]string{"release", "R0010"}, f.d); code != 1 {
			t.Fatalf("tracker release R0010: exit %d, want 1 (stderr=%q)", code, f.errOut.String())
		}
		if len(f.execs) != 0 {
			t.Fatalf("tracker release R0010 invoked exec %d times", len(f.execs))
		}
	})
}

func TestWaveBGuardRepoRoot(t *testing.T) {
	t.Parallel()
	base := resolved(t)
	repoDir := filepath.Join(base, "repo")
	subDir := filepath.Join(repoDir, "sub")
	otherDir := filepath.Join(base, "other")
	for _, d := range []string{subDir, otherDir, filepath.Join(repoDir, "z-nile")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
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

	cmds := [][]string{
		{"new", "issue", "c", "x"},
		{"status"},
		{"close", "c0010", "--reason", "x"},
		{"fold", "R0010", "c0010"},
		{"unfold", "R0010", "c0010"},
		{"recombine", "R0010", "R0020"},
		{"release", "R0010"},
		{"guess", "c0010", "--step", "design", "--open", "a", "--chose", "b", "--why", "c"},
		{"rework", "--help"},
	}
	for _, args := range cmds {
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return subDir, nil }
		f.d.env = append(f.d.env, "GIT_DIR="+filepath.Join(otherDir, ".git"))
		code := run(args, f.d)
		if code != 1 {
			t.Errorf("%v with foreign GIT_DIR: exit=%d, want 1 (stdout=%q stderr=%q)", args, code, f.out.String(), f.errOut.String())
		}
		if !strings.Contains(f.errOut.String(), "refusing to run") {
			t.Errorf("%v with foreign GIT_DIR: stderr=%q missing 'refusing to run'", args, f.errOut.String())
		}
		if len(f.execs) != 0 {
			t.Errorf("%v with foreign GIT_DIR: unexpectedly invoked exec (%d)", args, len(f.execs))
		}
	}
}
