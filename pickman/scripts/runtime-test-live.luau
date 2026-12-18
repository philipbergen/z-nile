--!strict
-- Runs the live runtime verification suite in a real Roblox server of a published live version through Open
-- Cloud's Luau Execution API (f0169: the plan and driver live in scripts/lib/live).
-- Usage: lune run scripts/runtime-test-live -- [--lobby] <version> [script files...]
local Live = require("@pickman_scripts/lib/live")
local OpenCloud = require("@pickman_scripts/lib/opencloud")
local fs = require("@lune/fs")
local process = require("@lune/process")

local code = Live.runtime(process.env, process.args, {
	isDir = fs.isDir,
	readDir = fs.readDir,
	readFile = fs.readFile,
	runSuite = function(cfg: OpenCloud.Config, ver: string, scripts: { OpenCloud.Script }): OpenCloud.Suite
		local version = tonumber(ver)
		assert(version ~= nil, `live: invalid version {ver}`)
		return OpenCloud.runSuite(cfg, version, scripts)
	end,
	log = print,
})
process.exit(code)
