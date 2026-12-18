--!strict
-- c0614 AC5: static-cache is registered in boundcmd TOOLING, light.PROTECTED.files (Luau and Go),
-- cachepaths.ALLOWED, watch-net ZN_STATIC_CACHE=off, and skills/docs document the new behavior.
-- c0524: the Luau engine and z-nile/static-cache script are gone; the gate calls the Go `./zn static-cache`, which zn
-- bounds itself (no `lune run` TOOLING target), under the protected z-nile/go/ folder, and the PR sync is Go's.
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
			-- 1. TOOLING allowlist: the static cache is `./zn static-cache`, no `lune run` target any more
			local tooling = string.match(
				fs.readFile(`{TOP}/z-nile/go/internal/boundcmd/boundcmd.go`),
				"var ToolingTargets = setOf%((.-)%)"
			) or ""
			t.expect(has(tooling, '"z-nile/tests/run"')).toBe(true)
			t.expect(has(tooling, '"z-nile/static-cache"')).toBe(false)

			-- 2. light.PROTECTED: the static cache's Go command is under the protected z-nile/go/ folder
			local lightGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`)
			t.expect(has(lightGo, '"z-nile/go/"')).toBe(true)
			t.expect(fs.isFile(`{TOP}/z-nile/go/internal/cmd/staticcache/staticcache.go`)).toBe(true)

			-- 3. watch-net disables static cache (Go)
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

			local prSyncGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/done/prsync.go`)
			t.expect(has(prSyncGo, "gh pr view <n> --json baseRefName")).toBe(false)
			t.expect(has(prSyncGo, "post-push")).toBe(true)
		end
	)
end)
