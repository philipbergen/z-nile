--!strict
-- d0634 AC3: `./zn reap` (Luau and Go) includes orphaned `go-build*/*.test` binaries in its orphan
-- table and ownerless chain (including detached `cmd.Dir = "/"` daemons whose executable path or
-- `--dir` argument lies inside the reaper's scope) while keeping live `go test` binaries, young
-- orphans, non-`go-build` `.test` binaries, argument-only mentions, and out-of-scope processes untouched.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0634-reap.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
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

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local REAP_GO_TEST = [==[
package reap_test

import (
	"sort"
	"testing"

	"znile/internal/cmd/reap"
)

func TestD0634ReapOrphanedGoTestBinaries(t *testing.T) {
	const me = 501
	const now int64 = 1793500000
	root := "/fixture/in"
	opts := reap.Options{
		UID:             me,
		Now:             now,
		MinAge:          60,
		Grace:           5,
		Roots:           []string{root},
		Self:            []int{7, 8},
		SessionAnywhere: false,
	}

	procs := []reap.Proc{
		// Detached autostart orphan with cmd.Dir = "/" and --dir inside scope -> REAP
		{PID: 1001, PPID: 1, UID: me, Age: 120, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/var/folders/ab/cd/T/go-build123456789/b001/stateutil.test live serve --dir /fixture/in/.cache/live --sock-dir /tmp", Cwd: "/"},
		// Direct go-build*/*.test in root cwd + nested child .test -> REAP root 1002 with 1 child
		{PID: 1002, PPID: 1, UID: me, Age: 60, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build99/livecmd.test -test.timeout=5m", Cwd: root},
		{PID: 1003, PPID: 1002, UID: me, Age: 60, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build99/child.test -test.v", Cwd: root},
		// Orphan with cwd "/" and no --dir (kept) whose in-scope child 1005 is ownerless -> REAP 1005 only
		{PID: 1004, PPID: 1, UID: me, Age: 120, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build77/parent.test live serve", Cwd: "/"},
		{PID: 1005, PPID: 1004, UID: me, Age: 120, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build77/leaf.test -test.v", Cwd: root},
		// Orphan with cwd "/" whose executable path itself is inside scope -> REAP
		{PID: 1006, PPID: 1, UID: me, Age: 120, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/fixture/in/.cache/tmp/go-build55/pkg.test -test.v", Cwd: "/"},
		// Detached autostart orphan with cwd "/" and --dir=<in-scope> form -> REAP
		{PID: 1007, PPID: 1, UID: me, Age: 120, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/var/folders/ab/cd/T/go-build123456789/b001/livecmd.test serve --dir=/fixture/in/.cache/live", Cwd: "/"},
		// Live go test owned by user's `go` command -> KEEP
		{PID: 2000, PPID: 1, UID: me, Age: 300, CPU: 2, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/usr/local/go/bin/go test ./...", Cwd: root},
		{PID: 2001, PPID: 2000, UID: me, Age: 120, CPU: 1, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/var/folders/ab/cd/T/go-build123/b001/live.test -test.v", Cwd: root},
		// Too young (age 59 < minAge 60) -> KEEP
		{PID: 2002, PPID: 1, UID: me, Age: 59, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build123/b001/young.test", Cwd: root},
		// Not under go-build* -> KEEP
		{PID: 2003, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/usr/local/bin/custom.test", Cwd: root},
		// Non-orphanable program merely mentioning go-build*/*.test in args -> KEEP
		{PID: 2004, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "vim /tmp/go-build123/b001/foo.test", Cwd: root},
		// Out-of-scope cwd and no in-scope --dir -> KEEP
		{PID: 2005, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build123/b001/other.test", Cwd: "/Users/me/other-project"},
		// Bare ".test" stem with no name before .test -> KEEP
		{PID: 2006, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/tmp/go-build123/.test", Cwd: root},
		// Detached go-build*/*.test with cwd "/" and --dir pointing to another project -> KEEP
		{PID: 2007, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "/var/folders/ab/cd/T/go-build123456789/b001/other.test live serve --dir /Users/me/other-project/.cache/live", Cwd: "/"},
		// Non-go-test command passing --dir in scope with cwd "/" -> KEEP
		{PID: 2008, PPID: 1, UID: me, Age: 120, CPU: 0, Start: "Sat Oct 31 13:00:00 2026",
			Command: "vim --dir /fixture/in/.cache/live", Cwd: "/"},
	}

	wantCwd := reap.WantCwd(procs, opts)
	wantSet := map[int]bool{}
	for _, pid := range wantCwd {
		wantSet[pid] = true
	}
	for _, need := range []int{1001, 1002, 1003, 1004, 1005, 1006, 1007} {
		if !wantSet[need] {
			t.Fatalf("WantCwd omitted go-build*/*.test pid %d (got %v)", need, wantCwd)
		}
	}

	targets := reap.Decide(procs, opts)
	got := make([]int, 0, len(targets))
	for _, tgt := range targets {
		got = append(got, tgt.Proc.PID)
	}
	sort.Ints(got)
	want := []int{1001, 1002, 1005, 1006, 1007}
	if len(got) != len(want) {
		t.Fatalf("Decide pids = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Decide pids = %v, want %v", got, want)
		}
	}
}
]==]

return t.spec("d0634 AC3: reap includes orphaned go-build*/*.test binaries", function(it)
	it(
		"AC3: Luau ./zn reap --dry-run flags orphaned go-build*/*.test binaries and spares live, young, non-go-build, arg-only, and out-of-scope processes",
		function()
			if process.os ~= "macos" then
				t.assert(true, "skip: reap is macOS-only")
				return
			end
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0634-reap/luau`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			local binDir = `{base}/bin`
			fs.writeDir(binDir)
			local uid = trim(process.exec("id", { "-u" }).stdout)

			local psMain = table.concat({
				`1001     1 {uid} 02:00 0:01.00 Sat Oct 31 13:00:00 2026 /var/folders/ab/cd/T/go-build12345/b001/stateutil.test live serve --dir /fixture/in/.cache/live --sock-dir /tmp`,
				`1002     1 {uid} 01:00 0:01.00 Sat Oct 31 13:00:00 2026 /tmp/go-build99/livecmd.test -test.v`,
				`1003  1002 {uid} 01:00 0:01.00 Sat Oct 31 13:00:00 2026 /tmp/go-build99/child.test -test.v`,
				`1004     1 {uid} 02:00 0:01.00 Sat Oct 31 13:00:00 2026 /tmp/go-build77/parent.test live serve`,
				`1005  1004 {uid} 02:00 0:01.00 Sat Oct 31 13:00:00 2026 /tmp/go-build77/leaf.test -test.v`,
				`1006     1 {uid} 02:00 0:01.00 Sat Oct 31 13:00:00 2026 /fixture/in/.cache/tmp/go-build55/pkg.test -test.v`,
				`1007     1 {uid} 02:00 0:01.00 Sat Oct 31 13:00:00 2026 /var/folders/ab/cd/T/go-build12345/b001/livecmd.test serve --dir=/fixture/in/.cache/live`,
				`2000     1 {uid} 05:00 0:02.00 Sat Oct 31 13:00:00 2026 /usr/local/go/bin/go test ./...`,
				`2001  2000 {uid} 02:00 0:01.00 Sat Oct 31 13:00:00 2026 /var/folders/ab/cd/T/go-build123/b001/live.test -test.v`,
				`2002     1 {uid} 00:59 0:00.00 Sat Oct 31 13:00:00 2026 /tmp/go-build123/b001/young.test`,
				`2003     1 {uid} 02:00 0:00.00 Sat Oct 31 13:00:00 2026 /usr/local/bin/custom.test`,
				`2004     1 {uid} 02:00 0:00.00 Sat Oct 31 13:00:00 2026 vim /tmp/go-build123/b001/foo.test`,
				`2005     1 {uid} 02:00 0:00.00 Sat Oct 31 13:00:00 2026 /tmp/go-build123/b001/other.test`,
				`2006     1 {uid} 02:00 0:00.00 Sat Oct 31 13:00:00 2026 /tmp/go-build123/.test`,
				`2007     1 {uid} 02:00 0:00.00 Sat Oct 31 13:00:00 2026 /var/folders/ab/cd/T/go-build12345/b001/other.test live serve --dir /Users/me/other-project/.cache/live`,
				`2008     1 {uid} 02:00 0:00.00 Sat Oct 31 13:00:00 2026 vim --dir /fixture/in/.cache/live`,
			}, "\n")
			fs.writeFile(`{base}/ps-main.txt`, psMain .. "\n")

			local lsofOut = table.concat({
				"p1001",
				"n/",
				"p1002",
				"n/fixture/in",
				"p1003",
				"n/fixture/in",
				"p1004",
				"n/",
				"p1005",
				"n/fixture/in",
				"p1006",
				"n/",
				"p1007",
				"n/",
				"p2001",
				"n/fixture/in",
				"p2002",
				"n/fixture/in",
				"p2003",
				"n/fixture/in",
				"p2004",
				"n/fixture/in",
				"p2005",
				"n/Users/me/other-project",
				"p2006",
				"n/fixture/in",
				"p2007",
				"n/",
				"p2008",
				"n/",
			}, "\n")
			fs.writeFile(`{base}/lsof.txt`, lsofOut .. "\n")

			local psScript = table.concat({
				"#!/bin/sh",
				'for a in "$@"; do if [ "$a" = "-E" ]; then exit 0; fi; done',
				`cat '{base}/ps-main.txt'`,
			}, "\n") .. "\n"
			local lsofScript = `#!/bin/sh\ncat '{base}/lsof.txt'\n`
			fs.writeFile(`{binDir}/ps`, psScript)
			fs.writeFile(`{binDir}/lsof`, lsofScript)
			process.exec("chmod", { "+x", `{binDir}/ps`, `{binDir}/lsof` })

			local res = process.exec(`{TOP}/zn`, {
				"reap",
				"--dry-run",
				"--min-age",
				"60",
				"--root",
				"/fixture/in",
			}, {
				cwd = TOP,
				-- c0524: ./zn is the Go-only launcher, so this leg now runs the Go reap the Luau reap was ported to
				env = {
					PATH = `{binDir}:{process.env.PATH or "/usr/bin:/bin"}`,
				},
			})
			t.expect(res.ok).toBe(true)
			t.expect(has(res.stderr, "reap: would stop pid 1001,")).toBe(true)
			t.expect(has(res.stderr, "reap: would stop pid 1002 +1 child(ren),")).toBe(true)
			t.expect(has(res.stderr, "reap: would stop pid 1005,")).toBe(true)
			t.expect(has(res.stderr, "reap: would stop pid 1006,")).toBe(true)
			t.expect(has(res.stderr, "reap: would stop pid 1007,")).toBe(true)
			for _, keepPid in
				{ "1004", "2000", "2001", "2002", "2003", "2004", "2005", "2006", "2007", "2008" }
			do
				t.expect(has(res.stderr, `pid {keepPid}`)).toBe(false)
			end
		end
	)

	it(
		"AC3: Go internal/cmd/reap matches Luau orphan-table and chain behavior for go-build*/*.test binaries",
		function()
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0634-reap/go-run`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)
			fs.writeFile(`{godir}/internal/cmd/reap/d0634_acceptance_test.go`, REAP_GO_TEST)
			local res = runGoTest(
				godir,
				goEnv(base),
				{ "-v", "-count=1", "-run", "^TestD0634", "./internal/cmd/reap" }
			)
			if not res.ok then
				error(`Go internal/cmd/reap acceptance failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(
				string.find(res.stdout, "--- PASS: TestD0634ReapOrphanedGoTestBinaries ", 1, true) ~= nil
			)
				.toBe(true)
		end
	)
end)
