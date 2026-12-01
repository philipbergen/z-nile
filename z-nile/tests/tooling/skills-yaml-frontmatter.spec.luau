--!strict
-- Regression spec for R0208 final-review-001 F1: SKILL.md YAML frontmatter validation in skills.plan
-- (propagated to ./zn skills --check and ./zn doctor --parity via skills.checkRoot) and z-code/SKILL.md parity.
local doctor = require("@znile/engine/doctor")
local process = require("@lune/process")
local skills = require("@znile/engine/skills")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ZN: skills.Folder = { project = "z-nile", path = "z-nile/skills" }
local PM: skills.Folder = { project = "pickman", path = "pickman/skills" }
local SN: skills.Folder = { project = "snake", path = "snake/skills" }

local function planOne(name: string, text: string): ({ skills.Skill }, { string })
	return skills.plan({ { folder = ZN, entries = { { name = name, text = text } } } })
end

local function joined(list: { string }): string
	return table.concat(list, "\n")
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("skills YAML frontmatter validation", function(it)
	it(
		"refuses unquoted YAML indicator starts, broken quotes, duplicate keys, and unclosed frontmatter",
		function()
			local backtick = "---\nname: z-code\ndescription: `/z-code <R>` is z-work.\n---\n"
			local list1, probs1 = planOne("z-code", backtick)
			t.expect(#list1).toBe(0)
			t.expect(#probs1).toBe(1)
			t.expect(has(probs1[1], "z-nile/skills/z-code/SKILL.md")).toBe(true)

			-- Propagates into doctor.evaluateParity as a parity:skills failure.
			local report = doctor.evaluateParity({
				skillsProblems = probs1,
				skillCount = #list1,
				claudeSettings = nil,
				agentsHooks = nil,
				hookScriptsPresent = {},
				verifierDoc = nil,
			})
			t.expect(report.ok).toBe(false)
			t.expect(report.checks[1].name).toBe("parity:skills")
			t.expect(report.checks[1].status).toBe("fail")
			t.expect(has(report.checks[1].detail, "z-code/SKILL.md")).toBe(true)

			for _, bad in
				{
					"---\nname: z-a\ndescription: @reserved\n---\n",
					"---\nname: z-a\ndescription: *alias\n---\n",
					"---\nname: z-a\ndescription: [flow]\n---\n",
					"---\nname: z-a\ndescription: {flow: 1}\n---\n",
					"---\nname: z-a\ndescription: 'unclosed\n---\n",
					'---\nname: z-a\ndescription: "unclosed\n---\n',
					'---\nname: z-a\ndescription: "escaped end\\"\n---\n',
					"---\nname: z-a\ndescription: 'unescaped ' inner'\n---\n",
					'---\nname: z-a\ndescription: "unescaped " inner"\n---\n',
					"---\nname: z-a\nname: z-a\n---\n",
					"---\nname: z-a\n  stray-indent\n---\n",
					"---\nname: z-a\nnot a key value line\n---\n",
					"---\nname: z-a\nno closing fence\n",
				}
			do
				local kept, probs = planOne("z-a", bad)
				t.expect(#kept).toBe(0)
				t.expect(#probs > 0).toBe(true)
			end
		end
	)

	it("accepts minimal stubs, single/double-quoted scalars, and block scalars", function()
		local kept, probs = skills.plan({
			{
				folder = ZN,
				entries = {
					{ name = "z-stub", text = "---\nname: z-stub\n---\n" },
					{
						name = "z-single",
						text = "---\nname: 'z-single'\ndescription: '`/z-single` with ''escaped'' quotes'\n---\n",
					},
					{
						name = "z-double",
						text = '---\nname: "z-double"\ndescription: "`/z-double` with \\"escaped\\" quotes"\n---\n',
					},
					{
						name = "z-block",
						text = "---\nname: z-block\ndescription: >-\n  `/z-block` wrapped\n  across lines\n---\n",
					},
				},
			},
			{
				folder = PM,
				entries = {
					{ name = "pickman-arch", text = "---\nname: pickman-arch\n---\n" },
				},
			},
			{
				folder = SN,
				entries = {
					{
						name = "snake-arch",
						text = "---\nname: 'snake-arch'\nextends: \"pickman-arch\"\n---\n",
					},
				},
			},
		})
		t.expect(probs).toEqual({})
		t.expect(#kept).toBe(6)
		local snakeExt: string? = nil
		for _, sk in kept do
			if sk.name == "snake-arch" then
				snakeExt = sk.extends
			end
		end
		t.expect(snakeExt).toBe("pickman-arch")
	end)

	it("validates every SKILL.md in the repository including z-code", function()
		local found = skills.load(TOP)
		local list, problems = skills.plan(found)
		t.expect(joined(problems)).toBe("")
		local foundZCode = false
		for _, sk in list do
			if sk.name == "z-code" then
				foundZCode = true
			end
		end
		t.expect(foundZCode).toBe(true)
	end)
end)
