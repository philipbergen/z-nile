--!strict
-- c0829 AC2: SETUP.md's Beta publishing section documents that pushes to main and manual dispatches publish
-- alongside ready same-repo pull requests, instead of claiming they skip the job.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function betaSection(): string
	local setup = fs.readFile("../SETUP.md")
	local from = string.find(setup, "## Beta publishing", 1, true)
	assert(from, "SETUP.md has a Beta publishing section")
	local to = string.find(setup, "\n## ", from + 5, true)
	return string.sub(setup, from, to)
end

return t.spec("c0829 SETUP.md documents main push and dispatch publishing", function(it)
	it("Beta publishing section says main pushes and manual dispatches publish, not skip", function()
		local beta = betaSection()
		local lower = string.lower(beta)
		t.expect(has(lower, "start the workflow and skip the job")).toBe(false)
		t.expect(has(lower, "push to `main`")).toBe(true)
		t.expect(has(lower, "manual dispatch")).toBe(true)
		t.expect(has(lower, "ready for review")).toBe(true)
		t.expect(has(lower, "draft")).toBe(true)
		t.expect(has(lower, "fork")).toBe(true)
		t.expect(has(lower, "pull-request comment") or has(lower, "pull request comment")).toBe(true)
	end)
end)
