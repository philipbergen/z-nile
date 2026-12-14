--!strict
-- c0545 AC3: zz-test's d0426 paragraph and the kernel-memory lesson drop every description of the machine-wide gate queue
-- (the lock, its messages, the waiting, exit 75, the background-start advice the wait needed) while keeping the kzone.sh
-- guard, its two levels and d0426's captured prose rule (one gate at a time, the gate once). The scan is scoped to the
-- d0426 paragraph of SKILL.md (its other paragraphs keep the per-checkout runner lock, which stays) and to the lesson,
-- and a second case proves the scan flags today's text with only the six old tokens deleted.
-- Requires only @lune/* and @tests/lib/* (z-design rule for z-nile acceptance specs).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local OPENING = "**Gate runs leak kernel memory on macOS (d0426).**"

local function has(text: string, needle: string): boolean
	return string.find(string.lower(text), string.lower(needle), 1, true) ~= nil
end

-- every phrase that describes the queue; the match ignores case
local FORBIDDEN = {
	"gatequeue",
	"gate-queue",
	"ZN_GATE_QUEUE",
	"ZN_GATE_WAIT",
	"machine-wide lock",
	"waiting for another gate",
	"still waiting",
	"proceeding after waiting",
	"enforces itself",
	"queue",
	"did not start",
	"**75**",
	"exit 75",
	"exits 75",
	"in the background",
}

local REQUIRED = {
	"z-nile/lib/kzone.sh",
	"5,000,000",
	"10,000,000",
	"one gate at a time",
	"never rerun a gate when nothing changed",
}

-- The d0426 paragraph of SKILL.md: its line, from the bold opening to the line's end; nil when it is missing.
local function paragraph(text: string): string?
	local at = string.find(text, OPENING, 1, true)
	if not at then
		return nil
	end
	local stop = string.find(text, "\n", at, true)
	return string.sub(text, at, if stop then stop - 1 else #text)
end

local function leaks(label: string, text: string): { string }
	local out: { string } = {}
	for _, word in FORBIDDEN do
		if has(text, word) then
			table.insert(out, `{label} still says "{word}"`)
		end
	end
	return out
end

local function missing(label: string, text: string): { string }
	local out: { string } = {}
	for _, word in REQUIRED do
		if not has(text, word) then
			table.insert(out, `{label} lost "{word}"`)
		end
	end
	return out
end

return t.spec("c0545 AC3 skill and lesson references updated", function(it)
	it(
		"zz-test/SKILL.md and lessons/gate-runs-leak-kernel-memory.md remove gate-queue rules and keep kzone.sh and one gate at a time",
		function()
			local skill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			local slice = paragraph(skill)
			t.assert(slice ~= nil, `z-nile/skills/zz-test/SKILL.md has no paragraph opening {OPENING}`)
			local lesson = fs.readFile(`{TOP}/z-nile/skills/zz-test/lessons/gate-runs-leak-kernel-memory.md`)
			local problems: { string } = {}
			for _, list in
				{
					leaks("SKILL.md's d0426 paragraph", slice :: string),
					missing("SKILL.md's d0426 paragraph", slice :: string),
					leaks("the lesson", lesson),
					missing("the lesson", lesson),
				}
			do
				for _, p in list do
					table.insert(problems, p)
				end
			end
			t.expect(table.concat(problems, "\n")).toBe("")
		end
	)

	it(
		"the scan flags the queue paragraph as it stood before c0545 with only the six old tokens deleted",
		function()
			-- an abridged copy of SKILL.md line 109 at 67a15c871 (its queue clauses, not every clause), with gatequeue.pl,
			-- ZN_GATE_QUEUE, ZN_GATE_WAIT, ./zn gate-queue, exits **75** and exit 75 deleted: a rewrite that stops there is
			-- not done
			local stale = OPENING
				.. " Each gate run leaves a few thousand allocations in the kernel zone `data.kalloc.1024` that only a reboot"
				.. " frees. Run the spec files you changed by name while iterating and the gate once; one gate at a time on the"
				.. " machine, subagents included, which the gate now enforces itself (d0426): every top-level run takes a"
				.. " machine-wide lock before it starts (``: one per user in `/private/tmp` or `/tmp`). While another runs it"
				.. " prints `gate: waiting for another gate on this machine: pid P, checkout C, mode M, since T`, then `gate:"
				.. " still waiting N s (...)` every 60 s, then `gate: proceeding after waiting N s`. A worker just waits. Start"
				.. " gates and gate-running `./zn` commands in the background and read their output; a run that did not start"
				.. " exits (neither pass nor failure). never rerun a gate when nothing changed. The gate reads the zone before"
				.. " it starts (`z-nile/lib/kzone.sh`), warns at 5,000,000 elements and refuses at 10,000,000."
			local found = leaks("stale", stale)
			t.expect(#found > 0).toBe(true)
			t.expect(table.concat(missing("stale", stale), "\n")).toBe("")
			-- and a file whose paragraph is gone is not read as clean
			t.expect(paragraph("# zz-test\n\nno such paragraph\n")).toBe(nil)
		end
	)
end)
