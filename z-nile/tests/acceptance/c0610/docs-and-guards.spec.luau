--!strict
-- c0610 AC8: restated CLI usage, skills (zz-rules, zz-test), and no sudo/tmutil in tooling files.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

return t.spec("c0610 docs, usage, and no-sudo/tmutil guard", function(it)
	it("AC8: usage text and skills document --all-merged, stamping, cleanup, and ZN_SCRATCH_DIR", function()
		local mainLuau = fs.readFile(`{TOP}/z-nile/engine/main.luau`)
		local renderGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/stateutil/render.go`)
		t.assert(has(mainLuau, "worktree-prune [--all-merged]"), "main.luau missing --all-merged usage")
		t.assert(has(renderGo, "worktree-prune [--all-merged]"), "render.go missing --all-merged usage")

		local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
		t.assert(has(rules, "--all-merged"), "zz-rules/SKILL.md missing --all-merged")

		local testSkill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		t.assert(has(testSkill, ".metadata_never_index"), "zz-test/SKILL.md missing .metadata_never_index")
		t.assert(
			has(testSkill, "com_apple_backup_excludeItem"),
			"zz-test/SKILL.md missing backup exclude xattr"
		)
		t.assert(has(testSkill, "ZN_SCRATCH_DIR"), "zz-test/SKILL.md missing ZN_SCRATCH_DIR")
	end)

	it("AC8: scratch and stamping helpers never invoke sudo or tmutil", function()
		local files = {
			"z-nile/lib/scratch.sh",
			"z-nile/lib/fence.sh",
			"z-nile/lib/gobuild.sh",
			"z-nile/check.sh",
			"z-nile/tests/lib/scratch.luau",
			"z-nile/tests/lib/fence.luau",
			"z-nile/tests/run.luau",
			"z-nile/engine/scratch.luau",
			"z-nile/engine/worktreeprune.luau",
			"z-nile/engine/cmd/worktree.luau",
			"z-nile/engine/cmd/worktree-prune.luau",
			"z-nile/go/internal/scratch/scratch.go",
			"z-nile/go/internal/cmd/worktree/worktree.go",
			"z-nile/go/internal/cmd/worktree/prune.go",
		}
		for _, rel in files do
			local full = `{TOP}/{rel}`
			t.assert(fs.isFile(full), `missing expected file {rel}`)
			local body = fs.readFile(full)
			for line in string.gmatch(body, "[^\n]+") do
				local trimmed = trim(line)
				local isComment = string.sub(trimmed, 1, 1) == "#"
					or string.sub(trimmed, 1, 2) == "--"
					or string.sub(trimmed, 1, 2) == "//"
				if not isComment then
					t.assert(
						string.find(line, "%f[%w]sudo%f[^%w]") == nil,
						`{rel} must not invoke sudo: {trimmed}`
					)
					t.assert(
						string.find(line, "%f[%w]tmutil%f[^%w]") == nil,
						`{rel} must not invoke tmutil: {trimmed}`
					)
				end
			end
		end
	end)
end)
