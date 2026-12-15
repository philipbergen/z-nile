--!strict
-- d0603 AC3: sequestered Go behavioral probe over z-nile/go/internal/proc verifies <=1/<=0
-- ErrInvalidTarget refusals with 0 SignalFunc calls, KillGroup grace/ESRCH, StopOwnGroupWith,
-- lifeline exit-2 guards, Inspect/IsStopped, and ParseLinuxProcStat; and bounded.go, lunepin.go,
-- cmd/zn/main.go, internal/host/front.go, and cmd/zn/front_round{5,6}_test.go route through proc.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function homeDir(): string
	return fixture.physical(".") :: string
end

local function fresh(dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function goEnv(base: string): { [string]: string }
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	local fhome = `{base}/home`
	fs.writeDir(fhome)
	fs.writeFile(`{fhome}/.gitconfig`, "[user]\n\tname = d0603\n\temail = d0603@example.invalid\n")
	local cache = `{base}/go-cache`
	fs.writeDir(cache)
	env.HOME = fhome
	env.GOCACHE = `{cache}/go-build`
	env.GOPATH = `{cache}/gopath`
	env.GOFLAGS = "-modcacherw"
	env.GOTOOLCHAIN = "local"
	env.GOTELEMETRY = "off"
	env.GIT_OPTIONAL_LOCKS = "0"
	env.XDG_CACHE_HOME = ""
	env.ZN_CACHE = ""
	env.ZN_TOP = ""
	env.ZN_CWD = ""
	env.ZN_LIVE = ""
	return env
end

local SEQUESTERED_GO_TEST = [[package proc_test

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"znile/internal/proc"
)

func TestD0603Acceptance(t *testing.T) {
	type call struct {
		target int
		sig    syscall.Signal
	}
	var calls []call
	rec := func(target int, sig syscall.Signal) error {
		calls = append(calls, call{target, sig})
		return nil
	}

	// 1. <=1 targets refused with ErrInvalidTarget and 0 SignalFunc calls
	for _, bad := range []int{1, 0, -1, -42} {
		calls = nil
		if err := proc.SignalPIDWith(rec, bad, syscall.SIGTERM); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("SignalPIDWith(%d): err=%v calls=%v", bad, err, calls)
		}
		if err := proc.SignalGroupWith(rec, bad, syscall.SIGTERM); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("SignalGroupWith(%d): err=%v calls=%v", bad, err, calls)
		}
		if err := proc.KillGroupWith(rec, bad, time.Millisecond); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("KillGroupWith(%d): err=%v calls=%v", bad, err, calls)
		}
		if err := proc.ProbeGroupWith(rec, bad); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("ProbeGroupWith(%d): err=%v calls=%v", bad, err, calls)
		}
	}

	// 2. Positive >1 targets invoke SignalFunc with expected sign
	calls = nil
	if err := proc.SignalPIDWith(rec, 4242, syscall.SIGTERM); err != nil || len(calls) != 1 || calls[0] != (call{4242, syscall.SIGTERM}) {
		t.Fatalf("SignalPIDWith(4242): err=%v calls=%v", err, calls)
	}
	calls = nil
	if err := proc.SignalGroupWith(rec, 4242, syscall.SIGTERM); err != nil || len(calls) != 1 || calls[0] != (call{-4242, syscall.SIGTERM}) {
		t.Fatalf("SignalGroupWith(4242): err=%v calls=%v", err, calls)
	}
	calls = nil
	if err := proc.ProbeGroupWith(rec, 4242); err != nil || len(calls) != 1 || calls[0] != (call{-4242, 0}) {
		t.Fatalf("ProbeGroupWith(4242): err=%v calls=%v", err, calls)
	}

	// 3. ProbePIDWith refuses <=0, accepts 1 with signal 0
	for _, bad := range []int{0, -1, -7} {
		calls = nil
		if err := proc.ProbePIDWith(rec, bad); !errors.Is(err, proc.ErrInvalidTarget) || len(calls) != 0 {
			t.Fatalf("ProbePIDWith(%d): err=%v calls=%v", bad, err, calls)
		}
	}
	calls = nil
	if err := proc.ProbePIDWith(rec, 1); err != nil || len(calls) != 1 || calls[0] != (call{1, 0}) {
		t.Fatalf("ProbePIDWith(1): err=%v calls=%v", err, calls)
	}

	// 4. KillGroupWith ESRCH short-circuit & grace default (<=0)
	calls = nil
	esrchRec := func(target int, sig syscall.Signal) error {
		calls = append(calls, call{target, sig})
		return syscall.ESRCH
	}
	if err := proc.KillGroupWith(esrchRec, 4242, 0); err != nil || len(calls) != 1 || calls[0] != (call{-4242, syscall.SIGTERM}) {
		t.Fatalf("KillGroupWith ESRCH: err=%v calls=%v", err, calls)
	}

	// 5. StopOwnGroupWith delivers (0, SIGSTOP) to injected fn
	calls = nil
	if err := proc.StopOwnGroupWith(rec); err != nil || len(calls) != 1 || calls[0] != (call{0, syscall.SIGSTOP}) {
		t.Fatalf("StopOwnGroupWith: err=%v calls=%v", err, calls)
	}

	// 6. BoundedLifelineScript refuses invalid/$1<=1 with exit 2 before kill
	script := proc.BoundedLifelineScript()
	for _, badArg := range []string{"", "abc", "0", "1", "-1"} {
		cmd := exec.Command("/bin/sh", "-c", script, "sh", badArg, "0.01")
		err := cmd.Run()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 2 {
			t.Fatalf("BoundedLifelineScript(%q): err=%v, want exit 2", badArg, err)
		}
	}

	// 7. EngineLifelineScript & ChildLifelineScript guard pg=$$ and never use kill ... 0
	for name, s := range map[string]string{
		"engine(tty)":   proc.EngineLifelineScript(false),
		"engine(notty)": proc.EngineLifelineScript(true),
		"child":         proc.ChildLifelineScript(),
	} {
		if !strings.Contains(s, "pg=$$") || !strings.Contains(s, "-gt 1") {
			t.Fatalf("%s missing pg=$$ / -gt 1 guard: %q", name, s)
		}
		if strings.Contains(s, "kill -KILL 0") || strings.Contains(s, "kill -9 0") {
			t.Fatalf("%s still contains group-0 kill: %q", name, s)
		}
	}

	// 8. Inspect & IsStopped work inside the sandbox without /bin/ps
	info, ok := proc.Inspect(os.Getpid())
	if !ok || info.PGID <= 1 || info.Stopped {
		t.Fatalf("Inspect(self): ok=%v info=%+v", ok, info)
	}
	sleeper := exec.Command("/bin/sleep", "30")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = proc.SignalPID(sleeper.Process.Pid, syscall.SIGCONT)
		_ = proc.SignalPID(sleeper.Process.Pid, syscall.SIGKILL)
		_ = sleeper.Wait()
	}()
	if err := proc.SignalPID(sleeper.Process.Pid, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	stopped := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if proc.IsStopped(sleeper.Process.Pid) {
			stopped = true
			break
		}
	}
	if !stopped {
		t.Fatal("IsStopped never reported true for SIGSTOPped child")
	}
	if err := proc.SignalPID(sleeper.Process.Pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	resumed := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if !proc.IsStopped(sleeper.Process.Pid) {
			resumed = true
			break
		}
	}
	if !resumed {
		t.Fatal("IsStopped stayed true after SIGCONT")
	}

	// 9. ParseLinuxProcStat handles hostile comm with spaces and ')'
	li, lok := proc.ParseLinuxProcStat("42 (my ) (cmd) T 1 42 42 0 99 0 0")
	if !lok || !li.Stopped || li.PGID != 42 || li.TPGID != 99 {
		t.Fatalf("ParseLinuxProcStat hostile comm: ok=%v info=%+v", lok, li)
	}
	li2, lok2 := proc.ParseLinuxProcStat("42 (sh) S 1 42 42 0 -1")
	if !lok2 || li2.Stopped || li2.PGID != 42 || li2.TPGID != -1 {
		t.Fatalf("ParseLinuxProcStat running: ok=%v info=%+v", lok2, li2)
	}
}
]]

return t.spec("d0603 AC3 canonical internal/proc signal guard", function(it)
	it(
		"sequestered Go behavioral probe proves <=1/<=0 refusals with 0 SignalFunc calls, KillGroup ESRCH/grace, StopOwnGroupWith, lifeline exit-2 guards, Inspect/IsStopped, and ParseLinuxProcStat",
		function()
			local signalPath = `{TOP}/z-nile/go/internal/proc/signal.go`
			t.assert(fs.isFile(signalPath), `missing {signalPath}`)

			local base = fresh(`{homeDir()}/.cache/d0603-proc`)
			local goDir = `{base}/go`
			fs.writeDir(`{goDir}/internal`)
			t.assert(
				process.exec("cp", { `{TOP}/z-nile/go/go.mod`, `{goDir}/go.mod` }).ok,
				"cp go.mod failed"
			)
			t.assert(
				process.exec("cp", { "-R", `{TOP}/z-nile/go/internal/proc`, `{goDir}/internal/proc` }).ok,
				"cp internal/proc failed"
			)
			fs.writeFile(`{goDir}/internal/proc/d0603_acceptance_test.go`, SEQUESTERED_GO_TEST)

			local env = goEnv(base)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-v",
				"-run",
				"^TestD0603Acceptance$",
				"./internal/proc",
			}, { cwd = goDir, env = env })
			t.assert(r.ok, `sequestered internal/proc test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			t.assert(
				has(r.stdout, "--- PASS: TestD0603Acceptance"),
				`TestD0603Acceptance did not pass:\n{r.stdout}`
			)
		end
	)

	it(
		"bounded.go, lunepin.go, cmd/zn/main.go, internal/host/front.go, and cmd/zn/front_round{5,6}_test.go route signals, lifelines, and process inspection through internal/proc",
		function()
			local bounded = fs.readFile(`{TOP}/z-nile/go/internal/proc/bounded.go`)
			t.expect(has(bounded, "syscall.Kill")).toBe(false)
			t.expect(has(bounded, "SignalGroupWith")).toBe(true)
			t.expect(has(bounded, "BoundedLifelineScript")).toBe(true)

			local lunepin = fs.readFile(`{TOP}/z-nile/go/internal/lunepin/lunepin.go`)
			t.expect(has(lunepin, "syscall.Kill")).toBe(false)
			t.expect(has(lunepin, "kill -9 0")).toBe(false)
			t.expect(has(lunepin, "proc.SignalGroup")).toBe(true)
			t.expect(has(lunepin, "proc.ChildLifelineScript")).toBe(true)

			local mainGo = fs.readFile(`{TOP}/z-nile/go/cmd/zn/main.go`)
			t.expect(has(mainGo, "syscall.Kill")).toBe(false)
			t.expect(has(mainGo, "kill -KILL 0")).toBe(false)
			t.expect(has(mainGo, "proc.StopOwnGroup")).toBe(true)
			t.expect(has(mainGo, "proc.SignalGroup")).toBe(true)
			t.expect(has(mainGo, "proc.ProbeGroup")).toBe(true)
			t.expect(has(mainGo, "proc.EngineLifelineScript")).toBe(true)

			local hostFront = fs.readFile(`{TOP}/z-nile/go/internal/host/front.go`)
			t.expect(has(hostFront, "proc.IsStopped")).toBe(true)
			t.expect(has(hostFront, '"/bin/ps"')).toBe(false)

			local round5 = fs.readFile(`{TOP}/z-nile/go/cmd/zn/front_round5_test.go`)
			t.expect(has(round5, 'exec.LookPath("ps")')).toBe(false)
			t.expect(has(round5, "ps -o tpgid=")).toBe(false)
			t.expect(has(round5, "proc.Inspect")).toBe(true)

			local round6 = fs.readFile(`{TOP}/z-nile/go/cmd/zn/front_round6_test.go`)
			t.expect(has(round6, 'needProgram(t, "ps"')).toBe(false)
			t.expect(has(round6, "ps -o pgid=")).toBe(false)
			t.expect(has(round6, "proc.Inspect")).toBe(true)
		end
	)
end)
