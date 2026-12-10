--!strict
-- c0581 AC6: the switch is committed as the owner ruled, the gate keeps its static and Go stages, and every text that
-- states the gate's spec rule says what the suspension does and who ends it.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

return t.spec("c0581: the switch, the gate's stages and the texts", function(it)
	it("AC6: z-nile/settings.toml holds the in-repo mode and the switch, and nothing else", function()
		t.expect(read("z-nile/settings.toml"))
			.toBe('[tracker]\nmode = "in-repo"\n\n[gate]\nluau_specs = "suspended"\n')
	end)

	it("AC6: the gate still plans its format, lint, type and Go build stages for z-nile", function()
		local r = process.exec(
			"bash",
			{ `{TOP}/z-nile/check.sh`, "--project", "z-nile", "--plan" },
			{ cwd = TOP }
		)
		t.assert(r.ok, `check.sh --plan failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
		for _, line in { "format: ", "lint: ", "types (Lune): ", "specs: z-nile, from z-nile" } do
			t.assert(has(r.stdout, line), `no "{line}" in the plan:\n{r.stdout}`)
		end
	end)

	it("AC6: zz-test says what is skipped, what still runs, how to run it anyway and who ends it", function()
		local text = read("z-nile/skills/zz-test/SKILL.md")
		for _, phrase in
			{
				'`[gate] luau_specs = "suspended"`',
				"`origin/main`",
				"`SKIP`",
				"`.trackers/**/acceptance/`",
				"added or changed",
				"`ZN_LUAU_SPECS=run`",
				"watch-net",
				"only the owner removes",
			}
		do
			t.assert(has(text, phrase), `zz-test does not say {phrase}`)
		end
	end)

	it("AC6: adding or removing the switch is a Tier 3 stop in the Autonomy Matrix", function()
		local text = read("z-nile/skills/zz-rules/SKILL.md")
		local row = string.match(text, "\n(| Tier 3 |[^\n]*)") or ""
		t.assert(has(row, "`[gate] luau_specs`"), `the Tier 3 row does not name the switch: {row}`)
	end)

	it("AC6: the gate's and the runner's headers name the switch", function()
		t.expect(has(read("z-nile/check.sh"), "z-nile/settings.toml")).toBe(true)
		local runner = read("z-nile/tests/run.luau")
		t.expect(has(runner, "z-nile/settings.toml")).toBe(true)
		t.expect(has(runner, "ZN_LUAU_SPECS")).toBe(true)
	end)
end)
