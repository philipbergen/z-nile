--!strict
-- c0611 AC4: Go quality gates (gofmt, go vet, sigguard, stdlib-only go.mod, doc comments on the new files' exported
-- identifiers, the approval guard, TestNativeGoCommands, the gostatus command count), the restated docs, the .cache list
-- and the fence's allow list, and the two promoted specs c0611 narrows (c0191/hooks, c0524/gate-and-hooks): they must
-- exist, still run from their items' check.sh, and equal their merge-base text with exactly the hunks below applied
-- (zz-test "Pin narrowed promoted specs whole"; design-review-001 F4). Missing promoted specs fail here (R0322
-- final-review-001 F1: no `if fs.isFile` pass); check.sh's AC4 line also runs both of them.
-- Requires only @lune/* and @tests/lib/* (c0460). Read-only over the checkout's own files: git only reads.
local fencerules = require("@tests/lib/fencerules")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-quality`
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local C0191_ID = renamed.id("c0191")
local C0524_ID = renamed.id("c0524")
local C0611_ID = renamed.id("c0611")
local S_HOOKS = `{ACC}/{C0191_ID}/hooks.spec.luau`
local S_GATE = `{ACC}/{C0524_ID}/gate-and-hooks.spec.luau`
local ALL_SPECS = { S_HOOKS, S_GATE }
local CHECK_OF: { [string]: string } = {
	[S_HOOKS] = `.trackers/z-nile/issues/done/{C0191_ID}/check.sh`,
	[S_GATE] = `.trackers/z-nile/issues/done/{C0524_ID}/check.sh`,
}

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function section(text: string, from: string, to: string): string
	local a = string.find(text, from, 1, true)
	t.assert(a ~= nil, `missing section {from}`)
	local b = string.find(text, to, (a :: number) + #from, true)
	t.assert(b ~= nil, `missing section end {to}`)
	return string.sub(text, a :: number, (b :: number) - 1)
end

local function checkExportedDocs(relFiles: { string }): { string }
	local missing: { string } = {}
	for _, rel in relFiles do
		local lines = string.split(read(rel), "\n")
		for idx, line in lines do
			local name = string.match(line, "^func%s+([A-Z][A-Za-z0-9_]*)%(")
				or string.match(line, "^func%s+%b()%s+([A-Z][A-Za-z0-9_]*)%(")
				or string.match(line, "^type%s+([A-Z][A-Za-z0-9_]*)%s+")
				or string.match(line, "^const%s+([A-Z][A-Za-z0-9_]*)%s*=")
				or string.match(line, "^var%s+([A-Z][A-Za-z0-9_]*)%s*=")
				or string.match(line, "^%s+([A-Z][A-Za-z0-9_]*)%s+[A-Za-z]+%s*=%s*iota")
			if name then
				local prev = if idx > 1 then lines[idx - 1] else ""
				if not string.match(prev, "^%s*//") then
					table.insert(missing, `{rel}:{idx} {name}`)
				end
			end
		end
	end
	return missing
end

-- c0611's own acceptance folder, wherever the item is in its lifecycle (prepared, active, or promoted by done)
local function ownAcceptance(): string
	local candidates: { string } = if IS_SEQUESTERED
		then {
			`.trackers/z-nile/issues/active/{C0611_ID}/acceptance`,
			`.trackers/z-nile/issues/{C0611_ID}/acceptance`,
		}
		else { `{ACC}/{C0611_ID}` }
	for _, rel in candidates do
		if fs.isFile(`{TOP}/{rel}/go-and-docs.spec.luau`) then
			return rel
		end
	end
	error(`c0611's acceptance folder is not at any of: {table.concat(candidates, ", ")}`)
end

type Hunk = { old: string, new: string, label: string }

-- Each hunk's `old` must occur exactly once in the spec's text at the merge base (the post-c0524 main); `new`
-- replaces it. An anchor that moved stops the build here (zz-test: check the base blob before applying).
local HUNKS: { [string]: { Hunk } } = {
	[S_HOOKS] = {
		{
			label = "header",
			old = [==[-- c0524 override: the hook entry is the Go zn's `guard-bash` (z-nile/guard-bash.luau is deleted), so the stand-in zn
-- answers `guard-bash` as the stand-in entry did.
]==],
			new = [==[-- c0524 override: the hook entry is the Go zn's `guard-bash` (z-nile/guard-bash.luau is deleted), so the stand-in zn
-- answers `guard-bash` as the stand-in entry did.
-- c0611 override: the hooks run `zn hook <name>`: the stand-in answers `hook pre-bash` and records `hook session-end`
-- with the checkout it was given and the payload on its stdin; the reap arguments, the log path and its folder, and
-- the resume skip are zn hook session-end's, pinned by c0611's Go cases.
]==],
		},
		{
			label = "stand-in",
			old = [==[-- c0524 override: the stand-in zn: records every call, succeeds only for the one call session-end.sh is meant to make,
-- and runs `entry` (shell) for `zn guard-bash`, the hook entry pre-bash.sh starts
local function standIn(entry: string): string
	return '#!/bin/sh\nprintf "%s\\n" "$*" >> "$(dirname "$0")/argv.log"\n'
		.. '[ "$1" = reap ] && [ "$2" = --session-end ] && [ "$3" = --min-age ] && [ "$4" = 60 ] && [ "$5" = --log ] && exit 3\n'
		.. 'if [ "$1" = guard-bash ]; then\n'
		.. entry
		.. "\nfi\n"
		.. "exit 64\n"
end]==],
			new = [==[-- c0611 override: the stand-in zn: records every call with its ZN_CHECKOUT, keeps the payload of `zn hook
-- session-end` (then fails with 3: the hook must end 0 whatever zn says), and runs `entry` (shell) for
-- `zn hook pre-bash`, the hook entry pre-bash.sh starts
local function standIn(entry: string): string
	return '#!/bin/sh\nprintf "%s|%s\\n" "$*" "${ZN_CHECKOUT:-none}" >> "$(dirname "$0")/argv.log"\n'
		.. 'if [ "$1" = hook ] && [ "$2" = session-end ]; then cat > "$(dirname "$0")/stdin.txt"; exit 3; fi\n'
		.. 'if [ "$1" = hook ] && [ "$2" = pre-bash ]; then\n'
		.. entry
		.. "\nfi\n"
		.. "exit 64\n"
end]==],
		},
		{
			label = "fixture-comments",
			old = [==[	-- the stand-in zn: records every call, and succeeds only for the one call session-end.sh is meant to make
	-- the stand-in hook entry (c0524: zn guard-bash): ends at once with `status` (default: prints and ends 0)]==],
			new = [==[	-- the stand-in zn: records every call, and keeps the payload session-end.sh hands to zn hook session-end
	-- the stand-in hook entry (c0611: zn hook pre-bash): ends at once with `status` (default: prints and ends 0)]==],
		},
		{
			label = "session-end-reap",
			old = [==[		"AC2: session-end.sh asks for a session-end reap with a log, and ends 0 whatever the reaper says",
		function()
			local want = `reap --session-end --min-age 60 --log {dir}/state/z-nile/reaped.log\n`]==],
			new = [==[		"AC2: session-end.sh hands the payload to zn hook session-end with ZN_CHECKOUT set, and ends 0 whatever zn says",
		function()
			-- c0611 override: the reap arguments, the log path and its folder are zn hook session-end's (c0611 Go cases)
			local want = `hook session-end|{dir}\n`]==],
		},
		{
			label = "session-end-folder",
			old = [==[				if argv() ~= want then
					error(`payload {payload}: the stand-in zn saw "{argv()}", expected "{want}"`, 0)
				end
				t.expect(fs.isDir(`{dir}/state/z-nile`)).toBe(true)]==],
			new = [==[				if argv() ~= want then
					error(`payload {payload}: the stand-in zn saw "{argv()}", expected "{want}"`, 0)
				end
				t.expect(fs.readFile(`{dir}/stdin.txt`)).toBe(payload)
				t.expect(r.stdout).toBe("")
				t.expect(fs.isDir(`{dir}/state`)).toBe(false)]==],
		},
		{
			label = "resume",
			old = [==[		local r = hook("session-end.sh", '{"reason":"resume"}', { XDG_STATE_HOME = `{dir}/state` })
		t.expect(r.code).toBe(0)
		t.expect(argv()).toBe("")
		t.expect(fs.isDir(`{dir}/state`)).toBe(false)]==],
			new = [==[		local r = hook("session-end.sh", '{"reason":"resume"}', { XDG_STATE_HOME = `{dir}/state` })
		-- c0611 override: the wrapper hands every payload to zn hook session-end, whose Go cases pin the resume skip;
		-- the wrapper itself makes no state folder, prints nothing for a Claude payload and ends 0
		t.expect(r.code).toBe(0)
		t.expect(argv()).toBe(`hook session-end|{dir}\n`)
		t.expect(fs.readFile(`{dir}/stdin.txt`)).toBe('{"reason":"resume"}')
		t.expect(r.stdout).toBe("")
		t.expect(fs.isDir(`{dir}/state`)).toBe(false)]==],
		},
		{
			label = "pre-bash-entry",
			old = [==[			-- c0524 override: the entry is zn guard-bash]==],
			new = [==[			-- c0611 override: the entry is zn hook pre-bash (c0524's zn guard-bash before it)]==],
		},
	},
	[S_GATE] = {
		{
			label = "pre-bash",
			old = [==[			t.expect(has(activeText("scripts/hooks/pre-bash.sh"), "guard-bash")).toBe(true)]==],
			new = [==[			-- c0611 override: pre-bash.sh runs the Go zn's `hook pre-bash`, which gives guard-bash's verdicts
			t.expect(has(activeText("scripts/hooks/pre-bash.sh"), "hook pre-bash")).toBe(true)]==],
		},
		{
			label = "no-perl-hooks",
			old = [==[			t.expect(has(fenceSh, "perl")).toBe(true)
			t.expect(has(activeText("scripts/hooks/post-edit.sh"), "perl")).toBe(true)
			t.expect(has(activeText("scripts/hooks/session-end.sh"), "perl")).toBe(true)]==],
			new = [==[			t.expect(has(fenceSh, "perl")).toBe(true)
			-- c0611 override: post-edit.sh and session-end.sh run the Go zn's hooks with no perl (c0611's capture)
			local postEdit = activeText("scripts/hooks/post-edit.sh")
			local sessionEnd = activeText("scripts/hooks/session-end.sh")
			t.expect(has(postEdit, "perl")).toBe(false)
			t.expect(has(sessionEnd, "perl")).toBe(false)
			t.expect(has(postEdit, "hook post-edit")).toBe(true)
			t.expect(has(sessionEnd, "hook session-end")).toBe(true)]==],
		},
	},
}

-- The careless edits the whole-file pin must notice: a check swallowed by the comment above it, and a check deleted.
local MUTANTS: { [string]: { comment: string, piece: string } } = {
	[S_HOOKS] = {
		comment = "-- c0611 override: the reap arguments, the log path and its folder are zn hook session-end's (c0611 Go cases)",
		piece = [==[t.expect(fs.readFile(`{dir}/stdin.txt`)).toBe('{"reason":"resume"}')]==],
	},
	[S_GATE] = {
		comment = "-- c0611 override: post-edit.sh and session-end.sh run the Go zn's hooks with no perl (c0611's capture)",
		piece = [==[t.expect(has(sessionEnd, "hook session-end")).toBe(true)]==],
	},
}

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in the merge-base text`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in the merge-base text`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

-- the finished item's check.sh still names the spec, so the narrowed spec keeps running for its owner
local function checkNames(specRel: string): boolean
	local base = string.match(specRel, "[^/]+$") :: string
	return has(read(CHECK_OF[specRel]), base)
end

local function verifyWholeFilePin(specRel: string, text: string)
	local m = MUTANTS[specRel]
	local want = text
	if IS_SEQUESTERED then
		local baseSha = mergeBase()
		local show = process.exec("git", { "show", `{baseSha}:{specRel}` }, { cwd = TOP })
		t.assert(show.ok, `git show {baseSha}:{specRel} failed (c0524 must be done on main): {show.stderr}`)
		want = show.stdout
		for _, h in HUNKS[specRel] do
			want = replaceExactOnce(want, h.old, h.new, `{specRel} {h.label}`)
		end
	end
	local wantDigest = pin.digest(want)
	t.expect(pin.digest(text)).toBe(wantDigest)
	t.expect(pin.digest(pin.joined(text, m.comment)) == wantDigest).toBe(false)
	t.expect(pin.digest(pin.without(text, m.piece)) == wantDigest).toBe(false)
end

local function narrowed(specRel: string, present: { string }, gone: { string })
	t.assert(
		fs.isFile(`{TOP}/{specRel}`),
		`{specRel} is missing: c0611 builds only on a main where c0524 is done and its specs are promoted`
	)
	t.expect(checkNames(specRel)).toBe(true)
	local text = fs.readFile(`{TOP}/{specRel}`)
	for _, needle in present do
		t.assert(has(text, needle), `{specRel} lacks: {needle}`)
	end
	for _, needle in gone do
		t.assert(not has(text, needle), `{specRel} still has: {needle}`)
	end
	verifyWholeFilePin(specRel, text)
end

return t.spec("c0611 AC4 Go quality gates, restated docs and the narrowed promoted specs", function(it)
	it(
		"gofmt, vet, sigguard, stdlib-only go.mod, doc comments, approval guard, TestNativeGoCommands and the gostatus command count",
		function()
			local goMod = read("z-nile/go/go.mod")
			t.expect(has(goMod, "module znile")).toBe(true)
			t.expect(string.match(goMod, "\nrequire[%s(]") == nil).toBe(true)

			t.expect(checkExportedDocs({
				"z-nile/go/internal/cmd/hook/hook.go",
				"z-nile/go/internal/cmd/hook/postedit.go",
				"z-nile/go/internal/cmd/hook/poststeps.go",
				"z-nile/go/internal/cmd/hook/sessionend.go",
				"z-nile/go/internal/host/gitplaces.go",
				"z-nile/go/internal/host/gitindex.go",
				"z-nile/go/internal/cmd/query/list.go",
				"z-nile/go/internal/cmd/query/frontcache.go",
				"z-nile/go/internal/cmd/cli/status.go",
			})).toEqual({})

			local godir = `{BASE}/go`
			if fs.isDir(godir) then
				fs.removeDir(godir)
			end
			fs.writeDir(BASE)
			t.assert(process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir }).ok, "cp z-nile/go")
			local env = {
				GOCACHE = `{HERE}/.cache/go-build`,
				GOPATH = `{BASE}/gopath`,
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				GOFLAGS = "-buildvcs=false",
				CGO_ENABLED = "0",
			}
			local fmtRes = process.exec("gofmt", { "-l", "." }, { cwd = godir, env = env })
			t.assert(fmtRes.ok, `gofmt failed: {fmtRes.stderr}`)
			t.expect(fmtRes.stdout).toBe("")
			local vet = process.exec("go", { "vet", "./..." }, { cwd = godir, env = env })
			t.assert(vet.ok, `go vet ./... failed ({vet.code}):\n{vet.stdout}\n{vet.stderr}`)
			local sig = process.exec("go", { "run", "./cmd/sigguard", "." }, { cwd = godir, env = env })
			t.assert(sig.ok, `sigguard failed ({sig.code}):\n{sig.stdout}\n{sig.stderr}`)
			for _, case in
				{
					{ pkg = "./internal/web", name = "TestNoGoSourceRecordsAnApproval" },
					{ pkg = "./cmd/zn", name = "TestNativeGoCommands" },
					{ pkg = "./internal/cmd/gostatus", name = "TestAfterTheCutoverEveryCommandIsGo" },
				}
			do
				local listed = process.exec(
					"go",
					{ "test", "-list", `^{case.name}$`, case.pkg },
					{ cwd = godir, env = env }
				)
				t.assert(listed.ok and has(listed.stdout, case.name), `{case.pkg} has no test {case.name}`)
				local r = process.exec(
					"go",
					{ "test", "-count=1", "-run", `^{case.name}$`, case.pkg },
					{ cwd = godir, env = env }
				)
				t.assert(r.ok, `{case.name} failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			end
			-- the cutover count in gostatus_test.go matches commands_test.go structurally (no brittle integer pin)
			local gs = read("z-nile/go/internal/cmd/gostatus/gostatus_test.go")
			local gsCount = string.match(gs, "if n != (%d+) {")
			local cmds = read("z-nile/go/cmd/zn/commands_test.go")
			local cmdsCount = string.match(cmds, "if len%(nativeGoCommands%) != (%d+) {")
			t.assert(
				gsCount ~= nil and cmdsCount ~= nil and gsCount == cmdsCount,
				`gostatus_test count ({tostring(gsCount)}) ~= commands_test count ({tostring(cmdsCount)})`
			)
		end
	)

	it("cachepaths, the fence's allow list, usage and skills restate the hooks and the cache", function()
		-- every wrapper's .cache/bin/zn line, poststeps.go's znlive and frontcache.go's cache are on the reviewed list;
		-- post-steps.sh's old znlive line is gone (c0077 reports a listed line that is missing)
		local cp = read("z-nile/tests/lib/cachepaths.luau")
		for _, rel in
			{
				"scripts/hooks/pre-bash.sh",
				"scripts/hooks/post-edit.sh",
				"scripts/hooks/post-steps.sh",
				"scripts/hooks/session-end.sh",
				"z-nile/go/internal/cmd/hook/poststeps.go",
				"z-nile/go/internal/cmd/query/frontcache.go",
			}
		do
			t.assert(has(cp, `["{rel}"]`), `cachepaths.luau does not list {rel}`)
		end
		t.expect(has(cp, 'znlive="${ZN_LIVE_BIN:-$dir/.cache/bin/znlive}"')).toBe(false)

		-- the fence finds nothing in c0611's acceptance files at the place done promotes them to: hooks-routing's
		-- marker variables are on fencerules' reviewed allow list (design-review-001 F2)
		local own = ownAcceptance()
		local exemptSet = fencerules.exemptSet({})
		local scanned = 0
		for _, name in fs.readDir(`{TOP}/{own}`) do
			if string.match(name, "%.luau$") then
				scanned += 1
				local promoted = `{ACC}/{C0611_ID}/{name}`
				t.expect(fencerules.problemsIn(promoted, fs.readFile(`{TOP}/{own}/{name}`), exemptSet))
					.toEqual({})
			end
		end
		t.expect(scanned).toBe(5)
		-- the entry is needed (hooks-routing does name banned markers) and scoped to that one file; post-steps.sh,
		-- which still reads the markers, keeps its own entry
		local routing = fs.readFile(`{TOP}/{own}/hooks-routing.spec.luau`)
		t.expect(#fencerules.bannedIn(routing, {}) > 0).toBe(true)
		t.expect(fencerules.ALLOWED[`{ACC}/{C0611_ID}/hooks-routing.spec.luau`] ~= nil).toBe(true)
		t.expect(
			#fencerules.bannedIn(
					routing,
					fencerules.ALLOWED[`{ACC}/{C0611_ID}/fast-list.spec.luau`] or {}
				) > 0
		)
			.toBe(true)
		local postSteps = "scripts/hooks/post-steps.sh"
		t.expect(fencerules.problemsIn(postSteps, read(postSteps), exemptSet)).toEqual({})

		t.expect(has(read("z-nile/go/cmd/zn/main.go"), "hook <pre-bash|post-edit|post-steps|session-end>"))
			.toBe(true)

		local rules = read("z-nile/skills/zz-rules/SKILL.md")
		t.expect(has(section(rules, "## Worktrees", "\n## "), "`hook`")).toBe(true)
		t.expect(has(section(rules, "## Other commands", "\n## "), "./zn hook")).toBe(true)

		local arch = read("z-nile/skills/zz-arch/SKILL.md")
		t.expect(has(arch, "internal/cmd/hook")).toBe(true)
		t.expect(has(arch, "gitindex.go")).toBe(true)
		t.expect(has(arch, "list-front.v1")).toBe(true)

		local test = read("z-nile/skills/zz-test/SKILL.md")
		t.expect(has(test, "zn hook")).toBe(true)
		t.expect(has(test, ".cache/zn/list-front.v1")).toBe(true)
	end)

	it(
		"c0191/hooks.spec.luau is pinned whole: the stand-in answers zn hook, no real zn starts, the CPU and exit cases stay",
		function()
			narrowed(S_HOOKS, {
				[==['if [ "$1" = hook ] && [ "$2" = pre-bash ]; then\n']==],
				[==[local want = `hook session-end|{dir}\n`]==],
				[==[t.expect(fs.readFile(`{dir}/limit.txt`)).toBe("15\n")]==],
				[==[t.expect(r.stdout).toBe(`2\n{dir}\n`)]==],
				[==[t.expect(hook("pre-bash.sh", "{}", {}).code).toBe(2)]==],
			}, {
				"reap --session-end",
				'[ "$1" = guard-bash ]',
				"ZN_PREBUILT_ZN",
				"{root}/zn",
				"{root}/.cache/bin/zn",
			})
		end
	)

	it(
		"c0524/gate-and-hooks.spec.luau is pinned whole: the hooks run zn hook with no perl, fence.sh keeps its perl",
		function()
			narrowed(S_GATE, {
				[==[t.expect(has(activeText("scripts/hooks/pre-bash.sh"), "hook pre-bash")).toBe(true)]==],
				[==[t.expect(has(postEdit, "perl")).toBe(false)]==],
				[==[t.expect(has(fenceSh, "perl")).toBe(true)]==],
				"-- User Ruling Q4A",
			}, {
				[==[t.expect(has(activeText("scripts/hooks/pre-bash.sh"), "guard-bash")).toBe(true)]==],
				[==[t.expect(has(activeText("scripts/hooks/post-edit.sh"), "perl")).toBe(true)]==],
				[==[t.expect(has(activeText("scripts/hooks/session-end.sh"), "perl")).toBe(true)]==],
			})
		end
	)

	it("no promoted acceptance spec other than the two Overrides names is changed", function()
		if not IS_SEQUESTERED then
			-- after promotion the merge base is gone: the two narrowed specs exist and keep their pins (cases above)
			for _, rel in ALL_SPECS do
				t.expect(fs.isFile(`{TOP}/{rel}`)).toBe(true)
			end
			return
		end
		local baseSha = mergeBase()
		local diff = process.exec(
			"git",
			{ "diff", "--no-renames", "--name-only", baseSha, "--", ACC },
			{ cwd = TOP }
		)
		t.assert(diff.ok, `git diff failed: {diff.stderr}`)
		local untracked = process.exec(
			"git",
			{ "ls-files", "--others", "--exclude-standard", "--", ACC },
			{ cwd = TOP }
		)
		t.assert(untracked.ok, `git ls-files failed: {untracked.stderr}`)
		local allowed: { [string]: boolean } = {}
		for _, rel in ALL_SPECS do
			allowed[rel] = true
		end
		local ownPrefix = `{ACC}/{C0611_ID}/`
		local undeclared: { string } = {}
		for _, out in { diff.stdout, untracked.stdout } do
			for rel in string.gmatch(out, "[^\n]+") do
				if string.sub(rel, 1, #ownPrefix) ~= ownPrefix and not allowed[rel] then
					table.insert(undeclared, rel)
				end
			end
		end
		t.expect(undeclared).toEqual({})
	end)
end)
