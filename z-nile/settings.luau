--!strict
-- CLI entrypoint for querying origin/main:z-nile/settings.toml switches (c0609):
--   lune run z-nile/settings -- --gate <key>
local process = require("@lune/process")
local settings = require("./lib/settings")
local stdio = require("@lune/stdio")

local function usageError(msg: string): never
	stdio.ewrite(`settings: {msg}\nusage: lune run z-nile/settings -- --gate <key>\n`)
	process.exit(2)
	error("unreachable")
end

local key: string? = nil
local i = 1
local nArgs = #process.args
while i <= nArgs do
	local a = process.args[i]
	if a == "--" and i == 1 then
		key = key
	elseif a == "--gate" then
		i += 1
		local val = process.args[i]
		if not val or val == "" then
			usageError("--gate needs a switch name")
		end
		if key ~= nil then
			usageError("only one --gate flag may be passed")
		end
		key = val
	else
		usageError(`unknown argument: {a}`)
	end
	i += 1
end

if not key or not settings.isKey(key) then
	usageError(`unknown [gate] switch: {key or "<missing>"}`)
end

local function gateValue(g: settings.Gate, k: string): string
	if k == "luau_specs" then
		return g.luau_specs
	elseif k == "go_test_cache" then
		return g.go_test_cache
	elseif k == "mutants" then
		return g.mutants
	elseif k == "lessons_harvest" then
		return g.lessons_harvest
	elseif k == "pre_code_approval" then
		return g.pre_code_approval
	end
	return ""
end

local selectedKey = key :: string
local gate, err = settings.readOrigin(".")
if err ~= nil then
	stdio.ewrite(`{err}\n`)
end
local out = gateValue(gate, selectedKey)
stdio.write(`{out}\n`)
