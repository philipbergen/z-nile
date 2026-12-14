--!strict
-- c0572 AC2: Overridden promoted acceptance specs (c0117/models.spec.luau and
-- c0474/pin-scope.spec.luau) and z-nile/tests/tooling/models-pin.spec.luau preserve all
-- unaffected assertions under whole-file @tests/lib/pin checks, with zero undeclared
-- promoted-spec edits while sequestered.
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
local C0117_MODELS = `{ACC}/{renamed.id("c0117")}/models.spec.luau`
local C0474_PINSCOPE = `{ACC}/{renamed.id("c0474")}/pin-scope.spec.luau`
local MODELS_PIN = "z-nile/tests/tooling/models-pin.spec.luau"

local C0117_OLD = table.concat({
	"\t\t\tt.expect(models.settings({}).stallSeconds).toBe(300)",
	"\t\t\tt.expect(models.settings({}).toolSeconds).toBe(900)",
}, "\n")

local C0117_NEW = table.concat({
	"\t\t\tt.expect(models.settings({}).stallSeconds).toBe(900)",
	"\t\t\tt.expect(models.settings({}).toolSeconds).toBe(2400)",
}, "\n")

local PINSCOPE_OLD = table.concat({
	"\t\t\t-- Dispatch settings and agent caps unchanged",
	"\t\t\tt.expect(models.settings(rootLayers)).toEqual(models.settings(frozenLayers))",
}, "\n")

local PINSCOPE_NEW = table.concat({
	"\t\t\t-- Dispatch auto_merge, timeout invariants, and agent caps preserved",
	"\t\t\tlocal rootSettings = models.settings(rootLayers)",
	"\t\t\tlocal frozenSettings = models.settings(frozenLayers)",
	"\t\t\tt.expect(rootSettings.autoMerge).toEqual(frozenSettings.autoMerge)",
	"\t\t\tt.expect(rootSettings.stallSeconds > 0).toBe(true)",
	"\t\t\tt.expect(rootSettings.toolSeconds >= rootSettings.stallSeconds).toBe(true)",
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

return t.spec("c0572 overridden promoted specs pinned", function(it)
	it(
		"c0117/models.spec.luau, c0474/pin-scope.spec.luau, and models-pin.spec.luau preserve unaffected assertions under whole-file pin checks",
		function()
			-- 1. Permanent structural invariants (hold both sequestered and after promotion)
			local c0117Text = fs.readFile(`{TOP}/{C0117_MODELS}`)
			t.expect(has(c0117Text, "t.expect(models.settings({}).stallSeconds).toBe(900)")).toBe(true)
			t.expect(has(c0117Text, "t.expect(models.settings({}).toolSeconds).toBe(2400)")).toBe(true)
			t.expect(has(c0117Text, "t.expect(models.settings({}).stallSeconds).toBe(300)")).toBe(false)
			t.expect(has(c0117Text, "t.expect(models.settings({}).toolSeconds).toBe(900)")).toBe(false)
			-- Synthetic inline ROOT and closer-file override assertions stay intact
			t.expect(has(c0117Text, "stall_seconds = 300")).toBe(true)
			t.expect(has(c0117Text, "t.expect(models.settings({ root, item }).toolSeconds).toBe(600)"))
				.toBe(true)

			local pinScopeText = fs.readFile(`{TOP}/{C0474_PINSCOPE}`)
			t.expect(
				has(
					pinScopeText,
					"t.expect(models.settings(rootLayers)).toEqual(models.settings(frozenLayers))"
				)
			).toBe(false)
			t.expect(has(pinScopeText, "t.expect(rootSettings.autoMerge).toEqual(frozenSettings.autoMerge)"))
				.toBe(true)
			t.expect(has(pinScopeText, "t.expect(rootSettings.stallSeconds > 0).toBe(true)")).toBe(true)
			t.expect(
				has(
					pinScopeText,
					"t.expect(rootSettings.toolSeconds >= rootSettings.stallSeconds).toBe(true)"
				)
			)
				.toBe(true)
			t.expect(has(pinScopeText, "FROZEN_TOML_SHA256")).toBe(true)
			t.expect(has(pinScopeText, "FROZEN_PIN_SHA256")).toBe(true)

			local modelsPinText = fs.readFile(`{TOP}/{MODELS_PIN}`)
			t.expect(
				has(modelsPinText, "t.expect(models.settings(layers)).toEqual(models.settings(frozenLayers))")
			)
				.toBe(false)
			t.expect(has(modelsPinText, "t.expect(rootSettings.autoMerge).toEqual(frozenSettings.autoMerge)"))
				.toBe(true)
			t.expect(has(modelsPinText, "t.expect(rootSettings.stallSeconds > 0).toBe(true)")).toBe(true)
			t.expect(
				has(
					modelsPinText,
					"t.expect(rootSettings.toolSeconds >= rootSettings.stallSeconds).toBe(true)"
				)
			)
				.toBe(true)
			t.expect(has(modelsPinText, "root-5e8f5eaa4.models.toml")).toBe(true)

			-- 2. Sequestered-only whole-file merge-base pins, mutant kills, and zero-undeclared-override check
			if IS_SEQUESTERED then
				local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
				t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
				local baseSha = trim(mb.stdout)

				local showC0117 = process.exec("git", { "show", `{baseSha}:{C0117_MODELS}` }, { cwd = TOP })
				t.assert(showC0117.ok, `git show {baseSha}:{C0117_MODELS} failed: {showC0117.stderr}`)
				local wantC0117 = replaceExactOnce(showC0117.stdout, C0117_OLD, C0117_NEW, C0117_MODELS)
				local digestC0117 = pin.digest(wantC0117)
				t.expect(pin.digest(c0117Text)).toBe(digestC0117)
				local joinedC0117 = pin.joined(
					c0117Text,
					"-- the fallback was not named in the closer file; it still runs at the role's cap and effort"
				)
				t.expect(pin.digest(joinedC0117) == digestC0117).toBe(false)
				local droppedC0117 =
					pin.without(c0117Text, "t.expect(models.settings({ root, item }).toolSeconds).toBe(600)")
				t.expect(pin.digest(droppedC0117) == digestC0117).toBe(false)

				local showPinScope = process.exec(
					"git",
					{ "show", `{baseSha}:{C0474_PINSCOPE}` },
					{ cwd = TOP }
				)
				t.assert(showPinScope.ok, `git show {baseSha}:{C0474_PINSCOPE} failed: {showPinScope.stderr}`)
				local wantPinScope =
					replaceExactOnce(showPinScope.stdout, PINSCOPE_OLD, PINSCOPE_NEW, C0474_PINSCOPE)
				local digestPinScope = pin.digest(wantPinScope)
				t.expect(pin.digest(pinScopeText)).toBe(digestPinScope)
				local joinedPinScope = pin.joined(
					pinScopeText,
					"-- Dispatch auto_merge, timeout invariants, and agent caps preserved"
				)
				t.expect(pin.digest(joinedPinScope) == digestPinScope).toBe(false)
				local droppedPinScope = pin.without(
					pinScopeText,
					"t.expect(rootLayer.clis.agent.max_calls).toBe(frozenLayer.clis.agent.max_calls)"
				)
				t.expect(pin.digest(droppedPinScope) == digestPinScope).toBe(false)

				-- No undeclared promoted acceptance spec changes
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
					[C0117_MODELS] = true,
					[C0474_PINSCOPE] = true,
				}
				local ownPrefix = `{ACC}/{renamed.id("c0572")}/`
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
