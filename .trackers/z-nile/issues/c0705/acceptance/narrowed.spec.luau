--!strict
-- c0705 AC1: z-nile/tests/acceptance/f0630/godview.test.mjs removes only the two AC5 assertions requiring
-- f0020 and f0021 to share data-y and have distinct data-x, preserving all other assertions under a
-- whole-file @tests/lib/pin check; .trackers/z-nile/issues/done/f0630/check.sh updates only G= to the
-- matching digest; no undeclared promoted acceptance spec or z-nile/app file changes.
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
local F0630_ID = renamed.id("f0630")
local C0705_ID = renamed.id("c0705")
local GODVIEW_SPEC = `{ACC}/{F0630_ID}/godview.test.mjs`
local F0630_DIR = `.trackers/z-nile/issues/done/{F0630_ID}`
local F0630_CHECK = `{F0630_DIR}/check.sh`

local REMOVED_Y =
	'  assert.equal(n1.getAttribute("data-y"), n2.getAttribute("data-y"), "parallel runnable units f0020 and f0021 share the same vertical y row");\n'
local REMOVED_X =
	'  assert.notEqual(n1.getAttribute("data-x"), n2.getAttribute("data-x"), "parallel runnable units f0020 and f0021 sit side by side at distinct x coordinates");\n'

local OLD_G = "G=7d205c6ae835d7291a5a34f74df81b270d2db4bda4f0feb1ffa36017fa5e68c4"
local NEW_G = "G=ea4aa11d6c6b14eba7fd2b96d30ea1037b6c8a5765ef4ec84ed9d020e8412220"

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

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

return t.spec("c0705 narrowed f0630 godview AC5 pinned", function(it)
	it(
		"godview.test.mjs removes only the two AC5 data-y/data-x assertions while preserving all kept AC5 assertions",
		function()
			t.expect(fs.isFile(`{TOP}/{GODVIEW_SPEC}`)).toBe(true)
			t.expect(fs.isFile(`{TOP}/{F0630_CHECK}`)).toBe(true)
			local text = fs.readFile(`{TOP}/{GODVIEW_SPEC}`)
			local checkText = fs.readFile(`{TOP}/{F0630_CHECK}`)

			-- Permanent structural invariants (hold both sequestered and after promotion)
			t.expect(has(text, trim(REMOVED_Y))).toBe(false)
			t.expect(has(text, trim(REMOVED_X))).toBe(false)

			local kept = {
				'test("AC5: Running group aligns parallel-runnable items side by side with mocked Start/Stop/Pause/Resume controls (f0566) and mocked river raft-bundling controls (f0565)", async () => {',
				"const n1 = h.elOf('.gv-river [data-node-id=\"f0020\"]');",
				"const n2 = h.elOf('.gv-river [data-node-id=\"f0021\"]');",
				'assert.equal(n1.getAttribute("data-node-state"), "active");',
				'assert.equal(n2.getAttribute("data-node-state"), "active");',
				'const pBadge = h.elOf("[data-parallel-count]");',
				'assert.ok(pBadge && Number(pBadge.getAttribute("data-parallel-count")) >= 2, "Running band displays visible parallelism indicator >= 2");',
				"const runSlot = h.elOf('[data-slot=\"god.run-controls\"]');",
				'assert.ok(runMark && runMark.getAttribute("data-owner") === "f0566", "god.run-controls is marked Mock · f0566");',
				'for (const label of ["Start", "Stop", "Pause", "Resume"]) {',
				"const bSlot = h.elOf('[data-slot=\"god.bundling\"]');",
				'assert.ok(bMark && bMark.getAttribute("data-owner") === "f0565", "god.bundling is marked Mock · f0565");',
				'assert.ok(bMark.querySelectorAll("button[data-act]").length >= 1, "god.bundling has interactive bundling control");',
			}
			for _, needle in kept do
				t.expect(has(text, needle)).toBe(true)
			end

			t.expect(has(checkText, 'pinned "$G" "$A/godview.test.mjs" AC5')).toBe(true)

			-- Mutant kills on @tests/lib/pin (hold both sequestered and after promotion)
			local selfDigest = pin.digest(text)
			local joined = pin.joined(text, "// Mocked river raft-bundling controls owned by f0565")
			t.expect(pin.digest(joined) == selfDigest).toBe(false)
			local dropped = pin.without(
				text,
				'assert.ok(pBadge && Number(pBadge.getAttribute("data-parallel-count")) >= 2, "Running band displays visible parallelism indicator >= 2");'
			)
			t.expect(pin.digest(dropped) == selfDigest).toBe(false)

			-- Whole-file merge-base pins (while sequestered)
			if IS_SEQUESTERED then
				local baseSha = mergeBase()
				local showSpec = process.exec("git", { "show", `{baseSha}:{GODVIEW_SPEC}` }, { cwd = TOP })
				t.assert(showSpec.ok, `git show {baseSha}:{GODVIEW_SPEC} failed: {showSpec.stderr}`)
				local wantSpec = showSpec.stdout
				wantSpec = replaceExactOnce(wantSpec, REMOVED_Y, "", `{GODVIEW_SPEC} data-y`)
				wantSpec = replaceExactOnce(wantSpec, REMOVED_X, "", `{GODVIEW_SPEC} data-x`)
				t.expect(pin.digest(text)).toBe(pin.digest(wantSpec))

				local showCheck = process.exec("git", { "show", `{baseSha}:{F0630_CHECK}` }, { cwd = TOP })
				t.assert(showCheck.ok, `git show {baseSha}:{F0630_CHECK} failed: {showCheck.stderr}`)
				local wantCheck = replaceExactOnce(showCheck.stdout, OLD_G, NEW_G, `{F0630_CHECK} G=`)
				t.expect(pin.digest(checkText)).toBe(pin.digest(wantCheck))
			end
		end
	)

	it("no undeclared promoted acceptance spec, done check.sh, or z-nile/app file is changed", function()
		if IS_SEQUESTERED then
			local baseSha = mergeBase()
			local diff = process.exec("git", {
				"diff",
				"--no-renames",
				"--name-only",
				baseSha,
				"--",
				ACC,
				"z-nile/app",
				"z-nile/tests/tooling/app-live.node.js",
				".trackers/z-nile/issues/done",
			}, { cwd = TOP })
			t.assert(diff.ok, `git diff failed: {diff.stderr}`)
			local untracked = process.exec("git", {
				"ls-files",
				"--others",
				"--exclude-standard",
				"--",
				ACC,
				"z-nile/app",
				"z-nile/tests/tooling/app-live.node.js",
				".trackers/z-nile/issues/done",
			}, { cwd = TOP })
			t.assert(untracked.ok, `git ls-files failed: {untracked.stderr}`)

			local allowed: { [string]: boolean } = {
				[GODVIEW_SPEC] = true,
				[F0630_CHECK] = true,
			}
			local ownPrefix = `{ACC}/{C0705_ID}/`
			local ownDonePrefix = `.trackers/z-nile/issues/done/{C0705_ID}/`
			local undeclared: { string } = {}
			for _, out in { diff.stdout, untracked.stdout } do
				for rel in string.gmatch(out, "[^\n]+") do
					if
						(string.sub(rel, 1, #ACC + 1) == `{ACC}/` and string.sub(rel, -10) == "/watch.txt")
						or string.sub(rel, 1, #ownPrefix) == ownPrefix
						or string.sub(rel, 1, #ownDonePrefix) == ownDonePrefix
					then
						continue
					end
					if not allowed[rel] then
						table.insert(undeclared, rel)
					end
				end
			end
			t.expect(undeclared).toEqual({})
		else
			-- After promotion: prove @tests/lib/pin detects both comment-join and deleted-pin mutants on done/f0630/check.sh
			local checkText = fs.readFile(`{TOP}/{F0630_CHECK}`)
			local d = pin.digest(checkText)
			local joined = pin.joined(
				checkText,
				"# Digest check over acceptance test + harness + facts, masking tracker IDs so path rewrites never break the pin."
			)
			t.expect(pin.digest(joined) == d).toBe(false)
			local dropped = pin.without(checkText, 'pinned "$G" "$A/godview.test.mjs" AC5')
			t.expect(pin.digest(dropped) == d).toBe(false)
		end
	end)
end)
