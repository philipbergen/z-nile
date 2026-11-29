--!strict
-- f0459 AC7: the documents tell an interactive agy session what to do when `./zn model` prints a model that is not its own:
-- hand the activity to `./zn dispatch <step> <id> --cli agy` instead of waiting for another worker; and what the guard does.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local top = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0459 delegation docs", function(it)
	it(
		"AC7: AGENTS.md hands a mismatched activity of an agy session to ./zn dispatch --cli agy and says its model is read",
		function()
			local text = fs.readFile(`{top}/AGENTS.md`)
			t.expect(has(text, "./zn dispatch <step> <id> --cli agy")).toBe(true)
			t.expect(has(text, "transcript")).toBe(true)
			t.expect(has(text, "status preparing")).toBe(true) -- the guarded commands are named
		end
	)

	it("AC7: z-work says the same at its step 3, and an exit 1 still waits", function()
		local text = fs.readFile(`{top}/z-nile/skills/z-work/SKILL.md`)
		t.expect(has(text, "./zn dispatch <step> <id> --cli agy")).toBe(true)
		t.expect(has(text, "transcript")).toBe(true)
		t.expect(has(text, "waiting for a worker with")).toBe(true)
	end)

	it(
		"AC7: zz-rules names the agy-cli runtime, the transcript as the session's model source and the guard",
		function()
			local text = fs.readFile(`{top}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(text, "agy-cli")).toBe(true)
			t.expect(has(text, "transcript.jsonl")).toBe(true)
			t.expect(has(text, "ANTIGRAVITY_CONVERSATION_ID")).toBe(true)
			t.expect(has(text, "modelguard")).toBe(true)
		end
	)

	it(
		"AC7: the root .models.toml's comment states the lineup and that a session's model is read from its transcript",
		function()
			local text = fs.readFile(`{top}/.models.toml`)
			t.expect(has(text, "transcript.jsonl")).toBe(true)
			t.expect(has(text, "gemini-4-hydrogen-xhigh")).toBe(true)
		end
	)
end)
