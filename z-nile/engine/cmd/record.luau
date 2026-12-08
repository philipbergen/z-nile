--!strict
-- Tracker CLI command `record`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local costrow = require("../costrow")
local fs = require("@lune/fs")
local process = require("@lune/process")

local function optNum(opts: { [string]: { string } }, name: string): number?
	local raw = opts[name] and opts[name][1]
	return if raw and raw ~= "" then tonumber(raw) else nil
end

local function optStr(opts: { [string]: { string } }, name: string): string?
	local raw = opts[name] and opts[name][1]
	return if raw and raw ~= "" then raw else nil
end

return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	local root = process.env.ZN_TOP or "."
	local phase = optStr(opts, "--phase") or "test"
	local wall, cpu = optNum(opts, "--wall"), optNum(opts, "--cpu")
	local report = optStr(opts, "--report")
	if report and fs.isFile(report) then
		local w, c = costrow.report(fs.readFile(report))
		wall = wall or w
		cpu = cpu or c
	end
	local missing: { string } = {}
	if opts["--unmeasured"] then
		for _, name in opts["--unmeasured"] do
			if name ~= "" then
				table.insert(missing, name)
			end
		end
	end
	if report and wall == nil then
		table.insert(missing, "wall")
	end
	if report and cpu == nil then
		table.insert(missing, "cpu")
	end
	local test = optNum(opts, "--test")
	if phase == "test" and test == nil then
		test = wall
	end
	local branch, head = costrow.branchOf(root)
	local kind = if phase == "test" then "test" elseif phase == "other" then "run" else "row"
	local appended = costrow.append(root, {
		ms = 0,
		kind = kind,
		phase = phase,
		subject = optStr(opts, "--subject") or "measured",
		wall = wall,
		cpu = cpu,
		ai = optNum(opts, "--ai"),
		test = test,
		tokens = optNum(opts, "--tokens"),
		model = optStr(opts, "--model"),
		unmeasured = if #missing > 0 then table.concat(missing, ",") else nil,
		id = optStr(opts, "--id") or "",
		branch = branch,
		head = head,
	})
	if not appended then
		cliLib.fail("record: could not append the measurement")
	end
	print(costrow.bufferFile(root))
end
