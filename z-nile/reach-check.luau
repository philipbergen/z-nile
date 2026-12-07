--!strict
-- Gate check for Engine Luau reach, runtime loads, and single-live-command rule (c0447).
-- Usage: lune run z-nile/reach-check -- [--root <dir>] [--base <ref>]
local goreach = require("./engine/goreach")
local process = require("@lune/process")
local stdio = require("@lune/stdio")

local root: string? = nil
local baseRef: string? = nil
local args = process.args
local i = 1
while i <= #args do
	local a = args[i]
	if a == "--" then
		i += 1
	elseif a == "--root" then
		if args[i + 1] == nil then
			stdio.ewrite("usage: lune run z-nile/reach-check -- [--root <dir>] [--base <ref>]\n")
			process.exit(2)
		end
		root = args[i + 1]
		i += 2
	elseif a == "--base" then
		if args[i + 1] == nil then
			stdio.ewrite("usage: lune run z-nile/reach-check -- [--root <dir>] [--base <ref>]\n")
			process.exit(2)
		end
		baseRef = args[i + 1]
		i += 2
	else
		stdio.ewrite(`reach-check: unknown argument {a}\n`)
		process.exit(2)
	end
end

local ok, res = pcall(goreach.load, root, baseRef)
if not ok then
	stdio.ewrite(`reach-check: {res}\n`)
	process.exit(1)
end

local result = res :: goreach.AnalysisResult
if #result.problems > 0 then
	for _, p in result.problems do
		stdio.ewrite(p .. "\n")
	end
	process.exit(1)
end
