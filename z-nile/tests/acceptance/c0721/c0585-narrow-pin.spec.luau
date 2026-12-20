--!strict
-- c0721 AC2: z-nile/tests/acceptance/c0599/c0585-narrow.spec.luau MON_HUNKS reconstructs
-- z-nile/tests/acceptance/c0585/monitor.spec.luau byte-for-byte from the pre-c0599 base commit.
-- Requires only @lune/* and @tests/lib/*.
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
local C0585_ID = renamed.id("c0585")
local C0599_ID = renamed.id("c0599")
local MON_SPEC = `{ACC}/{C0585_ID}/monitor.spec.luau`
local NAR_SPEC = `{ACC}/{C0599_ID}/c0585-narrow.spec.luau`
local PRE_C0599_SHA = "6b6d577573eadcc58d77525e22f81c0394927f07"

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in pre-c0599 base blob`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in pre-c0599 base blob`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function extractMonHunks(narText: string): { { old: string, new: string, label: string } }
	local start = string.find(narText, "local MON_HUNKS: { Hunk } = {", 1, true)
	t.assert(start ~= nil, "MON_HUNKS block not found in c0585-narrow.spec.luau")
	local finish = string.find(narText, "\n}\n\nlocal function has(", start :: number, true)
	t.assert(finish ~= nil, "end of MON_HUNKS block not found in c0585-narrow.spec.luau")
	local block = string.sub(narText, start :: number, finish :: number)

	local hunks: { { old: string, new: string, label: string } } = {}
	local pos = 1
	local idx = 0
	while true do
		local oStart, oAfter = string.find(block, "old = [=[", pos, true)
		if oStart == nil then
			break
		end
		local oBodyStart = (oAfter :: number) + 1
		if string.sub(block, oBodyStart, oBodyStart) == "\n" then
			oBodyStart += 1
		end
		local oEnd = string.find(block, "]=],", oBodyStart, true)
		t.assert(oEnd ~= nil, "unterminated old hunk in MON_HUNKS")
		local oldText = string.sub(block, oBodyStart, (oEnd :: number) - 1)

		local nStart, nAfter = string.find(block, "new = [=[", oEnd :: number, true)
		t.assert(nStart ~= nil, "missing new hunk in MON_HUNKS")
		local nBodyStart = (nAfter :: number) + 1
		if string.sub(block, nBodyStart, nBodyStart) == "\n" then
			nBodyStart += 1
		end
		local nEnd = string.find(block, "]=],", nBodyStart, true)
		t.assert(nEnd ~= nil, "unterminated new hunk in MON_HUNKS")
		local newText = string.sub(block, nBodyStart, (nEnd :: number) - 1)

		idx += 1
		table.insert(hunks, { old = oldText, new = newText, label = `MON_HUNKS[{idx}]` })
		pos = (nEnd :: number) + 4
	end
	t.assert(#hunks > 0, "no hunks extracted from MON_HUNKS")
	return hunks
end

return t.spec("c0721 AC2 c0585-narrow MON_HUNKS matches monitor.spec.luau", function(it)
	it("c0585-narrow MON_HUNKS reconstructs monitor.spec.luau byte-for-byte from pre-c0599 base", function()
		local narText = fs.readFile(`{TOP}/{NAR_SPEC}`)
		local monText = fs.readFile(`{TOP}/{MON_SPEC}`)
		local show = process.exec("git", { "show", `{PRE_C0599_SHA}:{MON_SPEC}` }, { cwd = TOP })
		t.assert(show.ok, `git show {PRE_C0599_SHA}:{MON_SPEC} failed: {show.stderr}`)

		local hunks = extractMonHunks(narText)
		local rebuilt = show.stdout
		for _, h in hunks do
			rebuilt = replaceExactOnce(rebuilt, h.old, h.new, h.label)
		end

		t.assert(
			string.find(rebuilt, "ZN_LAUNCHER_TOP", 1, true) ~= nil,
			"rebuilt monitor missing ZN_LAUNCHER_TOP"
		)
		t.assert(
			string.find(rebuilt, ".trackers/next", 1, true) ~= nil,
			"rebuilt monitor missing .trackers/next"
		)
		t.expect(pin.digest(pin.without(rebuilt, 'ZN_LAUNCHER_TOP = ""')) == pin.digest(rebuilt)).toBe(false)

		if IS_SEQUESTERED then
			t.expect(pin.digest(monText)).toBe(pin.digest(rebuilt))
		end
	end)
end)
