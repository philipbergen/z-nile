--!strict
-- d0519 acceptance:
-- 1) An early-killed dispatched step does not inherit stale wall/cpu from a prior run's measure.txt.
-- 2) Real JSON progress clears prior WAITING text so a later silent pause classifies as "stalled", not "quota".
-- Fixture under .cache/d0519-quota-measure.
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local MODELS = [[
[dispatch]
auto_merge = []
stall_seconds = 3
tool_seconds = 10

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = []
]]

local h: fakecli.Harness
local function issue(id: string, slug: string): string
	return trackerfix.stub(id, slug, "new-quiet-copper-falcon")
end
local function zn(args: { string }): fixture.Result
	return fakecli.zn(h, args)
end

return t.spec("d0519 quota fail-fast and measure.txt clear", function(it)
	it("sets up a fixture with .models.toml, issues and fake claude", function()
		h = fakecli.new("d0519-quota-measure", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "stale-measure"),
			[".trackers/pickman/issues/c0020/c0020.md"] = issue("c0020", "recovered-wait"),
		})
		t.expect(fs.isDir(h.f.main)).toBe(true)
	end)

	it("early-killed dispatched step does not inherit stale measure.txt from a prior run", function()
		fakecli.clear(h)
		local stateDir = `{h.f.main}/.cache/dispatch/c0010`
		fs.writeDir(stateDir)
		-- Seed a stale measure.txt as left behind by a prior ok run.
		fs.writeFile(`{stateDir}/measure.txt`, "wall=9999.123\ncpu=8888.456\n")
		fakecli.mode(h, "claude", "cap")
		local r = zn({ "dispatch", "z-design", "c0010" })
		t.expect(r.ok).toBe(false)
		local s = fakecli.state(h, "c0010")
		t.expect(s.outcome).toBe("cap")
		local last = s.history[#s.history]
		t.expect(last.wall == 9999.123).toBe(false)
		t.expect(last.cpu == 8888.456).toBe(false)
	end)

	it("real JSON progress clears prior WAITING text so a later silent pause is stalled not quota", function()
		fakecli.clear(h)
		-- Replace fake claude under .cache with a script that emits WAITING text on stderr and stdout,
		-- then emits a real assistant progress JSON event, then hangs silently past stall_seconds (3s).
		-- Because real progress clears cliText/stderrTail, the later stall must be "stalled", never "quota".
		local fakeBin = `{h.bin}/claude`
		local orig = fs.readFile(fakeBin)
		fs.writeFile(
			fakeBin,
			[[#!/usr/bin/env bash
echo "retrying in 5s" >&2
echo "waiting for quota"
sleep 0.2
printf '%s\n' '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5},"content":[{"type":"text","text":"working"}]}}'
sleep 15
]]
		)
		fixture.exec(h.f.main, "chmod", { "+x", fakeBin })
		local r = zn({ "dispatch", "z-design", "c0020" })
		fs.writeFile(fakeBin, orig)
		fixture.exec(h.f.main, "chmod", { "+x", fakeBin })
		t.expect(r.ok).toBe(false)
		local s = fakecli.state(h, "c0020")
		t.expect(s.outcome).toBe("stalled")
	end)
end)
