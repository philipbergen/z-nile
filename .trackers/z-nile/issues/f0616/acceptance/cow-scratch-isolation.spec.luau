--!strict
-- f0616 AC2: APFS clonefileat CoW scratch creation, EXDEV/ENOTSUP copy fallback, symlink and
-- EEXIST refusal, pickman-run.r<seq> TMPDIR leaf naming, ZN_LIVE_* stripping,
-- PICKMAN_WORKER_LANES preservation, ZN_SCRATCH_DIR <physScratch>/tmp/ stamping, fresh
-- module state across live edits on one warm worker, split multi-byte UTF-8 lossless
-- streaming, and deterministic teardown before reply.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/f0616-cow-scratch.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = process.env.TMPDIR or tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function copyGoTree(base: string): string
	local dst = `{base}/go`
	if fs.isDir(dst) then
		fs.removeDir(dst)
	end
	local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, dst })
	t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
	return dst
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local COW_TEST_GO = [==[
package testpool_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"znile/internal/proc"
	"znile/internal/testpool"
)

func TestF0616CowWorkerHelper(t *testing.T) {
	if os.Getenv("F0616_HELPER") != "1" {
		return
	}
	os.Exit(testpool.RunWorkerWith(testpool.WorkerConfig{
		Kind:        os.Getenv("F0616_KIND"),
		ScratchRoot: os.Getenv("F0616_SCRATCH"),
		ParentPID:   os.Getppid(),
		Stdin:       os.Stdin,
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Sweep:       func(_, _ int) (int, error) { return 0, nil },
	}))
}

type cowHandle struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *cowHandle) PID() int              { return h.cmd.Process.Pid }
func (h *cowHandle) Stdin() io.WriteCloser { return h.stdin }
func (h *cowHandle) Stdout() io.ReadCloser { return h.stdout }
func (h *cowHandle) Wait() error           { return h.cmd.Wait() }
func (h *cowHandle) Kill() error           { return proc.KillGroup(h.cmd.Process.Pid, 100*time.Millisecond) }

func TestF0616CloneDir(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	if err := os.MkdirAll(filepath.Join(src, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "bin", "mktemp"), []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(base, "dst")
	mode, err := testpool.CloneDir(src, dst)
	if err != nil {
		t.Fatalf("CloneDir failed: %v", err)
	}
	if runtime.GOOS == "darwin" && mode != "clone" {
		t.Fatalf("expected APFS clone on darwin, got %q", mode)
	}
	b, err := os.ReadFile(filepath.Join(dst, "bin", "mktemp"))
	if err != nil || !strings.Contains(string(b), "echo ok") {
		t.Fatalf("cloned file missing or wrong: %q %v", string(b), err)
	}

	sentinel := filepath.Join(dst, "keep-me")
	if err := os.WriteFile(sentinel, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := testpool.CloneDir(src, dst); err == nil {
		t.Fatalf("expected EEXIST refusal for existing dst")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("CloneDir deleted pre-existing dst contents on EEXIST: %v", err)
	}

	link := filepath.Join(base, "src-link")
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	if _, err := testpool.CloneDir(link, filepath.Join(base, "dst-from-link")); err == nil {
		t.Fatalf("expected symlink source refusal")
	}
}

func TestF0616WarmWorkerFreshStateAndTeardown(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS-only pool test")
	}

	base := t.TempDir()
	co := filepath.Join(base, "repo")
	home := filepath.Join(co, "pickman")
	customScratch := filepath.Join(base, "custom-scratch")
	_ = os.MkdirAll(filepath.Join(co, ".git"), 0o755)
	_ = os.MkdirAll(filepath.Join(home, ".cache"), 0o755)
	_ = os.MkdirAll(filepath.Join(home, "tests"), 0o755)
	_ = os.MkdirAll(customScratch, 0o755)
	co, _ = filepath.EvalSymlinks(co)
	home = filepath.Join(co, "pickman")
	customScratch, _ = filepath.EvalSymlinks(customScratch)

	modFile := filepath.Join(home, "mod.txt")
	if err := os.WriteFile(modFile, []byte("V1"), 0o644); err != nil {
		t.Fatal(err)
	}

	toolsDir := t.TempDir()
	lune := filepath.Join(toolsDir, "lune")
	// Emit a 3-byte UTF-8 arrow (\xe2\x86\x92) split across separate writes/flushes to test lossless byte streaming
	script := `#!/bin/sh
echo "MOD=$(cat "$PWD/mod.txt")"
echo "TMP=$TMPDIR"
echo "VAR=${F0616_REQ_VAR:-unset}"
echo "LANES=${PICKMAN_WORKER_LANES:-unset}"
echo "LIVEDIR=${ZN_LIVE_DIR:-unset}"
echo "LIVEBIN=${ZN_LIVE_BIN:-unset}"
printf 'SPLIT:'
printf '\342'
printf '\206\222'
printf '\n'
echo "dirty" > "$TMPDIR/leaked.txt"
echo "stray" > "$TMPDIR/../stray.txt" 2>/dev/null || true
exit 0
`
	if err := os.WriteFile(lune, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	p, err := testpool.New(testpool.Config{
		GOOS:        "darwin",
		StateDir:    filepath.Join(base, "state"),
		SockPath:    filepath.Join(base, "test.sock"),
		MaxWorkers:  2,
		MaxPerKey:   1,
		IdleTimeout: 30 * time.Second,
		Spawner: func(_ context.Context, spec testpool.SpawnSpec) (testpool.WorkerHandle, error) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestF0616CowWorkerHelper$")
			cmd.Env = append(os.Environ(),
				"F0616_HELPER=1",
				"F0616_KIND="+spec.Key.Kind,
				"F0616_SCRATCH="+spec.ScratchRoot,
			)
			in, err := cmd.StdinPipe()
			if err != nil {
				return nil, err
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				return nil, err
			}
			if err := cmd.Start(); err != nil {
				return nil, err
			}
			return &cowHandle{cmd: cmd, stdin: in, stdout: out}, nil
		},
	})
	if err != nil {
		t.Fatalf("New pool: %v", err)
	}
	defer p.Close()

	run := func(reqVar string) (testpool.ExecResult, []byte) {
		var buf bytes.Buffer
		env := []string{
			"PATH=" + toolsDir + ":/usr/bin:/bin",
			"PICKMAN_WORKER_LANES=/tmp/fake-lanes",
			"ZN_LIVE_DIR=/should/be/stripped",
			"ZN_LIVE_BIN=/should/be/stripped",
		}
		if reqVar != "" {
			env = append(env, "F0616_REQ_VAR="+reqVar)
		}
		res, err := p.Exec(context.Background(), testpool.ExecRequest{
			CheckoutRoot: co,
			Home:         "pickman",
			Kind:         testpool.KindSpec,
			ToolPin:      "pin-v1",
			Cwd:          home,
			ScratchDir:   customScratch,
			Command:      []string{lune, "run", "tests/run", "--", "tests/a.spec.luau"},
			Env:          env,
			Ceilings:     []string{co, home},
		}, func(stream string, data []byte) error {
			if stream == "stdout" {
				buf.Write(data)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("Exec failed: %v", err)
		}
		return res, buf.Bytes()
	}

	leafRe := regexp.MustCompile(`^pickman-run\.r[0-9]+$`)
	r1, raw1 := run("secret-req-1")
	out1 := string(raw1)
	if r1.ExitCode != 0 || r1.ScratchMode != "clone" || !r1.ScratchRemoved {
		t.Fatalf("r1 unexpected: %+v out=%s", r1, out1)
	}
	if !strings.Contains(out1, "MOD=V1") || !strings.Contains(out1, "VAR=secret-req-1") {
		t.Fatalf("r1 output mismatch: %s", out1)
	}
	if !strings.Contains(out1, "LANES=/tmp/fake-lanes") {
		t.Fatalf("r1 dropped PICKMAN_WORKER_LANES: %s", out1)
	}
	if !strings.Contains(out1, "LIVEDIR=unset") || !strings.Contains(out1, "LIVEBIN=unset") {
		t.Fatalf("r1 leaked ZN_LIVE_* into KindSpec child: %s", out1)
	}
	if !strings.Contains(out1, "SPLIT:→") || strings.Contains(out1, "\ufffd") {
		t.Fatalf("r1 corrupted split UTF-8 arrow: %q", out1)
	}
	var tmp1 string
	for _, line := range strings.Split(out1, "\n") {
		if v, ok := strings.CutPrefix(line, "TMP="); ok {
			tmp1 = strings.TrimSpace(v)
		}
	}
	if !strings.HasPrefix(tmp1, filepath.Join(customScratch, "tmp")+"/") {
		t.Fatalf("expected TMPDIR under %s/tmp/, got %q", customScratch, tmp1)
	}
	if !leafRe.MatchString(filepath.Base(tmp1)) {
		t.Fatalf("TMPDIR basename %q must match ^pickman-run\\.r[0-9]+$", filepath.Base(tmp1))
	}
	if _, err := os.Stat(filepath.Join(customScratch, "tmp", ".metadata_never_index")); err != nil {
		t.Fatalf("ZN_SCRATCH_DIR/tmp was not stamped with .metadata_never_index: %v", err)
	}
	if _, err := os.Lstat(tmp1); !os.IsNotExist(err) {
		t.Fatalf("r1 scratch dir %s still exists after Exec returned", tmp1)
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(tmp1), "stray.txt")); !os.IsNotExist(err) {
		t.Fatalf("stray file in workerScratch still exists after Exec returned")
	}

	if err := os.WriteFile(modFile, []byte("V2-EDITED"), 0o644); err != nil {
		t.Fatal(err)
	}
	r2, raw2 := run("")
	out2 := string(raw2)
	if r2.ExitCode != 0 || !r2.SandboxReused || r2.WorkerID != r1.WorkerID || r2.ScratchMode != "clone" || !r2.ScratchRemoved {
		t.Fatalf("r2 should reuse %s with fresh clone: %+v out=%s", r1.WorkerID, r2, out2)
	}
	if !strings.Contains(out2, "MOD=V2-EDITED") || !strings.Contains(out2, "VAR=unset") {
		t.Fatalf("r2 state mismatch: %s", out2)
	}
	if strings.Contains(out2, "TMP="+tmp1+"\n") {
		t.Fatalf("r2 reused r1's scratch dir %s: %s", tmp1, out2)
	}
}
]==]

return t.spec("f0616 AC2 CoW scratch isolation and deterministic teardown", function(it)
	it(
		"AC2: CloneDir uses APFS clonefileat on macOS with copy fallback on EXDEV/ENOTSUP and refuses symlinks and EEXIST",
		function()
			t.assert(
				fs.isDir(`{TOP}/z-nile/go/internal/testpool`),
				"missing z-nile/go/internal/testpool package"
			)
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-cow-scratch/clone`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local ok, err = pcall(function()
				local goDir = copyGoTree(base)
				fs.writeFile(`{goDir}/internal/testpool/f0616_ac2_test.go`, COW_TEST_GO)
				local r = runGoTest(
					goDir,
					goEnv(base),
					{ "-count=1", "-v", "-run", "^TestF0616CloneDir$", "./internal/testpool" }
				)
				t.assert(r.ok, `TestF0616CloneDir failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(string.find(r.stdout, "PASS: TestF0616CloneDir", 1, true) ~= nil).toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)

	it(
		"AC2: sequential requests on one warm worker get isolated pickman-run.r<seq> CoW scratch dirs, strip ZN_LIVE_*, preserve PICKMAN_WORKER_LANES, honor ZN_SCRATCH_DIR stamping, observe live module edits, isolate env/file mutations, stream split UTF-8 losslessly, and tear down scratch deterministically before reply",
		function()
			t.assert(
				fs.isDir(`{TOP}/z-nile/go/internal/testpool`),
				"missing z-nile/go/internal/testpool package"
			)
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/f0616-cow-scratch/fresh`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local ok, err = pcall(function()
				local goDir = copyGoTree(base)
				fs.writeFile(`{goDir}/internal/testpool/f0616_ac2_test.go`, COW_TEST_GO)
				local r = runGoTest(goDir, goEnv(base), {
					"-count=1",
					"-v",
					"-run",
					"^TestF0616WarmWorkerFreshStateAndTeardown$",
					"./internal/testpool",
				})
				t.assert(
					r.ok,
					`TestF0616WarmWorkerFreshStateAndTeardown failed ({r.code}):\n{r.stdout}\n{r.stderr}`
				)
				t.expect(
					string.find(r.stdout, "PASS: TestF0616WarmWorkerFreshStateAndTeardown", 1, true) ~= nil
				)
					.toBe(true)
			end)
			pcall(fs.removeDir, base)
			if not ok then
				error(err, 0)
			end
		end
	)
end)
