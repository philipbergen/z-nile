--!strict
-- c0521 AC1: z-nile/go/internal/cmd/run implements the bounded runner on c0520's proc and fsx packages
-- with parity to bounded.pl, cpu.sh, and measure.pl.
-- Requires only @lune/* and @tests/lib/* (c0460). Fixtures live under .cache/c0521-run-cmd.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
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

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local RUN_ACCEPTANCE_GO = [==[
package run_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	cmdrun "znile/internal/cmd/run"
	"znile/internal/proc"
)

func TestC0521RunParseAndUsage(t *testing.T) {
	p, err := cmdrun.ParseArgs([]string{"--time", "30", "--cpu", "10", "--report", "/tmp/r.txt", "--", "echo", "-n", "hi"})
	if err != nil {
		t.Fatalf("ParseArgs valid: %v", err)
	}
	if p.TimeSec != 30 || p.CPUSec != 10 || p.ReportPath != "/tmp/r.txt" || strings.Join(p.Command, " ") != "echo -n hi" {
		t.Fatalf("ParseArgs = %+v", p)
	}

	// Default --time=60 and --cpu defaults to --time
	pDef, err := cmdrun.ParseArgs([]string{"--time", "9", "--", "true"})
	if err != nil || pDef.TimeSec != 9 || pDef.CPUSec != 9 {
		t.Fatalf("default cpu = %+v, err=%v", pDef, err)
	}
	pMax, err := cmdrun.ParseArgs([]string{"--time", "129600", "--cpu", "3600", "--", "true"})
	if err != nil || pMax.TimeSec != 129600 || pMax.CPUSec != 3600 {
		t.Fatalf("max limits = %+v, err=%v", pMax, err)
	}

	badCases := []struct {
		args []string
		want string
	}{
		{[]string{"--time", "0", "--", "true"}, "--time must be 1..129600"},
		{[]string{"--time", "129601", "--", "true"}, "--time must be 1..129600"},
		{[]string{"--time", "abc", "--", "true"}, "--time needs a whole number"},
		{[]string{"--cpu", "0", "--", "true"}, "--cpu must be 1..3600"},
		{[]string{"--cpu", "3601", "--", "true"}, "--cpu must be 1..3600"},
		{[]string{"--time", "5"}, "no command given"},
		{[]string{"--time", "5", "--time", "6", "--", "true"}, "--time given twice"},
		{[]string{"--cpu", "5", "--cpu", "6", "--", "true"}, "--cpu given twice"},
		{[]string{"--report", ""}, "--report needs a path"},
		{[]string{"--report", "a", "--report", "b", "--", "true"}, "--report given twice"},
		{[]string{"--forever", "--", "true"}, "unknown option --forever"},
	}
	for _, tc := range badCases {
		var errBuf bytes.Buffer
		code := cmdrun.Run(context.Background(), tc.args, cmdrun.Options{Stderr: &errBuf})
		if code != cmdrun.ExitUsage {
			t.Fatalf("args %v: exit %d, want 2 (stderr=%q)", tc.args, code, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), tc.want) || !strings.Contains(errBuf.String(), "usage: ./zn run") {
			t.Fatalf("args %v: stderr %q missing %q or usage", tc.args, errBuf.String(), tc.want)
		}
	}
}

func TestC0521RunCPUAndClassify(t *testing.T) {
	eff, warn := cmdrun.EffectiveCPU(50, 20, true)
	if eff != 20 || !strings.Contains(warn, "caller's CPU limit of 20 s is lower than --cpu 50") {
		t.Fatalf("EffectiveCPU lower = (%d, %q)", eff, warn)
	}
	eff2, warn2 := cmdrun.EffectiveCPU(5, 20, true)
	if eff2 != 5 || warn2 != "" {
		t.Fatalf("EffectiveCPU tighter = (%d, %q)", eff2, warn2)
	}
	eff3, warn3 := cmdrun.EffectiveCPU(10, 0, false)
	if eff3 != 10 || warn3 != "" {
		t.Fatalf("EffectiveCPU unlimited = (%d, %q)", eff3, warn3)
	}

	// Exit 1 or 152 (SIGXCPU) at >= 90% CPU -> 125
	for _, ec := range []int{1, 128 + int(syscall.SIGXCPU)} {
		cl := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command: "spin", ExitCode: ec, TimeSec: 60, EffectiveCPU: 2, CPUSeconds: 1.9,
		})
		if cl.ExitCode != cmdrun.ExitCPULimit || !strings.Contains(cl.Stderr, "stopped at the CPU limit (--cpu 2 s") {
			t.Fatalf("ClassifyExit(%d) = %+v", ec, cl)
		}
		// Below 90% keeps own exit code
		clLow := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
			Command: "spin", ExitCode: ec, TimeSec: 60, EffectiveCPU: 2, CPUSeconds: 1.0,
		})
		if clLow.ExitCode != ec || clLow.Stderr != "" {
			t.Fatalf("ClassifyExit low(%d) = %+v", ec, clLow)
		}
	}
	// Non-1/non-152 exit near CPU limit keeps own status with note
	clNote := cmdrun.ClassifyExit(cmdrun.ClassifyInput{
		Command: "spin", ExitCode: 3, TimeSec: 60, EffectiveCPU: 5, CPUSeconds: 4.8,
	})
	if clNote.ExitCode != 3 || !strings.Contains(clNote.Stderr, "note: the command and its children used") {
		t.Fatalf("ClassifyExit note = %+v", clNote)
	}
	// Wall timeout -> 124, StarterGone -> 123, Signalled -> 128+sig
	clTO := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sleep", TimedOut: true, TimeSec: 12})
	if clTO.ExitCode != cmdrun.ExitTimeout || !strings.Contains(clTO.Stderr, "wall-clock limit (--time 12 s)") {
		t.Fatalf("ClassifyExit timeout = %+v", clTO)
	}
	clSG := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sleep", StarterGone: true})
	if clSG.ExitCode != cmdrun.ExitStarterGone || !strings.Contains(clSG.Stderr, "process that started it is gone") {
		t.Fatalf("ClassifyExit starter-gone = %+v", clSG)
	}
	clSig := cmdrun.ClassifyExit(cmdrun.ClassifyInput{Command: "sleep", Signalled: int(syscall.SIGTERM)})
	if clSig.ExitCode != 143 {
		t.Fatalf("ClassifyExit signal = %+v", clSig)
	}
}

func TestC0521RunLiveExecutionReportAndMeasure(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "report.txt")
	// Replace symlink without following it (fsx.ReplaceFile)
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, reportPath); err != nil {
		t.Fatal(err)
	}
	// 1. Hostile ambient ZN_TOP and ZN_MEASURE_* are unconditionally reset to GitTop and run/other/run (F1)
	var out, errBuf bytes.Buffer
	code := cmdrun.Run(context.Background(), []string{
		"--time", "20", "--cpu", "7", "--report", reportPath, "--",
		"sh", "-c", `echo "dl=$ZN_BOUNDED_DEADLINE cpu=$(ulimit -t) top=$ZN_TOP kind=$ZN_MEASURE_KIND"; echo errline >&2; exit 7`,
	}, cmdrun.Options{
		Dir: dir,
		Env: []string{
			"PATH=" + os.Getenv("PATH"),
			"ZN_TOP=/outer/repo",
			"ZN_MEASURED=",
			"ZN_MEASURE_BUFFER=1",
			"ZN_MEASURE_KIND=test",
			"ZN_MEASURE_PHASE=test",
			"ZN_MEASURE_SUBJECT=1 spec",
			"ZN_MEASURE_ID=c0521",
			"ZN_MEASURE_BRANCH=outer",
			"ZN_MEASURE_HEAD=deadbeef",
		},
		Stdout: &out,
		Stderr: &errBuf,
		GitTop: func(string, []string) (string, string, string, bool) {
			return dir, "prep", "abc123", true
		},
	})
	if code != 7 {
		t.Fatalf("code = %d, want 7 (stdout=%q stderr=%q)", code, out.String(), errBuf.String())
	}
	if errBuf.String() != "errline\n" {
		t.Fatalf("stderr = %q", errBuf.String())
	}
	if !regexp.MustCompile(`^dl=\d{10} cpu=7 top=` + regexp.QuoteMeta(dir) + ` kind=run\n$`).MatchString(out.String()) {
		t.Fatalf("stdout = %q (expected reset ZN_TOP=%q and ZN_MEASURE_KIND=run)", out.String(), dir)
	}
	// Report replaced symlink atomically; victim untouched
	vBytes, _ := os.ReadFile(victim)
	if string(vBytes) != "untouched" {
		t.Fatalf("symlink victim modified: %q", string(vBytes))
	}
	rBytes, err := os.ReadFile(reportPath)
	if err != nil || !regexp.MustCompile(`^wall=\d+\.\d{3} cpu=\d+\.\d{3}\n$`).MatchString(string(rBytes)) {
		t.Fatalf("report = %q, err=%v", string(rBytes), err)
	}
	// Measure buffer appended 14-column TSV row under dir (not /outer/repo) with reset run/other/run
	mBytes, err := os.ReadFile(filepath.Join(dir, ".cache", "measure.tsv"))
	if err != nil {
		t.Fatalf("measure.tsv missing: %v", err)
	}
	fields := strings.Split(strings.TrimSuffix(string(mBytes), "\n"), "\t")
	if len(fields) != 14 {
		t.Fatalf("measure.tsv fields = %d (%q), want 14", len(fields), string(mBytes))
	}
	if fields[1] != "run" || fields[2] != "other" || fields[3] != "run" || fields[10] != "tokens,ai" || fields[11] != "c0521" || fields[12] != "prep" || fields[13] != "abc123" {
		t.Fatalf("unexpected measure.tsv row: %v", fields)
	}

	// 1b. Outside any git repo (GitTop ok=false) with hostile ZN_MEASURE_BUFFER=1: strips buffer and creates no measure.tsv (F1)
	noGitDir := t.TempDir()
	var noGitOut bytes.Buffer
	codeNG := cmdrun.Run(context.Background(), []string{
		"--time", "10", "--", "sh", "-c", `printf 'buf=%s' "$ZN_MEASURE_BUFFER"`,
	}, cmdrun.Options{
		Dir: noGitDir,
		Env: []string{
			"PATH=" + os.Getenv("PATH"),
			"ZN_TOP=/outer/repo",
			"ZN_MEASURED=",
			"ZN_MEASURE_BUFFER=1",
		},
		Stdout: &noGitOut,
		GitTop: func(string, []string) (string, string, string, bool) {
			return "", "", "", false
		},
	})
	if codeNG != 0 || noGitOut.String() != "buf=" {
		t.Fatalf("no-git run = (%d, %q), want (0, \"buf=\")", codeNG, noGitOut.String())
	}
	if _, statErr := os.Stat(filepath.Join(noGitDir, ".cache", "measure.tsv")); !os.IsNotExist(statErr) {
		t.Fatalf("no-git run unexpectedly created measure.tsv (err=%v)", statErr)
	}

	// 1c. Direct-exec branch (effective >= inherited) with missing binary exits 127 naming error (F4)
	var missErr bytes.Buffer
	codeMiss := cmdrun.Run(context.Background(), []string{
		"--time", "20", "--cpu", "20", "--", "no-such-binary-c0521-xyz",
	}, cmdrun.Options{
		Dir:         dir,
		Env:         []string{"PATH=" + os.Getenv("PATH"), "ZN_MEASURED=1"},
		Stderr:      &missErr,
		GetCPULimit: func() (uint64, bool) { return 20, true },
	})
	if codeMiss != 127 || strings.TrimSpace(missErr.String()) == "" {
		t.Fatalf("direct-exec missing binary = (%d, %q), want exit 127 with stderr", codeMiss, missErr.String())
	}

	// Wall-clock timeout with grandchild reaped via proc.RunBounded -> exit 124
	pidFile := filepath.Join(dir, "gc.pid")
	var toErr bytes.Buffer
	codeTO := cmdrun.Run(context.Background(), []string{
		"--time", "1", "--", "sh", "-c", `trap '' TERM; sleep 30 & echo $! > "$1"; wait`, "sh", pidFile,
	}, cmdrun.Options{
		Dir:    dir,
		Env:    []string{"PATH=" + os.Getenv("PATH"), "ZN_MEASURED=1"},
		Stderr: &toErr,
		Grace:  250 * time.Millisecond,
	})
	if codeTO != cmdrun.ExitTimeout || !strings.Contains(toErr.String(), "wall-clock limit (--time 1 s)") {
		t.Fatalf("timeout = %d, stderr=%q", codeTO, toErr.String())
	}
	if b, rerr := os.ReadFile(pidFile); rerr == nil {
		if gpid, perr := strconv.Atoi(strings.TrimSpace(string(b))); perr == nil && gpid > 0 {
			time.Sleep(50 * time.Millisecond)
			if syscall.Kill(gpid, 0) == nil {
				_ = syscall.Kill(gpid, syscall.SIGKILL)
				t.Fatalf("grandchild %d survived timeout", gpid)
			}
		}
	}

	// Signal forwarding -> 128+SIGTERM
	sigCh := make(chan os.Signal, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		sigCh <- syscall.SIGTERM
	}()
	codeSig := cmdrun.Run(context.Background(), []string{"--time", "10", "--", "sleep", "30"}, cmdrun.Options{
		Dir:     dir,
		Env:     []string{"PATH=" + os.Getenv("PATH"), "ZN_MEASURED=1"},
		Grace:   200 * time.Millisecond,
		Signals: sigCh,
	})
	if codeSig != 128+int(syscall.SIGTERM) {
		t.Fatalf("signal exit = %d, want 143", codeSig)
	}

	// StarterGone injected via Runner -> exit 123
	var sgErr bytes.Buffer
	codeSG := cmdrun.Run(context.Background(), []string{"--time", "10", "--", "true"}, cmdrun.Options{
		Env:    []string{"ZN_MEASURED=1"},
		Stderr: &sgErr,
		Runner: func(context.Context, string, []string, proc.RunOptions) (proc.RunResult, error) {
			return proc.RunResult{ExitCode: proc.ExitStarterGone, StarterGone: true}, nil
		},
	})
	if codeSG != cmdrun.ExitStarterGone || !strings.Contains(sgErr.String(), "process that started it is gone") {
		t.Fatalf("starter-gone = %d, stderr=%q", codeSG, sgErr.String())
	}
}
]==]

return t.spec("c0521 AC1 Go internal/cmd/run", function(it)
	it(
		"z-nile/go/internal/cmd/run passes unit tests and black-box bounded runner, CPU limit, timeout, report, and measure buffer parity checks",
		function()
			local top = checkout()
			local pkgDir = `{top}/z-nile/go/internal/cmd/run`
			t.expect(fs.isDir(pkgDir)).toBe(true)

			local hasTest = false
			for _, name in fs.readDir(pkgDir) do
				if string.match(name, "_test%.go$") then
					hasTest = true
					break
				end
			end
			t.expect(hasTest).toBe(true)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0521-run-cmd`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			local env = goEnv(base)
			local own = runGoTest(godir, env, { "-v", "-count=1", "./internal/cmd/run" })
			if not own.ok then
				error(`internal/cmd/run unit tests failed:\n{own.stdout}\n{own.stderr}`, 2)
			end
			t.expect(string.find(own.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			fs.writeFile(`{godir}/internal/cmd/run/c0521_acceptance_test.go`, RUN_ACCEPTANCE_GO)
			local acc =
				runGoTest(godir, env, { "-v", "-count=1", "-run", "^TestC0521", "./internal/cmd/run" })
			if not acc.ok then
				error(`internal/cmd/run acceptance failed:\n{acc.stdout}\n{acc.stderr}`, 2)
			end
			t.expect(string.find(acc.stdout, "--- PASS: TestC0521RunParseAndUsage ", 1, true) ~= nil)
				.toBe(true)
			t.expect(string.find(acc.stdout, "--- PASS: TestC0521RunCPUAndClassify ", 1, true) ~= nil)
				.toBe(true)
			t.expect(
				string.find(acc.stdout, "--- PASS: TestC0521RunLiveExecutionReportAndMeasure ", 1, true)
					~= nil
			)
				.toBe(true)
		end
	)
end)
