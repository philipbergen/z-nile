-- runs c0194 callers.spec's ALLOWED table and scan() alone (the rest of the spec needs c0194's unbuilt tmp module)
local fs = require("@lune/fs")
local process = require("@lune/process")
local src = fs.readFile("z-nile/tests/acceptance/c0194/callers.spec.luau")
local a = string.find(src, "local ALLOWED", 1, true)
local b = select(2, string.find(src, "\treturn out\nend\n", a, true))
assert(a and b, "scan not found")
local prelude = [[
local fs, root = ...
local function has(s, n) return string.find(s, n, 1, true) ~= nil end
local function trim(s) return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", "")) end
]]
local chunk = assert(loadstring(prelude .. string.sub(src, a, b) .. "\nreturn scan()"))
local hits = chunk(fs, (string.gsub(process.cwd, "/+$", "")))
print(`CALLERS_HITS={#hits}`)
for _, h in hits do
	print(h)
end
