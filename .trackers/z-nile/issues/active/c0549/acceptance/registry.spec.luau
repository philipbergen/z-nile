--!strict
-- c0549 AC8 (absorbed from c0548, whose registry spec this adapts): artillery is registered as a project, the way
-- c0183 registered the arcade's games. The registry lists it with the root .trackers/artillery, its root has a
-- tributaries.toml with artillery-work, the deploy workflow ignores its root, .agents/skills.json names its skills
-- folder, and AGENTS.md, z-nile/README.md and the zz-rules skill name it and its home. The byte-for-byte copy of the
-- owner's design is a done-time claim in check.sh (AC9), not pinned here. Reads the real files as text and changes
-- nothing; these specs run from z-nile/, so the checkout is read from its top.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(path: string): string
	return fs.readFile(`{TOP}/{path}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- the root of each `[[project]]` block of the registry, by name, read as plain text
local function roots(): { [string]: string }
	local out: { [string]: string } = {}
	local text = read("z-nile/projects.toml") .. "\n[[project]]"
	for block in string.gmatch(text, "%[%[project%]%](.-)%f[%[]") do
		local name = string.match(block, '\nname%s*=%s*"([^"]+)"')
		local root = string.match(block, '\nroot%s*=%s*"([^"]+)"')
		if name and root then
			out[name] = root
		end
	end
	return out
end

-- the first `paths-ignore` line of the push trigger, which is where the workflow lists its ignored roots
local function pushIgnore(): string
	for line in string.gmatch(read(".github/workflows/deploy.yml"), "[^\n]+") do
		if has(line, "paths-ignore") then
			return line
		end
	end
	error("deploy.yml has no paths-ignore line")
end

return t.spec("c0549 artillery is registered as a project", function(it)
	it("AC8: the registry lists artillery with the root .trackers/artillery", function()
		t.expect(roots().artillery).toBe(".trackers/artillery")
	end)

	it("AC8: .trackers/artillery/tributaries.toml declares the tributary artillery-work", function()
		t.expect(fs.isFile(`{TOP}/.trackers/artillery/tributaries.toml`)).toBe(true)
		t.expect(has(read(".trackers/artillery/tributaries.toml"), 'name = "artillery-work"')).toBe(true)
	end)

	it("AC8: the deploy workflow's push paths-ignore lists .trackers/artillery/**", function()
		t.expect(has(pushIgnore(), "'.trackers/artillery/**'")).toBe(true)
	end)

	it("AC8: .agents/skills.json names artillery/skills", function()
		t.expect(has(read(".agents/skills.json"), '"path": "artillery/skills"')).toBe(true)
	end)

	it(
		"AC8: AGENTS.md, z-nile/README.md and the zz-rules skill name artillery, and the first two its home",
		function()
			for _, path in { "AGENTS.md", "z-nile/README.md", "z-nile/skills/zz-rules/SKILL.md" } do
				t.expect(`{path}: {has(read(path), "`artillery`")}`).toBe(`{path}: true`)
			end
			for _, path in { "AGENTS.md", "z-nile/README.md" } do
				t.expect(`{path} home: {has(read(path), "`artillery/`")}`).toBe(`{path} home: true`)
			end
		end
	)
end)
