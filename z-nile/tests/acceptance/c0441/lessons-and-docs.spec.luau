--!strict
-- c0441 AC3: lessons zz-arch/main-luau-local-limit and zz-arch/engine-main-local-limit are retired,
-- no comment under z-nile/engine/ claims main.luau is at the 200-local limit, and restated rules
-- in zz-arch, zz-rules, and zz-test match the split engine.
-- Requires only @tests/lib/* and @lune/* (z-design rule for z-nile acceptance specs).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function walkLuau(dir: string, out: { string })
	local entries = fs.readDir(dir)
	table.sort(entries)
	for _, name in entries do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			walkLuau(p, out)
		elseif string.sub(name, -5) == ".luau" then
			table.insert(out, p)
		end
	end
end

return t.spec("c0441 retired lessons, cleaned comments, and updated skill wording", function(it)
	it("retires both local-limit lessons in graduated.tsv and excludes both from ./zn lessons", function()
		t.expect(fs.isFile(`{TOP}/z-nile/skills/zz-arch/lessons/main-luau-local-limit.md`)).toBe(false)
		t.expect(fs.isFile(`{TOP}/z-nile/skills/zz-arch/lessons/engine-main-local-limit.md`)).toBe(false)

		local ledger = fs.readFile(`{TOP}/z-nile/skills/graduated.tsv`)
		local rows: { [string]: { string } } = {}
		for line in string.gmatch(ledger, "[^\n]+") do
			local cols = string.split(line, "\t")
			if #cols == 4 then
				rows[cols[1]] = cols
			end
		end
		t.expect(rows["zz-arch/engine-main-local-limit"] ~= nil).toBe(true)
		local mainRow = rows["zz-arch/main-luau-local-limit"]
		t.expect(mainRow ~= nil).toBe(true)
		if mainRow then
			t.expect(string.sub(mainRow[3], 1, 11)).toBe("graduated: ")
			t.expect(has(mainRow[3], "local-limit")).toBe(true)
		end

		local chk = process.exec("bash", { "./zn", "lessons", "--check" }, { cwd = TOP })
		t.expect(chk.ok).toBe(true)

		local search = process.exec("bash", { "./zn", "lessons", "main.luau", "local" }, { cwd = TOP })
		t.expect(search.ok).toBe(true)
		t.expect(has(search.stdout, "zz-arch/main-luau-local-limit")).toBe(false)
		t.expect(has(search.stdout, "zz-arch/engine-main-local-limit")).toBe(false)
	end)

	it("removes all 200-local-limit comments across z-nile/engine/", function()
		local files: { string } = {}
		walkLuau(`{TOP}/z-nile/engine`, files)
		t.expect(#files > 60).toBe(true)
		local bad: { string } = {}
		local patterns = {
			"limit of 200",
			"200 locals",
			"limit of top%-level locals",
			"near its limit of locals",
			"no room for another top%-level local",
			"main%.luau is at luau's limit",
			"no local here",
		}
		for _, abs in files do
			local rel = string.sub(abs, #TOP + 2)
			local lineNo = 0
			for line in string.gmatch(fs.readFile(abs) .. "\n", "([^\n]*)\n") do
				lineNo += 1
				local comment = string.match(line, "%-%-.*$")
				if comment then
					local lower = string.lower(comment)
					for _, pat in patterns do
						if string.find(lower, pat) ~= nil then
							table.insert(bad, `{rel}:{lineNo}: {comment}`)
							break
						end
					end
				end
			end
		end
		t.expect(table.concat(bad, "\n")).toBe("")
	end)

	it("updates restated rules in zz-arch, zz-rules, and zz-test", function()
		local arch = fs.readFile(`{TOP}/z-nile/skills/zz-arch/SKILL.md`)
		t.expect(has(arch, "cmd/<name>.luau")).toBe(true)
		t.expect(has(arch, "local-limit.luau")).toBe(true)

		local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
		t.expect(has(rules, "FREEZES` in `z-nile/engine/cmd/busy.luau`")).toBe(true)
		t.expect(has(rules, "FREEZES` in `z-nile/engine/main.luau`")).toBe(false)

		local testSkill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
		t.expect(has(testSkill, "ZN_SPEC_TRACE")).toBe(true)
		t.expect(has(testSkill, "watch-trace")).toBe(true)
	end)
end)
