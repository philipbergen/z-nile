--!strict
-- The experience's manifest, portal/experience.json (c0210): every place of the experience, the variable that holds its
-- Beta place id, the build it publishes and the name of its version in the deploy's output; and every build: its Rojo
-- project file, its runtime scripts' folder and the extra id attributes it is told. The one reader of the format.
-- The places are arcade's Places.NAMES (f0550: the start place, Portal, and the shared game place, Games).
-- Pure: it takes the file's text and returns the manifest or the first problem, naming the rule.
local Catalog = require("../../../arcade/src/server/Catalog")
local Hosted = require("@arcade/Hosted")
local Places = require("@arcade/Places")
local serde = require("@lune/serde")

export type Build = {
	project: string, -- the Rojo project file, relative to the manifest's folder
	runtime: string?, -- the folder of its runtime scripts, relative to the manifest's folder
	attributes: { [string]: string }, -- an extra attribute -> the place whose id it holds
}
export type Place = {
	name: string, -- one of Places.NAMES
	env: { string }, -- the variables that may hold its Beta place id, the first one first
	build: string, -- a key of builds
	output: string, -- the name of its version in the deploy's output
}
export type Manifest = { places: { Place }, builds: { [string]: Build } }

local Experience = {}
Experience.FILE = "experience.json"
Experience.START_VAR = "ROBLOX_BETA_PLACE_ID"
Experience.PAID_PLAY = "PaidPlay"

local PLACE_KEYS = { "name", "env", "build", "output" }
local BUILD_KEYS = { "project", "runtime", "attributes" }
local FIELDS = { "places", "builds", "name", "env", "build", "output", "project", "runtime", "attributes" }

local function fail(rule: string): (Manifest?, string?)
	return nil, `{Experience.FILE}: {rule}`
end

local function isArray(v: any): boolean
	if type(v) ~= "table" then
		return false
	end
	local n = 0
	for _ in v do
		n += 1
	end
	return n == #v
end

local function isObject(v: any): boolean
	if type(v) ~= "table" then
		return false
	end
	for k in v do
		if type(k) ~= "string" then
			return false
		end
	end
	return true
end

local function unknownKey(t: { [string]: any }, allowed: { string }): string?
	for k in t do
		if not table.find(allowed, k) then
			return k
		end
	end
	return nil
end

-- how many times `"<key>":` appears in the text: the decoder keeps the last of a repeated key, so every key it
-- returned is counted in the text and compared with the objects that hold it (c0210 design review 001 F3). Every key
-- has passed its name's pattern by then; `-` (in a build's name) is the one magic character among them.
local function occurrences(text: string, key: string): number
	local n = 0
	for _ in string.gmatch(text, `"{string.gsub(key, "%-", "%%-")}"%s*:`) do
		n += 1
	end
	return n
end

-- the number of objects holding each key, over the whole decoded document (lists are walked, not counted)
local function keys(node: any, into: { [string]: number })
	if type(node) ~= "table" then
		return
	end
	if isArray(node) then
		for _, v in node do
			keys(v, into)
		end
		return
	end
	for k, v in node do
		into[k] = (into[k] or 0) + 1
		keys(v, into)
	end
end

-- a project path in one spelling: `.` and empty segments dropped, `<dir>/..` folded, against `dir` when given
local function normal(dir: string?, path: string): string
	local parts: { string } = {}
	local full = if dir then `{dir}/{path}` else path
	for seg in string.gmatch(full, "[^/]+") do
		if seg == ".." and #parts > 0 and parts[#parts] ~= ".." then
			table.remove(parts)
		elseif seg ~= "." then
			table.insert(parts, seg)
		end
	end
	return (if dir and string.sub(dir, 1, 1) == "/" then "/" else "") .. table.concat(parts, "/")
end

-- every attribute the publish writes itself: each place's id, the hosted games (f0550's Hosted) and paid play's
-- (f0201's Catalog)
function Experience.reserved(): { string }
	local out: { string } = {}
	for _, name in Places.NAMES do
		table.insert(out, Places.attribute(name :: Places.Name))
	end
	table.insert(out, Hosted.ATTRIBUTE)
	table.insert(out, Experience.PAID_PLAY)
	for _, entry in Catalog do
		table.insert(out, entry.play)
		table.insert(out, entry.revive)
	end
	return out
end

-- `dir`, when given, is the manifest's folder: two builds' projects are compared as files under it.
function Experience.parse(text: string, dir: string?): (Manifest?, string?)
	if string.find(text, "\\", 1, true) then
		return fail("a backslash escape is not allowed")
	end
	local ok, decoded = pcall(serde.decode, "json" :: "json", text)
	if not ok or not isObject(decoded) then
		return fail("not a JSON object")
	end
	local doc = decoded :: { [string]: any }
	local extra = unknownKey(doc, { "places", "builds" })
	if extra then
		return fail(`unknown key {extra}`)
	end
	if not isArray(doc.places) or #doc.places == 0 then
		return fail("places must be a list of places")
	end
	if not isObject(doc.builds) then
		return fail("builds must be an object of builds")
	end
	local builds: { [string]: Build } = {}
	local reserved = Experience.reserved()
	local projects: { [string]: string } = {}
	local buildNames: { string } = {}
	for key in doc.builds :: { [string]: any } do
		table.insert(buildNames, key)
	end
	table.sort(buildNames)
	for _, key in buildNames do
		local raw = (doc.builds :: { [string]: any })[key]
		if not string.match(key, "^[a-z][a-z0-9-]*$") or table.find(FIELDS, key) then
			return fail(
				`build {key}: a build's name is lowercase letters, digits and dashes, and not a field's name`
			)
		end
		if not isObject(raw) then
			return fail(`build {key} must be an object`)
		end
		local bad = unknownKey(raw, BUILD_KEYS)
		if bad then
			return fail(`build {key}: unknown key {bad}`)
		end
		local project = raw.project
		if
			type(project) ~= "string"
			or not string.match(project, "%.project%.json$")
			or string.sub(project, 1, 1) == "/"
		then
			return fail(`build {key}: project must be a relative path to a *.project.json`)
		end
		local same = projects[normal(dir, project)]
		if same then
			return fail(`build {key}: project {project} is also build {same}'s`)
		end
		projects[normal(dir, project)] = key
		local runtime = raw.runtime
		if runtime ~= nil then
			if type(runtime) ~= "string" or runtime == "" or string.sub(runtime, 1, 1) == "/" then
				return fail(`build {key}: runtime must be a relative folder`)
			end
		end
		local attributes: { [string]: string } = {}
		if raw.attributes ~= nil then
			if not isObject(raw.attributes) then
				return fail(`build {key}: attributes must be an object`)
			end
			for attribute, place in raw.attributes :: { [string]: any } do
				if not string.match(attribute, "^[A-Z][A-Za-z0-9]*$") then
					return fail(`build {key}: attribute {attribute} must be a capitalized name`)
				end
				if table.find(reserved, attribute) then
					return fail(`build {key}: attribute {attribute} is one the publish writes itself`)
				end
				if type(place) ~= "string" or not table.find(Places.NAMES, place :: any) then
					return fail(`build {key}: attribute {attribute} must name a place of Places.NAMES`)
				end
				attributes[attribute] = place
			end
		end
		builds[key] = { project = project, runtime = runtime, attributes = attributes }
	end
	local places: { Place } = {}
	local names: { [string]: boolean } = {}
	local vars: { [string]: string } = {}
	local outputs: { [string]: boolean } = {}
	local used: { [string]: string } = {}
	local starts = 0
	for i, raw in doc.places :: { any } do
		if not isObject(raw) then
			return fail(`place {i} must be an object`)
		end
		local bad = unknownKey(raw, PLACE_KEYS)
		if bad then
			return fail(`place {i}: unknown key {bad}`)
		end
		local name = raw.name
		if type(name) ~= "string" or not table.find(Places.NAMES, name :: any) then
			return fail(`place {i}: name must be one of Places.NAMES`)
		end
		if names[name] then
			return fail(`place {name} is listed twice`)
		end
		names[name] = true
		if not isArray(raw.env) or #raw.env == 0 then
			return fail(`place {name}: env must be a list of variables`)
		end
		local env: { string } = {}
		for _, var in raw.env :: { any } do
			if type(var) ~= "string" or not string.match(var, "^ROBLOX_BETA_[A-Z0-9_]*PLACE_ID$") then
				return fail(`place {name}: env {tostring(var)} is not a ROBLOX_BETA_…PLACE_ID variable`)
			end
			if vars[var] then
				return fail(`place {name}: env {var} is also place {vars[var]}'s`)
			end
			vars[var] = name
			table.insert(env, var)
		end
		if table.find(env, Experience.START_VAR) then
			if #env ~= 1 then
				return fail(`place {name}: the start place reads {Experience.START_VAR} alone`)
			end
			starts += 1
		end
		local build = raw.build
		if type(build) ~= "string" or builds[build] == nil then
			return fail(`place {name}: build must name a build`)
		end
		if used[build] then
			return fail(`place {name}: build {build} is also place {used[build]}'s`)
		end
		used[build] = name
		local output = raw.output
		if type(output) ~= "string" or not string.match(output, "^[a-z][a-z0-9_]*$") then
			return fail(`place {name}: output must be lowercase letters, digits and underscores`)
		end
		if outputs[output] then
			return fail(`place {name}: output {output} is another place's`)
		end
		outputs[output] = true
		table.insert(places, { name = name, env = env, build = build, output = output })
	end
	for _, name in Places.NAMES do
		if not names[name] then
			return fail(`place {name} is missing: every place of Places.NAMES is listed`)
		end
	end
	if starts ~= 1 then
		return fail(`exactly one place reads {Experience.START_VAR}, the start place`)
	end
	local counted: { [string]: number } = {}
	keys(doc, counted)
	local all: { string } = {}
	for key in counted do
		table.insert(all, key)
	end
	table.sort(all)
	for _, key in all do
		if occurrences(text, key) ~= counted[key] then
			return fail(`a key {key} is repeated`)
		end
	end
	return { places = places, builds = builds }, nil
end

return Experience
