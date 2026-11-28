--!strict
-- c0466 AC4: the skills no longer tell an agent to type `./zn spend` at the five points; the deliver row is
-- `./zn done`'s binding commit; finish's preflight is documented.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local function skill(name: string): string
	return fs.readFile(`{TOP}/z-nile/skills/{name}/SKILL.md`)
end
local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0466 docs", function(it)
	it("AC4: z-idea, z-design, z-raft and zz-execute no longer type spend at the five points", function()
		t.expect(has(skill("z-idea"), "./zn spend <id> --phase capture")).toBe(false)
		t.expect(has(skill("z-design"), "--note design-review-NNN`")).toBe(false)
		t.expect(has(skill("z-design"), "--note design-refute-NNN`")).toBe(false)
		t.expect(has(skill("z-design"), "./zn spend <id> --phase prep")).toBe(false)
		t.expect(has(skill("z-raft"), "./zn spend <R-id> --phase design-review --begin")).toBe(false)
		t.expect(has(skill("zz-execute"), "./zn spend R0010 --phase deliver")).toBe(false)
	end)

	it("AC4: no typed spend survives in z-raft, zz-rules or z-design step 6", function()
		t.expect(has(skill("z-raft"), "--note design-review-NNN")).toBe(false)
		t.expect(has(skill("z-raft"), "As soon as a subagent reviewer returns")).toBe(false)
		t.expect(has(skill("z-design"), "Right after the prep PR is opened")).toBe(false)
		local rules = skill("zz-rules")
		t.expect(has(rules, "`./zn spend <issue> --phase capture` on the capture branch")).toBe(false)
		t.expect(has(rules, "`./zn spend <issue> --phase prep` once, when the issue's design PR is opened"))
			.toBe(false)
		t.expect(
			has(
				rules,
				"`./zn spend <issue> --phase design-review` for the reviewer's run and again for the answering time"
			)
		).toBe(false)
		t.expect(has(rules, "so record it before the merge if it should reach main with that pull request"))
			.toBe(false)
	end)

	it(
		"AC4: z-raft names the answer model call, and zz-rules keeps the explicit command for callers",
		function()
			t.expect(
				has(skill("z-raft"), "answer on the model `./zn model design-answer --for <R-id>` prints")
			)
				.toBe(true)
			t.expect(
				has(
					skill("zz-rules"),
					"`./zn spend <id> --phase capture, prep, design-review or deliver`, for callers"
				)
			).toBe(true)
		end
	)

	it("AC4: the skills say the commands write the row", function()
		t.expect(has(skill("zz-rules"), "written by the commands (c0466)")).toBe(true)
		t.expect(has(skill("zz-execute"), "`./zn done`'s binding commit writes the `deliver` row")).toBe(true)
	end)

	it("AC4: zz-execute says finish runs the static gate and the guard specs", function()
		t.expect(
			has(
				skill("zz-execute"),
				"`./zn finish` runs `z-nile/check.sh --static` and the guard specs (c0466)"
			)
		).toBe(true)
	end)
end)
