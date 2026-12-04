--!strict
-- f0484 AC7: behavioral guards for compact preservation of origin-snapshot.md, ready/stop byte-for-byte
-- origin-snapshot.md moves, guard-bash refusal of `import --owner-idea`, and scanner registration.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ROOT = ".trackers/pickman"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function hookCheck(command: string): number
	local payload = serde.encode("json", {
		tool_name = "Bash",
		tool_input = { command = command },
	})
	local r = process.exec("lune", { "run", "z-nile/guard-bash" }, {
		cwd = TOP,
		stdin = payload,
	})
	return r.code
end

return t.spec("f0484 compact, move, boundcmd, and scanner guards", function(it)
	it(
		"enforces compact preservation, ready/stop snapshot moves, boundcmd refusal, and scanner registration",
		function()
			local snapBody = "# Imported\n\nMentions f0100 verbatim.\n"
			local f = trackerfix.new("f0484-bridge-guards", {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				[".trackers/next"] = "issue 101 quiet-copper-falcon\nraft 11 quiet-copper-falcon\n",
				["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
				[`{ROOT}/issues/f0100/f0100.md`] = table.concat({
					"---",
					"id: f0100",
					"type: feature",
					"title: Imported",
					"slug: imported",
					"raft: ",
					"depends_on: []",
					"emergent: false",
					"design: ready",
					"created: 2026-12-04",
					"origin: ENG-100",
					`status: {PREPARED}`,
					"---",
					"",
					"# f0100",
					"",
					"## Problem",
					"Problem.",
					"",
					"## Solution",
					"Solution.",
					"",
					"## Design",
					"Design.",
					"",
					"## Regression guard",
					"Overrides: none",
					"",
					"## Acceptance criteria",
					"- AC1: ok",
					"",
					"## Test plan",
					"- ok",
					"",
				}, "\n"),
				[`{ROOT}/issues/f0100/check.sh`] = CHECK,
				[`{ROOT}/issues/f0100/origin-snapshot.md`] = snapBody,
			})

			-- 1. ready <issue> and stop <raft> move origin-snapshot.md byte-for-byte with the issue folder
			trackerfix.trOk(f, f.main, { "ready", "f0100" })
			t.expect(fs.isFile(`{f.main}/{ROOT}/issues/active/f0100/origin-snapshot.md`)).toBe(true)
			t.expect(fs.readFile(`{f.main}/{ROOT}/issues/active/f0100/origin-snapshot.md`)).toBe(snapBody)

			local raftId = string.match(
				fs.readFile(`{f.main}/{ROOT}/issues/active/f0100/f0100.md`),
				"\nraft:%s*(R%d%d%d%d)"
			) :: string
			t.expect(raftId ~= nil).toBe(true)
			trackerfix.trOk(f, f.main, { "stop", raftId })
			t.expect(fs.isFile(`{f.main}/{ROOT}/issues/f0100/origin-snapshot.md`)).toBe(true)
			t.expect(fs.readFile(`{f.main}/{ROOT}/issues/f0100/origin-snapshot.md`)).toBe(snapBody)

			-- 2. compact renumbers f0100 -> f0001 while keeping origin-snapshot.md text intact
			local compactWt = trackerfix.trOk(f, f.main, { "worktree", "compact-snap" })
			trackerfix.trOk(f, compactWt, { "compact" })
			t.expect(fs.isFile(`{compactWt}/{ROOT}/issues/f0001/origin-snapshot.md`)).toBe(true)
			t.expect(fs.readFile(`{compactWt}/{ROOT}/issues/f0001/origin-snapshot.md`)).toBe(snapBody)

			-- 3. guard-bash refuses `import --owner-idea` while allowing normal `import` and `bridge sync`
			t.expect(hookCheck("./zn import ENG-123 --owner-idea")).toBe(2)
			t.expect(hookCheck("zn import ENG-123 --owner-idea")).toBe(2)
			t.expect(hookCheck("./zn import ENG-123 --project pickman")).toBe(0)
			t.expect(hookCheck("./zn bridge sync")).toBe(0)

			-- 4. z-nile/tests/lib/scanners.luau registers f0484's text-scanning functions (zz-arch Rule 9)
			local scannersText = fs.readFile(`{TOP}/z-nile/tests/lib/scanners.luau`)
			t.expect(string.find(scannersText, '"bridges.parse"', 1, true) ~= nil).toBe(true)
			t.expect(string.find(scannersText, '"bridgemd.detect"', 1, true) ~= nil).toBe(true)
			t.expect(string.find(scannersText, '"bridgemd.normalizeMarkdown"', 1, true) ~= nil).toBe(true)
			t.expect(string.find(scannersText, '"bridgeledger.parse"', 1, true) ~= nil).toBe(true)
		end
	)
end)
