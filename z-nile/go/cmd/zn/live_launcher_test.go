package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunLiveLauncherTestExecEnv(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if realRepo, err := filepath.EvalSymlinks(repo); err == nil {
		repo = realRepo
	}
	stub := filepath.Join(tmp, "znlive-stub")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	envMap := func(env []string) map[string]string {
		m := make(map[string]string, len(env))
		for _, kv := range env {
			if k, v, ok := strings.Cut(kv, "="); ok {
				m[k] = v
			}
		}
		return m
	}

	run := func(name string, extraEnv []string, args ...string) map[string]string {
		t.Helper()
		var gotEnv []string
		called := false
		var stdout, stderr bytes.Buffer
		env := append([]string{"ZN_LIVE_BIN=" + stub}, extraEnv...)
		d := deps{
			shimTop: repo,
			env:     env,
			stdout:  &stdout,
			stderr:  &stderr,
			cwd:     func() (string, error) { return repo, nil },
			replaceWith: func(path string, argv, e []string) error {
				called = true
				gotEnv = e
				return nil
			},
		}
		rc := runLiveLauncher(args, d)
		if rc != 0 {
			t.Fatalf("%s: runLiveLauncher(%v) returned %d (stderr=%q)", name, args, rc, stderr.String())
		}
		if !called {
			t.Fatalf("%s: expected replaceWith to be called", name)
		}
		return envMap(gotEnv)
	}

	t.Run("test-exec-unset", func(t *testing.T) {
		t.Parallel()
		got := run("test-exec-unset", nil, "live", "test-exec", "--cpu", "5", "--", "true")
		if _, ok := got["ZN_LIVE_ROOT"]; ok {
			t.Errorf("expected ZN_LIVE_ROOT absent, got %q", got["ZN_LIVE_ROOT"])
		}
		if _, ok := got["ZN_LIVE_DIR"]; ok {
			t.Errorf("expected ZN_LIVE_DIR absent, got %q", got["ZN_LIVE_DIR"])
		}
	})

	t.Run("test-exec-explicit-dir", func(t *testing.T) {
		t.Parallel()
		customDir := filepath.Join(tmp, "custom-live")
		got := run("test-exec-explicit-dir", []string{"ZN_LIVE_DIR=" + customDir}, "live", "test-exec", "--cpu", "5", "--", "true")
		if _, ok := got["ZN_LIVE_ROOT"]; ok {
			t.Errorf("expected ZN_LIVE_ROOT absent, got %q", got["ZN_LIVE_ROOT"])
		}
		if got["ZN_LIVE_DIR"] != customDir {
			t.Errorf("expected ZN_LIVE_DIR=%q, got %q", customDir, got["ZN_LIVE_DIR"])
		}
	})

	t.Run("status-unset", func(t *testing.T) {
		t.Parallel()
		got := run("status-unset", nil, "live", "status")
		wantDir := filepath.Join(repo, ".cache", "live")
		if got["ZN_LIVE_ROOT"] != repo {
			t.Errorf("expected ZN_LIVE_ROOT=%q, got %q", repo, got["ZN_LIVE_ROOT"])
		}
		if got["ZN_LIVE_DIR"] != wantDir {
			t.Errorf("expected ZN_LIVE_DIR=%q, got %q", wantDir, got["ZN_LIVE_DIR"])
		}
	})
}
