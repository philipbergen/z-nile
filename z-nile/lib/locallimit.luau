--!strict
-- Counts column-0 `local ` lines per file and reports any over the limit (c0441).
-- Pure: file contents in, violations out. Does not parse Luau scopes or count registers.

local locallimit = {}

locallimit.MAX = 150

export type Violation = {
	file: string,
	count: number,
	limit: number,
}

-- Counts lines starting at column 0 with `local` followed by whitespace.
function locallimit.count(text: string): number
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if string.match(line, "^local%s") ~= nil then
			n += 1
		end
	end
	return n
end

-- Returns violations sorted by file path for every entry with count > (max or locallimit.MAX).
function locallimit.check(files: { [string]: string }, max: number?): { Violation }
	local limit = max or locallimit.MAX
	local names: { string } = {}
	for file in files do
		table.insert(names, file)
	end
	table.sort(names)
	local out: { Violation } = {}
	for _, file in names do
		local count = locallimit.count(files[file])
		if count > limit then
			table.insert(out, { file = file, count = count, limit = limit })
		end
	end
	return out
end

-- Formats violations one per line: `<file>: <count> lines start with local (limit <limit>)`.
function locallimit.format(violations: { Violation }): string
	local lines: { string } = {}
	for _, v in violations do
		table.insert(lines, `{v.file}: {v.count} lines start with local (limit {v.limit})`)
	end
	return table.concat(lines, "\n")
end

return locallimit
