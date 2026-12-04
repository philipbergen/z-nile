--!strict
-- f0461 AC4: check (d), every E<n> entry states whether it ran, and a run entry records a command that passes; the
-- `lune run` targets are the hook's own through boundcmd.isTooling.
local boundcmd = require("@znile/engine/boundcmd")
local checkdesign = require("@znile/engine/checkdesign")
local d = require("./doc-lib")
local t = require("@tests/lib/t")

local HOMES = { "z-nile", "pickman", "arcade" }

local function exp(entry: string): { string }
	local i = d.input(
		{ unknowns = { entry }, overrides = "Overrides: none", checked = { "- AC1: one" } },
		{ "AC1" }
	)
	return d.kind(checkdesign.problems(i), "d")
end

return t.spec("f0461 check (d)", function(it)
	it("the state words read as the Problem's examples say", function()
		t.expect(checkdesign.statesOf("- E1 (not run): q")).toEqual({ "not run" })
		t.expect(checkdesign.statesOf("- E1 (run in prep: PASS): q")).toEqual({ "run" })
		t.expect(checkdesign.statesOf("- E1 (pass, run): q")).toEqual({ "run" })
		t.expect(checkdesign.statesOf("- E1 (mutation check, run): q")).toEqual({ "run" })
		t.expect(checkdesign.statesOf("- E1 (executor, Phase 1): q")).toEqual({ "Phase 1" })
		t.expect(checkdesign.statesOf("- E1 (to run in Phase 1): q")).toEqual({ "Phase 1" })
		t.expect(checkdesign.statesOf("- E1 (read): q")).toEqual({ "read" })
		t.expect(checkdesign.statesOf("- E1 (reasoned): q")).toEqual({ "reasoned" })
		t.expect(checkdesign.statesOf("- **E1** (Run in prep): q")).toEqual({ "run" })
		t.expect(checkdesign.statesOf("- E1 (pass): q")).toEqual({})
		t.expect(checkdesign.statesOf("- E1: no parenthesis")).toEqual({})
	end)

	it("an entry with no state or with two states is reported (d)", function()
		t.expect(#exp("- E1: Does it? Pass: yes.")).toBe(1)
		t.expect(#exp("- E2 (pass): Does it?")).toBe(1)
		t.expect(#exp("- E3 (run, read): Does it? `./zn run --time 60 -- bash x.sh`")).toBe(1)
		t.expect(exp("- E4 (not run): Does it? Fallback: none.")).toEqual({})
		t.expect(exp("- E5 (to run in Phase 1): Does it?")).toEqual({})
	end)

	it("a run entry needs a command that passes", function()
		local ok = {
			"- E1 (run): q. `./zn run --time 60 -- bash /tmp/x.sh`",
			"- E1 (run): q. `./zn check c0001`",
			"- E1 (run): q. `bash .trackers/z-nile/issues/c0001/check.sh`",
			"- E1 (run): q. `lune run z-nile/affected -- z-nile/engine/x.luau`",
			"- E1 (run): q.\n  Command: `lune run tests/run -- tests/tooling/x.spec.luau`",
			"- E1 (run): q. `grep -c x file` and also `./zn run --time 9 -- true`",
		}
		for _, e in ok do
			t.expect(exp(e)).toEqual({})
		end
		local bad = {
			"- E1 (run): q. Took 1.63 s.",
			"- E1 (run): q. `lune run experiments/E1-probe.luau`",
			"- E1 (run): q. `./zn run -- bash x.sh`",
			"- E1 (run): q. `for i in 1 2 3; do x; done`",
		}
		for _, e in bad do
			t.expect(#exp(e)).toBe(1)
		end
	end)

	it("a comment or a fenced block holding an entry is not an entry", function()
		local i = d.input({
			unknowns = { "<!--", "- E8: no state in a comment", "-->", "```", "- E9: fenced", "```" },
			overrides = "Overrides: none",
			checked = { "- AC1: one" },
		}, { "AC1" })
		t.expect(d.kind(checkdesign.problems(i), "d")).toEqual({})
	end)

	it("an entry holds its continuation lines, and the next entry starts a new one", function()
		local e =
			{ "- E1 (run): q", "  more text", "  Command: `./zn run --time 9 -- true`", "- E2 (run): q two" }
		local i = d.input(
			{ unknowns = e, overrides = "Overrides: none", checked = { "- AC1: one" } },
			{ "AC1" }
		)
		local got = d.kind(checkdesign.problems(i), "d")
		t.expect(#got).toBe(1)
		t.expect(d.has(got, "E2")).toBe(true)
	end)

	it("an entry owes nothing when it did not run", function()
		t.expect(exp("- E1 (reasoned): q. Took 1.63 s.")).toEqual({})
	end)

	it("lune run targets pass where the hook lets them run bare", function()
		for _, target in
			{ "tests/run", "z-nile/tests/run", "z-nile/affected", "arcade/tests/run", "pickman/tests/run" }
		do
			t.expect(boundcmd.isTooling(target, HOMES)).toBe(true)
			t.expect(boundcmd.check(`lune run {target} -- x`, { homes = HOMES }).ok).toBe(true)
		end
		for _, target in { "experiments/E1-probe.luau", "arcade/tests/run/x", "snake/tests/run" } do
			t.expect(boundcmd.isTooling(target, HOMES)).toBe(false)
		end
		t.expect(boundcmd.check("lune run experiments/E1-probe.luau", { homes = HOMES }).ok).toBe(false)
		t.expect(boundcmd.isTooling("arcade/tests/run", {})).toBe(false)
	end)
end)
