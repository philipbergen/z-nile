--!strict
-- c0635 AC1: the two promoted dispatch specs narrowed for f0612 (c0117/dispatch-cli.spec.luau
-- and c0282/dispatch.spec.luau) preserve all unaffected assertions under whole-file @tests/lib/pin
-- checks, with zero undeclared promoted-spec edits and zero runtime source changes.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local C0117_ID = renamed.id("c0117")
local C0282_ID = renamed.id("c0282")
local C0635_ID = renamed.id("c0635")
local C0117_SPEC = `{ACC}/{C0117_ID}/dispatch-cli.spec.luau`
local C0282_SPEC = `{ACC}/{C0282_ID}/dispatch.spec.luau`
local C0117_CHECK = `.trackers/z-nile/issues/done/{C0117_ID}/check.sh`
local C0282_CHECK = `.trackers/z-nile/issues/done/{C0282_ID}/check.sh`

local C0117_ZNIN_OLD = table.concat({
	"local function znIn(dir: string, args: { string }): fixture.Result",
	'\tlocal argv = { "scripts/tracker.sh" }',
	"\tfor _, a in args do",
	"\t\ttable.insert(argv, a)",
	"\tend",
	'\treturn fixture.exec(dir, "bash", argv, {',
	"\t\tenv = {",
	"\t\t\tFAKE_DIR = h.fakes,",
	"\t\t\tPATH = `{h.bin}:{process.env.PATH}`,",
	"\t\t\tZN_AGENT_TOKEN_FILE = h.token,",
	'\t\t\tGH_TOKEN = "the-users-token",',
	"\t\t},",
	"\t})",
	"end",
}, "\n")

local C0117_ZNIN_NEW = table.concat({
	"local function znIn(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result",
	'\tlocal argv = { "scripts/tracker.sh" }',
	"\tfor _, a in args do",
	"\t\ttable.insert(argv, a)",
	"\tend",
	"\tlocal env: { [string]: string } = {",
	"\t\tFAKE_DIR = h.fakes,",
	"\t\tPATH = `{h.bin}:{process.env.PATH}`,",
	"\t\tZN_AGENT_TOKEN_FILE = h.token,",
	'\t\tGH_TOKEN = "the-users-token",',
	"\t}",
	"\tif extra then",
	"\t\tfor k, v in extra do",
	"\t\t\tenv[k] = v",
	"\t\tend",
	"\tend",
	'\treturn fixture.exec(dir, "bash", argv, { env = env })',
	"end",
}, "\n")

local C0117_Q1_OLD = table.concat({
	"\t\t\tfakecli.clear(h)",
	'\t\t\tmode("claude.zz-review", "scriptquota")',
	"\t\t\treviewer()",
	'\t\t\tlocal spent = znIn(wt, { "dispatch", "zz-review", "c0010", "--mode", "final" })',
	"\t\t\tt.expect(spent.ok).toBe(false)",
	"\t\t\tlocal spentLines = recordLines(spent.stdout)",
	"\t\t\tt.expect(#spentLines).toBe(1)",
	'\t\t\tt.expect(has(spentLines[1], "--model claude-opus-5-5-xhigh")).toBe(true)',
	'\t\t\tlocal after = state("c0010").history',
	"\t\t\tt.expect(after[#after].tokens).toBe(42)",
	'\t\t\tt.expect(after[#after].outcome).toBe("quota")',
}, "\n")

local C0117_Q1_NEW = table.concat({
	"\t\t\tfakecli.clear(h)",
	'\t\t\tmode("claude.zz-review", "scriptquota")',
	"\t\t\treviewer()",
	'\t\t\tlocal beforeHist = #state("c0010").history',
	"\t\t\tfs.move(`{h.bin}/grok`, `{h.bin}/grok.off`)",
	"\t\t\tlocal spent = znIn(",
	"\t\t\t\twt,",
	'\t\t\t\t{ "dispatch", "zz-review", "c0010", "--mode", "final" },',
	"\t\t\t\t{ PATH = `{h.bin}:/usr/bin:/bin` }",
	"\t\t\t)",
	"\t\t\tfs.move(`{h.bin}/grok.off`, `{h.bin}/grok`)",
	"\t\t\tt.expect(spent.ok).toBe(false)",
	"\t\t\tlocal spentLines = recordLines(spent.stdout)",
	"\t\t\tt.expect(#spentLines).toBe(1)",
	'\t\t\tt.expect(has(spentLines[1], "--model claude-opus-5-5-xhigh")).toBe(true)',
	'\t\t\tlocal after = state("c0010").history',
	"\t\t\tt.expect(after[beforeHist + 1].tokens).toBe(42)",
	'\t\t\tt.expect(after[beforeHist + 1].outcome).toBe("quota")',
}, "\n")

local C0117_Q2_OLD = table.concat({
	"\t\tlocal wt = fixture.physical(`{h.f.main}/.worktree/prep-first-thing`) :: string",
	'\t\tlocal r = znIn(wt, { "dispatch", "zz-review", "c0010", "--mode", "final" })',
	'\t\tlocal files = reviewNames(`{wt}/.trackers/pickman/issues/c0010`, "final-review-")',
}, "\n")

local C0117_Q2_NEW = table.concat({
	"\t\tlocal wt = fixture.physical(`{h.f.main}/.worktree/prep-first-thing`) :: string",
	"\t\tfs.move(`{h.bin}/grok`, `{h.bin}/grok.off`)",
	"\t\tlocal r = znIn(",
	"\t\t\twt,",
	'\t\t\t{ "dispatch", "zz-review", "c0010", "--mode", "final" },',
	"\t\t\t{ PATH = `{h.bin}:/usr/bin:/bin` }",
	"\t\t)",
	"\t\tfs.move(`{h.bin}/grok.off`, `{h.bin}/grok`)",
	'\t\tlocal files = reviewNames(`{wt}/.trackers/pickman/issues/c0010`, "final-review-")',
}, "\n")

local C0117_Q3_OLD = table.concat({
	'\t\tmode("claude", "quota")',
	'\t\tlocal q = zn({ "dispatch", "z-design", "c0020" })',
	"\t\tt.expect(q.ok).toBe(false)",
	'\t\tt.expect(count(log(), "claude step=z-design mode=quota")).toBe(1)',
	'\t\tt.expect(count(log(), "grok step=")).toBe(0)',
	'\t\tlocal qs = state("c0020")',
	'\t\tt.expect(qs.outcome).toBe("quota")',
	'\t\tt.expect(string.sub(qs.history[#qs.history].detail, 1, 22)).toBe("claude is out of quota")',
}, "\n")

local C0117_Q3_NEW = table.concat({
	'\t\tmode("claude", "quota")',
	"\t\tfs.move(`{h.bin}/grok`, `{h.bin}/grok.off`)",
	"\t\tfs.move(`{h.bin}/agent`, `{h.bin}/agent.off`)",
	'\t\tlocal q = zn({ "dispatch", "z-design", "c0020" }, { PATH = `{h.bin}:/usr/bin:/bin` })',
	"\t\tfs.move(`{h.bin}/grok.off`, `{h.bin}/grok`)",
	"\t\tfs.move(`{h.bin}/agent.off`, `{h.bin}/agent`)",
	"\t\tt.expect(q.ok).toBe(false)",
	'\t\tt.expect(count(log(), "claude step=z-design mode=quota")).toBe(1)',
	'\t\tt.expect(count(log(), "grok step=")).toBe(0)',
	'\t\tlocal qs = state("c0020")',
	'\t\tt.expect(qs.outcome).toBe("quota")',
	'\t\tt.expect(string.sub(qs.history[1].detail, 1, 22)).toBe("claude is out of quota")',
}, "\n")

local C0117_Q4_OLD = table.concat({
	"\t\t\tfakecli.clear(h)",
	'\t\t\tmode("claude", "wait")',
	'\t\t\tt.expect(zn({ "dispatch", "z-design", "c0040" }).ok).toBe(false)',
	'\t\t\tt.expect(count(log(), "grok step=")).toBe(0)',
	'\t\t\tlocal s = state("c0040")',
	'\t\t\tt.expect(s.outcome).toBe("quota")',
	'\t\t\tt.expect(s.history[#s.history].outcome).toBe("quota")',
}, "\n")

local C0117_Q4_NEW = table.concat({
	"\t\t\tfakecli.clear(h)",
	'\t\t\tmode("claude", "wait")',
	'\t\t\tlocal beforeHist = #state("c0040").history',
	"\t\t\tfs.move(`{h.bin}/grok`, `{h.bin}/grok.off`)",
	"\t\t\tfs.move(`{h.bin}/agent`, `{h.bin}/agent.off`)",
	'\t\t\tlocal q = zn({ "dispatch", "z-design", "c0040" }, { PATH = `{h.bin}:/usr/bin:/bin` })',
	"\t\t\tfs.move(`{h.bin}/grok.off`, `{h.bin}/grok`)",
	"\t\t\tfs.move(`{h.bin}/agent.off`, `{h.bin}/agent`)",
	"\t\t\tt.expect(q.ok).toBe(false)",
	'\t\t\tt.expect(count(log(), "grok step=")).toBe(0)',
	'\t\t\tlocal s = state("c0040")',
	'\t\t\tt.expect(s.outcome).toBe("quota")',
	'\t\t\tt.expect(s.history[beforeHist + 1].outcome).toBe("quota")',
}, "\n")

local C0282_OLD = table.concat({
	'\t\tfakecli.mode(h, "claude.z-design", "scriptquota")',
	'\t\tfakecli.mode(h, "grok.z-design", "script")',
	"\t\t-- f0421: quota stops the run and asks for an explicit --cli <name> rerun (configurable fallthrough is f0505)",
	'\t\tlocal r1 = zn({ "dispatch", "z-design", "c0010" })',
	"\t\tt.expect(r1.ok).toBe(false)",
	'\t\tlocal r2 = zn({ "dispatch", "z-design", "c0010", "--cli", "grok" })',
}, "\n")

local C0282_NEW = table.concat({
	'\t\tfakecli.mode(h, "claude.z-design", "scriptquota")',
	'\t\tfakecli.mode(h, "grok.z-design", "scriptquota")',
	"\t\t-- f0421 / f0612: quota stops r1 (single-CLI stop before f0612; exhausted fallback after f0612) before explicit --cli grok",
	'\t\tlocal r1 = zn({ "dispatch", "z-design", "c0010" })',
	"\t\tt.expect(r1.ok).toBe(false)",
	'\t\tfakecli.mode(h, "grok.z-design", "script")',
	'\t\tlocal r2 = zn({ "dispatch", "z-design", "c0010", "--cli", "grok" })',
}, "\n")

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in base blob`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in base blob`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function countOccurrences(text: string, needle: string): number
	local n, i = 0, 1
	while true do
		local a, b = string.find(text, needle, i, true)
		if not a then
			return n
		end
		n += 1
		i = (b :: number) + 1
	end
end

local function checkRuns(checkPath: string, name: string): boolean
	local text = string.gsub(fs.readFile(`{TOP}/{checkPath}`), "\\\r?\n", " ")
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, 7) == 'check "' and has(line, name) then
			return true
		end
	end
	return false
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

return t.spec("c0635 narrowed dispatch quota specs pinned", function(it)
	it(
		"c0117/dispatch-cli.spec.luau narrows its four quota blocks with PATH isolation and primary-attempt history indexing while preserving unaffected assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{C0117_SPEC}`)).toBe(true)
			t.expect(checkRuns(C0117_CHECK, "dispatch-cli.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{C0117_SPEC}`)

			-- Permanent structural invariants (hold both sequestered and after promotion)
			t.expect(
				has(
					text,
					"local function znIn(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result"
				)
			).toBe(true)
			t.expect(has(text, 'local beforeHist = #state("c0010").history')).toBe(true)
			t.expect(has(text, "t.expect(after[beforeHist + 1].tokens).toBe(42)")).toBe(true)
			t.expect(has(text, 't.expect(after[beforeHist + 1].outcome).toBe("quota")')).toBe(true)
			t.expect(
				has(text, 't.expect(string.sub(qs.history[1].detail, 1, 22)).toBe("claude is out of quota")')
			)
				.toBe(true)
			t.expect(has(text, 'local beforeHist = #state("c0040").history')).toBe(true)
			t.expect(has(text, 't.expect(s.history[beforeHist + 1].outcome).toBe("quota")')).toBe(true)
			t.expect(countOccurrences(text, "{ PATH = `{h.bin}:/usr/bin:/bin` }") >= 7).toBe(true)
			t.expect(has(text, "after[#after].tokens")).toBe(false)
			t.expect(has(text, "qs.history[#qs.history].detail")).toBe(false)
			t.expect(has(text, 's.history[#s.history].outcome).toBe("quota")')).toBe(false)

			-- Unaffected assertions stay intact
			t.expect(has(text, 'deadWithin(grandchildPid("grandchild-stop"), 60)')).toBe(true)
			t.expect(has(text, 'deadWithin(grandchildPid("grandchild-cap"), 60)')).toBe(true)
			t.expect(has(text, "stall_seconds = 120")).toBe(true)
			t.expect(has(text, 't.expect(has(r.stderr, "refusing to start agent")).toBe(true)')).toBe(true)
			t.expect(has(text, 'zn({ "dispatch", "z-design", "c0020", "--cli", "grok" })')).toBe(true)
			t.expect(
				has(
					text,
					'znIn(wt, { "dispatch", "zz-review", "c0010", "--mode", "final", "--cli", "grok" })'
				)
			)
				.toBe(true)
			t.expect(has(text, 'process.exec("ln", { "-s", "/bin/echo", `{h.bin}/agent` })')).toBe(true)

			-- Whole-file merge-base pin + mutant kills while sequestered
			if IS_SEQUESTERED then
				local baseSha = mergeBase()
				local show = process.exec("git", { "show", `{baseSha}:{C0117_SPEC}` }, { cwd = TOP })
				t.assert(show.ok, `git show {baseSha}:{C0117_SPEC} failed: {show.stderr}`)
				local want = show.stdout
				want = replaceExactOnce(want, C0117_ZNIN_OLD, C0117_ZNIN_NEW, `{C0117_SPEC} znIn`)
				want = replaceExactOnce(want, C0117_Q1_OLD, C0117_Q1_NEW, `{C0117_SPEC} quota-1`)
				want = replaceExactOnce(want, C0117_Q2_OLD, C0117_Q2_NEW, `{C0117_SPEC} quota-2`)
				want = replaceExactOnce(want, C0117_Q3_OLD, C0117_Q3_NEW, `{C0117_SPEC} quota-3`)
				want = replaceExactOnce(want, C0117_Q4_OLD, C0117_Q4_NEW, `{C0117_SPEC} quota-4`)
				local wantDigest = pin.digest(want)
				t.expect(pin.digest(text)).toBe(wantDigest)
				local joined = pin.joined(
					text,
					"-- agent resolves outside .cache (a link to /bin/echo): the dispatcher must refuse to start it"
				)
				t.expect(pin.digest(joined) == wantDigest).toBe(false)
				local dropped =
					pin.without(text, 't.expect(has(r.stderr, "refusing to start agent")).toBe(true)')
				t.expect(pin.digest(dropped) == wantDigest).toBe(false)
			end
		end
	)

	it(
		"c0282/dispatch.spec.luau exhausts grok on quota during r1 before switching to script for r2 while preserving provenance assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{C0282_SPEC}`)).toBe(true)
			t.expect(checkRuns(C0282_CHECK, "dispatch.spec.luau")).toBe(true)
			local text = fs.readFile(`{TOP}/{C0282_SPEC}`)

			-- Permanent structural invariants (hold both sequestered and after promotion)
			local grokQuotaAt = string.find(text, 'fakecli.mode(h, "grok.z-design", "scriptquota")', 1, true)
			local r1At = string.find(text, 'local r1 = zn({ "dispatch", "z-design", "c0010" })', 1, true)
			local grokScriptAt = string.find(text, 'fakecli.mode(h, "grok.z-design", "script")', 1, true)
			local r2At = string.find(
				text,
				'local r2 = zn({ "dispatch", "z-design", "c0010", "--cli", "grok" })',
				1,
				true
			)
			t.assert(grokQuotaAt ~= nil, "missing grok.z-design scriptquota mode before r1")
			t.assert(r1At ~= nil, "missing r1 dispatch call")
			t.assert(grokScriptAt ~= nil, "missing grok.z-design script mode before r2")
			t.assert(r2At ~= nil, "missing r2 --cli grok dispatch call")
			t.expect((grokQuotaAt :: number) < (r1At :: number)).toBe(true)
			t.expect((r1At :: number) < (grokScriptAt :: number)).toBe(true)
			t.expect((grokScriptAt :: number) < (r2At :: number)).toBe(true)

			-- Unaffected provenance assertions stay intact
			t.expect(has(text, 't.expect(has(l, "actor=agent:claude-opus-5-5 effort high\\n")).toBe(true)'))
				.toBe(true)
			t.expect(has(text, 't.expect(has(l, "actor=agent:grok-4-7 effort high\\n")).toBe(true)'))
				.toBe(true)
			t.expect(has(text, "via=dispatch:fold")).toBe(true)
			t.expect(has(text, "realgh pr merge 51 --squash --match-head-commit")).toBe(true)

			-- Whole-file merge-base pin + mutant kills while sequestered
			if IS_SEQUESTERED then
				local baseSha = mergeBase()
				local show = process.exec("git", { "show", `{baseSha}:{C0282_SPEC}` }, { cwd = TOP })
				t.assert(show.ok, `git show {baseSha}:{C0282_SPEC} failed: {show.stderr}`)
				local want = replaceExactOnce(show.stdout, C0282_OLD, C0282_NEW, `{C0282_SPEC} quota`)
				local wantDigest = pin.digest(want)
				t.expect(pin.digest(text)).toBe(wantDigest)
				local joined = pin.joined(
					text,
					"-- the synced PR #51 carries what the engine's union yields: main's rows (approved, ranked) first, then ours; the gate merges it"
				)
				t.expect(pin.digest(joined) == wantDigest).toBe(false)
				local dropped =
					pin.without(text, 't.expect(has(l, "actor=agent:grok-4-7 effort high\\n")).toBe(true)')
				t.expect(pin.digest(dropped) == wantDigest).toBe(false)
			end
		end
	)

	it(
		"no undeclared promoted acceptance spec is changed and runtime engine sources stay untouched",
		function()
			if IS_SEQUESTERED then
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

				local allowed: { [string]: boolean } = {
					[C0117_SPEC] = true,
					[C0282_SPEC] = true,
				}
				local ownPrefix = `{ACC}/{C0635_ID}/`
				local undeclared: { string } = {}
				for _, out in { diff.stdout, untracked.stdout } do
					for rel in string.gmatch(out, "[^\n]+") do
						if
							string.sub(rel, -10) == "/watch.txt"
							or string.sub(rel, 1, #ownPrefix) == ownPrefix
						then
							continue
						end
						if not allowed[rel] then
							table.insert(undeclared, rel)
						end
					end
				end
				t.expect(undeclared).toEqual({})

				-- Non-goal guard: zero runtime/dispatch/.models.toml changes
				local runtimeDiff = process.exec("git", {
					"diff",
					"--no-renames",
					"--name-only",
					baseSha,
					"--",
					"z-nile/engine",
					"z-nile/go",
					".models.toml",
				}, { cwd = TOP })
				t.assert(runtimeDiff.ok, `git diff runtime failed: {runtimeDiff.stderr}`)
				t.expect(trim(runtimeDiff.stdout)).toBe("")
			else
				-- After promotion: prove @tests/lib/pin detects both comment-join and deleted-assertion mutants on both files
				local c0117Text = fs.readFile(`{TOP}/{C0117_SPEC}`)
				local d1 = pin.digest(c0117Text)
				t.expect(
					pin.digest(
						pin.joined(
							c0117Text,
							"-- agent resolves outside .cache (a link to /bin/echo): the dispatcher must refuse to start it"
						)
					) == d1
				).toBe(false)
				t.expect(
					pin.digest(
						pin.without(
							c0117Text,
							't.expect(has(r.stderr, "refusing to start agent")).toBe(true)'
						)
					) == d1
				).toBe(false)

				local c0282Text = fs.readFile(`{TOP}/{C0282_SPEC}`)
				local d2 = pin.digest(c0282Text)
				t.expect(
					pin.digest(
						pin.joined(
							c0282Text,
							"-- the synced PR #51 carries what the engine's union yields: main's rows (approved, ranked) first, then ours; the gate merges it"
						)
					) == d2
				).toBe(false)
				t.expect(
					pin.digest(
						pin.without(
							c0282Text,
							't.expect(has(l, "actor=agent:grok-4-7 effort high\\n")).toBe(true)'
						)
					) == d2
				).toBe(false)
			end
		end
	)
end)
