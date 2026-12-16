--!strict
-- c0614 AC5: static-cache is registered in boundcmd TOOLING, light.PROTECTED.files (Luau and Go),
-- cachepaths.ALLOWED, watch-net ZN_STATIC_CACHE=off, and skills/docs document the new behavior.
local cachepaths = require("@tests/lib/cachepaths")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0614 AC5: guards, registrations, cachepaths, and documentation", function(it)
	it(
		"static-cache is registered in boundcmd TOOLING, light.PROTECTED.files (Luau and Go), cachepaths.ALLOWED, watch-net ZN_STATIC_CACHE=off, and skills document the new behavior",
		function()
			-- 1. TOOLING allowlist (Luau + Go)
			t.expect(has(fs.readFile(`{TOP}/z-nile/engine/boundcmd.luau`), '"z-nile/static-cache"'))
				.toBe(true)
			t.expect(
				has(fs.readFile(`{TOP}/z-nile/go/internal/boundcmd/boundcmd.go`), '"z-nile/static-cache"')
			)
				.toBe(true)

			-- 2. light.PROTECTED.files (Luau + Go)
			local lightLuau = fs.readFile(`{TOP}/z-nile/engine/light.luau`)
			local lightGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`)
			t.expect(has(lightLuau, '"z-nile/lib/staticcache.luau"')).toBe(true)
			t.expect(has(lightLuau, '"z-nile/static-cache.luau"')).toBe(true)
			t.expect(has(lightGo, '"z-nile/lib/staticcache.luau"')).toBe(true)
			t.expect(has(lightGo, '"z-nile/static-cache.luau"')).toBe(true)

			-- 3. watch-net disables static cache (Luau + Go)
			t.expect(has(fs.readFile(`{TOP}/z-nile/engine/watchcmd.luau`), "ZN_STATIC_CACHE")).toBe(true)
			t.expect(has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/watchcmd/net.go`), "ZN_STATIC_CACHE"))
				.toBe(true)

			-- 4. cachepaths scan passes cleanly (zero unlisted or stale .cache lines)
			local problems = cachepaths.scan(cachepaths.files(), cachepaths.ALLOWED)
			t.expect(table.concat(problems, "\n")).toBe("")

			-- 5. Skills and contract comments document incremental stylua/selene, home static cache, and post-push PR sync
			local zzTest = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			t.expect(has(zzTest, "ZN_STATIC_CACHE=off")).toBe(true)
			t.expect(has(zzTest, "static-pass")).toBe(true)
			t.expect(has(zzTest, "stylua.toml")).toBe(true)
			t.expect(has(zzTest, "selene.toml")).toBe(true)

			local zzRules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(zzRules, "A failing gate or a failed retarget rolls back")).toBe(false)
			t.expect(has(zzRules, "GraphQL")).toBe(true)

			local stackLuau = fs.readFile(`{TOP}/z-nile/engine/stack.luau`)
			t.expect(has(stackLuau, "gh pr view <n> --json baseRefName")).toBe(false)
			t.expect(has(stackLuau, "post-push")).toBe(true)
		end
	)
end)
