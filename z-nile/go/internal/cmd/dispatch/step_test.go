package dispatch

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestModelRunPromptCopiesZRunPromptToStateDir(t *testing.T) {
	t.Parallel()
	mainDir := t.TempDir()
	stateDir := filepath.Join(mainDir, ".cache", "dispatch", "R0020")
	src := filepath.Join(mainDir, ".trackers", "z-nile", "rafts", "active", "R0020", "prompt.md")
	const body = "# Readied prompt body\n"
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	zn := filepath.Join(mainDir, "zn")
	if err := os.WriteFile(zn, []byte("#!/bin/sh\necho '"+src+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := &modelRun{
		dispatcher: &dispatcher{ctx: context.Background(), main: mainDir, env: guardutil.Env{Environ: []string{"PATH=/usr/bin:/bin"}}},
		step:       "z-run",
		id:         "R0020",
		cwd:        filepath.Join(mainDir, ".worktree", "R0020"),
		stateDir:   stateDir,
	}
	text, err := r.prompt()
	if err != nil {
		t.Fatalf("r.prompt() failed: %v", err)
	}
	dst := filepath.Join(stateDir, "prompt.md")
	if strings.Contains(text, src) {
		t.Fatalf("prompt leaked main-checkout path %q:\n%s", src, text)
	}
	if !strings.Contains(text, dst) {
		t.Fatalf("prompt missing copied path %q:\n%s", dst, text)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != body {
		t.Fatalf("copied prompt = (%q, %v), want %q", string(got), err, body)
	}

	// Fails closed when the readied prompt file cannot be read.
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if _, err := r.prompt(); err == nil {
		t.Fatalf("expected error when readied prompt cannot be read")
	}
}
