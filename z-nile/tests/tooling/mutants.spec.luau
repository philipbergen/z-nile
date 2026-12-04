--!strict
-- c0460: unit cases for z-nile/engine/mutants.luau and approval.partsOf ignoring mutants.md.
local approval = require("@znile/engine/approval")
local contract = require("@znile/engine/contract")
local mutants = require("@znile/engine/mutants")
local t = require("@tests/lib/t")

local HEAD = "| rule | spec :: case | mutant | result |\n|---|---|---|---|\n"

return t.spec("mutants pure rules (c0460)", function(it)
	it("carries accepts the exact line and - marker, ignores fences, and flags near-misses", function()
		local ok, err = mutants.carries("a\nMutants: mutants.md\nb")
		t.expect(ok).toBe(true)
		t.expect(err).toBe(nil)

		local okList, errList = mutants.carries("  - Mutants: mutants.md  ")
		t.expect(okList).toBe(true)
		t.expect(errList).toBe(nil)

		local okFence, errFence =
			mutants.carries("```\nMutants: mutants.md\n```\n~~~\nMutants: mutants.md\n~~~")
		t.expect(okFence).toBe(false)
		t.expect(errFence).toBe(nil)

		local okNone, errNone = mutants.carries("just a spec line")
		t.expect(okNone).toBe(false)
		t.expect(errNone).toBe(nil)

		for _, near in { "`Mutants: mutants.md`", "**Mutants:** mutants.md", "Mutants: mutants.txt" } do
			local nearOk, nearErr = mutants.carries(near)
			t.expect(nearOk).toBe(false)
			t.expect(nearErr).toBe("write exactly `Mutants: mutants.md`")
		end
	end)

	it(
		"rows skips header and separator, unescapes pipes, flags wrong cell counts, and keeps exact result",
		function()
			local text = HEAD
				.. "| r1 | a :: b | m \\| n | killed |\n"
				.. "| r2 | c :: d | m | Killed |\n"
				.. "| r3 | e :: f | m | killed x |\n"
				.. "| r4 | g :: h | m | x | killed |\n"
				.. "| r5 | i :: j | killed |\n"
			local parsed = mutants.rows(text)
			t.expect(#parsed).toBe(5)
			t.expect(parsed[1].n).toBe(1)
			t.expect(parsed[1].cells).toBe(4)
			t.expect(parsed[1].mutant).toBe("m | n")
			t.expect(parsed[1].result).toBe("killed")

			t.expect(parsed[2].cells).toBe(4)
			t.expect(parsed[2].result).toBe("Killed") -- case-sensitive: not "killed"

			t.expect(parsed[3].cells).toBe(4)
			t.expect(parsed[3].result).toBe("killed x") -- exact word only: not prefix "killed"

			t.expect(parsed[4].cells).toBe(5)
			t.expect(parsed[4].result).toBe("")

			t.expect(parsed[5].cells).toBe(3)
			t.expect(parsed[5].result).toBe("")
		end
	)

	it("owed exempts .md, *.spec.luau, and whole .tracker path segments, and owes everything else", function()
		t.expect(mutants.owed({})).toBe(false)
		t.expect(mutants.owed({ "a.md", "x.spec.luau", ".trackers/pickman/issues/c1/spend.d/x.tsv" }))
			.toBe(false)
		t.expect(mutants.owed({ ".tracker/notes.txt" })).toBe(false)
		t.expect(mutants.owed({ "x.luau" })).toBe(true)
		t.expect(mutants.owed({ "x.spec.luau.bak" })).toBe(true)
		t.expect(mutants.owed({ "src/x.tracker/y.luau" })).toBe(true)
		t.expect(mutants.owed({ "a.md", "x.luau" })).toBe(true)
	end)

	it(
		"refusal requires all four conditions, treats bad risk as owed, and applies exemptions to near-misses",
		function()
			local killedFile = HEAD .. "| the rule | a.spec.luau :: c | drop it | killed |\n"
			local base: mutants.Input = {
				testPlan = "Mutants: mutants.md",
				risk = "normal",
				paths = { "z-nile/engine/x.luau" },
				file = killedFile,
				name = "c0460",
			}
			-- 1. All killed -> nil
			t.expect(mutants.refusal(base)).toBe(nil)
			-- 2. Missing Mutants line -> nil
			local noLine = table.clone(base)
			noLine.testPlan = "just a plan"
			noLine.file = nil
			t.expect(mutants.refusal(noLine)).toBe(nil)
			-- 3. risk = easy -> nil
			local easy = table.clone(base)
			easy.risk = "easy"
			easy.file = nil
			t.expect(mutants.refusal(easy)).toBe(nil)
			-- 4. Docs/specs/.tracker only -> nil
			local docsOnly = table.clone(base)
			docsOnly.paths =
				{ "README.md", "z-nile/tests/x.spec.luau", ".trackers/z-nile/issues/c1/results.txt" }
			docsOnly.file = nil
			t.expect(mutants.refusal(docsOnly)).toBe(nil)
			-- Missing file -> refused
			local missing = table.clone(base)
			missing.file = nil
			local msgMissing = mutants.refusal(missing)
			t.expect(msgMissing ~= nil and string.find(msgMissing :: string, "mutants.md", 1, true) ~= nil)
				.toBe(true)
			-- Header-only file -> refused
			local headerOnly = table.clone(base)
			headerOnly.file = HEAD
			local msgEmpty = mutants.refusal(headerOnly)
			t.expect(msgEmpty ~= nil and string.find(msgEmpty :: string, "mutants.md", 1, true) ~= nil)
				.toBe(true)
			-- Bad risk value is owed (not easy)
			local badRisk = table.clone(base)
			badRisk.risk = "bogus"
			badRisk.file = nil
			t.expect(mutants.refusal(badRisk) ~= nil).toBe(true)
			-- Non-killed rows (Killed, prefix match, survived, 5-cell pipe)
			for _, badResult in { "Killed", "killed x", "survived" } do
				local r = table.clone(base)
				r.file = killedFile .. `| second rule | s :: c | m | {badResult} |\n`
				local msg = mutants.refusal(r)
				t.expect(msg ~= nil and string.find(msg :: string, "row 2", 1, true) ~= nil).toBe(true)
			end
			local piped = table.clone(base)
			piped.file = HEAD .. "| r1 | s :: c | a | b | killed |\n"
			local msgPiped = mutants.refusal(piped)
			t.expect(msgPiped ~= nil and string.find(msgPiped :: string, "escape", 1, true) ~= nil).toBe(true)
			-- Near-miss refuses normal source layer, but exempts easy and docs-only
			local near = table.clone(base)
			near.testPlan = "**Mutants:** mutants.md"
			local msgNear = mutants.refusal(near)
			t.expect(msgNear ~= nil and string.find(msgNear :: string, "exactly", 1, true) ~= nil).toBe(true)
			local nearEasy = table.clone(near)
			nearEasy.risk = "easy"
			t.expect(mutants.refusal(nearEasy)).toBe(nil)
			local nearDocs = table.clone(near)
			nearDocs.paths = { "notes.md" }
			t.expect(mutants.refusal(nearDocs)).toBe(nil)
		end
	)

	it("approval.partsOf ignores mutants.md and acceptance/mutants.md", function()
		local baseFiles = {
			["c0460.md"] = "---\nid: c0460\nrisk: normal\n---\n\n## Problem\nP\n\n## Test plan\nMutants: mutants.md\n",
			["check.sh"] = 'check "AC1: ok" true\n',
			["acceptance/a.spec.luau"] = "--!strict\nreturn {}\n",
		}
		local withMutants = table.clone(baseFiles)
		withMutants["mutants.md"] = HEAD .. "| r | s :: c | m | killed |\n"
		withMutants["acceptance/mutants.md"] = "stray\n"
		local p1 = approval.partsOf("c0460", baseFiles) :: contract.Parts
		local p2 = approval.partsOf("c0460", withMutants) :: contract.Parts
		t.expect(contract.hash(p1)).toBe(contract.hash(p2))
	end)
end)
