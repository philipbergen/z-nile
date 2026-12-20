--!strict
-- c0721 AC3: only z-nile/tests/acceptance/c0585/monitor.spec.luau and
-- z-nile/tests/acceptance/c0599/c0585-narrow.spec.luau change; zn, z-nile/go/, AGENTS.md,
-- z-nile/skills/, and all other promoted acceptance specs stay untouched.
-- Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"
local C0585_ID = renamed.id("c0585")
local C0599_ID = renamed.id("c0599")
local C0721_ID = renamed.id("c0721")

local ALLOWED: { [string]: boolean } = {
	[`{ACC}/{C0585_ID}/monitor.spec.luau`] = true,
	[`{ACC}/{C0599_ID}/c0585-narrow.spec.luau`] = true,
}

return t.spec("c0721 scope and non-goal guard", function(it)
	it("changes only c0585/monitor.spec.luau and c0599/c0585-narrow.spec.luau", function()
		for rel in ALLOWED do
			t.assert(fs.isFile(`{TOP}/{rel}`), `missing target spec: {rel}`)
		end
		if not IS_SEQUESTERED then
			return
		end
		local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
		t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
		local baseSha = trim(mb.stdout)
		local paths = {
			ACC,
			"zn",
			"z-nile/go",
			"AGENTS.md",
			"z-nile/skills",
		}
		local diffArgs = { "diff", "--no-renames", "--name-only", baseSha, "--" }
		local untrackedArgs = { "ls-files", "--others", "--exclude-standard", "--" }
		for _, p in paths do
			table.insert(diffArgs, p)
			table.insert(untrackedArgs, p)
		end
		local diff = process.exec("git", diffArgs, { cwd = TOP })
		t.assert(diff.ok, `git diff failed: {diff.stderr}`)
		local untracked = process.exec("git", untrackedArgs, { cwd = TOP })
		t.assert(untracked.ok, `git ls-files failed: {untracked.stderr}`)

		local ownPrefix = `{ACC}/{C0721_ID}/`
		local undeclared: { string } = {}
		for _, out in { diff.stdout, untracked.stdout } do
			for rel in string.gmatch(out, "[^\n]+") do
				if
					(string.sub(rel, 1, #ACC + 1) == `{ACC}/` and string.sub(rel, -10) == "/watch.txt")
					or string.sub(rel, 1, #ownPrefix) == ownPrefix
				then
					continue
				end
				if not ALLOWED[rel] then
					table.insert(undeclared, rel)
				end
			end
		end
		t.expect(undeclared).toEqual({})
	end)
end)
