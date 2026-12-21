--!strict
-- f0714 AC7: skills document approval:, strict order auto < post-code < pre-code < both, risk/type defaults,
-- ratchet-up-only escalation (including Approval: review lines), raft-level collapse, and 0-approval digest.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, part: string): boolean
	return string.find(text, part, 1, true) ~= nil
end

return t.spec("f0714 AC7: skills document approval modes and raft collapse", function(it)
	it(
		"skills document approval modes, strict order, defaults, ratchet-up escalation, raft collapse, and zero-approval digest",
		function()
			local order = "auto < post-code < pre-code < both"
			for _, skill in
				{
					"z-nile/skills/z-idea/SKILL.md",
					"z-nile/skills/z-design/SKILL.md",
					"z-nile/skills/z-raft/SKILL.md",
					"z-nile/skills/z-approve/SKILL.md",
					"z-nile/skills/zz-review/SKILL.md",
					"z-nile/skills/zz-rules/SKILL.md",
				}
			do
				local text = read(skill)
				t.assert(has(text, "approval:"), `{skill} must document approval: frontmatter field`)
				t.assert(has(text, order), `{skill} must document strict order "{order}"`)
			end

			local zdesign = read("z-nile/skills/z-design/SKILL.md")
			t.expect(has(zdesign, "Approval decision (user,")).toBe(true)

			local zzreview = read("z-nile/skills/zz-review/SKILL.md")
			t.expect(has(zzreview, "Approval:")).toBe(true)

			local zraft = read("z-nile/skills/z-raft/SKILL.md")
			t.expect(has(zraft, "approval-digest:")).toBe(true)

			local zzrules = read("z-nile/skills/zz-rules/SKILL.md")
			t.expect(has(zzrules, "stage=post-code")).toBe(true)
			t.expect(has(zzrules, "approval-digest:")).toBe(true)
		end
	)
end)
