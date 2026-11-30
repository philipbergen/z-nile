--!strict
-- E2: inspect loops.problems and scanners single-character literal checks on checkpaths.luau as if it lived in
-- z-nile/engine/checkpaths.luau, so we know every loops.ALLOWED and scanners.CASES/EXCEPT entry needed.
local fs = require("@lune/fs")
local loops = require("@tests/lib/loops")
local scanners = require("@tests/lib/scanners")

local text = fs.readFile("tests/acceptance/c0120/checkpaths.luau")
local found = loops.find(text)
print(`Total loops in checkpaths.luau: {#found}`)
for _, lp in found do
	print(
		string.format(
			"  line %d: advances=%s scansText=%s  %s",
			lp.line,
			tostring(lp.advances),
			tostring(lp.scansText),
			lp.header
		)
	)
end
local probs = loops.problems("z-nile/engine/checkpaths.luau", text, nil, {})
print(`Problems without ALLOWED ({#probs}):`)
for _, p in probs do
	print("  " .. p)
end

-- Check single-char literals vs scanners.ALPHABET
local alpha: { [string]: boolean } = {}
for _, c in scanners.ALPHABET do
	alpha[c] = true
end
local missing: { [string]: boolean } = {}
for _, ch in string.gmatch(text, '([=~]=)%s*"([^"\\])"') do
	if not alpha[ch] then
		missing[ch] = true
	end
end
for _, ch in string.gmatch(text, "([=~]=)%s*'([^'\\])'") do
	if not alpha[ch] then
		missing[ch] = true
	end
end
local list: { string } = {}
for ch in missing do
	table.insert(list, ch)
end
table.sort(list)
print("1-char literals not in scanners.ALPHABET:", table.concat(list, " "))
