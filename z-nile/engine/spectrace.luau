--!strict
-- Engine command trace for ZN_SPEC_TRACE (c0441): records which commands a spec invokes into one or more
-- colon-separated physical `.cache/spec-trace/<leaf>` directories. Fails closed with zero writes on any bad entry.
local fs = require("@lune/fs")
local process = require("@lune/process")
local sh = require("../lib/sh")

local spectrace = {}

local MARKER = "/.cache/spec-trace/"

-- Splits raw ZN_SPEC_TRACE on `:`. Returns {} only for ""; preserves empty segments so they fail closed.
function spectrace.parse(raw: string): { string }
	if raw == "" then
		return {}
	end
	return string.split(raw, ":")
end

-- Validates a command/usage trace name (lowercase letters and hyphens).
function spectrace.validName(name: string): boolean
	return string.match(name, "^[a-z][a-z%-]*$") ~= nil
end

-- Accepts only an absolute physical path ending in `/.cache/spec-trace/<leaf>` where `<leaf>` is one safe segment.
function spectrace.validPath(entry: string, physical: string?): (boolean, string?)
	local err =
		`zn: ZN_SPEC_TRACE entry {entry} is not a .cache/spec-trace/<name> directory by its physical path`
	if entry == "" or string.sub(entry, 1, 1) ~= "/" then
		return false, err
	end
	if physical == nil or physical ~= entry then
		return false, err
	end
	if string.sub(entry, -1) == "/" then
		return false, err
	end
	-- Locate the last `/.cache/spec-trace/` segment and verify the remainder is a single safe leaf.
	local lastAt: number? = nil
	local from = 1
	for _ = 1, #entry do
		local at = string.find(entry, MARKER, from, true)
		if not at then
			break
		end
		lastAt = at
		from = at + 1
	end
	if lastAt == nil then
		return false, err
	end
	local leaf = string.sub(entry, (lastAt :: number) + #MARKER)
	if leaf == "" or leaf == "." or leaf == ".." or string.find(leaf, "/", 1, true) ~= nil then
		return false, err
	end
	if string.match(leaf, "^[%w_%-%.]+$") == nil then
		return false, err
	end
	return true, nil
end

-- Records `name` into every entry in `raw`. No-op when `raw` is nil or "". Validates all entries before writing any.
function spectrace.record(raw: string?, name: string): (boolean, string?)
	if raw == nil or raw == "" then
		return true, nil
	end
	if not spectrace.validName(name) then
		return false, `zn: ZN_SPEC_TRACE invalid command name: {name}`
	end
	local entries = spectrace.parse(raw)
	for _, entry in entries do
		local physical: string? = nil
		if entry ~= "" and fs.isDir(entry) then
			local r = process.exec("pwd", { "-P" }, { cwd = entry })
			if r.ok then
				physical = sh.trim(r.stdout)
			end
		end
		local ok, err = spectrace.validPath(entry, physical)
		if not ok then
			return false, err
		end
	end
	for _, entry in entries do
		local ok, err = pcall(function(): any
			sh.writeReplacing(`{entry}/{name}`, "")
			return nil
		end)
		if not ok then
			return false, `zn: cannot record the spec trace in {entry}: {err}`
		end
	end
	return true, nil
end

return spectrace
