--!strict
-- Builds the experience's places with Rojo and publishes them to the live paid-play experience (f0870).
-- Configured by ROBLOX_LIVE_API_KEY, ROBLOX_LIVE_UNIVERSE_ID, ROBLOX_LIVE_PLACE_ID, ROBLOX_LIVE_GAME_PLACE_ID,
-- ROBLOX_LIVE_PLAY_PRODUCT_ID, ROBLOX_LIVE_CONTINUE_PRODUCT_ID, and optional ROBLOX_BETA_UNIVERSE_ID guard.
-- Delegates planning, build-all-first, temp cleanup, and GITHUB_OUTPUT writing to scripts/lib/live.
local Live = require("@portal_scripts/lib/live")
local OpenCloud = require("@portal_scripts/lib/opencloud")
local fs = require("@lune/fs")
local process = require("@lune/process")

local function znPath(): string
	local src = string.gsub(tostring((debug.info(1, "s"))), "^@", "")
	local dir = string.match(src, "^(.*)/[^/]+$")
	if dir and dir ~= "" then
		local candidate = `{dir}/../../zn`
		if fs.isFile(candidate) then
			return candidate
		end
	end
	return "../zn"
end

local zn = znPath()

local code = Live.deploy(process.env, {
	root = process.cwd,
	newTmp = function(): string
		local r = process.exec(zn, { "tmp", "new", "deploy-live" })
		if not r.ok then
			error(`zn tmp new deploy-live failed ({r.code}): {r.stderr}{r.stdout}`, 2)
		end
		return (string.gsub(r.stdout, "%s+$", ""))
	end,
	removeTmp = function(dir: string)
		pcall(process.exec, zn, { "tmp", "rm", dir })
	end,
	isFile = fs.isFile,
	readFile = fs.readFile,
	writeFile = fs.writeFile,
	rojoBuild = function(projectPath: string, outPath: string): (boolean, string)
		local built = process.exec("rojo", { "build", projectPath, "-o", outPath })
		return built.ok, `{built.stderr}{built.stdout}`
	end,
	publish = OpenCloud.publish,
	log = print,
})
process.exit(code)
