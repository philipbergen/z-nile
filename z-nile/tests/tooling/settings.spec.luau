--!strict
-- c0609 unit and integration checks: settings.parseGate, reap zn-sync-board end-to-end rules, promoted-spec
-- whole-file pins, affected --touches parity, malformed origin settings warnings, and Luau async sync / lock.
-- c0524: the parser is the runner's (tests/lib/testsettings.luau, G10); reap and affected are Go zn. The reap rules
-- are Go's reap.Decide, called from a probe test compiled in a .cache copy of the packages it needs (the real tree is
-- only read), on the same process trees as before, with the board refresh's Go command line.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local serde = require("@lune/serde")
local settings = require("../lib/testsettings")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local REAP_BASE = `{HERE}/.cache/c0609-reap-probe`

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

-- The probe: Go's reap.Decide and reap.WantCwd on three process trees, one line per tree (`<name>\tboard=<bool>
-- \twantCwd=<pids>\ttargets=<pid> <why>;...`), then `maxAge\t<BoardMaxAge>`, written to C0609_OUT. The board, its
-- child and the other refresh's command lines come from C0609_BOARD, C0609_CHILD and C0609_OTHER. Pure: it reads and
-- signals no process.
local REAP_PROBE = table.concat({
	"package reap",
	"",
	"import (",
	'\t"fmt"',
	'\t"os"',
	'\t"strings"',
	'\t"testing"',
	")",
	"",
	"func TestC0609BoardProbe(t *testing.T) {",
	"\tconst now = int64(1_800_000_000)",
	'\topts := Options{Now: now, UID: 501, Grace: 10, MinAge: 60, Roots: []string{"/repo"}, Scratch: []string{"/repo/.cache"}, Self: []int{}}',
	"\tmk := func(age int, deadline string) []Proc {",
	"\t\treturn []Proc{",
	'\t\t\t{PID: 101, PPID: 1, UID: 501, Age: age, Cwd: "/repo", Command: os.Getenv("C0609_BOARD")},',
	'\t\t\t{PID: 102, PPID: 101, UID: 501, Age: age, Cwd: "/repo", Command: "perl -e locker"},',
	'\t\t\t{PID: 103, PPID: 101, UID: 501, Age: age, Cwd: "/repo", Command: os.Getenv("C0609_CHILD"), Deadline: deadline},',
	"\t\t}",
	"\t}",
	"\tvar out []string",
	"\tline := func(name string, procs []Proc) {",
	"\t\tvar targets, want []string",
	"\t\tfor _, tg := range Decide(procs, opts) {",
	'\t\t\ttargets = append(targets, fmt.Sprintf("%d %s", tg.Proc.PID, tg.Why))',
	"\t\t}",
	"\t\tfor _, pid := range WantCwd(procs, opts) {",
	"\t\t\twant = append(want, fmt.Sprint(pid))",
	"\t\t}",
	'\t\tout = append(out, fmt.Sprintf("%s\\tboard=%t\\twantCwd=%s\\ttargets=%s", name, IsBoardRefresh(procs[0]),',
	'\t\t\tstrings.Join(want, ","), strings.Join(targets, ";")))',
	"\t}",
	'\tline("young", mk(120, fmt.Sprint(now-20)))',
	'\tline("expired", mk(BoardMaxAge+1, ""))',
	'\tline("nonBoard", []Proc{{PID: 104, PPID: 1, UID: 501, Age: 120, Cwd: "/repo", Command: os.Getenv("C0609_OTHER")}})',
	'\tout = append(out, fmt.Sprintf("maxAge\\t%d", BoardMaxAge))',
	'\tif err := os.WriteFile(os.Getenv("C0609_OUT"), []byte(strings.Join(out, "\\n")+"\\n"), 0o644); err != nil {',
	"\t\tt.Fatal(err)",
	"\t}",
	"}",
	"",
}, "\n")

type ReapTarget = { pid: number, why: string }
type ReapLine = { board: boolean, wantCwd: { number }, targets: { ReapTarget } }

-- Runs the probe in a .cache copy of z-nile/go's module (go.mod and the non-test files of every package reap needs)
-- and returns its lines by tree name, and BoardMaxAge.
local function reapProbe(board: string, child: string, other: string): ({ [string]: ReapLine }, number)
	if fs.isDir(REAP_BASE) then
		fs.removeDir(REAP_BASE)
	end
	fs.writeDir(`{REAP_BASE}/home`)
	local env: { [string]: string } = {
		HOME = `{REAP_BASE}/home`,
		GOCACHE = `{HERE}/.cache/go-build`,
		GOPATH = `{REAP_BASE}/gopath`,
		GOFLAGS = "",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		CGO_ENABLED = "0",
	}
	local src = `{TOP}/z-nile/go`
	local list = process.exec(
		"go",
		{ "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./internal/cmd/reap" },
		{ cwd = src, env = env }
	)
	t.assert(list.ok, `go list failed: {list.stderr}`)
	local dest = `{REAP_BASE}/go`
	fs.writeDir(dest)
	fs.writeFile(`{dest}/go.mod`, fs.readFile(`{src}/go.mod`))
	for line in string.gmatch(list.stdout, "[^\n]+") do
		local rel = string.match(line, "^znile/(.+)$")
		if rel then
			fs.writeDir(`{dest}/{rel}`)
			for _, name in fs.readDir(`{src}/{rel}`) do
				if string.sub(name, -3) == ".go" and string.sub(name, -8) ~= "_test.go" then
					fs.writeFile(`{dest}/{rel}/{name}`, fs.readFile(`{src}/{rel}/{name}`))
				end
			end
		end
	end
	fs.writeFile(`{dest}/internal/cmd/reap/c0609_probe_test.go`, REAP_PROBE)
	local outPath = `{REAP_BASE}/out.tsv`
	local runEnv = table.clone(env)
	runEnv.C0609_OUT = outPath
	runEnv.C0609_BOARD = board
	runEnv.C0609_CHILD = child
	runEnv.C0609_OTHER = other
	local r = process.exec(
		"go",
		{ "test", "-count=1", "-run", "^TestC0609BoardProbe$", "./internal/cmd/reap" },
		{ cwd = dest, env = runEnv }
	)
	t.assert(r.ok, `the reap probe failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
	local lines: { [string]: ReapLine } = {}
	local maxAge = -1
	for line in string.gmatch(fs.readFile(outPath), "[^\n]+") do
		local age = string.match(line, "^maxAge\t(%d+)$")
		if age then
			maxAge = tonumber(age) :: number
			continue
		end
		local name, board_, want, targets =
			string.match(line, "^(%w+)\tboard=(%a+)\twantCwd=([^\t]*)\ttargets=(.*)$")
		t.assert(name ~= nil, `unreadable probe line: {line}`)
		local entry: ReapLine = { board = board_ == "true", wantCwd = {}, targets = {} }
		for pid in string.gmatch(want :: string, "%d+") do
			table.insert(entry.wantCwd, tonumber(pid) :: number)
		end
		for one in string.gmatch(targets :: string, "[^;]+") do
			local pid, why = string.match(one, "^(%d+) (.*)$")
			table.insert(entry.targets, { pid = tonumber(pid) :: number, why = why :: string })
		end
		lines[name :: string] = entry
	end
	if fs.isDir(REAP_BASE) then
		fs.removeDir(REAP_BASE)
	end
	return lines, maxAge
end

return t.spec("c0609: settings, reap, affected, act-site warnings, and pins", function(it)
	it("parses empty or partial [gate] tables to guarded defaults plus enabled switches", function()
		local d, derr = settings.parseGate(nil)
		t.expect(derr).toBe(nil)
		t.expect(d).toEqual({
			luau_specs = "on",
			go_test_cache = "off",
			mutants = "on",
			lessons_harvest = "on",
			pre_code_approval = "on",
		})
		t.expect(settings.isKey("pre_code_approval")).toBe(true)
		t.expect(settings.isKey("unknown_key")).toBe(false)

		local partial, perr =
			settings.parseGate('[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n')
		t.expect(perr).toBe(nil)
		t.expect(partial.pre_code_approval).toBe("off")
		t.expect(partial.mutants).toBe("on")
		t.expect(partial.go_test_cache).toBe("off")
	end)

	it("resets all switches to guarded defaults on any non-table [gate] or invalid switch value", function()
		local badGate, err1 = settings.parseGate('gate = "on"\n')
		t.expect(err1 ~= nil).toBe(true)
		t.expect(badGate.pre_code_approval).toBe("on")

		local wrongVal, err2 = settings.parseGate('[gate]\npre_code_approval = "off"\nmutants = "off"\n')
		t.expect(err2 ~= nil).toBe(true)
		t.expect(wrongVal.pre_code_approval).toBe("on")
		t.expect(wrongVal.mutants).toBe("on")
	end)

	it(
		"reap shelters young zn-sync-board trees from orphans while enforcing deadlines and BOARD_MAX_AGE",
		function()
			-- the detached refresh `zn sync` starts (internal/cmd/sync: argv[0] zn-sync-board, bounded by zn run), and a
			-- tool under it past the deadline zn run marked it with
			local exe = "/repo/.cache/bin/zn"
			local boardCmd = `zn-sync-board run --time 300 -- {exe} sync --board-only`
			local probe, maxAge = reapProbe(
				boardCmd,
				"git -C /repo fetch -q origin",
				`zn-sync-board run --time 300 -- {exe} status`
			)
			t.expect(maxAge).toBe(360)

			local young = probe.young
			t.expect(young.board).toBe(true)
			local youngTargets = young.targets
			t.expect(#youngTargets).toBe(1)
			t.expect(youngTargets[1].pid).toBe(103)
			t.assert(
				has(youngTargets[1].why, "deadline"),
				`expected deadline target, got {youngTargets[1].why}`
			)

			local expired = probe.expired
			t.expect(expired.board).toBe(false)
			local wantCwd = expired.wantCwd
			t.assert(table.find(wantCwd, 101) ~= nil, "wantCwd missing expired zn-sync-board pid 101")
			local expTargets = expired.targets
			t.expect(#expTargets).toBe(1)
			t.expect(expTargets[1].pid).toBe(101)
			t.assert(has(expTargets[1].why, "orphaned"), `expected orphaned target, got {expTargets[1].why}`)

			local nonTargets = probe.nonBoard.targets
			t.expect(#nonTargets).toBe(1)
			t.expect(nonTargets[1].pid).toBe(104)
		end
	)

	it("pins the three narrowed promoted specs whole against comment-join and deleted assertions", function()
		local c0070 = fs.readFile(`{TOP}/z-nile/tests/acceptance/c0070/board-refresh.spec.luau`)
		local c0070Want = "79080679604263046251d8c7c9950236a17b4c53d2e4d95c6208451901a7b50b"
		t.expect(pin.digest(c0070)).toBe(c0070Want)
		t.expect(
			pin.digest(
				pin.joined(
					c0070,
					"-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)"
				)
			) ~= c0070Want
		).toBe(true)
		t.expect(
			pin.digest(
				pin.without(
					c0070,
					't.expect(board()).toBe(held)\n\t\ttrOk(main, { "sync", "--sync-board" })\n\t\tcurrent()\n\t\theld = board()'
				)
			) ~= c0070Want
		).toBe(true)

		local f0481 = fs.readFile(`{TOP}/z-nile/tests/acceptance/f0481/refresh-approvals.spec.luau`)
		local f0481Want = "d1828a5e4b503d1cc34d040802ec6dc08772175775629fcfbbed32da4257e798"
		t.expect(pin.digest(f0481)).toBe(f0481Want)
		t.expect(
			pin.digest(
				pin.joined(
					f0481,
					"-- keeping the earlier file on failure, and writing/poking nothing when waiting tickets and contract hashes are unchanged."
				)
			) ~= f0481Want
		).toBe(true)
		t.expect(
			pin.digest(
				pin.without(
					f0481,
					'local s1 = fixlib.exec(f.main, "./zn", { "sync", "--sync-board" }, { env = env })'
				)
			) ~= f0481Want
		).toBe(true)

		local f0578 = fs.readFile(`{TOP}/z-nile/tests/acceptance/f0578/gate-checks.test.mjs`)
		local f0578Want = "b756ae6a7f95e8cad1755560b63c7c80f04178135194c85b166a0477073667d8"
		t.expect(pin.digest(f0578)).toBe(f0578Want)
		t.expect(
			pin.digest(
				pin.without(
					f0578,
					[[assert.ok(!/app page \(node\)/.test((affPlan.stdout || "") + (affPlan.stderr || "")), "./z-nile/check.sh --affected --plan omits app page (node) when clean:\n" + affPlan.stdout + affPlan.stderr);]]
				)
			) ~= f0578Want
		).toBe(true)
		t.expect(serde.hash("sha256", f0578) ~= "").toBe(true)
	end)

	it("affected supports multiple --touches flags, exact files, and exits 2 on missing value", function()
		local zn = `{TOP}/zn`
		local rDir = process.exec(zn, {
			"affected",
			"--touches",
			"z-nile/app",
			"--touches",
			"z-nile/tests/acceptance/f0483/setup-ui.node.js",
			"z-nile/app/index.html",
		}, { cwd = TOP })
		t.assert(rDir.ok, rDir.stderr)
		t.expect((string.gsub(rDir.stdout, "%s+$", ""))).toBe("yes")

		local rExact = process.exec(zn, {
			"affected",
			"--touches",
			"z-nile/app",
			"--touches",
			"z-nile/tests/acceptance/f0483/setup-ui.node.js",
			"z-nile/tests/acceptance/f0483/setup-ui.node.js",
		}, { cwd = TOP })
		t.assert(rExact.ok, rExact.stderr)
		t.expect((string.gsub(rExact.stdout, "%s+$", ""))).toBe("yes")

		local rMiss = process.exec(zn, {
			"affected",
			"--touches",
			"z-nile/app",
			"--touches",
			"z-nile/tests/acceptance/f0483/setup-ui.node.js",
			"z-nile/go/cmd/zn/main.go",
		}, { cwd = TOP })
		t.assert(rMiss.ok, rMiss.stderr)
		t.expect((string.gsub(rMiss.stdout, "%s+$", ""))).toBe("no")

		local rMissing = process.exec(zn, { "affected", "--touches" }, { cwd = TOP })
		t.expect(rMissing.code).toBe(2)
	end)

	it(
		"emits malformed origin/main:z-nile/settings.toml warning on stderr where work next, approve, and ready act",
		function()
			local f = trackerfix.new("c0609-warn-act-sites", nil, { noLessons = true })
			local id = "c0920"
			local doc =
				`---\nid: {id}\ntype: chore\ntitle: Warn\nslug: warn-{id}\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\nrisk: normal\ncreated: 2026-12-15\nidea: challenged\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n\n## Problem\n- A.\n\n## Non-goals\n- None.\n\n## Solution\n- B.\n\n## Design\nC.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- a :: b -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: x\n\n### Judged\nnone\n\n### Observed\nnone\n\n## Open to the human\nnone\n`
			local chk = '#!/usr/bin/env bash\ncheck "AC1: x" true\nfinish\n'
			trackerfix.elsewhere(f, {
				[`.trackers/z-nile/issues/{id}/{id}.md`] = doc,
				[`.trackers/z-nile/issues/{id}/check.sh`] = chk,
				[`.trackers/z-nile/issues/{id}/idea-review-001.md`] = "# Idea\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n",
				["z-nile/settings.toml"] = '[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "invalid"\n',
			}, "malformed settings.toml on origin/main")
			fixture.git(f.main, { "pull", "-q", "--ff-only", "origin", "main" })

			local wn = trackerfix.tr(f, f.main, { "work", "next" })
			t.assert(wn.ok, wn.stderr)
			t.assert(has(wn.stderr, "z-nile/settings.toml"), `work next missed warning: {wn.stderr}`)

			local aq = trackerfix.tr(f, f.main, { "approve", "--walk", id, "--queue" })
			t.assert(aq.ok, aq.stderr)
			t.assert(has(aq.stderr, "z-nile/settings.toml"), `approve --queue missed warning: {aq.stderr}`)

			local rd = trackerfix.tr(f, f.main, { "ready", id })
			t.expect(rd.ok).toBe(false)
			t.assert(has(rd.stderr, "z-nile/settings.toml"), `ready missed warning: {rd.stderr}`)
		end
	)

	it(
		"Luau async sync builds board.html after starter exit and --board-only enforces O_NOFOLLOW lock",
		function()
			local f = trackerfix.new("c0609-luau-async-sync", nil, { noLessons = true })
			local cacheRel = "." .. "cache"
			local cacheDir = `{f.main}/{cacheRel}`
			local lockPath = `{cacheDir}/sync-board.lock`
			local boardPath = `{cacheDir}/board.html`
			local target = `{cacheDir}/symtarget`
			fs.writeDir(cacheDir)
			fs.writeFile(target, "untouched\n")
			local ln = process.exec("ln", { "-s", target, lockPath })
			t.assert(ln.ok, ln.stderr)

			local rSym = trackerfix.tr(f, f.main, { "sync", "--board-only" })
			t.expect(rSym.ok).toBe(false)
			t.expect(fs.readFile(target)).toBe("untouched\n")
			fs.removeFile(lockPath)

			if fs.isFile(boardPath) then
				fs.removeFile(boardPath)
			end
			local coalesced = process.exec("perl", {
				"-e",
				[[
use strict; use warnings; use Fcntl qw(O_RDWR O_CREAT O_NOFOLLOW LOCK_EX LOCK_NB);
my ($lk, $cwd) = @ARGV;
sysopen(my $f, $lk, O_RDWR | O_CREAT | O_NOFOLLOW, 0600) or die "open: $!\n";
flock($f, LOCK_EX | LOCK_NB) or die "flock: $!\n";
chdir($cwd) or die "chdir: $!\n";
my $out = `bash scripts/tracker.sh sync --board-only 2>&1`;
my $st = $? >> 8;
close($f);
print $out;
exit $st;
]],
				lockPath,
				f.main,
			})
			t.assert(
				coalesced.ok,
				`locked --board-only failed ({coalesced.code}): {coalesced.stdout}{coalesced.stderr}`
			)
			t.expect(coalesced.stdout).toBe("")
			t.expect(fs.isFile(boardPath)).toBe(false)

			trackerfix.elsewhere(f, {
				[".trackers/z-nile/issues/c0930/c0930.md"] = trackerfix.stub(
					"c0930",
					"luau-async-sync",
					"new"
				),
			}, "add c0930")
			local rSync = trackerfix.tr(f, f.main, { "sync" }, { ZN_LIVE = "off" })
			t.assert(rSync.ok, `luau async sync failed: {rSync.stdout}{rSync.stderr}`)
			t.assert(has(rSync.stdout, "synced to "), `missing synced to line: {rSync.stdout}`)
			t.expect(fixture.git(f.main, { "rev-parse", "HEAD" }))
				.toBe(fixture.git(f.origin, { "rev-parse", "main" }))

			-- Wait for detached board.html creation AND lock release (plus brief exit settle) so the jail sweeper sees zero children.
			local settled = process.exec("perl", {
				"-e",
				[[
use strict; use warnings; use Fcntl qw(O_RDWR O_CREAT O_NOFOLLOW LOCK_EX LOCK_NB);
my ($board, $lk, $needle) = @ARGV;
for (1..450) {
  if (-f $board && open(my $fh, "<", $board)) {
    local $/; my $txt = <$fh>; close $fh;
    if (index($txt, $needle) >= 0) {
      my $lf;
      if (sysopen($lf, $lk, O_RDWR | O_CREAT | O_NOFOLLOW, 0600) && flock($lf, LOCK_EX | LOCK_NB)) {
        close $lf;
        select(undef, undef, undef, 0.3);
        exit 0;
      }
    }
  }
  select(undef, undef, undef, 0.1);
}
die "timed out waiting for detached board.html with $needle and released lock\n";
]],
				boardPath,
				lockPath,
				"c0930",
			})
			t.assert(settled.ok, settled.stderr)
			t.expect(has(fs.readFile(boardPath), "c0930")).toBe(true)
		end
	)
end)
