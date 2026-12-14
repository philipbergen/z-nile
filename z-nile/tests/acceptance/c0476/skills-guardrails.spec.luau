--!strict
-- c0476 AC3: z-design and zz-execute add Anti-rationalization tables, zz-review adds comprehension
-- goldfish, evidence verification, and code simplification checks under Code mode, and c0456/c0457/c0467
-- rules remain intact. Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function section(text: string, heading: string): string
	local a, b = string.find(text, `\n## {heading}\n`, 1, true)
	if not a then
		a, b = string.find(text, `\n## {heading}`, 1, true)
	end
	t.assert(a ~= nil, `missing section "## {heading}"`)
	local nxt = string.find(text, "\n## ", (b :: number) + 1, true)
	return string.sub(text, (a :: number) + 1, if nxt then nxt - 1 else #text)
end

local function tableRows(sec: string): number
	local n = 0
	for line in string.gmatch(sec, "[^\n]+") do
		if
			string.sub(line, 1, 1) == "|"
			and not has(line, "| Rationalization |")
			and not has(line, "|---|")
		then
			n += 1
		end
	end
	return n
end

return t.spec("c0476 skill anti-rationalization tables and review checks", function(it)
	it(
		"z-design adds ## Anti-rationalization table before ## Guess mode and preserves prior rules",
		function()
			local text = read("z-nile/skills/z-design/SKILL.md")
			local arAt = string.find(text, "\n## Anti-rationalization\n", 1, true)
			local gmAt = string.find(text, "\n## Guess mode\n", 1, true)
			local hdAt = string.find(text, "\n## Headless (under `./zn dispatch`)\n", 1, true)
			local lsAt = string.find(text, "\n## Lessons\n", 1, true)
			t.assert(arAt ~= nil and gmAt ~= nil and hdAt ~= nil and lsAt ~= nil, "missing z-design sections")
			t.expect((arAt :: number) < (gmAt :: number)).toBe(true)
			t.expect((gmAt :: number) < (hdAt :: number)).toBe(true)
			t.expect((hdAt :: number) < (lsAt :: number)).toBe(true)

			local sec = section(text, "Anti-rationalization")
			t.expect(has(sec, "| Rationalization | Reality |")).toBe(true)
			t.expect(tableRows(sec) >= 6).toBe(true)
			for _, topic in
				{ "experiment", "Scope decision", "Overrides:", "Checked", "promote-check", "mutants.md" }
			do
				t.expect(has(sec, topic)).toBe(true)
			end

			-- Non-goal 3: c0456 checklists and c0467 slimming remain intact
			t.expect(has(text, "and refuses an issue another terminal holds.")).toBe(false)
			t.expect(has(read("z-nile/skills/z-design/checklists/chore.md"), "**Confirmed overrides**"))
				.toBe(true)
			t.expect(
				has(read("z-nile/skills/z-design/checklists/feature.md"), "**Spec–Design correspondence**")
			)
				.toBe(true)
		end
	)

	it(
		"zz-execute adds ## Anti-rationalization table before ## Final report format and preserves prior rules",
		function()
			local text = read("z-nile/skills/zz-execute/SKILL.md")
			local stopAt = string.find(text, "\n## Stop conditions", 1, true)
			local arAt = string.find(text, "\n## Anti-rationalization\n", 1, true)
			local repAt = string.find(text, "\n## Final report format\n", 1, true)
			local lsAt = string.find(text, "\n## Lessons\n", 1, true)
			t.assert(
				stopAt ~= nil and arAt ~= nil and repAt ~= nil and lsAt ~= nil,
				"missing zz-execute sections"
			)
			t.expect((stopAt :: number) < (arAt :: number)).toBe(true)
			t.expect((arAt :: number) < (repAt :: number)).toBe(true)
			t.expect((repAt :: number) < (lsAt :: number)).toBe(true)

			local sec = section(text, "Anti-rationalization")
			t.expect(has(sec, "| Rationalization | Reality |")).toBe(true)
			t.expect(tableRows(sec) >= 6).toBe(true)
			for _, topic in
				{ "check.sh", "tests first", "mutants.md", "zn run --time", "red gate", "Verification log" }
			do
				t.expect(has(string.lower(sec), string.lower(topic))).toBe(true)
			end

			-- Non-goal 3: c0467 Phase 5 step 5 slimming stays intact
			t.expect(has(text, "done R0010` lands the stack once the harvest is confirmed.")).toBe(true)
		end
	)

	it(
		"zz-review adds comprehension goldfish, evidence verification, and code-simplify checks under Code mode",
		function()
			local text = read("z-nile/skills/zz-review/SKILL.md")
			local code = section(text, "Code mode")
			local m13 = string.find(code, "13. **Mutants**", 1, true)
			local c14 = string.find(code, "14. **Comprehension goldfish**", 1, true)
			local c15 = string.find(code, "15. **Evidence verification**", 1, true)
			local c16 = string.find(code, "16. **Code simplification (`code-simplify`)**", 1, true)
			t.assert(
				m13 ~= nil and c14 ~= nil and c15 ~= nil and c16 ~= nil,
				"zz-review Code mode missing checks 14-16"
			)
			t.expect((m13 :: number) < (c14 :: number)).toBe(true)
			t.expect((c14 :: number) < (c15 :: number)).toBe(true)
			t.expect((c15 :: number) < (c16 :: number)).toBe(true)

			-- Must not violate c0458 or c0460 Code mode negative pins
			t.expect(has(code, "one layer")).toBe(false)
			t.expect(has(code, "Rules and mutants")).toBe(false)
		end
	)
end)
