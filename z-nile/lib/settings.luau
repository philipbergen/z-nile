--!strict
-- Owner-controlled [gate] switches in origin/main:z-nile/settings.toml (c0609).
-- Pure parser (parseGate) plus a strict origin/main reader (readOrigin). Never trusts the working tree.
local process = require("@lune/process")
local serde = require("@lune/serde")

local settings = {}

export type Gate = {
	luau_specs: "on" | "suspended",
	go_test_cache: "off" | "on",
	mutants: "on" | "suspended",
	lessons_harvest: "on" | "suspended",
	pre_code_approval: "on" | "off",
}

settings.FILE = "z-nile/settings.toml"
settings.REF = `origin/main:{settings.FILE}`

local ALLOWED: { [string]: string } = {
	luau_specs = "suspended",
	go_test_cache = "on",
	mutants = "suspended",
	lessons_harvest = "suspended",
	pre_code_approval = "off",
}

-- Returns the guarded default state for every [gate] switch.
function settings.defaults(): Gate
	return {
		luau_specs = "on",
		go_test_cache = "off",
		mutants = "on",
		lessons_harvest = "on",
		pre_code_approval = "on",
	}
end

-- True when key is a supported [gate] switch name.
function settings.isKey(key: string): boolean
	return ALLOWED[key] ~= nil
end

local function problem(rule: string): (Gate, string?)
	return settings.defaults(), `{settings.FILE}: {rule}`
end

local function assignSwitch(gate: Gate, key: string, value: any)
	if key == "luau_specs" then
		gate.luau_specs = value
	elseif key == "go_test_cache" then
		gate.go_test_cache = value
	elseif key == "mutants" then
		gate.mutants = value
	elseif key == "lessons_harvest" then
		gate.lessons_harvest = value
	elseif key == "pre_code_approval" then
		gate.pre_code_approval = value
	end
end

-- Parses settings.toml text fail-closed: nil or missing [gate] returns guarded defaults with no error; any invalid
-- TOML, non-table [gate], unknown [gate] key, or non-matching value resets every switch to its guarded default and
-- returns an error naming z-nile/settings.toml.
function settings.parseGate(text: string?): (Gate, string?)
	if text == nil then
		return settings.defaults(), nil
	end
	local ok, doc = pcall(serde.decode, "toml" :: "toml", text)
	if not ok then
		return problem(`does not read as TOML ({tostring(doc)})`)
	end
	if type(doc) ~= "table" then
		return problem("does not read as a TOML table")
	end
	local rawGate = (doc :: any).gate
	if rawGate == nil then
		return settings.defaults(), nil
	end
	if type(rawGate) ~= "table" then
		return problem("gate must be a [gate] section")
	end
	local gate = settings.defaults()
	for key, value in rawGate :: { [unknown]: unknown } do
		local k = tostring(key)
		local want = ALLOWED[k]
		if want == nil then
			return problem(`[gate] has the unknown key {k}`)
		end
		if value ~= want then
			return problem(`[gate] {k} must be "{want}", not {tostring(value)}`)
		end
		assignSwitch(gate, k, value)
	end
	return gate, nil
end

-- Reads origin/main:z-nile/settings.toml under root (default ".") and returns (gate, err). Missing origin/main or
-- missing file resolves silently to guarded defaults; malformed origin/main TOML fails closed with err.
function settings.readOrigin(root: string?): (Gate, string?)
	local args = if root
			and root ~= ""
			and root ~= "."
		then { "-C", root, "show", settings.REF }
		else { "show", settings.REF }
	local ok, res = pcall(process.exec, "git", args)
	if not ok or not res.ok then
		return settings.parseGate(nil)
	end
	return settings.parseGate(res.stdout)
end

return settings
