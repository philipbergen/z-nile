// Acceptance checks for d0817: repo-fence.spec.luau honors the validated external scratch base
// exported via PICKMAN_TEST_SCRATCH_BASE by fence.luau and testpool (while keeping ZN_SCRATCH_DIR unset).
package d0817

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("D0817_REPO_TOP")); env != "" {
		return env
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "z-nile", "check.sh")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatalf("could not locate z-nile/check.sh above %s", wd)
		}
	}
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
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

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copyDir(%s -> %s): %v", src, dst, err)
	}
}

func TestD0817AC1_RepoFenceHonorsScratchBase(t *testing.T) {
	root := repoRoot(t)
	specPath := filepath.Join(root, "z-nile", "tests", "tooling", "repo-fence.spec.luau")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read %s: %v", specPath, err)
	}
	src := string(raw)

	startMarker := "\t\tlocal tmp = env.TMPDIR or \"\""
	endMarker := "\t\tlocal made = trim(process.exec(\"mktemp\""
	si := strings.Index(src, startMarker)
	if si < 0 {
		t.Fatalf("missing TMPDIR check start marker in %s", specPath)
	}
	ei := strings.Index(src[si:], endMarker)
	if ei < 0 {
		t.Fatalf("missing TMPDIR check end marker in %s", specPath)
	}
	block := src[si : si+ei]

	harness := fmt.Sprintf(`--!strict
local function runCase(here: string, tmp: string, scratchBase: string?): boolean
	local env: { [string]: string } = { TMPDIR = tmp }
	if scratchBase ~= nil then
		env.PICKMAN_TEST_SCRATCH_BASE = scratchBase
	end
	local passed = false
	local t = {
		expect = function(v: any)
			return {
				toBe = function(want: any)
					passed = (v == want)
				end,
			}
		end,
	}
%s
	return passed
end

local cases = {
	{ name = "default-direct", here = "/repo/z-nile", tmp = "/repo/z-nile/.cache/.tmp/pickman-run.AbC123", base = nil, want = true },
	{ name = "default-pooled", here = "/repo/z-nile", tmp = "/repo/z-nile/.cache/.tmp/zp-0123abcd/w-2/pickman-run.r7", base = nil, want = true },
	{ name = "default-rejects-hardcoded-zn-scratch", here = "/repo/z-nile", tmp = "/Volumes/zn-scratch/tmp/pickman-run.AbC123", base = nil, want = false },
	{ name = "default-rejects-private-tmp", here = "/repo/z-nile", tmp = "/private/tmp/pickman-run.AbC123", base = nil, want = false },
	{ name = "empty-base-uses-default", here = "/repo/z-nile", tmp = "/repo/z-nile/.cache/.tmp/pickman-run.AbC123", base = "", want = true },
	{ name = "empty-base-rejects-hardcoded-zn-scratch", here = "/repo/z-nile", tmp = "/Volumes/zn-scratch/tmp/pickman-run.AbC123", base = "", want = false },
	{ name = "ext-direct-pattern-chars", here = "/repo/z-nile", tmp = "/Volumes/my-scratch.1/tmp/pickman-run.XyZ9", base = "/Volumes/my-scratch.1/tmp", want = true },
	{ name = "ext-pooled-pattern-chars", here = "/repo/z-nile", tmp = "/Volumes/my-scratch.1/tmp/zp-deadbeef/w-0/pickman-run.r42", base = "/Volumes/my-scratch.1/tmp", want = true },
	{ name = "ext-rejects-unescaped-dot-wildcard", here = "/repo/z-nile", tmp = "/Volumes/my-scratchX1/tmp/pickman-run.XyZ9", base = "/Volumes/my-scratch.1/tmp", want = false },
	{ name = "ext-strips-trailing-slash", here = "/repo/z-nile", tmp = "/Volumes/my-scratch.1/tmp/pickman-run.XyZ9", base = "/Volumes/my-scratch.1/tmp/", want = true },
	{ name = "ext-rejects-wrong-volume", here = "/repo/z-nile", tmp = "/Volumes/zn-scratch/tmp/pickman-run.XyZ9", base = "/Volumes/my-scratch.1/tmp", want = false },
	{ name = "ext-rejects-cache-tmp-fallback", here = "/repo/z-nile", tmp = "/repo/z-nile/.cache/.tmp/pickman-run.XyZ9", base = "/Volumes/my-scratch.1/tmp", want = false },
	{ name = "ext-rejects-relative-base", here = "/repo/z-nile", tmp = "relative/tmp/pickman-run.XyZ9", base = "relative/tmp", want = false },
	{ name = "ext-rejects-non-tmp-suffix", here = "/repo/z-nile", tmp = "/Volumes/my-scratch.1/pickman-run.XyZ9", base = "/Volumes/my-scratch.1", want = false },
	{ name = "ext-rejects-root-tmp", here = "/repo/z-nile", tmp = "/tmp/pickman-run.XyZ9", base = "/tmp", want = false },
}

local fails = 0
for _, c in cases do
	local got = runCase(c.here, c.tmp, c.base)
	if got ~= c.want then
		print("FAIL " .. c.name .. ": got=" .. tostring(got) .. " want=" .. tostring(c.want))
		fails += 1
	end
end
if fails > 0 then
	error(tostring(fails) .. " case(s) failed")
end
print("OK " .. tostring(#cases))
`, block)

	tmpDir := t.TempDir()
	probe := filepath.Join(tmpDir, "probe.luau")
	if err := os.WriteFile(probe, []byte(harness), 0o644); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	code, out, errOut := runCmd(t, tmpDir, os.Environ(), "lune", "run", probe)
	if code != 0 || !strings.Contains(out, "OK 15") {
		t.Fatalf("AC1 repo-fence TMPDIR probe failed (code=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}

func TestD0817AC2_FenceLuauExportsScratchBase(t *testing.T) {
	root := repoRoot(t)
	fencePath := filepath.Join(root, "z-nile", "tests", "lib", "fence.luau")
	raw, err := os.ReadFile(fencePath)
	if err != nil {
		t.Fatalf("read %s: %v", fencePath, err)
	}
	src := string(raw)

	// Extract the direct-launcher `local argv = { ... }` table from fence.luau.
	argvMarker := "\tlocal argv = {"
	ai := strings.Index(src, argvMarker)
	if ai < 0 {
		t.Fatalf("missing direct launcher argv in %s", fencePath)
	}
	tail := src[ai:]
	endIdx := strings.Index(tail, "\n\t}")
	if endIdx < 0 {
		t.Fatalf("unterminated argv table in %s", fencePath)
	}
	argvBlock := tail[:endIdx]

	// Extract fence.enter() pooled-path guard block to verify it delegates to fence.poolSupportsScratch.
	enterMarker := "function fence.enter()"
	ei := strings.Index(src, enterMarker)
	if ei < 0 {
		t.Fatalf("missing fence.enter() in %s", fencePath)
	}
	enterSrc := src[ei:]
	if !strings.Contains(enterSrc, "fence.poolSupportsScratch(") || !strings.Contains(enterSrc, "types.go") {
		t.Fatalf("fence.enter() must guard the pooled znlive path by calling fence.poolSupportsScratch on testpool/types.go")
	}

	tmpDir := t.TempDir()
	// Copy fence.luau into tmpDir so require("./fence") tests the real exported pure helpers without repo writes.
	if err := os.WriteFile(filepath.Join(tmpDir, "fence.luau"), raw, 0o644); err != nil {
		t.Fatalf("copy fence.luau: %v", err)
	}

	// 1. Test fence.scratchBaseFor and fence.poolSupportsScratch directly via Lune, and evaluate the real argv table.
	stubRoot := filepath.Join(tmpDir, "root")
	stubBin := filepath.Join(tmpDir, "bin")
	runTemp := filepath.Join(tmpDir, "run-temp")
	for _, d := range []string{filepath.Join(stubRoot, "z-nile", "lib"), filepath.Join(tmpDir, "tests"), stubBin, runTemp, filepath.Join(runTemp, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	// Present tests/run.luau so real fence.luau's `[ -f tests/run.luau ] || runner=z-nile/tests/run` picks tests/run.
	if err := os.WriteFile(filepath.Join(tmpDir, "tests", "run.luau"), []byte("-- stub\n"), 0o644); err != nil {
		t.Fatalf("write stub tests/run.luau: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stubRoot, "z-nile", "lib", "fence.sh"), []byte(
		"pickman_fence_ceiling() { return 0; }\npickman_fence() { return 0; }\n",
	), 0o644); err != nil {
		t.Fatalf("write stub fence.sh: %v", err)
	}
	stubLune := filepath.Join(stubBin, "lune")
	if err := os.WriteFile(stubLune, []byte(
		"#!/bin/sh\nprintf 'SCRATCH=%s|ZN_SCRATCH=%s|TMP=%s|ARGS=%s\\n' \"${PICKMAN_TEST_SCRATCH_BASE-<unset>}\" \"${ZN_SCRATCH_DIR-<unset>}\" \"${TMPDIR-<unset>}\" \"$*\"\n",
	), 0o755); err != nil {
		t.Fatalf("write stub lune: %v", err)
	}

	// Use require via concatenation to avoid static require scanners matching string literals.
	luneProbe := fmt.Sprintf(`--!strict
local fence: any = require("./fence")
if type(fence.scratchBaseFor) ~= "function" then
	error("missing fence.scratchBaseFor helper")
end
if type(fence.poolSupportsScratch) ~= "function" then
	error("missing fence.poolSupportsScratch helper")
end

local function expectEq(name: string, got: any, want: any)
	if got ~= want then
		error(name .. ": got=" .. tostring(got) .. " want=" .. tostring(want))
	end
end

-- Pure helper assertions (R3, R4)
expectEq("scratchBaseFor nil", fence.scratchBaseFor(nil, "/Volumes/ext/tmp"), "")
expectEq("scratchBaseFor empty", fence.scratchBaseFor("", "/Volumes/ext/tmp"), "")
expectEq("scratchBaseFor set", fence.scratchBaseFor("/Volumes/ext", "/Volumes/ext/tmp"), "/Volumes/ext/tmp")

expectEq("poolSupportsScratch unset nil", fence.poolSupportsScratch(nil, nil), true)
expectEq("poolSupportsScratch empty old", fence.poolSupportsScratch("", "no marker here"), true)
expectEq("poolSupportsScratch set nil", fence.poolSupportsScratch("/Volumes/ext", nil), false)
expectEq("poolSupportsScratch set old", fence.poolSupportsScratch("/Volumes/ext", "no marker here"), false)
expectEq("poolSupportsScratch set new", fence.poolSupportsScratch("/Volumes/ext", "const X = \"PICKMAN_TEST_SCRATCH_BASE\""), true)

local function renderArgv(rawScratch: string?, tmpBase: string): { string }
	local here = "/h"
	local jailed = "sandbox-exec"
	local runTemp = %q
	local ROOT = %q
	local ceilings = ""
	local cpuLimit = 60
	local process = { env = { ZN_SCRATCH_DIR = rawScratch, PATH = "" } }
%s
	}
	return argv
end

local defArgv = renderArgv(nil, "/h/.cache/.tmp")
local emptyArgv = renderArgv("", "/h/.cache/.tmp")
local extArgv = renderArgv("/Volumes/custom-ext", "/Volumes/custom-ext/tmp")
expectEq("defArgv[11] ($8)", defArgv[11], "")
expectEq("emptyArgv[11] ($8)", emptyArgv[11], "")
expectEq("extArgv[11] ($8)", extArgv[11], "/Volumes/custom-ext/tmp")
if defArgv[2] ~= extArgv[2] then
	error("bash command template must be identical across default and external modes")
end
print("BASH_CMD_BEGIN")
print(defArgv[2])
print("BASH_CMD_END")
print("OK_HELPERS")
`, runTemp, stubRoot, argvBlock)

	probeFile := filepath.Join(tmpDir, "probe_helpers.luau")
	if err := os.WriteFile(probeFile, []byte(luneProbe), 0o644); err != nil {
		t.Fatalf("write probe_helpers.luau: %v", err)
	}
	code, out, errOut := runCmd(t, tmpDir, os.Environ(), "lune", "run", probeFile)
	if code != 0 || !strings.Contains(out, "OK_HELPERS") {
		t.Fatalf("AC2 fence helper probe failed (code=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	bStart := strings.Index(out, "BASH_CMD_BEGIN\n")
	bEnd := strings.Index(out, "\nBASH_CMD_END")
	if bStart < 0 || bEnd < 0 || bEnd <= bStart+len("BASH_CMD_BEGIN\n") {
		t.Fatalf("could not extract bashCmd from probe output:\n%s", out)
	}
	bashCmd := out[bStart+len("BASH_CMD_BEGIN\n") : bEnd]

	// 2. Execute the extracted direct-launcher bash command with trailing spec arguments to catch shift 7 vs shift 8.
	for _, tc := range []struct {
		name        string
		extArg      string
		wantScratch string
	}{
		{name: "default-unsets-both-and-shifts-8", extArg: "", wantScratch: "<unset>"},
		{name: "external-exports-validated-base-and-shifts-8", extArg: "/Volumes/custom-ext/tmp", wantScratch: "/Volumes/custom-ext/tmp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := append(os.Environ(),
				"ZN_SCRATCH_DIR=/spoof/zn",
				"PICKMAN_TEST_SCRATCH_BASE=/spoof/base",
			)
			args := []string{
				"-c", bashCmd, "_",
				filepath.Join(tmpDir, "here"),
				"sandbox-exec",
				runTemp,
				stubRoot,
				"",
				"60",
				stubBin + ":" + os.Getenv("PATH"),
				tc.extArg,
				"tests/sample.spec.luau",
				"tests/other.spec.luau",
			}
			c, cmdOut, eOut := runCmd(t, tmpDir, env, "/bin/bash", args...)
			want := fmt.Sprintf("SCRATCH=%s|ZN_SCRATCH=<unset>|TMP=%s|ARGS=run tests/run -- tests/sample.spec.luau tests/other.spec.luau", tc.wantScratch, runTemp)
			if c != 0 || strings.TrimSpace(cmdOut) != want {
				t.Fatalf("case %s: code=%d got=%q want=%q stderr=%s", tc.name, c, strings.TrimSpace(cmdOut), want, eOut)
			}
		})
	}
}

func TestD0817AC3_TestpoolSanitizesScratchBase(t *testing.T) {
	root := repoRoot(t)
	goDir := filepath.Join(root, "z-nile", "go")
	work := t.TempDir()

	for _, name := range []string{"go.mod", "go.sum"} {
		p := filepath.Join(goDir, name)
		if data, err := os.ReadFile(p); err == nil {
			if err := os.WriteFile(filepath.Join(work, name), data, 0o644); err != nil {
				t.Fatalf("copy %s: %v", name, err)
			}
		}
	}
	depsCode, depsOut, depsErr := runCmd(t, goDir, append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local"),
		"go", "list", "-f", "{{range .Deps}}{{.}}\n{{end}}", "./internal/testpool")
	if depsCode != 0 {
		t.Fatalf("go list testpool deps failed (code=%d): %s%s", depsCode, depsOut, depsErr)
	}
	pkgs := []string{"internal/testpool"}
	for _, line := range strings.Split(depsOut, "\n") {
		if rel, ok := strings.CutPrefix(strings.TrimSpace(line), "znile/"); ok && rel != "" {
			pkgs = append(pkgs, rel)
		}
	}
	for _, rel := range pkgs {
		copyDir(t, filepath.Join(goDir, filepath.FromSlash(rel)), filepath.Join(work, filepath.FromSlash(rel)))
	}

	probe := `package testpool_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"znile/internal/testpool"
)

type fakeHandle struct {
	mu      sync.Mutex
	inR     *io.PipeReader
	inW     *io.PipeWriter
	outR    *io.PipeReader
	outW    *io.PipeWriter
	done    chan struct{}
	lastEnv []string
}

func newFakeHandle(t *testing.T, onEnv func([]string)) *fakeHandle {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	h := &fakeHandle{inR: inR, inW: inW, outR: outR, outW: outW, done: make(chan struct{})}
	go func() {
		defer close(h.done)
		sc := bufio.NewScanner(inR)
		sc.Buffer(make([]byte, 1024), 1024*1024)
		for sc.Scan() {
			var req struct {
				ReqID string   ` + "`json:\"req_id\"`" + `
				Env   []string ` + "`json:\"env\"`" + `
			}
			if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
				return
			}
			h.mu.Lock()
			h.lastEnv = req.Env
			h.mu.Unlock()
			onEnv(req.Env)
			resp, _ := json.Marshal(map[string]any{"req_id": req.ReqID, "done": true, "exit_code": 0})
			_, _ = outW.Write(append(resp, '\n'))
		}
	}()
	return h
}

func (h *fakeHandle) PID() int              { return 1 }
func (h *fakeHandle) Stdin() io.WriteCloser { return h.inW }
func (h *fakeHandle) Stdout() io.ReadCloser { return h.outR }
func (h *fakeHandle) Wait() error           { <-h.done; return nil }
func (h *fakeHandle) Kill() error {
	_ = h.inW.Close()
	_ = h.outW.Close()
	<-h.done
	return nil
}

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}

func TestD0817AC3Probe(t *testing.T) {
	// 1. Direct SanitizeSpecEnv checks.
	caller := []string{
		"PATH=/usr/bin:/bin",
		"ZN_SCRATCH_DIR=/spoof/zn",
		"PICKMAN_TEST_SCRATCH_BASE=/spoof/base",
	}
	defEnv := envMap(testpool.SanitizeSpecEnv(caller, testpool.SpecEnvOpts{
		Here:   "/repo/z-nile",
		ReqDir: "/repo/z-nile/.cache/.tmp/pickman-run.r1",
	}))
	if _, ok := defEnv["ZN_SCRATCH_DIR"]; ok {
		t.Fatalf("default SanitizeSpecEnv leaked ZN_SCRATCH_DIR=%q", defEnv["ZN_SCRATCH_DIR"])
	}
	if _, ok := defEnv["PICKMAN_TEST_SCRATCH_BASE"]; ok {
		t.Fatalf("default SanitizeSpecEnv leaked PICKMAN_TEST_SCRATCH_BASE=%q", defEnv["PICKMAN_TEST_SCRATCH_BASE"])
	}

	extEnv := envMap(testpool.SanitizeSpecEnv(caller, testpool.SpecEnvOpts{
		Here:        "/repo/z-nile",
		ReqDir:      "/Volumes/ext/tmp/zp-1/w-0/pickman-run.r1",
		ScratchBase: "/Volumes/ext/tmp",
	}))
	if _, ok := extEnv["ZN_SCRATCH_DIR"]; ok {
		t.Fatalf("external SanitizeSpecEnv leaked ZN_SCRATCH_DIR=%q", extEnv["ZN_SCRATCH_DIR"])
	}
	if got := extEnv["PICKMAN_TEST_SCRATCH_BASE"]; got != "/Volumes/ext/tmp" {
		t.Fatalf("external PICKMAN_TEST_SCRATCH_BASE=%q, want /Volumes/ext/tmp", got)
	}

	// 2. End-to-end Pool.Exec wiring checks strictly under t.TempDir() (jail-safe).
	// Pad extDir so neither direct nor pooled TMPDIR fits a Unix socket, guaranteeing socketRoom passes on every host.
	baseDir := t.TempDir()
	repo := filepath.Join(baseDir, "r")
	home := filepath.Join(repo, "z-nile")
	extDir := filepath.Join(baseDir, strings.Repeat("s", 80))
	privDir := filepath.Join(baseDir, "p")
	stateDir := filepath.Join(baseDir, "st")
	for _, d := range []string{filepath.Join(home, ".cache"), extDir, privDir, stateDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	physExt, err := filepath.EvalSymlinks(extDir)
	if err != nil {
		t.Fatalf("eval extDir: %v", err)
	}

	var mu sync.Mutex
	var captured []map[string]string
	pool, err := testpool.New(testpool.Config{
		GOOS:              "darwin",
		MaxWorkers:        2,
		StateDir:          stateDir,
		PrivateRootParent: privDir,
		Spawner: func(_ context.Context, _ testpool.SpawnSpec) (testpool.WorkerHandle, error) {
			return newFakeHandle(t, func(env []string) {
				mu.Lock()
				captured = append(captured, envMap(env))
				mu.Unlock()
			}), nil
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = pool.Close() }()

	for _, sc := range []string{"", extDir} {
		if _, err := pool.Exec(context.Background(), testpool.ExecRequest{
			CheckoutRoot: repo,
			Home:         "z-nile",
			Cwd:          home,
			Kind:         testpool.KindSpec,
			ToolPin:      "pin-" + sc,
			ScratchDir:   sc,
			Command:      []string{"lune", "run", "tests/run"},
			Env:          caller,
		}, nil); err != nil {
			t.Fatalf("Pool.Exec(scratch=%q): %v", sc, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(captured) != 2 {
		t.Fatalf("captured %d envs, want 2", len(captured))
	}
	if _, ok := captured[0]["ZN_SCRATCH_DIR"]; ok {
		t.Fatalf("default Pool.Exec leaked ZN_SCRATCH_DIR")
	}
	if _, ok := captured[0]["PICKMAN_TEST_SCRATCH_BASE"]; ok {
		t.Fatalf("default Pool.Exec leaked PICKMAN_TEST_SCRATCH_BASE")
	}
	if _, ok := captured[1]["ZN_SCRATCH_DIR"]; ok {
		t.Fatalf("external Pool.Exec leaked ZN_SCRATCH_DIR")
	}
	wantExt := filepath.Join(physExt, "tmp")
	if got := captured[1]["PICKMAN_TEST_SCRATCH_BASE"]; got != wantExt {
		t.Fatalf("external Pool.Exec PICKMAN_TEST_SCRATCH_BASE=%q, want %q", got, wantExt)
	}
}
`
	probePath := filepath.Join(work, "internal", "testpool", "d0817_ac3_probe_test.go")
	if err := os.WriteFile(probePath, []byte(probe), 0o644); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	env := append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	code, out, errOut := runCmd(t, work, env, "go", "test", "-count=1", "-v", "-timeout", "120s", "-run", "^TestD0817AC3Probe$", "./internal/testpool")
	if code != 0 || !strings.Contains(out, "--- PASS: TestD0817AC3Probe") {
		t.Fatalf("AC3 testpool probe failed (code=%d):\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}
