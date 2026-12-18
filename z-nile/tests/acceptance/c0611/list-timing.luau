--!strict
-- c0611 AC5 (check.sh only, never a .spec.luau, so the gate never runs it): `zn list` on the real checkout finishes in
-- under 15 ms, warm median of 11 runs, both as the ./zn shim runs it (ZN_LAUNCHER_TOP set, no front door) and called
-- directly (through the front door, as an installed `zn list` runs). Lune's own spawn cost is inside each sample, so
-- the measure is stricter than the binary's own time. Prints the item count and both medians for the Verification log.
-- Usage: lune run acceptance/list-timing.luau -- <checkout>
local datetime = require("@lune/datetime")
local fs = require("@lune/fs")
local process = require("@lune/process")

local args = table.clone(process.args)
if args[1] == "--" then
	table.remove(args, 1)
end
local root = args[1] or ""
if root == "" or not fs.isDir(root) then
	error("usage: lune run list-timing.luau -- <checkout>", 0)
end
local zn = process.env.ZN_PREBUILT_ZN or ""
if zn == "" then
	zn = `{root}/.cache/bin/zn`
end
if not fs.isFile(zn) then
	error(`no built zn at {zn}: run ./zn once in {root} so the shim builds it`, 0)
end

local BUDGET_MS = 15
local RUNS = 11

local function median(samples: { number }): number
	table.sort(samples)
	return samples[(#samples + 1) // 2]
end

local function measure(label: string, launcher: string): (number, number)
	local env = { ZN_LIVE = "off", ZN_LAUNCHER_TOP = launcher }
	local lines = 0
	for _ = 1, 3 do -- warm: page cache, the binary's pages, the list cache
		local r = process.exec(zn, { "list" }, { cwd = root, env = env })
		if not r.ok then
			error(`{label}: zn list failed ({r.code}): {r.stderr}`, 0)
		end
		lines = #string.split(r.stdout, "\n") - 1
	end
	local samples: { number } = {}
	for _ = 1, RUNS do
		local t0 = datetime.now().unixTimestampMillis
		local r = process.exec(zn, { "list" }, { cwd = root, env = env })
		local dt = datetime.now().unixTimestampMillis - t0
		if not r.ok then
			error(`{label}: zn list failed ({r.code}): {r.stderr}`, 0)
		end
		table.insert(samples, dt)
	end
	local m = median(table.clone(samples))
	print(`{label}: median {m} ms over {RUNS} runs ({table.concat(samples, ", ")}), {lines} lines listed`)
	return m, lines
end

local viaShim, lines = measure("ZN_LAUNCHER_TOP (as ./zn runs it)", root)
local direct = measure("direct (front door)", "")
if lines < 100 then
	error(`only {lines} lines listed: this proof is for the real checkout`, 0)
end
if viaShim >= BUDGET_MS or direct >= BUDGET_MS then
	error(`zn list is not under {BUDGET_MS} ms: {viaShim} ms with ZN_LAUNCHER_TOP, {direct} ms direct`, 0)
end
print(`ok: zn list under {BUDGET_MS} ms on {lines} lines ({viaShim} ms, {direct} ms)`)
