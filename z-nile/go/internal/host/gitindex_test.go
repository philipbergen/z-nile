package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gitx"
)

func TestIndexEntryModeReadsGitIndexes(t *testing.T) {
	t.Parallel()
	t.Run("v2 regular, executable, symlink, and absent", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "v2")
		makeSeededRepo(t, repo)
		if err := os.WriteFile(filepath.Join(repo, "exec.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("README.md", filepath.Join(repo, "link")); err != nil {
			t.Fatal(err)
		}
		run(t, repo, "add", "exec.sh", "link")

		idx := filepath.Join(repo, ".git", "index")
		for _, tc := range []struct {
			path string
			want uint32
		}{
			{"README.md", 0o100644},
			{"exec.sh", 0o100755},
			{"link", 0o120000},
			{".trackers", 0},
		} {
			mode, ans := indexEntryMode(idx, tc.path, false)
			if ans != IndexRead || mode != tc.want {
				t.Errorf("%s: got (%#o, %v), want (%#o, IndexRead)", tc.path, mode, ans, tc.want)
			}
		}
	})

	t.Run("v3 with intent-to-add extended flag", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "v3")
		makeSeededRepo(t, repo)
		if err := os.WriteFile(filepath.Join(repo, "intent.txt"), []byte("hello\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, repo, "add", "-N", "intent.txt")

		idx := filepath.Join(repo, ".git", "index")
		raw, err := os.ReadFile(idx)
		if err != nil {
			t.Fatal(err)
		}
		if ver := binary.BigEndian.Uint32(raw[4:8]); ver != 3 {
			t.Fatalf("expected v3 index from git add -N, got version %d", ver)
		}
		mode, ans := indexEntryMode(idx, "intent.txt", false)
		if ans != IndexRead || mode != 0o100644 {
			t.Errorf("intent.txt: got (%#o, %v), want (0100644, IndexRead)", mode, ans)
		}
		mode, ans = indexEntryMode(idx, "README.md", false)
		if ans != IndexRead || mode != 0o100644 {
			t.Errorf("README.md: got (%#o, %v), want (0100644, IndexRead)", mode, ans)
		}
	})

	t.Run("4095-byte path", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "longpath")
		makeSeededRepo(t, repo)
		blob := run(t, repo, "hash-object", "-w", filepath.Join(repo, "README.md"))
		// Construct a valid git path of length >= 4095 bytes (0xFFF) using segments.
		seg := strings.Repeat("a", 50) + "/"
		longPath := strings.Repeat(seg, 81) + "end.txt"
		if len(longPath) < 0xfff {
			t.Fatalf("longPath len = %d, want >= 4095", len(longPath))
		}
		run(t, repo, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+longPath)

		idx := filepath.Join(repo, ".git", "index")
		mode, ans := indexEntryMode(idx, longPath, false)
		if ans != IndexRead || mode != 0o100644 {
			t.Errorf("longPath: got (%#o, %v), want (0100644, IndexRead)", mode, ans)
		}
		mode, ans = indexEntryMode(idx, "README.md", false)
		if ans != IndexRead || mode != 0o100644 {
			t.Errorf("README.md after longPath: got (%#o, %v), want (0100644, IndexRead)", mode, ans)
		}
	})

	t.Run("sha256 index", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "sha256")
		makeSeededRepo(t, repo, "--object-format=sha256")
		idx := filepath.Join(repo, ".git", "index")
		mode, ans := indexEntryMode(idx, "README.md", true)
		if ans != IndexRead || mode != 0o100644 {
			t.Errorf("sha256 README.md: got (%#o, %v), want (0100644, IndexRead)", mode, ans)
		}
		// Reading a sha256 index as sha1 must fail closed.
		if _, ans := indexEntryMode(idx, "README.md", false); ans != IndexCannot {
			t.Errorf("sha256 index with sha256=false: got %v, want IndexCannot", ans)
		}
	})
}

func TestIndexEntryModeRefuses(t *testing.T) {
	t.Parallel()
	t.Run("truncated file", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "trunc")
		makeSeededRepo(t, repo)
		raw, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
		if err != nil {
			t.Fatal(err)
		}
		bad := filepath.Join(root, "trunc.idx")
		if err := os.WriteFile(bad, raw[:len(raw)-5], 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ans := indexEntryMode(bad, "README.md", false); ans != IndexCannot {
			t.Fatalf("truncated: got %v, want IndexCannot", ans)
		}
	})

	t.Run("bad signature", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "badsig")
		makeSeededRepo(t, repo)
		raw, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
		if err != nil {
			t.Fatal(err)
		}
		raw[0] = 'X'
		bad := filepath.Join(root, "badsig.idx")
		if err := os.WriteFile(bad, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ans := indexEntryMode(bad, "README.md", false); ans != IndexCannot {
			t.Fatalf("bad signature: got %v, want IndexCannot", ans)
		}
	})

	t.Run("v4 index", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "v4")
		makeSeededRepo(t, repo)
		run(t, repo, "update-index", "--index-version", "4")
		if _, ans := indexEntryMode(filepath.Join(repo, ".git", "index"), "README.md", false); ans != IndexCannot {
			t.Fatalf("v4 index: got %v, want IndexCannot", ans)
		}
	})

	t.Run("split index (link extension)", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "split")
		makeSeededRepo(t, repo)
		run(t, repo, "update-index", "--split-index")
		if _, ans := indexEntryMode(filepath.Join(repo, ".git", "index"), "README.md", false); ans != IndexCannot {
			t.Fatalf("split index: got %v, want IndexCannot", ans)
		}
	})

	t.Run("sparse index (sdir extension)", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "sparse")
		if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, repo, "init", "-q", "-b", "main")
		if err := os.WriteFile(filepath.Join(repo, "sub", "a.txt"), []byte("a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(t, repo, "add", "-A")
		run(t, repo, "commit", "-q", "-m", "seed")
		run(t, repo, "sparse-checkout", "init", "--cone", "--sparse-index")
		if _, ans := indexEntryMode(filepath.Join(repo, ".git", "index"), "sub/a.txt", false); ans != IndexCannot {
			t.Fatalf("sparse index: got %v, want IndexCannot", ans)
		}
	})

	t.Run("lowercase unknown extension", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		// Build a minimal valid 0-entry v2 index with a lowercase extension "xxxx" + 20-byte trailer.
		var buf bytes.Buffer
		buf.WriteString("DIRC")
		binary.Write(&buf, binary.BigEndian, uint32(2))
		binary.Write(&buf, binary.BigEndian, uint32(0))
		buf.WriteString("xxxx")
		binary.Write(&buf, binary.BigEndian, uint32(2))
		buf.Write([]byte{0x01, 0x02})
		buf.Write(make([]byte, 20))
		bad := filepath.Join(root, "ext.idx")
		if err := os.WriteFile(bad, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ans := indexEntryMode(bad, "README.md", false); ans != IndexCannot {
			t.Fatalf("lowercase extension: got %v, want IndexCannot", ans)
		}
	})

	t.Run("symlinked index", func(t *testing.T) {
		t.Parallel()
		root := realTemp(t)
		repo := filepath.Join(root, "symidx")
		makeSeededRepo(t, repo)
		moved := filepath.Join(root, "real-index")
		if err := os.Rename(filepath.Join(repo, ".git", "index"), moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(moved, filepath.Join(repo, ".git", "index")); err != nil {
			t.Fatal(err)
		}
		if _, ans := indexEntryMode(filepath.Join(repo, ".git", "index"), "README.md", false); ans != IndexCannot {
			t.Fatalf("symlinked index: got %v, want IndexCannot", ans)
		}
	})
}

func TestIndexEntryModeUnmergedStages(t *testing.T) {
	t.Parallel()
	root := realTemp(t)
	repo := filepath.Join(root, "unmerged")
	makeSeededRepo(t, repo)
	if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".trackers", "z-nile", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".trackers", "next"), []byte("issue 1 a-b-c\nraft 1 d-e-f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	blob1 := run(t, repo, "hash-object", "-w", filepath.Join(repo, "README.md"))
	blob2 := run(t, repo, "hash-object", "-w", filepath.Join(repo, "z-nile", "projects.toml"))

	// Write unmerged stages for .trackers: stage 1 (100644) and stage 2 (120000).
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	gitEnv := readEnv(os.Environ(), "")
	gitPath, lookErr := gitx.LookGitInEnv(repo, gitEnv)
	if lookErr != nil {
		t.Fatalf("look git: %v", lookErr)
	}
	cmd := exec.CommandContext(ctx, gitPath, "-C", repo, "update-index", "--index-info")
	cmd.Env = gitEnv
	cmd.Stdin = strings.NewReader("100644 " + blob1 + " 1\t.trackers\n120000 " + blob2 + " 2\t.trackers\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("update-index --index-info: %v: %s", err, out)
	}

	if _, ans := indexEntryMode(filepath.Join(repo, ".git", "index"), ".trackers", false); ans != IndexCannot {
		t.Fatalf("unmerged .trackers: got %v, want IndexCannot", ans)
	}

	// Verify isInRepoTracker falls back to git's ls-files on the conflicted .trackers.
	logFile := filepath.Join(root, "git.log")
	stubDir := makeRecordingGitStub(t, root, logFile, false)
	out, err := runHostSubprocess(t, "isInRepoTracker", repo, stubDir, nil)
	if err != nil {
		t.Fatalf("subprocess failed: %v\n%s", err, out)
	}
	if strings.TrimSpace(out) != "false" {
		t.Fatalf("isInRepoTracker on unmerged 120000 .trackers = %q, want false", strings.TrimSpace(out))
	}
	logged, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("git log missing: %v", err)
	}
	if !strings.Contains(string(logged), "ls-files") {
		t.Fatalf("expected ls-files fallback, got git calls:\n%s", string(logged))
	}
}
