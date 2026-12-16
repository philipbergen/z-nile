--!strict
-- The tooling's text scanners that the hostile sweep runs (zz-arch skill, lesson scanning-loops-advance): one case per
-- public function whose loops walk a text. tests/lib/loops.luau's list names these cases in its `sweep` field. A new
-- text scanner adds its case here; tests/acceptance/c0193/scanners.spec.luau runs them all.
local hostile = require("./hostile")

local scanners = {}

local RAFT_HEAD = '#!/bin/sh\ncheck "RC0: gate" true\n'
local RAFT_RENDERED = RAFT_HEAD .. "finish\n"

scanners.CASES = {
	{
		name = "graph.stripComments",
		module = "@znile/lib/graph",
		call = "m.stripComments(text)",
		witness = { text = "a --c\nb", result = "a \nb" },
	},
	{
		name = "testgraph.stripComments",
		module = "@tests/lib/graph",
		call = "m.stripComments(text)",
		witness = { text = "a --c\nb", result = "a \nb" },
	},
	{
		name = "paths.rewrite",
		module = "@znile/engine/paths",
		call = 'm.rewrite(text, { c0001 = ".trackers/z-nile/issues/active/c0001" })',
		witness = {
			text = "see .trackers/z-nile/issues/c0001/c0001.md",
			result = "see .trackers/z-nile/issues/active/c0001/c0001.md",
		},
	},
	{
		name = "ids.rewritePaths",
		module = "@znile/engine/ids",
		call = 'm.rewritePaths(text, { c0001 = "c0002" }, { "pickman", "z-nile" })',
		witness = { text = "tests/acceptance/c0001/a.spec", result = "tests/acceptance/c0002/a.spec" },
	},
	{
		name = "ids.rewrite",
		module = "@znile/engine/ids",
		call = 'm.rewrite(text, { c0001 = "c0002" })',
		witness = { text = "c0001 and c0001", result = "c0002 and c0002" },
	},
	{
		name = "skills.oldLessonIds",
		module = "@znile/engine/skills",
		call = '#m.oldLessonIds(text, { ["zz-test/pin"] = true })',
		witness = { text = "see testing/pin and x", result = "1" },
	},
	{
		name = "skills.oldNames",
		module = "@znile/engine/skills",
		call = "#m.oldNames(text)",
		witness = { text = "the " .. "testing" .. " skill", result = "1" },
	},
	{
		name = "loops.find",
		module = "@tests/lib/loops",
		-- the text goes into a body line that names the bound n, so every text reaches writes()'s `while at do` loop
		call = '#m.find("while i < n do\\n\\tx(" .. text .. "n" .. text .. ")\\n\\ti += 1\\nend\\n")',
		witness = { text = "", result = "1" },
	},
	{
		name = "raftcheck.judge",
		module = "@znile/engine/raftcheck",
		call = `m.judge(text, {string.format("%q", RAFT_RENDERED)})`,
		prefix = RAFT_HEAD .. 'check "RC1: ',
		witness = { text = '" true\nfinish\n', result = "nil" },
	},
	{
		name = "boundcmd.check",
		module = "@znile/engine/boundcmd",
		call = "m.check(text, { background = true }).ok",
		witness = { text = "lune run probe.luau", result = "false" },
	},
	{
		-- f0437 slice 2: the deletion log of git, read line by line for the documents it names
		name = "unitsfacts.parseWithdrawn",
		module = "@znile/engine/unitsfacts",
		call = "#m.parseWithdrawn(text, {})",
		prefix = "@@\t2026-11-20\ts\nz/.tracker/issues/c0261/c0261.md\n",
		witness = { text = "z/.tracker/issues/c0262/c0262.md\n", result = "2" },
	},
	{
		name = "trace.splitLines",
		module = "@znile/engine/trace",
		call = 'table.concat(m.splitLines(text), "|")',
		witness = { text = "a\nb", result = "a|b" },
	},
	{
		name = "modelpreflight.parseCatalog",
		module = "@znile/engine/modelpreflight",
		call = 'table.concat((m.parseCatalog("agy", text)), "|")',
		witness = { text = "gemini-4-neon-high\tGemini 4 Neon (High)\n", result = "gemini-4-neon-high" },
	},
	{
		name = "checkpaths.lintText",
		module = "@znile/engine/checkpaths",
		call = '#m.lintText(text, { home = "z-nile", own = {}, present = function() return false end })',
		witness = { text = "test -f src/gone.luau\n", result = "1" },
	},
	{
		name = "checkdesign.problems",
		module = "@znile/engine/checkdesign",
		call = '#m.problems({ id = "c0001", doc = text, checkSh = text, acceptance = { ["a.spec.luau"] = text }, basePaths = {}, pending = {}, home = "z-nile", homes = { "z-nile" } })',
		witness = {
			text = "## Regression guard\nOverrides: none\n## Acceptance criteria\n### Checked\n- AC1: x\n",
			result = "1",
		},
	},
	{
		name = "checkdesign.statesOf",
		module = "@znile/engine/checkdesign",
		call = 'table.concat(m.statesOf(text), "|")',
		witness = { text = "- E1 (run, read): q", result = "run|read" },
	},
	{
		name = "speccache.parseLsTree",
		module = "@tests/lib/speccache",
		call = "m.parseLsTree(text) ~= nil",
		witness = {
			text = "100644 blob 1111111111111111111111111111111111111111\tz-nile/tests/run.luau\0",
			result = "true",
		},
	},
	{
		name = "speccache.parseStatus",
		module = "@tests/lib/speccache",
		call = "#m.parseStatus(text)",
		witness = { text = " M pickman/src/A.luau\0", result = "1" },
	},
	{
		name = "speccache.parseInputs",
		module = "@tests/lib/speccache",
		call = "m.parseInputs(text) ~= nil",
		witness = { text = "tests/a.spec.luau\t*\n", result = "true" },
	},
	{
		name = "sendback.parse",
		module = "@znile/engine/sendback",
		call = '(select(2, m.parse(text)) or "ok")',
		prefix = "# rework\n## W1 (design, 2026-11-20T18:42:00Z)\n- guess: none\n- rejected: "
			.. string.rep("a", 64)
			.. "\n- owner: ",
		witness = { text = "fix layout\n", result = "ok" },
	},
	{
		name = "sendback.docGuard",
		module = "@znile/engine/sendback",
		call = '(m.docGuard("---\\ndesign: ready\\nstatus: prepared-a-b-c\\n---\\nbody\\n", text) or "ok")',
		prefix = "---\ndesign: draft\nstatus: new-a-b-c\n---\n",
		witness = { text = "body\n", result = "ok" },
	},
	{
		name = "goreach.scanStrings",
		module = "@znile/engine/goreach",
		call = "#m.scanStrings(text)",
		witness = { text = 'local s = "hi"', result = "1" },
	},
	{
		name = "goreach.scanRequires",
		module = "@znile/engine/goreach",
		call = "#m.scanRequires(text)",
		witness = { text = "local x = req" .. 'uire("@tests/lib/t")', result = "1" },
	},
	{
		name = "goreach.scanRuntimeLoads",
		module = "@znile/engine/goreach",
		call = "#m.scanRuntimeLoads(text)",
		prefix = "local hostile = 1\nlocal c = { module = ",
		witness = { text = "dynVar }", result = "1" },
	},
	{
		name = "goreach.namedAliases",
		module = "@znile/engine/goreach",
		call = "#m.namedAliases(text)",
		witness = {
			text = 'local p = "@znile/engine/goreach"',
			result = "1",
		},
	},
	{
		name = "goreach.executesZn",
		module = "@znile/engine/goreach",
		call = "m.executesZn(text)",
		prefix = 'local r = fixture.exec(".", "./zn", ',
		witness = { text = '{ "list" })', result = "true" },
	},
	{
		name = "bindvet.parseMessage",
		module = "@znile/engine/bindvet",
		call = '(m.parseMessage(text) and "ok" or "nil")',
		prefix = "R0311: bind f0612\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0311/",
		witness = { text = "trace.md\n", result = "ok" },
	},
} :: { hostile.Case }

-- the repository file each case's module names, by alias: `@znile/` is z-nile/, `@tests/` z-nile/tests/, `@scripts/`
-- scripts/. An alias not listed maps to "?", which no file equals, so loops.problems refuses a sweep that names it.
local ALIASES: { [string]: string } =
	{ ["@znile/"] = "z-nile/", ["@tests/"] = "z-nile/tests/", ["@scripts/"] = "scripts/" }

function scanners.files(): { [string]: string }
	local out: { [string]: string } = {}
	for _, c in scanners.CASES do
		local file = "?"
		local m: string = c.module or ""
		for alias, root in ALIASES do
			if string.sub(m, 1, #alias) == alias then
				file = root .. string.sub(m, #alias + 1) .. ".luau"
			end
		end
		out[c.name] = file
	end
	return out
end

-- The characters the scanners above compare a character with, beyond hostile.ALPHABET's: path and mention characters.
-- scanners.spec checks that every one-character literal a case's module compares is in the alphabet or on
-- `scanners.EXCEPT` (case name -> character -> why none is needed).
scanners.ALPHABET = {} :: { string }
for _, c in hostile.ALPHABET do
	table.insert(scanners.ALPHABET, c)
end
for _, c in { ".", "/", "@", "~", ")", "<", "&", ";", ">", "|", "}" } do
	table.insert(scanners.ALPHABET, c)
end
scanners.EXCEPT = {
	["checkpaths.lintText"] = {
		["!"] = "compared only as a tokenized shell word (words[i - 2] == '!') for negated file tests, not in a character-scanning loop",
	},
	["skills.oldLessonIds"] = {
		[":"] = "compared only by parseFrontmatter's YAML scalar helper on a line's first character, not inside oldLessonIds",
		["?"] = "compared only by parseFrontmatter's YAML scalar helper on a line's first character, not inside oldLessonIds",
		L = "compared only by readlinks on perl output (string.sub(part, 1, 1) == 'L'), not inside oldLessonIds",
	},
	["skills.oldNames"] = {
		[":"] = "compared only by parseFrontmatter's YAML scalar helper on a line's first character, not inside oldNames",
		["?"] = "compared only by parseFrontmatter's YAML scalar helper on a line's first character, not inside oldNames",
		L = "compared only by readlinks on perl output (string.sub(part, 1, 1) == 'L'), not inside oldNames",
	},
	["unitsfacts.parseWithdrawn"] = {
		R = "compared only by kindOf, on an id the scan has already matched; the scan itself holds R as one character of a pattern class, and the hostile alphabet feeds every character beside the needle",
	},
	["speccache.parseLsTree"] = {
		R = "git status porcelain XY flag compared in parseStatus/snapshot, never in parseLsTree's NUL-split loop",
		C = "git status porcelain XY flag compared in parseStatus, never in parseLsTree's NUL-split loop",
		D = "git status porcelain XY flag compared in snapshot, never in parseLsTree's NUL-split loop",
		U = "git status porcelain unmerged flag compared in snapshot, never in parseLsTree's NUL-split loop",
		["*"] = "inputs.tsv wildcard rule compared in classify/extraDigest, never in parseLsTree's NUL-split loop",
		["0"] = "git ls-files --stage number compared in readStageEntries, never in parseLsTree's NUL-split loop",
	},
	["speccache.parseStatus"] = {
		R = "git status rename flag checked only on the 2-char XY prefix after NUL split; numeric for loop advances by 1 per record",
		C = "git status copy flag checked only on the 2-char XY prefix after NUL split; numeric for loop advances by 1 per record",
		D = "git status deletion flag compared in snapshot overlay, never in parseStatus",
		U = "git status unmerged flag compared in snapshot overlay, never in parseStatus",
		["*"] = "inputs.tsv wildcard rule compared in classify/extraDigest, never in parseStatus",
		["0"] = "git ls-files --stage number compared in readStageEntries, never in parseStatus",
	},
	["speccache.parseInputs"] = {
		R = "git status porcelain XY flag compared in parseStatus/snapshot, never in parseInputs (delegates to select.parseInputs)",
		C = "git status porcelain XY flag compared in parseStatus, never in parseInputs (delegates to select.parseInputs)",
		D = "git status porcelain XY flag compared in snapshot, never in parseInputs (delegates to select.parseInputs)",
		U = "git status porcelain unmerged flag compared in snapshot, never in parseInputs (delegates to select.parseInputs)",
		["*"] = "inputs.tsv wildcard rule compared in classify/extraDigest and select.parseInputs after line split; fixed gmatch advances every line",
		["0"] = "git ls-files --stage number compared in readStageEntries, never in parseInputs",
	},
	["bindvet.parseMessage"] = {
		A = "git diff-tree raw status flag checked in judgeDelta, never in parseMessage (no character-scanning loop)",
		D = "git diff-tree raw status flag checked in judgeDelta, never in parseMessage (no character-scanning loop)",
	},
} :: { [string]: { [string]: string } }

-- the scanners' own needles: the strings their loops look for, each fed with every wider character on either side
scanners.NEEDLES = {
	"tests/acceptance/c0001",
	".trackers/z-nile/issues/c0001",
	"pickman/",
	".claude/" .. "skills/" .. "testing" .. "/",
	"the " .. "testing" .. " skill",
	"zz-test/pin",
	"env -",
	"lune -",
	"python -",
	"grep -",
} :: { string }

-- The texts the sweep feeds each: every text of up to 4 hostile characters, every text of up to 3 characters over the
-- wider alphabet, and each scanner's own needles with every wider character on either side, so a scanner that matches
-- a needle meets the characters next to it. (A case with a guard on its input, such as a check line that must start
-- with a template, sets `prefix` on its Case; raftcheck.judge's starts with the rendered RC0 head and ends with
-- `check "RC1: `, or the sweep never reaches its loops.) Every case has a `witness`: an input and the result only the
-- scanner's work gives, so a call that never reaches the scanner's loops (a map of the wrong shape, a changed
-- signature) fails; scanners.spec requires it.
function scanners.texts(): { string }
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	local function add(s: string)
		if not seen[s] then
			seen[s] = true
			table.insert(out, s)
		end
	end
	for _, s in hostile.texts() do
		add(s)
	end
	for _, s in hostile.texts(scanners.ALPHABET, 3) do
		add(s)
	end
	for _, n in scanners.NEEDLES do
		for _, c in scanners.ALPHABET do
			add(n .. c)
			add(c .. n)
		end
	end
	return out
end

return scanners
