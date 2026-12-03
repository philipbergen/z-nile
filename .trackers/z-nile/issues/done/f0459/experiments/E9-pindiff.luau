local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local modelspin = require("@tests/lib/modelspin")

local F = "tests/fixtures/models"
local now = modelspin.lines({ models.parse(fs.readFile(`{F}/root-5e8f5eaa4.models.toml`), ".models.toml") })
local want: { string } = {}
for line in string.gmatch(fs.readFile(`{F}/models-pin.expected.txt`), "[^\n]+") do
	table.insert(want, line)
end
print(`lines now={#now} pinned={#want}`)
local cli = "?"
local byCli: { [string]: number } = {}
local nonAgy: { string } = {}
for i = 1, math.max(#now, #want) do
	local w = want[i] or ""
	local c = string.match(w, "^cli (%S+)")
	if c then
		cli = c
	end
	if now[i] ~= w then
		byCli[cli] = (byCli[cli] or 0) + 1
		local wordedOnly = string.gsub(w, "agy running [%w%.%-]+", "agy") == now[i]
		if cli ~= "agy" and not wordedOnly then
			table.insert(nonAgy, `{i}: want {w}\n      got {now[i]}`)
		end
	end
end
for k, v in byCli do
	print(`changed in section {k}: {v}`)
end
print(`changed outside agy's section other than "agy running <m>" -> "agy": {#nonAgy}`)
for _, l in nonAgy do
	print(l)
end
