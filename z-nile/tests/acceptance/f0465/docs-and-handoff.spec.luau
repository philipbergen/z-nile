--!strict
-- f0465 AC9: sendback.luau exists, f0453's z-nile/engine/rework.luau is untouched (NG5), f0423.md hands off
-- Design section 6, AC10-AC12, AC16 and build steps 3-5 to f0465 and rewrites its Non-goal (S5, S6), and ./zn
-- usage and skills document pre-code approval and ./zn rework.
-- c0524: the Luau engine is gone; its sendback.luau is the Go stateutil/sendback.go and f0453's rework.luau metric
-- module is the Go spendutil/rework.go.
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function readIssue(oldId: string): string
	local id = renamed.id(oldId)
	for _, state in { "", "active/", "done/" } do
		local rel = `.trackers/z-nile/issues/{state}{id}/{id}.md`
		if fs.isFile(`{TOP}/{rel}`) then
			return fs.readFile(`{TOP}/{rel}`)
		end
	end
	error(`issue document for {oldId} ({id}) not found`, 2)
end

local function has(text: string, part: string): boolean
	return string.find(text, part, 1, true) ~= nil
end

return t.spec("f0465 module layout, f0423 handoff, and docs", function(it)
	it("AC9: sendback.luau exists and f0453 rework.luau stays the defect rework metric module", function()
		t.expect(fs.isFile(`{TOP}/z-nile/go/internal/cmd/stateutil/sendback.go`)).toBe(true)
		local metric = read("z-nile/go/internal/cmd/spendutil/rework.go")
		t.expect(has(metric, "f0453")).toBe(true)
		t.expect(has(metric, "sendback")).toBe(false)
	end)

	it(
		"AC9: f0423.md depends on f0465, hands Design section 6, AC10-AC12, AC16 and steps 3-5 to f0465 with no stale rework.luau/AC11 refs, and updates its Non-goal",
		function()
			local f423 = readIssue("f0423")
			local id465 = renamed.id("f0465")
			t.expect(has(f423, id465)).toBe(true)
			-- f0423 depends on f0465
			local front = string.match(f423, "^%-%-%-\n(.-)\n%-%-%-") or ""
			local deps = string.match(front, "\ndepends_on:[ ]*([^\n]*)") or ""
			t.expect(has(deps, id465)).toBe(true)
			-- Old Non-goal rewritten (S6)
			t.expect(has(f423, "The worker does not wait for approval before it designs, rafts or builds"))
				.toBe(false)
			t.expect(has(f423, "normal") and has(f423, "risky")).toBe(true)
			-- f0423 no longer defines ./zn rework, rework.luau, or AC10-AC12/AC16 as its own build work (S5)
			t.expect(has(f423, "### 6. Rework (`./zn rework`, `z-nile/engine/rework.luau`)")).toBe(false)
			t.expect(has(f423, "**Rework, design and code stages:** add `rework.luau`")).toBe(false)
			t.expect(has(f423, "rework.luau")).toBe(false)
			t.expect(has(f423, "rework.spec.luau -> AC10-AC12")).toBe(false)
			t.expect(has(f423, "| AC11 |")).toBe(false)
		end
	)

	it(
		"AC9: usage text and skills document pre-code approval, ./zn rework, <ID>/rework.md, and z-design open-rework rules",
		function()
			local usage = process.exec("./zn", {}, { cwd = TOP })
			t.expect(usage.ok).toBe(true)
			t.expect(has(usage.stdout, "rework <issue-id> --stage idea|design|code")).toBe(true)

			local zready = read("z-nile/skills/z-ready/SKILL.md")
			t.expect(has(zready, "normal")).toBe(true)
			t.expect(has(zready, "risky")).toBe(true)
			t.expect(has(zready, "easy")).toBe(true)

			local zdesign = read("z-nile/skills/z-design/SKILL.md")
			t.expect(has(zdesign, "./zn rework")).toBe(true)
			t.expect(has(zdesign, "rework.md")).toBe(true)

			local zapprove = read("z-nile/skills/z-approve/SKILL.md")
			t.expect(has(zapprove, "./zn rework is not built")).toBe(false)
			t.expect(has(zapprove, "./zn rework")).toBe(true)

			local zzrules = read("z-nile/skills/zz-rules/SKILL.md")
			t.expect(has(zzrules, "| rework | `./zn rework")).toBe(true)
			t.expect(has(zzrules, "<ID>/rework.md")).toBe(true)
		end
	)
end)
