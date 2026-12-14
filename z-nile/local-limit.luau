--!strict
-- Gate check: fails when any .luau file recursively under a directory has more than --max
-- lines starting with `local` (default directory: z-nile/engine, default max: 150) (c0441).
-- Usage: lune run z-nile/local-limit [--dir <path>] [--max <n>]

local fs = require("@lune/fs")
local graph = require("./lib/graph")
local locallimit = require("./lib/locallimit")
local process = require("@lune/process")
local stdio = require("@lune/stdio")

local function usageFail(msg: string): never
	stdio.ewrite(`local-limit: {msg}\n`)
	return process.exit(2)
end

local dir = "z-nile/engine"
local maxLimit = locallimit.MAX

local args = process.args
local pendingFlag: string? = nil
for _, arg in args do
	if pendingFlag == "--dir" then
		dir = arg
		pendingFlag = nil
	elseif pendingFlag == "--max" then
		if string.match(arg, "^%d+$") == nil then
			usageFail(`bad --max value: {arg}`)
		end
		local n = tonumber(arg)
		if n == nil or n < 1 then
			usageFail(`bad --max value: {arg}`)
		end
		maxLimit = n :: number
		pendingFlag = nil
	elseif arg == "--" then
		continue
	elseif arg == "--dir" or arg == "--max" then
		pendingFlag = arg
	else
		usageFail(`unknown argument: {arg}`)
	end
end
if pendingFlag ~= nil then
	usageFail(`missing value for {pendingFlag}`)
end

if not fs.isDir(dir) then
	usageFail(`no .luau files under {dir}`)
end

local luauFiles = graph.listLuau(dir)
if #luauFiles == 0 then
	usageFail(`no .luau files under {dir}`)
end

local contents: { [string]: string } = {}
for _, file in luauFiles do
	contents[file] = fs.readFile(file)
end

local violations = locallimit.check(contents, maxLimit)
if #violations > 0 then
	stdio.ewrite(locallimit.format(violations) .. "\n")
	process.exit(1)
end
