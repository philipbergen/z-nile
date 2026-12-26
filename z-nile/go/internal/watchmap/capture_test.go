package watchmap

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/gittest"
)

func writeCaptureFile(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureFolderIsolationAndFallback(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("stages only destDir watch.txt and leaves other watch files untouched", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		env := gittest.Env(t, "GIT_CEILING_DIRECTORIES="+filepath.Dir(root))
		gittest.Run(t, root, env, "init", "-q", "-b", "main")
		const origOtherWatch = "z-nile/lib/existing.luau\n"
		writeCaptureFile(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		writeCaptureFile(t, root, "z-nile/lib/a.luau", "return 1\n")
		writeCaptureFile(t, root, "z-nile/lib/existing.luau", "return 2\n")
		writeCaptureFile(t, root, "z-nile/tests/tooling/other.spec.luau", "--!strict\nreturn true\n")
		writeCaptureFile(t, root, "z-nile/tests/tooling/other.watch.txt", origOtherWatch)
		writeCaptureFile(t, root, "z-nile/tests/acceptance/R0001/rc.spec.luau", "--!strict\nreturn true\n")
		gittest.Run(t, root, env, "add", "-A")
		gittest.Run(t, root, env, "commit", "-q", "-m", "base")

		writeCaptureFile(t, root, "z-nile/lib/a.luau", "return 3\n")
		writeCaptureFile(t, root, "z-nile/tests/tooling/other.spec.luau", "--!strict\nreturn false\n")

		var out bytes.Buffer
		err := CaptureFolder(ctx, root, env, "R0001", "z-nile/tests/acceptance/R0001", []string{
			"z-nile/lib/a.luau",
			"z-nile/tests/tooling/other.spec.luau",
		}, &out)
		if err != nil {
			t.Fatalf("CaptureFolder failed: %v", err)
		}
		staged := strings.TrimSpace(gittest.Run(t, root, env, "diff", "--cached", "--name-only"))
		if staged != "z-nile/tests/acceptance/R0001/watch.txt" {
			t.Fatalf("staged = %q, want only z-nile/tests/acceptance/R0001/watch.txt", staged)
		}
		gotRaftWatch, err := os.ReadFile(filepath.Join(root, "z-nile/tests/acceptance/R0001/watch.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(gotRaftWatch), "z-nile/lib/a.luau") {
			t.Fatalf("raft watch.txt = %q, want z-nile/lib/a.luau", string(gotRaftWatch))
		}
		gotOtherWatch, err := os.ReadFile(filepath.Join(root, "z-nile/tests/tooling/other.watch.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if string(gotOtherWatch) != origOtherWatch {
			t.Fatalf("other.watch.txt changed to %q, want %q", string(gotOtherWatch), origOtherWatch)
		}
	})

	t.Run("falls back to ResolvedRequires when allPaths has no suite sources", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		env := gittest.Env(t, "GIT_CEILING_DIRECTORIES="+filepath.Dir(root))
		gittest.Run(t, root, env, "init", "-q", "-b", "main")
		writeCaptureFile(t, root, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
		writeCaptureFile(t, root, "z-nile/lib/req.luau", "return 1\n")
		writeCaptureFile(t, root, "z-nile/tests/acceptance/R0002/rc.spec.luau", "--!strict\nlocal _ = require(\"../../../lib/req\")\nreturn true\n")
		writeCaptureFile(t, root, "README.md", "# hi\n")
		gittest.Run(t, root, env, "add", "-A")
		gittest.Run(t, root, env, "commit", "-q", "-m", "base")

		var out bytes.Buffer
		err := CaptureFolder(ctx, root, env, "R0002", "z-nile/tests/acceptance/R0002", []string{"README.md"}, &out)
		if err != nil {
			t.Fatalf("CaptureFolder fallback failed: %v", err)
		}
		staged := strings.TrimSpace(gittest.Run(t, root, env, "diff", "--cached", "--name-only"))
		if staged != "z-nile/tests/acceptance/R0002/watch.txt" {
			t.Fatalf("staged = %q, want z-nile/tests/acceptance/R0002/watch.txt", staged)
		}
		gotWatch, err := os.ReadFile(filepath.Join(root, "z-nile/tests/acceptance/R0002/watch.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(gotWatch), "z-nile/lib/req.luau") {
			t.Fatalf("fallback watch.txt = %q, want z-nile/lib/req.luau", string(gotWatch))
		}
	})
}
