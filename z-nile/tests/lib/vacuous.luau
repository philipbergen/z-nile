--!strict
-- Pure rules of the zero-assertion check (c0462): exempt list parsing, item-id matching, fixture-root check,
-- nested-run inheritance, landing gate decision, and failure formatting.
local vacuous = {}

-- Parses `z-nile/tests/vacuous-exempt.txt`: one sorted, unique item id per non-comment, non-blank line;
-- returns nil on any malformed, unsorted, duplicate, or empty list (fail closed).
function vacuous.parseExempt(text: string): { [string]: true }?
	local out: { [string]: true } = {}
	local prev: string? = nil
	local count = 0
	for raw in string.gmatch(text, "[^\n]+") do
		local line = string.gsub(raw, "\r$", "")
		if string.match(line, "^%s*$") or string.match(line, "^%s*#") then
			continue
		end
		if not string.match(line, "^[cfd]%d%d%d%d+$") then
			return nil
		end
		if prev ~= nil and line <= prev then
			return nil
		end
		out[line] = true
		prev = line
		count += 1
	end
	if count == 0 then
		return nil
	end
	return out
end

-- Returns the item id of a spec path: the first path component after `.trackers/` (or legacy `.tracker/`) or the
-- component immediately after `tests/acceptance/` that matches `^[cfd]%d+$`, else nil.
function vacuous.itemOf(path: string): string?
	local segs: { string } = {}
	for seg in string.gmatch(path, "[^/]+") do
		table.insert(segs, seg)
	end
	for i, seg in segs do
		if seg == ".trackers" or seg == ".tracker" then
			for j = i + 1, #segs do
				if string.match(segs[j], "^[cfd]%d+$") then
					return segs[j]
				end
			end
			return nil
		elseif seg == "acceptance" and i > 1 and segs[i - 1] == "tests" then
			local nextSeg = segs[i + 1]
			if nextSeg ~= nil and string.match(nextSeg, "^[cfd]%d+$") then
				return nextSeg
			end
			return nil
		end
	end
	return nil
end

export type ExemptList = { [string]: boolean } | { [string]: true }

-- Whether a spec path belongs to an item on the exempt list.
function vacuous.exempt(list: ExemptList, path: string): boolean
	local id = vacuous.itemOf(path)
	return id ~= nil and (list :: { [string]: boolean })[id] == true
end

-- Whether `root` has a `.cache` path component (a fixture copy of the repository).
function vacuous.inCache(root: string): boolean
	for seg in string.gmatch(root, "[^/]+") do
		if seg == ".cache" then
			return true
		end
	end
	return false
end

-- Honors `ZN_VACUOUS_PARENT` only inside a measured run (`ZN_MEASURED == "1"`) and when listed.
function vacuous.inherited(value: string?, measured: string?, list: ExemptList): string?
	if measured ~= "1" or value == nil or value == "" then
		return nil
	end
	if (list :: { [string]: boolean })[value] then
		return value
	end
	return nil
end

-- Whether any changed repository-relative path is a `*.spec.luau` or lies under a `tests/` component.
function vacuous.gateNeeded(changed: { string }): boolean
	for _, p in changed do
		if string.sub(p, -10) == ".spec.luau" then
			return true
		end
		if string.sub(p, 1, 6) == "tests/" or string.find(p, "/tests/", 1, true) ~= nil then
			return true
		end
	end
	return false
end

-- Formats the failure message for a case that passed with zero assertions.
function vacuous.message(file: string, caseName: string): string
	return `case made no assertion (call t.expect(...).toX() or t.assert(...)): {file} :: {caseName}`
end

return vacuous
