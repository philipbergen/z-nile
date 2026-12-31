--!strict
-- Runs live runtime verification scripts (`tests/runtime/live/*.luau` by default) in a real Roblox server of a
-- published live place version, through Open Cloud's Luau Execution API (f0870).
-- Usage: lune run scripts/runtime-test-live -- [--place <name>] <version> [script files...]
local Live = require("@portal_scripts/lib/live")
local OpenCloud = require("@portal_scripts/lib/opencloud")
local fs = require("@lune/fs")
local process = require("@lune/process")

local args: { string } = {}
for i, a in process.args do
	if not (i == 1 and a == "--") then
		table.insert(args, a)
	end
end

local code = Live.runtime(process.env, args, {
	root = process.cwd,
	isDir = fs.isDir,
	isFile = fs.isFile,
	readDir = fs.readDir,
	readFile = fs.readFile,
	runSuite = function(cfg: OpenCloud.Config, version: number, scripts: { OpenCloud.Script })
		return OpenCloud.runSuite(cfg, version, scripts)
	end,
	log = print,
})
process.exit(code)
