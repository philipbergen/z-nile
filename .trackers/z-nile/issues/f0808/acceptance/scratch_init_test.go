package f0808_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoTop(t *testing.T) string {
	t.Helper()
	if top := os.Getenv("F0808_TOP"); top != "" {
		return physPath(t, top)
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	return physPath(t, strings.TrimSpace(string(out)))
}

func physPath(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("abs %s: %v", p, err)
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func stripWrapperBins(pathEnv string) string {
	var out []string
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" || strings.Contains(dir, "z-nile/bin") {
			continue
		}
		out = append(out, dir)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func baseEnv(t *testing.T, home, xdg string, extra ...string) []string {
	t.Helper()
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if xdg != "" {
		if err := os.MkdirAll(xdg, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	skip := map[string]bool{
		"HOME":                      true,
		"XDG_CONFIG_HOME":           true,
		"ZN_SCRATCH_DIR":            true,
		"PICKMAN_TEST_JAIL":         true,
		"PICKMAN_FENCE_SPECS":       true,
		"PICKMAN_TEST_SCRATCH_BASE": true,
		"ZN_DISPATCH":               true,
		"ZN_PUBLISH_BROKER":         true,
		"ZN_PUBLISH_TOKEN":          true,
		"ZN_STAGE_DIR":              true,
		"ZN_STAGE_ROOT":             true,
		"ZN_LIVE_DIR":               true,
		"ZN_LIVE_BIN":               true,
		"ZN_LIVE":                   true,
		"ZN_MEASURED":               true,
		"GOCACHE":                   true,
		"GOTMPDIR":                  true,
		"PATH":                      true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if skip[k] {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+stripWrapperBins(os.Getenv("PATH")), "HOME="+home, "ZN_LIVE=off")
	if os.Getenv("ROKIT_ROOT") == "" {
		if realHome := os.Getenv("HOME"); realHome != "" {
			env = append(env, "ROKIT_ROOT="+filepath.Join(realHome, ".rokit"))
		}
	}
	if xdg != "" {
		env = append(env, "XDG_CONFIG_HOME="+xdg)
	}
	env = append(env, extra...)
	return env
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec %s %v: %v", name, args, err)
		}
	}
	return code, outBuf.String(), errBuf.String()
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestF0808AC1_InitScratchWorkflow(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	znBin := filepath.Join(top, "zn")
	base := physPath(t, t.TempDir())
	home := filepath.Join(base, "home")
	xdg := filepath.Join(base, "xdg")
	workRepo := filepath.Join(base, "workrepo")

	settingsPath := filepath.Join(workRepo, "z-nile", "settings.toml")
	modelsPath := filepath.Join(workRepo, ".models.toml")
	origSettings := "[gate]\nluau_specs = \"suspended\"\n"
	origModels := "[roles]\n"
	writeFile(t, settingsPath, origSettings)
	writeFile(t, modelsPath, origModels)

	env := baseEnv(t, home, xdg)

	// 1. Invalid flag combinations exit 2 with usage.
	for _, badArgs := range [][]string{
		{"init", "--scratch", "--models"},
		{"init", "--scratch", "https://example.invalid/tracker.git"},
		{"init", "--scratch-dir", filepath.Join(base, "x")},
		{"init", "--scratch-quota", "20g"},
		{"init", "--scratch", "--scratch-quota", "0g"},
	} {
		code, _, stderr := runCmd(t, workRepo, env, znBin, badArgs...)
		if code != 2 {
			t.Errorf("zn %v: exit %d, want 2 (stderr=%q)", badArgs, code, stderr)
		}
		if !strings.Contains(strings.ToLower(stderr), "usage") && !strings.Contains(strings.ToLower(stderr), "quota") {
			t.Errorf("zn %v: expected usage/quota diagnostic in stderr=%q", badArgs, stderr)
		}
	}

	// 2. Missing volume: prints exact diskutil/sudo/remount commands on macOS (exit 1) without writing config.
	missingVol := filepath.Join(base, "zn-scratch-missing")
	code, stdout, stderr := runCmd(t, workRepo, env, znBin, "init", "--scratch", "--scratch-dir", missingVol, "--scratch-quota", "20g")
	cfgFile := filepath.Join(xdg, "zn", "config.toml")
	if runtime.GOOS == "darwin" {
		if code != 1 {
			t.Fatalf("missing volume: exit %d, want 1\nstdout=%s\nstderr=%s", code, stdout, stderr)
		}
		for _, want := range []string{"diskutil apfs addVolume", "-quota 20g", ".fseventsd/no_log", "diskutil unmount", "diskutil mount"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("missing volume output lacks %q:\n%s", want, stdout)
			}
		}
		if _, err := os.Stat(cfgFile); !os.IsNotExist(err) {
			t.Fatalf("missing volume must not write %s", cfgFile)
		}
	} else {
		if code != 0 {
			t.Fatalf("non-darwin zn init --scratch: exit %d, want 0 (stderr=%q)", code, stderr)
		}
	}

	// 3. Ready volume on macOS: creates & stamps tmp/ and go-build/, writes XDG config.toml, exits 0.
	if runtime.GOOS == "darwin" {
		readyVol := filepath.Join(base, "zn-scratch-ready")
		writeFile(t, filepath.Join(readyVol, ".fseventsd", "no_log"), "")
		code, stdout, stderr = runCmd(t, workRepo, env, znBin, "init", "--scratch", "--scratch-dir", readyVol)
		if code != 0 {
			t.Fatalf("ready volume: exit %d, want 0\nstdout=%s\nstderr=%s", code, stdout, stderr)
		}
		for _, sub := range []string{"", "tmp", "go-build"} {
			dir := filepath.Join(readyVol, sub)
			st, err := os.Lstat(dir)
			if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("expected plain dir %s (err=%v)", dir, err)
			}
			marker := filepath.Join(dir, ".metadata_never_index")
			mst, merr := os.Lstat(marker)
			if merr != nil || !mst.Mode().IsRegular() {
				t.Fatalf("expected regular marker %s (err=%v)", marker, merr)
			}
		}
		gotCfg, err := os.ReadFile(cfgFile)
		if err != nil {
			t.Fatalf("expected config written at %s: %v", cfgFile, err)
		}
		cfgText := string(gotCfg)
		if !strings.Contains(cfgText, "[scratch]") || !strings.Contains(cfgText, fmt.Sprintf("dir = %q", readyVol)) {
			t.Fatalf("unexpected config.toml content:\n%s", cfgText)
		}
		// Idempotent re-run exits 0.
		code2, _, stderr2 := runCmd(t, workRepo, env, znBin, "init", "--scratch", "--scratch-dir", readyVol)
		if code2 != 0 {
			t.Fatalf("idempotent re-run: exit %d, want 0 (stderr=%q)", code2, stderr2)
		}
		// Symlinked scratch-dir refuses with exit 2.
		symVol := filepath.Join(base, "zn-scratch-link")
		if err := os.Symlink(readyVol, symVol); err != nil {
			t.Fatal(err)
		}
		code3, _, _ := runCmd(t, workRepo, env, znBin, "init", "--scratch", "--scratch-dir", symVol)
		if code3 != 2 {
			t.Fatalf("symlinked --scratch-dir: exit %d, want 2", code3)
		}
	}

	// 4. Tracker/settings/model files are never touched by zn init --scratch.
	if b, err := os.ReadFile(settingsPath); err != nil || string(b) != origSettings {
		t.Fatalf("z-nile/settings.toml was modified: %q (%v)", string(b), err)
	}
	if b, err := os.ReadFile(modelsPath); err != nil || string(b) != origModels {
		t.Fatalf(".models.toml was modified: %q (%v)", string(b), err)
	}
}

func TestF0808AC2_ConfigParserAndPrecedence(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	scratchSh := filepath.Join(top, "z-nile", "lib", "scratch.sh")
	base := physPath(t, t.TempDir())
	home := filepath.Join(base, "home")
	xdg := filepath.Join(base, "xdg")
	volCfg := filepath.Join(base, "vol-cfg")
	volEnv := filepath.Join(base, "vol-env")
	if err := os.MkdirAll(volCfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(volEnv, 0o755); err != nil {
		t.Fatal(err)
	}

	runShellResolve := func(env []string) (int, string, string) {
		return runCmd(t, top, env, "bash", "-c", fmt.Sprintf("source %q && zn_resolve_scratch_dir", scratchSh))
	}
	runLuauResolve := func(env []string) (int, string, string) {
		writeFile(t, filepath.Join(base, ".luaurc"), fmt.Sprintf(`{"aliases":{"tests":%q}}`, filepath.Join(top, "z-nile", "tests")))
		probe := filepath.Join(base, "probe-resolve.luau")
		script := `
local scratch = require("@tests/lib/scratch")
local stdio = require("@lune/stdio")
local process = require("@lune/process")
local dir, err = scratch.resolveScratchDir()
if err then
	stdio.ewrite(err .. "\n")
	process.exit(2)
end
stdio.write(dir or "")
`
		writeFile(t, probe, script)
		return runCmd(t, filepath.Join(top, "z-nile"), env, "lune", "run", probe)
	}

	// 1. Missing config -> empty, exit 0.
	envMissing := baseEnv(t, home, xdg)
	for label, fn := range map[string]func([]string) (int, string, string){"shell": runShellResolve, "luau": runLuauResolve} {
		code, out, errOut := fn(envMissing)
		if code != 0 || strings.TrimSpace(out) != "" {
			t.Fatalf("%s missing config: code=%d out=%q err=%q", label, code, out, errOut)
		}
	}

	// 2. Valid XDG config -> resolves to volCfg; env override wins; empty env disables; jail skips.
	cfgPath := filepath.Join(xdg, "zn", "config.toml")
	writeFile(t, cfgPath, fmt.Sprintf("# comment\n[scratch]\ndir = %q # inline\n", volCfg))

	for label, fn := range map[string]func([]string) (int, string, string){"shell": runShellResolve, "luau": runLuauResolve} {
		// Config fallback.
		code, out, errOut := fn(baseEnv(t, home, xdg))
		if code != 0 || strings.TrimSpace(out) != volCfg {
			t.Fatalf("%s config fallback: code=%d out=%q want=%q err=%q", label, code, out, volCfg, errOut)
		}
		// Env override wins over config.
		code, out, errOut = fn(baseEnv(t, home, xdg, "ZN_SCRATCH_DIR="+volEnv))
		if code != 0 || strings.TrimSpace(out) != volEnv {
			t.Fatalf("%s env override: code=%d out=%q want=%q err=%q", label, code, out, volEnv, errOut)
		}
		// Explicit empty ZN_SCRATCH_DIR disables fallback.
		code, out, errOut = fn(baseEnv(t, home, xdg, "ZN_SCRATCH_DIR="))
		if code != 0 || strings.TrimSpace(out) != "" {
			t.Fatalf("%s explicit empty env: code=%d out=%q err=%q", label, code, out, errOut)
		}
		// PICKMAN_TEST_JAIL skips config.
		code, out, errOut = fn(baseEnv(t, home, xdg, "PICKMAN_TEST_JAIL=sandbox-exec"))
		if code != 0 || strings.TrimSpace(out) != "" {
			t.Fatalf("%s PICKMAN_TEST_JAIL: code=%d out=%q err=%q", label, code, out, errOut)
		}
		// PICKMAN_FENCE_SPECS=1 skips config.
		code, out, errOut = fn(baseEnv(t, home, xdg, "PICKMAN_FENCE_SPECS=1"))
		if code != 0 || strings.TrimSpace(out) != "" {
			t.Fatalf("%s PICKMAN_FENCE_SPECS: code=%d out=%q err=%q", label, code, out, errOut)
		}
	}

	// 3. Fallback to $HOME/.config/zn/config.toml when XDG_CONFIG_HOME is unset.
	homeCfg := filepath.Join(home, ".config", "zn", "config.toml")
	writeFile(t, homeCfg, fmt.Sprintf("[scratch]\ndir = '%s'\n", volCfg))
	for label, fn := range map[string]func([]string) (int, string, string){"shell": runShellResolve, "luau": runLuauResolve} {
		code, out, errOut := fn(baseEnv(t, home, ""))
		if code != 0 || strings.TrimSpace(out) != volCfg {
			t.Fatalf("%s HOME/.config fallback: code=%d out=%q want=%q err=%q", label, code, out, volCfg, errOut)
		}
	}

	// 4. Strict parser rejects unknown section, unknown key, duplicate dir, malformed syntax, and symlinks (exit 2).
	badCases := []struct {
		name string
		body string
	}{
		{"unknown-section", "[other]\ndir = \"/tmp\"\n"},
		{"unknown-key", "[scratch]\nfoo = \"bar\"\n"},
		{"duplicate-dir", "[scratch]\ndir = \"/tmp\"\ndir = \"/var\"\n"},
		{"unclosed-quote", "[scratch]\ndir = \"/tmp\n"},
	}
	for _, bc := range badCases {
		badXDG := filepath.Join(base, "bad-"+bc.name)
		writeFile(t, filepath.Join(badXDG, "zn", "config.toml"), bc.body)
		for label, fn := range map[string]func([]string) (int, string, string){"shell": runShellResolve, "luau": runLuauResolve} {
			code, _, errOut := fn(baseEnv(t, home, badXDG))
			if code != 2 {
				t.Errorf("%s %s: exit %d, want 2 (err=%q)", label, bc.name, code, errOut)
			}
		}
	}

	symXDG := filepath.Join(base, "bad-symlink")
	if err := os.MkdirAll(filepath.Join(symXDG, "zn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cfgPath, filepath.Join(symXDG, "zn", "config.toml")); err != nil {
		t.Fatal(err)
	}
	for label, fn := range map[string]func([]string) (int, string, string){"shell": runShellResolve, "luau": runLuauResolve} {
		code, _, errOut := fn(baseEnv(t, home, symXDG))
		if code != 2 {
			t.Errorf("%s symlink config: exit %d, want 2 (err=%q)", label, code, errOut)
		}
	}
}

func TestF0808AC3_CheckAndGobuildConfigFallback(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	checkSh := filepath.Join(top, "z-nile", "check.sh")
	gobuildSh := filepath.Join(top, "z-nile", "lib", "gobuild.sh")
	base := physPath(t, t.TempDir())
	home := filepath.Join(base, "home")
	xdg := filepath.Join(base, "xdg")
	vol1 := filepath.Join(base, "vol1")
	vol2 := filepath.Join(base, "vol2")
	writeFile(t, filepath.Join(vol1, ".fseventsd", "no_log"), "")
	if err := os.MkdirAll(vol2, 0o755); err != nil {
		t.Fatal(err)
	}

	// 1. No config -> check.sh --plan exits 0 with no scratch: line.
	code, stdout, stderr := runCmd(t, top, baseEnv(t, home, xdg), "bash", checkSh, "--plan", "--project", "arcade")
	if code != 0 {
		t.Fatalf("check.sh --plan (no config): exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "scratch:") {
		t.Fatalf("check.sh --plan (no config) unexpectedly printed scratch line:\n%s", stdout)
	}

	// 2. Config pointing to vol1 -> check.sh --plan picks it up immediately without restart.
	cfgPath := filepath.Join(xdg, "zn", "config.toml")
	writeFile(t, cfgPath, fmt.Sprintf("[scratch]\ndir = %q\n", vol1))
	code, stdout, stderr = runCmd(t, top, baseEnv(t, home, xdg), "bash", checkSh, "--plan", "--project", "arcade")
	if code != 0 {
		t.Fatalf("check.sh --plan (vol1): exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	wantLine1 := fmt.Sprintf("scratch: %s (no_log: yes)", vol1)
	if !strings.Contains(stdout, wantLine1) {
		t.Fatalf("check.sh --plan (vol1) missing %q:\n%s", wantLine1, stdout)
	}

	// 3. Updating config to vol2 takes effect on next invocation immediately.
	writeFile(t, cfgPath, fmt.Sprintf("[scratch]\ndir = %q\n", vol2))
	code, stdout, stderr = runCmd(t, top, baseEnv(t, home, xdg), "bash", checkSh, "--plan", "--project", "arcade")
	if code != 0 {
		t.Fatalf("check.sh --plan (vol2): exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, fmt.Sprintf("scratch: %s (", vol2)) {
		t.Fatalf("check.sh --plan (vol2) missing vol2:\n%s", stdout)
	}

	// 4. Malformed config fails closed with exit 2 in both check.sh and gobuild.sh.
	writeFile(t, cfgPath, "[scratch]\nbad_key = \"x\"\n")
	code, _, stderr = runCmd(t, top, baseEnv(t, home, xdg), "bash", checkSh, "--plan", "--project", "arcade")
	if code != 2 {
		t.Fatalf("check.sh --plan (malformed config): exit %d, want 2 (stderr=%q)", code, stderr)
	}
	outBin := filepath.Join(base, "bin", "zn")
	code, _, stderr = runCmd(t, top, baseEnv(t, home, xdg), "bash", gobuildSh, top, outBin, "--cmd", "zn")
	if code != 2 {
		t.Fatalf("gobuild.sh (malformed config): exit %d, want 2 (stderr=%q)", code, stderr)
	}

	// 5. gobuild.sh routes GOCACHE, GOTMPDIR, and TMPDIR onto configured scratch dir when ZN_SCRATCH_DIR is unset.
	writeFile(t, cfgPath, fmt.Sprintf("[scratch]\ndir = %q\n", vol1))
	stubDir := filepath.Join(base, "stub-bin")
	goLog := filepath.Join(base, "go-env.log")
	stubGo := filepath.Join(stubDir, "go")
	writeFile(t, stubGo, fmt.Sprintf(`#!/usr/bin/env bash
if [[ "${1:-}" == "env" && "${2:-}" == "GOVERSION" ]]; then
  echo "go1.24.0"
  exit 0
fi
printf 'GOCACHE=%%s\nGOTMPDIR=%%s\nTMPDIR=%%s\n' "${GOCACHE:-}" "${GOTMPDIR:-}" "${TMPDIR:-}" > %q
while [[ $# -gt 0 ]]; do
  if [[ "$1" == "-o" ]]; then
    printf '#!/bin/sh\nexit 0\n' > "$2"
    exit 0
  fi
  shift
done
exit 0
`, goLog))
	if err := os.Chmod(stubGo, 0o755); err != nil {
		t.Fatal(err)
	}
	stubEnv := baseEnv(t, home, xdg)
	for i, kv := range stubEnv {
		if strings.HasPrefix(kv, "PATH=") {
			stubEnv[i] = "PATH=" + stubDir + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
		}
	}
	code, stdout, stderr = runCmd(t, top, stubEnv, "bash", gobuildSh, top, outBin, "--cmd", "zn")
	if code != 0 {
		t.Fatalf("gobuild.sh (vol1): exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	logged, err := os.ReadFile(goLog)
	if err != nil {
		t.Fatalf("gobuild.sh did not invoke stub go: %v", err)
	}
	logText := string(logged)
	for _, want := range []string{
		"GOCACHE=" + filepath.Join(vol1, "go-build"),
		"GOTMPDIR=" + filepath.Join(vol1, "tmp"),
		"TMPDIR=" + filepath.Join(vol1, "tmp"),
	} {
		if !strings.Contains(logText, want) {
			t.Errorf("gobuild.sh env log missing %q:\n%s", want, logText)
		}
	}
}

func TestF0808AC4_FenceAndPoolConfigFallback(t *testing.T) {
	t.Parallel()
	top := repoTop(t)
	znBin := filepath.Join(top, "zn")
	base := physPath(t, t.TempDir())
	home := filepath.Join(base, "home")
	xdg := filepath.Join(base, "xdg")
	vol := filepath.Join(base, "vol-fence")
	if err := os.MkdirAll(vol, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(xdg, "zn", "config.toml")
	writeFile(t, cfgPath, fmt.Sprintf("[scratch]\ndir = %q\n", vol))

	// 1. fence.luau + scratch.luau resolve configured scratch base when ZN_SCRATCH_DIR is unset,
	//    and ignore host config when PICKMAN_TEST_JAIL or PICKMAN_FENCE_SPECS=1 is set.
	writeFile(t, filepath.Join(base, ".luaurc"), fmt.Sprintf(`{"aliases":{"tests":%q}}`, filepath.Join(top, "z-nile", "tests")))
	probe := filepath.Join(base, "probe-fence.luau")
	writeFile(t, probe, `
local fence = require("@tests/lib/fence")
local scratch = require("@tests/lib/scratch")
local stdio = require("@lune/stdio")
local process = require("@lune/process")
local dir, err = scratch.resolveScratchDir()
if err then
	stdio.ewrite(err .. "\n")
	process.exit(2)
end
local sb = fence.scratchBaseFor(dir, (dir or "") .. "/tmp")
stdio.write("DIR=" .. (dir or "") .. "|BASE=" .. sb .. "\n")
`)

	code, stdout, stderr := runCmd(t, filepath.Join(top, "z-nile"), baseEnv(t, home, xdg), "lune", "run", probe)
	if code != 0 {
		t.Fatalf("fence probe (config): exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	wantLine := fmt.Sprintf("DIR=%s|BASE=%s", vol, filepath.Join(vol, "tmp"))
	if strings.TrimSpace(stdout) != wantLine {
		t.Fatalf("fence probe (config): got %q, want %q", strings.TrimSpace(stdout), wantLine)
	}

	code, stdout, stderr = runCmd(t, filepath.Join(top, "z-nile"), baseEnv(t, home, xdg, "PICKMAN_TEST_JAIL=sandbox-exec"), "lune", "run", probe)
	if code != 0 || strings.TrimSpace(stdout) != "DIR=|BASE=" {
		t.Fatalf("fence probe (jailed): code=%d out=%q err=%q", code, stdout, stderr)
	}

	// 2. zn live pool-exec reads machine-local config when ZN_SCRATCH_DIR is unset and fails closed (exit 2) on malformed config.
	badXDG := filepath.Join(base, "bad-pool-xdg")
	writeFile(t, filepath.Join(badXDG, "zn", "config.toml"), "[scratch]\nunknown = \"nope\"\n")
	code, _, stderr = runCmd(t, top, baseEnv(t, home, badXDG), znBin, "live", "pool-exec", "--kind", "signal", "--", "true")
	if code != 2 {
		t.Fatalf("zn live pool-exec (malformed config): exit %d, want 2 (stderr=%q)", code, stderr)
	}
	if !strings.Contains(stderr, "config.toml") {
		t.Errorf("zn live pool-exec error should name config.toml: %q", stderr)
	}
}
