--!strict
-- Builds the live production places with Rojo and publishes them through Roblox Open Cloud (f0169: the plan
-- and driver live in scripts/lib/live). Configured by ROBLOX_LIVE_* environment variables; skips cleanly when
-- unconfigured.
local Live = require("@pickman_scripts/lib/live")
local OpenCloud = require("@pickman_scripts/lib/opencloud")
local fs = require("@lune/fs")
local process = require("@lune/process")

local function mustMktemp(): string
	local r = process.exec("mktemp", { "-d" })
	if not r.ok then
		error(`mktemp -d failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local code = Live.deploy(process.env, {
	root = process.cwd,
	mktemp = mustMktemp,
	removeDir = function(dir: string)
		if fs.isDir(dir) then
			fs.removeDir(dir)
		end
	end,
	isFile = fs.isFile,
	readFile = fs.readFile,
	writeFile = fs.writeFile,
	rojoBuild = function(projectPath: string, outPath: string): (boolean, string)
		local res = process.exec("rojo", { "build", projectPath, "-o", outPath })
		return res.ok, `{res.stderr}{res.stdout}`
	end,
	publish = function(cfg: OpenCloud.Config, body: string): string
		return tostring(OpenCloud.publish(cfg, body))
	end,
	log = print,
})
process.exit(code)
