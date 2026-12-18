--!strict
-- The tooling's text scanners that the hostile sweep runs (zz-arch skill, lesson scanning-loops-advance): one case per
-- public function whose loops walk a text. tests/lib/loops.luau's list names these cases in its `sweep` field. A new
-- text scanner adds its case here; tests/acceptance/c0193/scanners.spec.luau runs them all.
local hostile = require("./hostile")

local scanners = {}

scanners.CASES = {
	{
		name = "testgraph.stripComments",
		module = "@tests/lib/graph",
		call = "m.stripComments(text)",
		witness = { text = "a --c\nb", result = "a \nb" },
	},
	{
		name = "loops.find",
		module = "@tests/lib/loops",
		-- the text goes into a body line that names the bound n, so every text reaches writes()'s `while at do` loop
		call = '#m.find("while i < n do\\n\\tx(" .. text .. "n" .. text .. ")\\n\\ti += 1\\nend\\n")',
		witness = { text = "", result = "1" },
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
} :: { hostile.Case }

-- the repository file each case's module names, by alias: `@znile/` is z-nile/, `@tests/` z-nile/tests/ (c0524: the
-- root scripts/ holds no Luau after the cutover, so its alias left the map). An alias not listed maps to "?", which
-- no file equals, so loops.problems refuses a sweep that names it.
local ALIASES: { [string]: string } = { ["@znile/"] = "z-nile/", ["@tests/"] = "z-nile/tests/" }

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
