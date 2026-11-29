--!strict
-- f0459 AC6: the lifecycle guard. From an agy session, `status preparing`, `status prepared`, `commit`, `finish` and `done`
-- refuse when the transcript's model is not the model `./zn model <activity> --for <id>` prints for the activity the command
-- records, or when the transcript cannot be read; from every other CLI's session, a dispatched step and a terminal with no
-- AI session they run as they do today. `modelguard.check` is pure: facts in, a refusal text or nil out. The wiring of the
-- five commands is checked in main.luau's text (a command's own refusal is run by the executor's specs in a fixture).
local fs = require("@lune/fs")
local modelcmd = require("@znile/engine/modelcmd")
local modelguard = require("@znile/engine/modelguard")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local G: any = modelguard
local M: any = modelcmd

local function has(text: string?, needle: string): boolean
	return string.find(text or "", needle, 1, true) ~= nil
end

local function facts(over: { [string]: any }?): any
	local f: any = {
		command = "commit-build",
		id = "R0001",
		cli = "agy",
		dispatched = false,
		session = "gemini-4-hydrogen-high",
		sessionWhy = nil,
		expected = "gemini-4-hydrogen-high",
		expectedWhy = nil,
	}
	local extra: any = over or {}
	for k, v in extra do
		-- false stands for nil: a table constructor cannot carry a nil value, so `cli = false` unsets the default
		f[k] = if v == false then nil else v
	end
	return f
end

return t.spec("f0459 the lifecycle model guard", function(it)
	it(
		"AC6: each of the five commands records one activity, and a commit records the one its phase names",
		function()
			t.expect(G.ACTIVITY["status-preparing"]).toBe("design")
			t.expect(G.ACTIVITY["status-prepared"]).toBe("design")
			t.expect(G.ACTIVITY["commit-build"]).toBe("code")
			t.expect(G.ACTIVITY["commit-deliver"]).toBe("code")
			t.expect(G.ACTIVITY["commit-code-review"]).toBe("final-review")
			t.expect(G.ACTIVITY.finish).toBe("code")
			t.expect(G.ACTIVITY.done).toBe("code")
		end
	)

	it("AC6: an agy session on the model the activity needs runs the command", function()
		t.expect(G.check(facts())).toBe(nil)
		t.expect(G.check(facts({ command = "done" }))).toBe(nil)
	end)

	it(
		"AC6: another model is refused, naming both models and the dispatch line that does the step on the right one",
		function()
			local why = G.check(facts({
				session = "gemini-4-carbon-high",
				expected = "gemini-4-hydrogen-high",
				command = "finish",
				id = "c0010",
			}))
			t.expect(has(why, "gemini-4-carbon-high")).toBe(true)
			t.expect(has(why, "gemini-4-hydrogen-high")).toBe(true)
			t.expect(has(why, "./zn dispatch z-code c0010 --cli agy")).toBe(true)
			local design = G.check(
				facts({ session = "gemini-4-carbon-high", command = "status-preparing", id = "f0459" })
			)
			t.expect(has(design, "./zn dispatch z-design f0459 --cli agy")).toBe(true)
			local review = G.check(facts({
				session = "gemini-4-carbon-high",
				expected = "gemini-4-argon-high",
				command = "commit-code-review",
			}))
			t.expect(has(review, "./zn dispatch zz-review R0001 --mode final --cli agy")).toBe(true)
		end
	)

	it(
		"AC6: a transcript that cannot be read refuses, with the reader's reason and no dispatch line",
		function()
			local why =
				G.check(facts({ session = nil, sessionWhy = "agy's transcript.jsonl names no model" }))
			t.expect(has(why, "names no model")).toBe(true)
			t.expect(has(why, "./zn dispatch")).toBe(false)
		end
	)

	it(
		"AC6: an activity agy cannot deliver at all refuses with the waiting line, not a dispatch line",
		function()
			local why = G.check(facts({
				expected = nil,
				expectedWhy = "agy cannot deliver final-review/risky; waiting for a worker with ultra",
			}))
			t.expect(has(why, "waiting for a worker with ultra")).toBe(true)
			t.expect(has(why, "./zn dispatch")).toBe(false)
		end
	)

	it(
		"AC6: every other CLI, a dispatched step and a terminal with no AI session run exactly as before",
		function()
			for _, cli in { "claude", "grok", "kimi", "agent" } do
				t.expect(G.check(facts({ cli = cli, session = "other", sessionWhy = "x" }))).toBe(nil)
			end
			t.expect(G.check(facts({ cli = false, session = nil, sessionWhy = "x" }))).toBe(nil)
			t.expect(G.check(facts({ dispatched = true, session = "gemini-4-carbon-high" }))).toBe(nil)
		end
	)

	it("AC6: the expected model is what ./zn model resolves for the activity at the item's level", function()
		local l = {
			models.parse(
				fs.readFile(
					`{(string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))}/.models.toml`
				),
				".models.toml"
			),
		}
		local spec, why = M.expected(l, "agy", "code", "normal", {})
		t.expect(why).toBe(nil)
		t.expect(spec ~= nil and spec.model).toBe("gemini-4-hydrogen-high")
		local risky = M.expected(l, "agy", "code", "risky", {})
		t.expect(risky ~= nil and risky.model).toBe("gemini-4-hydrogen-xhigh")
		local design = M.expected(l, "agy", "design", "easy", {})
		t.expect(design ~= nil and design.model).toBe("gemini-3.8-flash-high")
	end)

	it("AC6: main.luau asks the guard before each of the five commands acts", function()
		local text = fs.readFile("engine/main.luau")
		for _, key in
			{ "status-preparing", "status-prepared", "commit-build", "commit-code-review", "finish", "done" }
		do
			t.expect(has(text, `guardModel("{key}"`)).toBe(true)
		end
	end)
end)
