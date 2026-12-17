--!strict
-- Pure tests/inputs.tsv parser for Luau test-runner helpers and game place specs (relocated from z-nile/lib/select.luau, c0557).
-- Zero Engine Luau imports and zero while/repeat loops (zz-arch rules 1, 3-9).
local testprojects = require("./testprojects")

local testselect = {}

export type Inputs = { [string]: { string } }

local function isRefEntry(e: string): boolean
	return string.sub(e, 1, 4) == "ref:"
end

local function refOk(ref: string): boolean
	if string.sub(ref, 1, 5) ~= "refs/" or #ref <= 5 then
		return false
	end
	if
		string.find(ref, "[%c%s~%^:%?%*%[\\]")
		or string.find(ref, "..", 1, true)
		or string.find(ref, "@{", 1, true)
	then
		return false
	end
	if string.sub(ref, -1) == "/" or string.sub(ref, -1) == "." or string.find(ref, "//", 1, true) then
		return false
	end
	for comp in string.gmatch(ref, "[^/]+") do
		if string.sub(comp, 1, 1) == "." or string.sub(comp, -5) == ".lock" then
			return false
		end
	end
	return ref ~= "@"
end

function testselect.parseInputs(text: string, homePrefix: string, roots: { string }?): (Inputs?, string?)
	local out: Inputs = {}
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		n += 1
		if line ~= "" and string.sub(line, 1, 1) ~= "#" then
			local fields = string.split(line, "\t")
			if #fields ~= 2 then
				return nil, `line {n}: expected <spec><TAB><input>`
			end
			local spec, input = fields[1] :: string, fields[2] :: string
			if string.sub(spec, -10) ~= ".spec.luau" then
				return nil, `line {n}: {spec} is not a .spec.luau path`
			end
			if input == "" then
				return nil, `line {n}: empty input`
			end
			if isRefEntry(input) then
				if not refOk(string.sub(input, 5)) then
					return nil, `line {n}: {input} is not a full ref name`
				end
			elseif input ~= "*" then
				if string.sub(input, 1, 1) == "/" then
					return nil, `line {n}: {input} is absolute`
				end
				for comp in string.gmatch(input, "[^/]+") do
					if comp == ".." then
						return nil, `line {n}: {input} contains ..`
					end
				end
				local bare = if string.sub(input, -1) == "/" then string.sub(input, 1, -2) else input
				for _, r in (roots :: { string }?) or ({} :: { string }) do
					if bare == r then
						return nil, `line {n}: {input} is a project root`
					end
				end
				if
					string.sub(bare, -8) == ".tracker"
					or bare == ".trackers"
					or (string.sub(bare, 1, 10) == ".trackers/" and testprojects.shapeOk(bare))
				then
					return nil, `line {n}: {input} is a project root`
				end
				if string.match(bare, "[^/]*$") == "spend.md" then
					return nil, `line {n}: {input} is a spend.md`
				end
			end
			local key = homePrefix .. spec
			local list = out[key]
			if list == nil then
				list = {}
				out[key] = list
			end
			table.insert(list, input)
		end
	end
	return out, nil
end

return testselect
