--!strict
-- d0535 AC3: the three bounded runs whose command reports its own failures pass `--own-status`, so a failing gate,
-- spec run or watch net is never called "stopped at the CPU limit" because its many processes together used the
-- per-process allowance: the gate's self-wrap in z-nile/check.sh, the spec runner's self-wrap in z-nile/tests/run.luau,
-- and the watch net's `./zn run` in reap.NET_SCRIPT (z-nile/engine/reap.luau). Read as text: each call is the one
-- place its runner is started, and AC2 pins what the option does.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ROOT = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

-- the options between the runner's name and its `--`, for every call of the runner in `text`
local function optionsAfter(text: string, runner: string, stop: string): { string }
	local out: { string } = {}
	local from = 1
	while true do
		local s, e = string.find(text, runner, from, true)
		if not s then
			break
		end
		local close = string.find(text, stop, (e :: number) + 1, true)
		table.insert(out, string.sub(text, (e :: number) + 1, if close then close - 1 else #text))
		from = (e :: number) + 1
	end
	return out
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

return t.spec("d0535 self-reporting bounded runs pass --own-status", function(it)
	it("the gate's own bounded run in z-nile/check.sh passes --own-status", function()
		local calls = optionsAfter(fs.readFile(`{ROOT}/z-nile/check.sh`), 'z-nile/lib/bounded.pl"', " -- ")
		t.expect(#calls).toBe(1)
		t.expect(has(calls[1], "--own-status")).toBe(true)
	end)

	it("the spec runner's own bounded run in z-nile/tests/run.luau passes --own-status", function()
		local calls =
			optionsAfter(fs.readFile(`{ROOT}/z-nile/tests/run.luau`), "z-nile/lib/bounded.pl`,", '"--",')
		t.expect(#calls).toBe(1)
		t.expect(has(calls[1], '"--own-status"')).toBe(true)
	end)

	it("the watch net's ./zn run in reap.NET_SCRIPT passes --own-status", function()
		local calls =
			optionsAfter(fs.readFile(`{ROOT}/z-nile/engine/reap.luau`), "( ./zn run", " -- ./zn watch-net")
		t.expect(#calls).toBe(1)
		t.expect(has(calls[1], "--own-status")).toBe(true)
	end)
end)
