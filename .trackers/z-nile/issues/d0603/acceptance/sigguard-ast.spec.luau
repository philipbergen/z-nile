--!strict
-- d0603 AC4: static go/ast gate check (internal/sigguard + cmd/sigguard) passes over z-nile/go/
-- and rejects unguarded syscall.Kill, aliased/SYS_KILL/Syscall6/os.FindProcess/StopOwnGroup,
-- shell group-kills (literal, --, fmt.Sprintf, concat, exec.Command), and <=1 targets without
-- an injected recording SignalFunc (including R0286 modelstep, watchcmd_test, killPid, and
-- struct-slice tables) while accepting patched code and *Skill* identifiers.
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

return t.spec("d0603 AC4 static go/ast signal guard check", function(it)
	it("cmd/sigguard passes on repository z-nile/go and unit tests pass", function()
		t.assert(fs.isFile(`{TOP}/z-nile/go/cmd/sigguard/main.go`), "missing z-nile/go/cmd/sigguard/main.go")
		t.assert(
			fs.isFile(`{TOP}/z-nile/go/internal/sigguard/sigguard.go`),
			"missing z-nile/go/internal/sigguard/sigguard.go"
		)

		local base = fresh(`{homeDir()}/.cache/d0603-ast/repo`)
		local env = goEnv(base)

		local unit = process.exec("go", { "test", "-count=1", "-v", "./internal/sigguard" }, {
			cwd = `{TOP}/z-nile/go`,
			env = env,
		})
		t.assert(unit.ok, `go test ./internal/sigguard failed ({unit.code}):\n{unit.stdout}\n{unit.stderr}`)
		t.assert(has(unit.stdout, "--- PASS:"), `no passing test in internal/sigguard:\n{unit.stdout}`)

		local run = process.exec("go", { "run", "./cmd/sigguard", "." }, {
			cwd = `{TOP}/z-nile/go`,
			env = env,
		})
		t.assert(run.ok, `cmd/sigguard failed on z-nile/go ({run.code}):\n{run.stdout}\n{run.stderr}`)
	end)

	it(
		"cmd/sigguard rejects unguarded syscall.Kill, aliased/SYS_KILL/Syscall6/os.FindProcess/StopOwnGroup, shell group-kills (literal, --, fmt.Sprintf, concat, exec.Command), and <=1 targets without injected SignalFunc (including R0286 modelstep, watchcmd_test, killPid, and struct-slice tables) while accepting patched code and skill-named identifiers",
		function()
			local base = fresh(`{homeDir()}/.cache/d0603-ast/cases`)
			local env = goEnv(base)
			local bin = `{base}/sigguard`
			local build = process.exec("go", { "build", "-o", bin, "./cmd/sigguard" }, {
				cwd = `{TOP}/z-nile/go`,
				env = env,
			})
			t.assert(build.ok, `go build ./cmd/sigguard failed:\n{build.stdout}\n{build.stderr}`)

			local function runOn(name: string, rel: string, code: string)
				local dir = `{base}/fx-{name}`
				fs.writeDir(dir)
				local full = `{dir}/{rel}`
				local parent = string.match(full, "^(.*)/[^/]+$")
				if parent then
					fs.writeDir(parent)
				end
				fs.writeFile(full, code)
				return process.exec(bin, { dir }, { env = env })
			end

			local rejectCases: { { name: string, rel: string, code: string, rule: string } } = {
				{
					name = "watch-bad",
					rel = "internal/cmd/watchcmd/watchcmd_test.go",
					code = 'package watchcmd\nimport "syscall"\nfunc f(group int) { _ = syscall.Kill(-group, syscall.SIGKILL) }\n',
					rule = "unguarded-syscall-kill",
				},
				{
					name = "alias-syscall6",
					rel = "internal/foo/foo.go",
					code = 'package foo\nimport sc "syscall"\nvar fn = sc.Kill\nfunc g() { _, _, _ = sc.Syscall6(sc.SYS_KILL, 2, 15, 0, 0, 0, 0) }\n',
					rule = "unguarded-syscall-kill",
				},
				{
					name = "find-process",
					rel = "internal/foo/find.go",
					code = 'package foo\nimport "os"\nfunc g() { p, _ := os.FindProcess(-1); _ = p }\n',
					rule = "unguarded-syscall-kill",
				},
				{
					name = "process-literal",
					rel = "internal/foo/proclit.go",
					code = 'package foo\nimport "os"\nfunc g() { p := os.Process{Pid: -1}; _ = p }\n',
					rule = "unguarded-syscall-kill",
				},
				{
					name = "stop-own-group-test",
					rel = "internal/foo/stop_test.go",
					code = 'package foo\nimport "znile/internal/proc"\nfunc TestStop() { _ = proc.StopOwnGroup() }\n',
					rule = "unguarded-syscall-kill",
				},
				{
					name = "shell-bad",
					rel = "internal/modelstep/runner.go",
					code = 'package modelstep\nconst lifeline = `read -r _ <&3; kill -TERM -"$1" 2>/dev/null; kill -KILL -"$1" 2>/dev/null`\n',
					rule = "unguarded-shell-group-kill",
				},
				{
					name = "shell-dashdash",
					rel = "internal/foo/dashdash.go",
					code = 'package foo\nconst s = "kill -TERM -- -1"\n',
					rule = "unguarded-shell-group-kill",
				},
				{
					name = "shell-sprintf",
					rel = "internal/foo/sprintf.go",
					code = 'package foo\nimport "fmt"\nfunc g(pg int) string { return fmt.Sprintf("kill -TERM -%d", pg) }\n',
					rule = "unguarded-shell-group-kill",
				},
				{
					name = "shell-concat",
					rel = "internal/foo/concat.go",
					code = 'package foo\nimport "strconv"\nfunc g(pg int) string { return "kill -TERM -" + strconv.Itoa(pg) }\n',
					rule = "unguarded-shell-group-kill",
				},
				{
					name = "exec-kill-group",
					rel = "internal/foo/execkill.go",
					code = 'package foo\nimport "os/exec"\nfunc g() { _ = exec.Command("/bin/kill", "-TERM", "-1") }\n',
					rule = "unguarded-shell-group-kill",
				},
				{
					name = "zero-shell-bad",
					rel = "cmd/zn/x.go",
					code = "package main\nconst l = `{ read -r _ <&3; kill -KILL 0; } &`\n",
					rule = "unguarded-shell-group-kill",
				},
				{
					name = "modelstep-test-bad",
					rel = "internal/modelstep/modelstep_test.go",
					code = 'package modelstep\nimport "time"\nfunc TestDriveKillsGroup() { KillGroup(1, time.Millisecond); KillGroup(-1, time.Millisecond) }\n',
					rule = "unsafe-target-without-injected-signal",
				},
				{
					name = "lowercase-killpid",
					rel = "cmd/zn/bad_test.go",
					code = "package main\nfunc TestLower() { killPid(1) }\n",
					rule = "unsafe-target-without-injected-signal",
				},
				{
					name = "local-slice-loop",
					rel = "internal/modelstep/loop_test.go",
					code = 'package modelstep\nimport "time"\nfunc TestLoop() { cases := []int{1, 0, -1}; for _, pg := range cases { KillGroup(pg, time.Millisecond) } }\n',
					rule = "unsafe-target-without-injected-signal",
				},
				{
					name = "struct-slice-loop",
					rel = "internal/modelstep/struct_test.go",
					code = 'package modelstep\nimport "time"\nfunc TestTable() { for _, tc := range []struct{ pg int }{{pg: 1}, {pg: -1}} { KillGroup(tc.pg, time.Millisecond) } }\n',
					rule = "unsafe-target-without-injected-signal",
				},
				{
					name = "nil-fn-bad",
					rel = "internal/proc/bad_test.go",
					code = 'package proc_test\nimport ("syscall"; "znile/internal/proc")\nfunc TestBad() { _ = proc.SignalGroupWith(nil, 1, syscall.SIGTERM) }\n',
					rule = "nil-or-real-signal-fn",
				},
				{
					name = "stop-own-group-with-nil",
					rel = "internal/proc/stopnil_test.go",
					code = 'package proc_test\nimport "znile/internal/proc"\nfunc TestStopNil() { _ = proc.StopOwnGroupWith(nil) }\n',
					rule = "nil-or-real-signal-fn",
				},
			}

			for _, c in rejectCases do
				local r = runOn(c.name, c.rel, c.code)
				t.assert(not r.ok, `case {c.name} unexpectedly passed sigguard`)
				t.assert(
					has(r.stderr, c.rule),
					`case {c.name}: expected rule {c.rule}, got stderr:\n{r.stderr}`
				)
			end

			-- Patched code + skill-named identifiers must pass cleanly
			local good = runOn(
				"patched-good",
				"internal/modelstep/good_test.go",
				'package modelstep\nimport ("syscall"; "time"; "znile/internal/proc")\n'
					.. "func canonSkill(n int) int { return n }\n"
					.. "func skillLine(n int) int { return n }\n"
					.. "func TestGood(group int) {\n"
					.. "\trec := func(target int, sig syscall.Signal) error { return nil }\n"
					.. "\tfor _, pg := range []int{1, 0, -1} { _ = proc.KillGroupWith(rec, pg, time.Millisecond) }\n"
					.. "\t_ = proc.StopOwnGroupWith(rec)\n"
					.. "\t_ = proc.SignalGroup(group, syscall.SIGKILL)\n"
					.. "\t_ = proc.ProbePID(1)\n"
					.. "\t_ = canonSkill(0) + skillLine(1)\n"
					.. '\t_ = "kill -9 $$"\n'
					.. '\t_ = "while kill -0 \\"$1\\" 2>/dev/null; do sleep 0.1; done"\n'
					.. '\t_ = "Bring it back (fg in its terminal, or kill -CONT with its pid)"\n'
					.. "}\n"
			)
			t.assert(good.ok, `patched good file was rejected:\n{good.stdout}\n{good.stderr}`)
		end
	)
end)
