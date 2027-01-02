package scratch_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func findRepoTop(t *testing.T) string {
	t.Helper()
	// affected: z-nile/tests/lib, z-nile/lib
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "z-nile", "tests", "lib", "fence.luau")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate repository root from %s", dir)
		}
		dir = parent
	}
}

func cleanFenceEnv(extra ...string) []string {
	skip := map[string]bool{
		"ZN_SCRATCH_DIR":            true,
		"XDG_CONFIG_HOME":           true,
		"PICKMAN_TEST_JAIL":         true,
		"PICKMAN_FENCE_SPECS":       true,
		"PICKMAN_TEST_FENCE":        true,
		"PICKMAN_TEST_SCRATCH_BASE": true,
		"ZN_LIVE":                   true,
		"ZN_LIVE_DIR":               true,
		"ZN_LIVE_ROOT":              true,
		"ZN_TEST_POOL":              true,
		"ZN_AC_RUNNING":             true,
		"ZN_ROOT":                   true,
		"ZN_LUAU_SPECS":             true,
		"ZN_BOUNDED_DEADLINE":       true,
		"ZN_GO_BIN":                 true,
		"ZN_PREBUILT_ZN":            true,
	}
	var out []string
	var origHome, rokitRoot string
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if k == "HOME" {
			origHome = v
		}
		if k == "ROKIT_ROOT" {
			rokitRoot = v
		}
		if skip[k] {
			continue
		}
		out = append(out, kv)
	}
	if rokitRoot == "" && origHome != "" {
		out = append(out, "ROKIT_ROOT="+filepath.Join(origHome, ".rokit"))
	}
	out = append(out, "ZN_LIVE=off", "ZN_TEST_POOL=off", "ZN_LUAU_SPECS=run", "ZN_BOUNDED_DEADLINE=9999999999")
	return append(out, extra...)
}

func copyFixtureFile(t *testing.T, src, dst string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, mode); err != nil {
		t.Fatal(err)
	}
}

func TestFenceLuauConfigPropagation(t *testing.T) {
	t.Parallel()
	lune, err := exec.LookPath("lune")
	if err != nil {
		t.Skip("lune not on PATH")
	}
	top := findRepoTop(t)
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Build a minimal throwaway repo fixture under t.TempDir() with z-nile/tests/{run.luau,lib/*.luau},
	// z-nile/lib/{fence,scratch}.sh, and a minimal projects.toml.
	fix := filepath.Join(tmp, "repo")
	znHome := filepath.Join(fix, "z-nile")
	if err := os.MkdirAll(filepath.Join(znHome, "tests", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", fix, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	copyFixtureFile(t, filepath.Join(top, "z-nile", "tests", "run.luau"), filepath.Join(znHome, "tests", "run.luau"), 0o644)
	copyFixtureFile(t, filepath.Join(top, "z-nile", "lib", "fence.sh"), filepath.Join(znHome, "lib", "fence.sh"), 0o644)
	copyFixtureFile(t, filepath.Join(top, "z-nile", "lib", "scratch.sh"), filepath.Join(znHome, "lib", "scratch.sh"), 0o644)
	if err := os.MkdirAll(filepath.Join(znHome, ".tracker"), 0o755); err != nil {
		t.Fatal(err)
	}
	znBin := filepath.Join(top, ".cache", "bin", "zn")
	if _, err := os.Stat(znBin); err != nil {
		znBin = filepath.Join(top, "zn")
	}
	entries, err := os.ReadDir(filepath.Join(top, "z-nile", "tests", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".luau") {
			continue
		}
		copyFixtureFile(t, filepath.Join(top, "z-nile", "tests", "lib", e.Name()), filepath.Join(znHome, "tests", "lib", e.Name()), 0o644)
	}

	// Spec asserting that inside the fenced run, TMPDIR and PICKMAN_TEST_SCRATCH_BASE come from config.toml
	// and ZN_SCRATCH_DIR is unset.
	specPath := filepath.Join(znHome, "tests", "probe.spec.luau")
	specSrc := `local process = require("@lune/process")
return function(t)
	t.test("propagates config.toml scratch base", function()
		local wantBase = process.env.WANT_SCRATCH_BASE
		local gotBase = process.env.PICKMAN_TEST_SCRATCH_BASE
		local gotTmp = process.env.TMPDIR or ""
		local gotScratch = process.env.ZN_SCRATCH_DIR
		t.expect(gotBase).toBe(wantBase)
		t.expect(gotScratch).toBe(nil)
		local prefix = wantBase .. "/pickman-run."
		t.expect(string.sub(gotTmp, 1, #prefix)).toBe(prefix)
	end)
end
`
	if err := os.WriteFile(specPath, []byte(specSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", fix, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "add", ".").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", fix, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "-m", "init").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v %s", err, out)
	}

	// 1. Malformed config.toml must cause lune run tests/run to fail closed with exit 2.
	badXDG := filepath.Join(tmp, "bad-xdg")
	if err := os.MkdirAll(filepath.Join(badXDG, "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badXDG, "zn", "config.toml"), []byte("[scratch]\nbad = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	badCtx, badCancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer badCancel()
	badCmd := exec.CommandContext(badCtx, lune, "run", "tests/run", "--", "tests/probe.spec.luau")
	badCmd.Dir = znHome
	badCmd.Env = cleanFenceEnv("HOME="+tmp, "XDG_CONFIG_HOME="+badXDG, "ZN_GO_BIN="+znBin)
	badCmd.WaitDelay = 3 * time.Second
	badOut, badErr := badCmd.CombinedOutput()
	var ee *exec.ExitError
	if badErr == nil || !strings.Contains(string(badOut), "config.toml") {
		t.Fatalf("malformed config: expected exit 2 with config.toml diagnostic, err=%v out=%s", badErr, badOut)
	}
	if errors.As(badErr, &ee) && ee.ExitCode() != 2 {
		t.Fatalf("malformed config: exit %d, want 2; out=%s", ee.ExitCode(), badOut)
	}

	// 2. Valid config.toml: fence.enter() resolves config.toml, stamps <scratch>/tmp/.metadata_never_index,
	// and (when sandbox-exec can apply a profile on this host) executes the jailed spec with TMPDIR under <scratch>/tmp.
	goodXDG := filepath.Join(tmp, "good-xdg")
	if err := os.MkdirAll(filepath.Join(goodXDG, "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	scratchVol := filepath.Join(tmp, "scratch-vol")
	if err := os.MkdirAll(scratchVol, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goodXDG, "zn", "config.toml"), []byte("[scratch]\ndir = \""+scratchVol+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantBase := filepath.Join(scratchVol, "tmp")

	canJail := true
	if runtime.GOOS == "darwin" {
		if exec.Command("/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)", "/usr/bin/true").Run() != nil {
			canJail = false
		}
	}

	goodCtx, goodCancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer goodCancel()
	goodCmd := exec.CommandContext(goodCtx, lune, "run", "tests/run", "--", "tests/probe.spec.luau")
	goodCmd.Dir = znHome
	goodCmd.Env = cleanFenceEnv("HOME="+tmp, "XDG_CONFIG_HOME="+goodXDG, "WANT_SCRATCH_BASE="+wantBase, "ZN_GO_BIN="+znBin)
	goodCmd.WaitDelay = 3 * time.Second
	goodOut, goodErr := goodCmd.CombinedOutput()
	if canJail {
		if goodErr != nil {
			t.Fatalf("valid config fence run failed: %v\n%s", goodErr, goodOut)
		}
	}
	// Even inside a nested sandbox where sandbox-exec refuses to nest, fence.enter()'s resolveScratchBase
	// runs before sandbox-exec and must have created and stamped <scratch>/tmp/.metadata_never_index.
	if _, err := os.Stat(filepath.Join(wantBase, ".metadata_never_index")); err != nil {
		t.Fatalf("expected fence.enter() to create and stamp %s/.metadata_never_index (canJail=%v, err=%v, out=%s)", wantBase, canJail, err, goodOut)
	}
}
