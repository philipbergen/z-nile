--!strict
-- d0573 AC1: z-nile/tests/acceptance/c0520/frontmatter-store.spec.luau replaces its legacy
-- document filename literal with Go string concatenation so c0044/guard.spec.luau passes,
-- keeps the runtime legacy-document error check and c0044/guard.spec.luau unrelaxed, and
-- preserves all unaffected lines under whole-file @tests/lib/pin checks.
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
local C0520_STORE = `{ACC}/{renamed.id("c0520")}/frontmatter-store.spec.luau`
local C0044_GUARD = `{ACC}/{renamed.id("c0044")}/guard.spec.luau`
local LEGACY = "[fdcR]%d%d%d%d%-[a-z][%w%-]*%.md"

-- Build the old and new Go lines by concatenation so this spec itself never matches LEGACY.
local LINE_PREFIX = '\twriteFile(t, base, ".trackers/z-nile/issues/c0032/c0032-'
local LINE_SUFFIX = 'old-slug.md", "---\\nid: c0032\\nslug: old-slug\\n---\\n")'
local OLD_LINE = LINE_PREFIX .. LINE_SUFFIX
local NEW_LINE = LINE_PREFIX .. '" + "' .. LINE_SUFFIX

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

return t.spec("d0573 c0520 legacy literal replaced and pinned", function(it)
	it(
		"c0520/frontmatter-store.spec.luau uses concatenated Go path with zero legacy-pattern matches and preserves unaffected lines under whole-file pin checks",
		function()
			-- 1. Permanent invariants (hold both sequestered and after promotion)
			local storeText = fs.readFile(`{TOP}/{C0520_STORE}`)
			local hits: { string } = {}
			for n, line in string.split(storeText, "\n") do
				local hit = string.match(line, LEGACY)
				if hit then
					table.insert(hits, `{C0520_STORE}:{n}: {hit}`)
				end
			end
			t.expect(table.concat(hits, "\n")).toBe("")

			-- Concatenated Go path and runtime legacy-document error assertion remain intact
			t.expect(
				string.match(
					storeText,
					'writeFile%(t, base, "%.trackers/z%-nile/issues/c%d+/c%d+%-" %+ "old%-slug%.md"'
				) ~= nil
			).toBe(true)
			t.expect(has(storeText, 'strings.Contains(err.Error(), "legacy document name")')).toBe(true)

			-- Non-goal: c0044/guard.spec.luau keeps the LEGACY pattern and does not exempt frontmatter-store
			local guardText = fs.readFile(`{TOP}/{C0044_GUARD}`)
			t.expect(has(guardText, 'local LEGACY = "[fdcR]%d%d%d%d%-[a-z][%w%-]*%.md"')).toBe(true)
			t.expect(has(guardText, "frontmatter-store.spec.luau")).toBe(false)

			-- 2. Sequestered-only whole-file merge-base pin, mutant kills, and zero-undeclared-override check
			if IS_SEQUESTERED then
				local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
				t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
				local baseSha = trim(mb.stdout)

				local showStore = process.exec("git", { "show", `{baseSha}:{C0520_STORE}` }, { cwd = TOP })
				t.assert(showStore.ok, `git show {baseSha}:{C0520_STORE} failed: {showStore.stderr}`)
				local wantStore = replaceExactOnce(showStore.stdout, OLD_LINE, NEW_LINE, C0520_STORE)
				-- Exact text check (preserves embedded Go indentation tabs) + pin.digest mutant kills
				t.expect(storeText).toBe(wantStore)
				local wantDigest = pin.digest(wantStore)
				t.expect(pin.digest(storeText)).toBe(wantDigest)
				local joined =
					pin.joined(storeText, "-- 2. Inject and run sequestered black-box acceptance tests")
				t.expect(pin.digest(joined) == wantDigest).toBe(false)
				local dropped = pin.without(
					storeText,
					't.expect(string.find(ownStore.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)'
				)
				t.expect(pin.digest(dropped) == wantDigest).toBe(false)

				-- Zero undeclared promoted acceptance spec changes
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
					[C0520_STORE] = true,
				}
				local ownPrefix = `{ACC}/{renamed.id("d0573")}/`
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
			end
		end
	)
end)
