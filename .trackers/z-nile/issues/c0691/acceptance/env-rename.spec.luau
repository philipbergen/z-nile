--!strict
-- c0691 AC1: Verify zero live legacy env var references remain in z-nile/ or scripts/hooks/post-steps.sh
-- (apart from the owner-approved preserved exclusions), scripts/hooks/post-steps.sh reads the renamed ZN_ vars,
-- z-nile/tests/lib/fencerules.luau bans the renamed ZN_ names, and the three mirrored port_*.go files match c0594 byte-for-byte.
-- Requires only @tests/lib/* and @lune/* (c0460). Read-only over the checkout.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

-- Build legacy and renamed prefixes dynamically so this spec neither matches its own scan nor trips fencerules.
local OLD_PREFIX = "PICK" .. "MAN_"
local OLD_TEST_FENCE = OLD_PREFIX .. "TEST_FENCE"
local OLD_FENCE_PRE = OLD_PREFIX .. "FENCE_"
local NEW_FENCE_SPECS = "ZN_" .. "FENCE_SPECS"
local NEW_TEST_FENCE = "ZN_" .. "TEST_FENCE"
local NEW_FENCE_PRE = "ZN_" .. "FENCE_"

-- Exact approved whole-file exclusions (Q2 Option A + G2).
local PRESERVED_FILES: { [string]: boolean } = {
	["z-nile/tests/fixtures/units-real.served.json"] = true,
	["z-nile/tests/acceptance/c0239/docs.spec.luau"] = true,
	["z-nile/tests/acceptance/c0055/setup-run.spec.luau"] = true,
	["z-nile/tests/acceptance/c0441/narrow.py"] = true,
}

type LineRule = { marker: string, tokens: { string } }

-- Exact approved historical narrative lines in lesson files (Q2 Option A: **Why:** lines plus the withdrawn-var Note in runner-knobs-are-flags).
local PRESERVED_LESSON_LINES: { [string]: { LineRule } } = {
	["z-nile/skills/zz-arch/lessons/child-env-passes-through-exec.md"] = {
		{ marker = "**Why:**", tokens = { OLD_PREFIX .. "WORKER_LANES" } },
	},
	["z-nile/skills/zz-test/lessons/runner-knobs-are-flags.md"] = {
		{ marker = "**Why:**", tokens = { OLD_PREFIX .. "SPEC_BUDGET" } },
		{ marker = "**Note** (c0178", tokens = { OLD_PREFIX .. "FIXTURE_VOLUME" } },
	},
	["z-nile/skills/zz-test/lessons/derive-after-stripping-overrides.md"] = {
		{ marker = "**Why:**", tokens = { OLD_PREFIX .. "FENCE_REAL_GIT" } },
	},
	["z-nile/skills/zz-test/lessons/narrow-guard-allowances.md"] = {
		{ marker = "**Why:**", tokens = { OLD_PREFIX .. "TEST_FENCE" } },
	},
	["z-nile/skills/zz-test/lessons/specs-set-host-markers-explicitly.md"] = {
		{ marker = "**Why:**", tokens = { OLD_PREFIX .. "TEST_JAIL" } },
	},
}

-- Non-env local Luau constants whose names start with the legacy prefix.
local LOCAL_CONSTANTS: { [string]: { string } } = {
	["z-nile/tests/acceptance/c0120/homes.spec.luau"] = {
		OLD_PREFIX .. "CHECK",
	},
	["z-nile/tests/acceptance/c0120/runner-home.spec.luau"] = {
		OLD_PREFIX .. "SPEC",
	},
}

local function isAllowedTokenOnLine(rel: string, line: string, tok: string): boolean
	local consts = LOCAL_CONSTANTS[rel]
	if consts then
		for _, c in consts do
			if tok == c then
				return true
			end
		end
	end
	local rules = PRESERVED_LESSON_LINES[rel]
	if rules then
		for _, rule in rules do
			if string.find(line, rule.marker, 1, true) ~= nil then
				for _, wt in rule.tokens do
					if tok == wt then
						return true
					end
				end
			end
		end
	end
	return false
end

local function trackedFiles(): { string }
	local r = process.exec("git", { "-C", TOP, "ls-files", "--", "z-nile/", "scripts/hooks/post-steps.sh" })
	t.assert(r.ok, `git ls-files failed: {r.stderr}`)
	local out: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		if line ~= "" then
			table.insert(out, line)
		end
	end
	return out
end

local function hasSplitLegacy(text: string): boolean
	local splitPat1 = `"PICK` .. `MAN_"%s*[+%.]+`
	local splitPat2 = `"PICK` .. `MAN"%s*%.%.%s*"_FENCE_"`
	return string.find(text, splitPat1) ~= nil or string.find(text, splitPat2) ~= nil
end

return t.spec("c0691 AC1: legacy env vars renamed to ZN_", function(it)
	it(
		"no live legacy env var token or split literal remains in z-nile/ or scripts/hooks/post-steps.sh",
		function()
			local offenders: { string } = {}
			local tokPat = OLD_PREFIX .. "[A-Z0-9_]*"
			for _, rel in trackedFiles() do
				if PRESERVED_FILES[rel] then
					continue
				end
				if string.find(rel, "z-nile/tests/" .. "acceptance/c0691/", 1, true) == 1 then
					continue
				end
				local full = `{TOP}/{rel}`
				if not fs.isFile(full) then
					continue
				end
				local text = fs.readFile(full)
				if hasSplitLegacy(text) then
					table.insert(offenders, `{rel}: split legacy prefix literal`)
				end
				if string.find(text, OLD_PREFIX, 1, true) == nil then
					continue
				end
				local lineNo = 0
				for line in string.gmatch(text .. "\n", "(.-)\n") do
					lineNo += 1
					if string.find(line, OLD_PREFIX, 1, true) == nil then
						continue
					end
					for tok in string.gmatch(line, tokPat) do
						if not isAllowedTokenOnLine(rel, line, tok) then
							table.insert(offenders, `{rel}:{lineNo}: {tok}`)
						end
					end
				end
			end
			if #offenders > 0 then
				local sample = table.concat(offenders, "\n", 1, math.min(#offenders, 40))
				error(`{#offenders} legacy env var occurrence(s) remain:\n{sample}`, 0)
			end
			t.expect(#offenders).toBe(0)
		end
	)

	it("scripts/hooks/post-steps.sh reads the renamed ZN_ fence markers", function()
		local text = fs.readFile(`{TOP}/scripts/hooks/post-steps.sh`)
		t.expect(string.find(text, NEW_FENCE_SPECS, 1, true) ~= nil).toBe(true)
		t.expect(string.find(text, NEW_TEST_FENCE, 1, true) ~= nil).toBe(true)
		t.expect(string.find(text, OLD_PREFIX .. "FENCE_SPECS", 1, true) == nil).toBe(true)
		t.expect(string.find(text, OLD_TEST_FENCE, 1, true) == nil).toBe(true)
	end)

	it(
		"z-nile/tests/lib/fencerules.luau bans the renamed ZN_ fence markers instead of the legacy ones",
		function()
			local text = fs.readFile(`{TOP}/z-nile/tests/lib/fencerules.luau`)
			t.expect(string.find(text, `"{NEW_TEST_FENCE}"`, 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, `"{NEW_FENCE_PRE}"`, 1, true) ~= nil).toBe(true)
			t.expect(string.find(text, OLD_TEST_FENCE, 1, true) == nil).toBe(true)
			t.expect(string.find(text, OLD_FENCE_PRE, 1, true) == nil).toBe(true)
		end
	)

	it(
		"z-nile/go/internal/porttest and z-nile/tests/acceptance/c0594 remain byte-for-byte identical",
		function()
			local srcDir = `{TOP}/z-nile/go/internal/porttest`
			local dstDir = `{TOP}/z-nile/tests/acceptance/c0594`
			local mirrored = {
				"port_cases_run_test.go",
				"port_cases_test.go",
				"port_golden_test.go",
			}
			for _, name in mirrored do
				local src = `{srcDir}/{name}`
				local dst = `{dstDir}/{name}`
				t.assert(fs.isFile(src), `missing source file: {src}`)
				t.assert(fs.isFile(dst), `missing mirrored file: {dst}`)
				t.expect(fs.readFile(dst)).toBe(fs.readFile(src))
			end
			t.expect(#mirrored).toBe(3)
		end
	)
end)
