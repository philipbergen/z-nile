--!strict
-- c0604: Lesson tests never fire real kills.
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local LESSON_PATH = `{TOP}/z-nile/skills/zz-test/lessons/tests-never-fire-real-kills.md`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0604: zz-test/tests-never-fire-real-kills lesson", function(it)
	it("exists with cause: defect d0603, when: both, tags, and check ending in ?", function()
		t.expect(fs.isFile(LESSON_PATH)).toBe(true)
		local text = fs.readFile(LESSON_PATH)
		local parsed, err = lessons.parse("zz-test/tests-never-fire-real-kills", text)
		t.expect(err).toBe(nil)
		assert(parsed ~= nil, "parsed lesson")
		t.expect(parsed.cause).toBe("defect d0603")
		t.expect(parsed.when).toBe("both")
		t.expect(string.sub(parsed.check, -1)).toBe("?")
		for _, tag in { "guards", "signals", "mutants", "safety", "fixtures" } do
			t.expect(table.find(parsed.tags, tag) ~= nil).toBe(true)
		end
	end)

	it("records the d0603 incident and the injected-recorder and mutant-containment rules", function()
		local text = fs.readFile(LESSON_PATH)
		local parsed, err = lessons.parse("zz-test/tests-never-fire-real-kills", text)
		t.expect(err).toBe(nil)
		assert(parsed ~= nil, "parsed lesson")
		local body = parsed.body
		t.expect(has(body, "d0603")).toBe(true)
		t.expect(has(body, "TestDriveKillsGroup")).toBe(true)
		t.expect(has(body, "KillGroup")).toBe(true)
		t.expect(has(body, "pgid <= 1")).toBe(true)
		t.expect(has(body, "kill(-1, SIGTERM)")).toBe(true)
		for _, tool in { "kill", "pkill", "launch" .. "ctl", "rm" } do
			t.expect(has(body, tool)).toBe(true)
		end
		t.expect(has(body, "injected recording function")).toBe(true)
		t.expect(has(body, "mutant")).toBe(true)
	end)

	it("passes ./zn lessons --check", function()
		local res = process.exec(`{TOP}/zn`, { "lessons", "--check" }, { cwd = TOP })
		t.expect(res.code).toBe(0)
	end)
end)
