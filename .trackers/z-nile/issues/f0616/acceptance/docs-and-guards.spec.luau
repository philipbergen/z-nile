--!strict
-- f0616 AC6: zn live usage, livecmd usage, zz-test and zz-rules skills document the
-- persistent pre-jailed CoW test worker pool (pool-exec, pool-status, pool-drain,
-- ZN_TEST_POOL=off, macOS-only, non-pooling of general shell commands), and
-- z-nile/tests/lib/testpool.luau is protected by light.PROTECTED in both Luau and Go.
-- Requires only @tests/lib/* and @lune/* (c0460).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

return t.spec("f0616 AC6 docs, usage, and light-path protection", function(it)
	it(
		"AC6: zn usage, livecmd usage, zz-test and zz-rules skills document the test worker pool, and light.PROTECTED protects testpool.luau in both Luau and Go",
		function()
			local znText = fs.readFile(`{TOP}/zn`)
			for _, token in { "pool-exec", "pool-status", "pool-drain" } do
				t.assert(has(znText, token), `zn live usage missing {token}`)
			end

			local livecmdText = fs.readFile(`{TOP}/z-nile/go/internal/livecmd/livecmd.go`)
			for _, token in { "pool-exec", "pool-status", "pool-drain" } do
				t.assert(has(livecmdText, token), `livecmd.go usageText missing {token}`)
			end

			local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			for _, token in { "pool-exec", "pool-status", "pool-drain", "ZN_TEST_POOL=off", "clonefileat" } do
				t.assert(has(zzTest, token), `zz-test/SKILL.md missing {token}`)
			end

			local zzRules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			for _, token in { "pool-exec", "pool-status", "pool-drain" } do
				t.assert(has(zzRules, token), `zz-rules/SKILL.md missing {token}`)
			end

			local lightLuau = fs.readFile(`{TOP}/z-nile/engine/light.luau`)
			t.assert(
				has(lightLuau, '"z-nile/tests/lib/testpool.luau"'),
				"z-nile/engine/light.luau missing z-nile/tests/lib/testpool.luau in light.PROTECTED.files"
			)

			local readyGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`)
			t.assert(
				has(readyGo, '"z-nile/tests/lib/testpool.luau"'),
				"z-nile/go/internal/cmd/deliveryutil/readycheck.go missing z-nile/tests/lib/testpool.luau in lightProtectedFiles"
			)
		end
	)
end)
