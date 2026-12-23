--!strict
-- c0557 AC1: All seven game and library test suites reach zero Engine Luau in `./zn go-status`,
-- pickman/.luaurc and .trackers/pickman/.luaurc map pickman_scripts consistently,
-- pickman/scripts/*.luau has zero legacy alias or engine imports with deploy-beta runnable unconfigured,
-- and reach-check passes.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local AT = "@"
local ENGINE_PREFIXES = {
	AT .. "scripts/",
	AT .. "znile/" .. "engine/",
	AT .. "znile/" .. "lib/",
}

-- Strips inline `--` and block `--[=[...]=]` Luau comments while keeping string literals intact (zero while loops).
local function stripLuauComments(src: string): string
	local out: { string } = {}
	local i = 1
	local n = #src
	for _ = 1, n do
		if i > n then
			break
		end
		local b = string.byte(src, i)
		if b == 45 and string.byte(src, i + 1) == 45 then
			local eq = string.match(src, "^%[(=*)%[", i + 2)
			if eq ~= nil then
				local _, closeEnd = string.find(src, "]" .. eq .. "]", i + 4 + #eq, true)
				i = if closeEnd then closeEnd + 1 else n + 1
			else
				local nl = string.find(src, "\n", i + 2, true)
				if nl then
					table.insert(out, "\n")
					i = nl + 1
				else
					i = n + 1
				end
			end
		elseif b == 91 then
			local eq = string.match(src, "^%[(=*)%[", i)
			if eq ~= nil then
				local _, closeEnd = string.find(src, "]" .. eq .. "]", i + 2 + #eq, true)
				local stop = closeEnd or n
				table.insert(out, string.sub(src, i, stop))
				i = stop + 1
			else
				table.insert(out, "[")
				i += 1
			end
		elseif b == 34 or b == 39 or b == 96 then
			local j = i + 1
			for _ = j, n do
				if j > n then
					break
				end
				local c = string.byte(src, j)
				if c == 92 then
					j += 2
				elseif c == b then
					j += 1
					break
				else
					j += 1
				end
			end
			table.insert(out, string.sub(src, i, math.min(j - 1, n)))
			i = j
		else
			table.insert(out, string.sub(src, i, i))
			i += 1
		end
	end
	return table.concat(out)
end

local function listLuau(dir: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	for _, name in fs.readDir(dir) do
		local path = `{dir}/{name}`
		if fs.isDir(path) then
			listLuau(path, out)
		elseif string.sub(name, -5) == ".luau" then
			table.insert(out, path)
		end
	end
end

local function runReachCheck(): process.ExecResult
	local luauScript = `{TOP}/z-nile/reach-check.luau`
	if fs.isFile(luauScript) then
		return process.exec("lune", { "run", `{TOP}/z-nile/reach-check` }, { cwd = TOP })
	end
	return process.exec("bash", { `{TOP}/zn`, "reach-check" }, { cwd = TOP })
end

return t.spec("c0557 AC1 game and pickman_scripts decoupling", function(it)
	it(
		"all seven game and library test suites reach zero Engine Luau, pickman_scripts alias and pickman/scripts are decoupled, and reach-check passes",
		function()
			-- 0. Self-check comment stripper preserves `--` inside strings while stripping inline and block comments
			local sample =
				`local a = "x -- {AT}scripts/keep"\nlocal b = 1 -- {AT}scripts/drop\n--[=[ {AT}scripts/block ]=] local c = 2`
			local stripped = stripLuauComments(sample)
			t.expect(string.find(stripped, AT .. "scripts/keep", 1, true) ~= nil).toBe(true)
			t.expect(string.find(stripped, AT .. "scripts/drop", 1, true) == nil).toBe(true)
			t.expect(string.find(stripped, AT .. "scripts/block", 1, true) == nil).toBe(true)

			-- 1. All 7 non-z-nile test suites report reaching=0, naming=0, through-helper=0 in ./zn go-status
			local st = process.exec("bash", { `{TOP}/zn`, "go-status" }, { cwd = TOP })
			t.assert(st.ok, `go-status failed ({st.code}):\n{st.stderr}{st.stdout}`)
			local gameTrees = {
				"pickman/tests",
				"portal/tests",
				"arcade/tests",
				"snake/tests",
				"invaders/tests",
				"asteroids/tests",
				"artillery/tests",
			}
			for _, tree in gameTrees do
				local escaped = (string.gsub(tree, "%-", "%%-"))
				local row = string.match(st.stdout, `\n{escaped}  [^\n]+`)
				t.assert(row ~= nil, `go-status missing row for {tree}`)
				local reaching = string.match(row :: string, "reaching=(%d+)")
				local naming = string.match(row :: string, "naming=(%d+)")
				local through = string.match(row :: string, "through%-helper=(%d+)")
				t.expect(`{tree} reaching={reaching}`).toBe(`{tree} reaching=0`)
				t.expect(`{tree} naming={naming}`).toBe(`{tree} naming=0`)
				t.expect(`{tree} through-helper={through}`).toBe(`{tree} through-helper=0`)
			end

			-- 2. pickman/.luaurc and .trackers/pickman/.luaurc map pickman_scripts consistently
			local pickCfg = serde.decode("json" :: "json", fs.readFile(`{TOP}/pickman/.luaurc`)) :: any
			local trCfg =
				serde.decode("json" :: "json", fs.readFile(`{TOP}/.trackers/pickman/.luaurc`)) :: any
			-- c0210 override: the deploy scripts moved to portal/scripts, and pickman_scripts follows them
			t.expect(pickCfg.aliases.pickman_scripts).toBe("../portal/scripts")
			t.expect(trCfg.aliases.pickman_scripts).toBe("../../portal/scripts")
			t.expect(pickCfg.aliases.scripts).toBe("./scripts")
			t.expect(trCfg.aliases.scripts).toBe("../../pickman/scripts")

			-- 3. portal/scripts/*.luau (c0210 override: was pickman/scripts) has zero legacy @scripts/ or @znile/{engine,lib}/
			-- imports in code
			local scriptFiles: { string } = {}
			listLuau(`{TOP}/portal/scripts`, scriptFiles)
			table.sort(scriptFiles)
			t.assert(#scriptFiles >= 4, "expected portal/scripts/*.luau files")
			local badScripts: { string } = {}
			for _, full in scriptFiles do
				local body = stripLuauComments(fs.readFile(full))
				for _, pref in ENGINE_PREFIXES do
					if string.find(body, pref, 1, true) ~= nil then
						table.insert(badScripts, `{full} still names {pref}`)
					end
				end
			end
			t.expect(table.concat(badScripts, "\n")).toBe("")

			-- 4. portal/scripts/deploy-beta.luau (c0210 override: was pickman/scripts) runs cleanly when unconfigured (no
			-- @znile/lib/sh error)
			local deploy = process.exec("lune", { "run", "scripts/deploy-beta" }, {
				cwd = `{TOP}/portal`,
				env = {
					ROBLOX_API_KEY = "",
					ROBLOX_BETA_UNIVERSE_ID = "",
					ROBLOX_BETA_PLACE_ID = "",
					ROBLOX_BETA_GAME_PLACE_ID = "",
					ROBLOX_BETA_GAMES_PLACE_ID = "",
				},
			})
			t.assert(
				deploy.ok,
				`deploy-beta failed unconfigured ({deploy.code}):\n{deploy.stderr}{deploy.stdout}`
			)
			t.expect(string.find(deploy.stdout, "beta publish is not configured", 1, true) ~= nil).toBe(true)

			-- 5. reach-check passes with exit 0 and empty stderr
			local rc = runReachCheck()
			t.assert(rc.ok, `reach-check failed ({rc.code}):\n{rc.stderr}{rc.stdout}`)
			t.expect(trim(rc.stderr)).toBe("")
		end
	)
end)
