--!strict
-- Pure watch-file locator and parser for Luau test-runner helpers (relocated from z-nile/lib/watch.luau, c0557).
-- Zero requires and zero while/repeat loops (zz-arch rules 1, 3-9).
local testwatch = {}

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

function testwatch.fileFor(spec: string): string
	local dir = string.match(spec, "^(.-/tests/acceptance/[^/]+)/%S+%.spec%.luau$")
		or string.match(spec, "^(tests/acceptance/[^/]+)/%S+%.spec%.luau$")
	if dir then
		return `{dir}/watch.txt`
	end
	if string.sub(spec, -10) == ".spec.luau" then
		return string.sub(spec, 1, #spec - 10) .. ".watch.txt"
	end
	return spec .. ".watch.txt"
end

function testwatch.parse(text: string): ({ string }?, string?)
	local out: { string } = {}
	local prev = ""
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		n += 1
		if line ~= "" then
			if line ~= trim(line) or string.find(line, "%s") then
				return nil, `line {n}: a path has whitespace`
			end
			if string.sub(line, 1, 1) == "#" or string.sub(line, 1, 1) == "/" then
				return nil, `line {n}: {line} is not a repository-relative path`
			end
			for comp in string.gmatch(line, "[^/]+") do
				if comp == ".." or comp == "." then
					return nil, `line {n}: {line} contains {comp}`
				end
			end
			if string.sub(line, -1) == "/" then
				return nil, `line {n}: {line} is a directory`
			end
			if prev ~= "" and line == prev then
				return nil, `line {n}: {line} is duplicated`
			end
			if prev ~= "" and line < prev then
				return nil, `line {n}: {line} is out of order`
			end
			prev = line
			table.insert(out, line)
		end
	end
	return out, nil
end

return testwatch
