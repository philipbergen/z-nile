// SEQUESTERED acceptance tests for d0762 (standard library only).
// Verifies black-box --dir <main>/.cache/live resolution in z-nile/lib/fence.sh when ZN_LIVE_DIR
// is unset and pickman_signal_jail runs from inside .cache/ behind a .cache/.git sentinel.
package d0762_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func d0762RepoTop(t *testing.T) string {
	t.Helper()
	if top := strings.TrimSpace(os.Getenv("D0762_TOP")); top != "" {
		return top
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo top: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func d0762MainRoot(t *testing.T, top string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", top, "rev-parse", "--path-format=absolute", "--git-common-dir")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("resolve git-common-dir for %s: %v", top, err)
	}
	common := strings.TrimSpace(string(out))
	phys, err := filepath.EvalSymlinks(common)
	if err == nil {
		common = phys
	}
	return filepath.Dir(common)
}

func d0762PhysTempDir(t *testing.T) string {
	t.Helper()
	raw := t.TempDir()
	phys, err := filepath.EvalSymlinks(raw)
	if err != nil {
		t.Fatalf("EvalSymlinks %s: %v", raw, err)
	}
	return phys
}

func d0762WriteFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func d0762FakeBin(t *testing.T, base, poolLog string) (binDir, fakeLive string) {
	t.Helper()
	binDir = filepath.Join(base, "bin-darwin")
	d0762WriteFile(t, filepath.Join(binDir, "uname"), "#!/bin/sh\necho Darwin\n", 0o755)
	d0762WriteFile(t, filepath.Join(binDir, "lune"), "#!/bin/sh\necho LUNE_OK:$PICKMAN_SIGNAL_JAIL\nexit 0\n", 0o755)
	fakeLive = filepath.Join(binDir, "znlive")
	script := fmt.Sprintf(`#!/bin/sh
echo "ARGS:$*" >> %q
echo "ENV:ROOT=${ZN_LIVE_ROOT+SET}:${ZN_LIVE_ROOT-};DIR=${ZN_LIVE_DIR+SET}:${ZN_LIVE_DIR-}" >> %q
if [ "$1" = "pool-status" ]; then
  echo '{"ok":true,"can_sandbox":true}'
  exit 0
fi
sf=""; prev=""
for a in "$@"; do
  if [ "$prev" = "--status-file" ]; then sf="$a"; fi
  prev="$a"
done
if [ -n "$sf" ]; then
  printf '{"ran":true,"exit_code":0,"worker_id":"w-1","sandbox_reused":true,"scratch_mode":"clone","scratch_removed":true}\n' > "$sf"
fi
echo "POOL_OK:$*"
exit 0
`, poolLog, poolLog)
	d0762WriteFile(t, fakeLive, script, 0o755)
	return binDir, fakeLive
}

func d0762RunBash(t *testing.T, cwd string, env []string, script string, args ...string) (int, string, string) {
	t.Helper()
	allArgs := append([]string{"-euo", "pipefail", "-c", script, "_"}, args...)
	cmd := exec.Command("bash", allArgs...)
	cmd.Dir = cwd
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	rc := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		} else {
			t.Fatalf("exec bash: %v", err)
		}
	}
	return rc, stdout.String(), stderr.String()
}

func d0762EnvWithout(base []string, drop ...string) []string {
	skip := make(map[string]bool, len(drop))
	for _, k := range drop {
		skip[k] = true
	}
	out := make([]string, 0, len(base))
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if skip[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func TestD0762AC1_FencePassesPoolDirFromCacheSentinel(t *testing.T) {
	top := d0762RepoTop(t)
	mainRoot := d0762MainRoot(t, top)
	fencePath := filepath.Join(top, "z-nile", "lib", "fence.sh")
	// Resolve physical path for checkout comparison.
	physTop := top
	if p, err := filepath.EvalSymlinks(top); err == nil {
		physTop = p
	}
	base := d0762PhysTempDir(t)
	poolLog := filepath.Join(base, "pool.log")
	directLog := filepath.Join(base, "direct.log")
	binDir, fakeLive := d0762FakeBin(t, base, poolLog)

	// Throwaway .cache/sub directory blocked by a .cache/.git sentinel (matching ac.sh/fence.sh).
	cacheSub := filepath.Join(base, "sentinel", ".cache", "sub")
	d0762WriteFile(t, filepath.Join(base, "sentinel", ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)
	if err := os.MkdirAll(cacheSub, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheSub, err)
	}

	makeEnv := func(extra ...string) []string {
		env := d0762EnvWithout(
			[]string{
				"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
				"HOME=" + base,
				"TMPDIR=" + base,
				"ZN_LIVE=",
				"ZN_LIVE_BIN=" + fakeLive,
				"ZN_TEST_POOL=on",
			},
			"ZN_LIVE_DIR", "ZN_LIVE_ROOT", "PICKMAN_FENCE_SPECS", "PICKMAN_TEST_FENCE",
		)
		return append(env, extra...)
	}

	harness := fmt.Sprintf(`source "$1"
shift
_pickman_signal_jail_outer_confined() { return 1; }
_pickman_signal_jail_sandbox_exec() { echo "DIRECT:$*" >> %q; return 71; }
pickman_signal_jail --require -- "$@"
`, directLog)

	runSub := func(name, sourceFence, cwd string, env []string, cmdArgs ...string) (int, string, string, string, string) {
		t.Helper()
		_ = os.Remove(poolLog)
		_ = os.Remove(directLog)
		allArgs := append([]string{sourceFence}, cmdArgs...)
		rc, out, errb := d0762RunBash(t, cwd, env, harness, allArgs...)
		pBytes, _ := os.ReadFile(poolLog)
		dBytes, _ := os.ReadFile(directLog)
		return rc, out, errb, string(pBytes), string(dBytes)
	}

	wantMain := mainRoot
	wantDirFlag := "--dir " + filepath.Join(wantMain, ".cache", "live")
	wantRootEnv := "ROOT=SET:" + wantMain

	// 1. Real checkout fence.sh invoked from inside .cache/sub behind .cache/.git sentinel with ZN_LIVE_DIR unset.
	for _, tc := range []struct {
		name      string
		extraEnv  []string
		cmdArgs   []string
		wantArg   string
		wantDir   string
		wantRoot  string
		wantNoDir bool
	}{
		{
			name:     "go test unset ZN_LIVE_DIR",
			cmdArgs:  []string{"go", "test", "./..."},
			wantArg:  "ARGS:pool-exec --kind signal",
			wantDir:  wantDirFlag,
			wantRoot: wantRootEnv,
		},
		{
			name:     "go test empty ZN_LIVE_DIR",
			extraEnv: []string{"ZN_LIVE_DIR="},
			cmdArgs:  []string{"go", "test", "./..."},
			wantArg:  "ARGS:pool-exec --kind signal",
			wantDir:  wantDirFlag,
			wantRoot: wantRootEnv,
		},
		{
			name:     "lune run tests/run unset ZN_LIVE_DIR",
			cmdArgs:  []string{"lune", "run", filepath.Join(physTop, "z-nile", "tests", "run"), "--", "tests/x.spec.luau"},
			wantArg:  "ARGS:pool-status --autostart",
			wantDir:  wantDirFlag,
			wantRoot: wantRootEnv,
		},
		{
			name:     "explicit ZN_LIVE_ROOT overrides resolved main",
			extraEnv: []string{"ZN_LIVE_ROOT=" + filepath.Join(base, "custom-main")},
			cmdArgs:  []string{"go", "test", "./..."},
			wantArg:  "ARGS:pool-exec --kind signal",
			wantDir:  "--dir " + filepath.Join(base, "custom-main", ".cache", "live"),
			wantRoot: "ROOT=SET:" + filepath.Join(base, "custom-main"),
		},
		{
			name:      "explicit ZN_LIVE_DIR omits --dir and preserves unset ZN_LIVE_ROOT",
			extraEnv:  []string{"ZN_LIVE_DIR=" + filepath.Join(base, "explicit-state")},
			cmdArgs:   []string{"go", "test", "./..."},
			wantArg:   "ARGS:pool-exec --kind signal",
			wantNoDir: true,
			wantRoot:  "ROOT=:",
		},
		{
			name:      "ZN_LIVE_ROOT=/ strips to empty and omits --dir",
			extraEnv:  []string{"ZN_LIVE_ROOT=/"},
			cmdArgs:   []string{"go", "test", "./..."},
			wantArg:   "ARGS:pool-exec --kind signal",
			wantNoDir: true,
			wantRoot:  "ROOT=SET:/",
		},
	} {
		rc, out, stderr, pLog, dLog := runSub(tc.name, fencePath, cacheSub, makeEnv(tc.extraEnv...), tc.cmdArgs...)
		if rc != 0 {
			t.Errorf("%s: want exit 0, got %d (stdout=%q stderr=%q pool=%q direct=%q)", tc.name, rc, out, stderr, pLog, dLog)
			continue
		}
		if dLog != "" {
			t.Errorf("%s: unexpectedly fell back to direct sandbox-exec: %q", tc.name, dLog)
		}
		if !strings.Contains(pLog, tc.wantArg) {
			t.Errorf("%s: pool log missing %q:\n%s", tc.name, tc.wantArg, pLog)
		}
		if tc.wantNoDir {
			if strings.Contains(pLog, "--dir ") {
				t.Errorf("%s: pool log unexpectedly passed --dir:\n%s", tc.name, pLog)
			}
		} else if !strings.Contains(pLog, tc.wantDir) {
			t.Errorf("%s: pool log missing %q:\n%s", tc.name, tc.wantDir, pLog)
		}
		if !strings.Contains(pLog, tc.wantRoot) {
			t.Errorf("%s: pool log missing %q:\n%s", tc.name, tc.wantRoot, pLog)
		}
	}

	// 2. Linked worktree resolution: must pass <main>/.cache/live, never <wt>/.cache/live.
	fenceBytes, err := os.ReadFile(fencePath)
	if err != nil {
		t.Fatalf("read %s: %v", fencePath, err)
	}
	if !strings.Contains(base, "/.cache/") && !strings.HasSuffix(base, "/.cache") {
		synMain := filepath.Join(base, "syn-main")
		synWt := filepath.Join(base, "syn-wt")
		if err := os.MkdirAll(filepath.Join(synMain, ".git", "worktrees", "wt"), 0o755); err != nil {
			t.Fatalf("mkdir synMain worktree dir: %v", err)
		}
		d0762WriteFile(t, filepath.Join(synMain, ".git", "worktrees", "wt", "commondir"), "../..\n", 0o644)
		d0762WriteFile(t, filepath.Join(synWt, ".git"), fmt.Sprintf("gitdir: %s\n", filepath.Join(synMain, ".git", "worktrees", "wt")), 0o644)
		wtFence := filepath.Join(synWt, "z-nile", "lib", "fence.sh")
		d0762WriteFile(t, wtFence, string(fenceBytes), 0o644)
		wtCacheSub := filepath.Join(synWt, "z-nile", ".cache", "sub")
		d0762WriteFile(t, filepath.Join(synWt, "z-nile", ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)
		if err := os.MkdirAll(wtCacheSub, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", wtCacheSub, err)
		}
		rc, out, stderr, pLog, dLog := runSub("linked worktree go test", wtFence, wtCacheSub, makeEnv(), "go", "test", "./...")
		wantWtDir := "--dir " + filepath.Join(synMain, ".cache", "live")
		wantWtRoot := "ROOT=SET:" + synMain
		if rc != 0 || dLog != "" || !strings.Contains(pLog, wantWtDir) || !strings.Contains(pLog, wantWtRoot) {
			t.Errorf("linked worktree go test: want exit 0 with %q and %q, got rc=%d out=%q stderr=%q pool=%q direct=%q",
				wantWtDir, wantWtRoot, rc, out, stderr, pLog, dLog)
		}
	} else {
		// When TMPDIR itself lives under .cache/.tmp (session-tmp.sh), fence.sh line 621 disables pooling
		// for any copied checkout under .cache/. Still verify _pickman_signal_jail_resolve_main on a linked worktree.
		synMain := filepath.Join(base, "syn-main")
		synWt := filepath.Join(base, "syn-wt")
		if err := os.MkdirAll(filepath.Join(synMain, ".git", "worktrees", "wt"), 0o755); err != nil {
			t.Fatalf("mkdir synMain worktree dir: %v", err)
		}
		d0762WriteFile(t, filepath.Join(synMain, ".git", "worktrees", "wt", "commondir"), "../..\n", 0o644)
		d0762WriteFile(t, filepath.Join(synWt, ".git"), fmt.Sprintf("gitdir: %s\n", filepath.Join(synMain, ".git", "worktrees", "wt")), 0o644)
		rc, out, stderr := d0762RunBash(t, base, makeEnv(), `source "$1" && _pickman_signal_jail_resolve_main "$2"`, fencePath, synWt)
		if rc != 0 || strings.TrimSpace(out) != synMain {
			t.Errorf("linked worktree _pickman_signal_jail_resolve_main: want %q, got rc=%d out=%q stderr=%q", synMain, rc, out, stderr)
		}
	}
}

func TestD0762AC2_RefusalGuardsUnchanged(t *testing.T) {
	top := d0762RepoTop(t)
	fencePath := filepath.Join(top, "z-nile", "lib", "fence.sh")
	fenceBytes, err := os.ReadFile(fencePath)
	if err != nil {
		t.Fatalf("read %s: %v", fencePath, err)
	}
	base := d0762PhysTempDir(t)
	poolLog := filepath.Join(base, "pool.log")
	directLog := filepath.Join(base, "direct.log")
	binDir, fakeLive := d0762FakeBin(t, base, poolLog)

	cacheSub := filepath.Join(base, "sentinel", ".cache", "sub")
	d0762WriteFile(t, filepath.Join(base, "sentinel", ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)
	if err := os.MkdirAll(cacheSub, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheSub, err)
	}

	// Copy of fence.sh whose checkout_root lies under /.cache/.
	cachedRepo := filepath.Join(base, ".cache", "repo")
	cachedFence := filepath.Join(cachedRepo, "z-nile", "lib", "fence.sh")
	d0762WriteFile(t, cachedFence, string(fenceBytes), 0o644)
	if err := os.MkdirAll(filepath.Join(cachedRepo, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir cachedRepo/.git: %v", err)
	}

	harness := fmt.Sprintf(`source "$1"
_pickman_signal_jail_outer_confined() { return 1; }
_pickman_signal_jail_sandbox_exec() { echo "DIRECT:$*" >> %q; return 71; }
pickman_signal_jail --require -- go test ./...
`, directLog)

	cases := []struct {
		name  string
		fence string
		cwd   string
		extra []string
	}{
		{
			name:  "ZN_TEST_POOL=off",
			fence: fencePath,
			cwd:   cacheSub,
			extra: []string{"ZN_TEST_POOL=off"},
		},
		{
			name:  "ZN_LIVE=off without ZN_TEST_POOL=on",
			fence: fencePath,
			cwd:   cacheSub,
			extra: []string{"ZN_LIVE=off"},
		},
		{
			name:  "PICKMAN_FENCE_SPECS=1",
			fence: fencePath,
			cwd:   cacheSub,
			extra: []string{"ZN_TEST_POOL=on", "PICKMAN_FENCE_SPECS=1"},
		},
		{
			name:  "PICKMAN_TEST_FENCE set",
			fence: fencePath,
			cwd:   cacheSub,
			extra: []string{"ZN_TEST_POOL=on", "PICKMAN_TEST_FENCE=" + top},
		},
		{
			name:  "checkout_root under .cache",
			fence: cachedFence,
			cwd:   cachedRepo,
			extra: []string{"ZN_TEST_POOL=on"},
		},
	}

	for _, tc := range cases {
		_ = os.Remove(poolLog)
		_ = os.Remove(directLog)
		env := []string{
			"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
			"HOME=" + base,
			"TMPDIR=" + base,
			"ZN_LIVE_BIN=" + fakeLive,
		}
		env = append(env, tc.extra...)
		rc, out, stderr := d0762RunBash(t, tc.cwd, env, harness, tc.fence)
		pBytes, _ := os.ReadFile(poolLog)
		dBytes, _ := os.ReadFile(directLog)
		if rc == 0 || len(pBytes) > 0 || !strings.Contains(string(dBytes), "DIRECT:") {
			t.Errorf("%s: want fail-closed direct fallback with zero znlive calls, got rc=%d out=%q stderr=%q pool=%q direct=%q",
				tc.name, rc, out, stderr, string(pBytes), string(dBytes))
		}
	}
}

func TestD0762AC3_ZnliveResolvesDefaultDirBehindSentinel(t *testing.T) {
	top := d0762RepoTop(t)
	goDir := filepath.Join(top, "z-nile", "go")
	base := d0762PhysTempDir(t)
	znliveBin := filepath.Join(base, "znlive")

	build := exec.Command("go", "build", "-o", znliveBin, "./cmd/znlive")
	build.Dir = goDir
	build.Env = append(os.Environ(), "GOTELEMETRY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build znlive: %v\n%s", err, out)
	}

	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir repo/.git: %v", err)
	}
	cacheSub := filepath.Join(repo, "z-nile", ".cache", "sub")
	d0762WriteFile(t, filepath.Join(repo, "z-nile", ".cache", ".git"), "gitdir: /nonexistent/pickman-fence\n", 0o644)
	if err := os.MkdirAll(cacheSub, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", cacheSub, err)
	}
	liveDir := filepath.Join(repo, ".cache", "live")

	runLive := func(extraEnv []string, args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(znliveBin, args...)
		cmd.Dir = cacheSub
		cmd.Env = append([]string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + base,
			"TMPDIR=" + base,
		}, extraEnv...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		rc := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				rc = ee.ExitCode()
			} else {
				t.Fatalf("run znlive %v: %v", args, err)
			}
		}
		return rc, stdout.String(), stderr.String()
	}

	// (a) Without --dir or ZN_LIVE_ROOT, .cache/.git sentinel blocks state-dir discovery.
	rc, _, stderr := runLive([]string{"ZN_LIVE_NO_START=1"}, "pool-status", "--autostart")
	if rc != 3 || !strings.Contains(stderr, "cannot find the state directory") {
		t.Errorf("baseline without --dir: want exit 3 with cannot find the state directory, got rc=%d stderr=%q", rc, stderr)
	}

	// (b) With --dir <main>/.cache/live and ZN_LIVE_ROOT=<main>, discovery succeeds past the sentinel.
	rc, _, stderr = runLive([]string{"ZN_LIVE_ROOT=" + repo, "ZN_LIVE_NO_START=1"}, "pool-status", "--autostart", "--dir", liveDir)
	if rc != 3 || !strings.Contains(stderr, "live daemon not running for "+liveDir) ||
		strings.Contains(stderr, "cannot find the state directory") || strings.Contains(stderr, "commondir") {
		t.Errorf("with --dir and ZN_LIVE_ROOT: want exit 3 daemon-not-running for %s, got rc=%d stderr=%q", liveDir, rc, stderr)
	}

	// (c) With --dir <main>/.cache/live and ZN_LIVE_ROOT=<main>, PICKMAN_FENCE_SPECS=1 still refuses it as default dir.
	rc, _, stderr = runLive([]string{"ZN_LIVE_ROOT=" + repo, "PICKMAN_FENCE_SPECS=1"}, "pool-status", "--autostart", "--dir", liveDir)
	if rc != 3 || !strings.Contains(stderr, "refusing the repository's own state directory") || !strings.Contains(stderr, "PICKMAN_FENCE_SPECS") {
		t.Errorf("PICKMAN_FENCE_SPECS with --dir and ZN_LIVE_ROOT: want default-dir refusal, got rc=%d stderr=%q", rc, stderr)
	}
}
