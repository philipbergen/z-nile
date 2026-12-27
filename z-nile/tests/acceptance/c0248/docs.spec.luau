--!strict
-- c0248 AC13 and AC14: the documents say the Go-era, risk: risky-gated stacked delivery rules.
-- Reads the checkout's files only (read-only). Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local root = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{root}/{rel}`)
end

local function says(rel: string, line: string)
	if string.find(read(rel), line, 1, true) == nil then
		error(`{rel} does not say: {line}`, 2)
	end
end

local function unsays(rel: string, line: string)
	if string.find(read(rel), line, 1, true) ~= nil then
		error(`{rel} still says: {line}`, 2)
	end
end

local function section(rel: string, heading: string): string
	local text = "\n" .. read(rel)
	local at = string.find(text, `\n### {heading}\n`, 1, true)
	if not at then
		error(`{rel} has no section {heading}`, 2)
	end
	local body = string.sub(text, at + #heading + 6)
	local stop = string.find(body, "\n#", 1, true)
	return if stop then string.sub(body, 1, stop) else body
end

local EXECUTE = "z-nile/skills/zz-execute/SKILL.md"
local RULES = "z-nile/skills/zz-rules/SKILL.md"
local REVIEW = "z-nile/skills/zz-review/SKILL.md"
local WORK = "z-nile/skills/z-work/SKILL.md"
local PROMPT = "z-nile/templates/prompt.md"
local RAFT = "z-nile/templates/raft/doc.md"
local README = "z-nile/README.md"

return t.spec("c0248 the documents say it", function(it)
	it(
		"AC13: zz-execute, zz-rules, zz-review, z-work, the prompt template and the raft template say it",
		function()
			-- zz-execute: one worker, in order, takeover for a second machine; streams are subagents
			says(
				EXECUTE,
				"One worker holds the raft and builds its layers one at a time, each complete before the next starts; a second machine works on the raft only through a takeover (c0274)."
			)
			says(
				EXECUTE,
				"A layer may still be built by streams: subagents of the worker committing on the layer it is on."
			)
			unsays(EXECUTE, "Two machines work on different layers of the same raft")
			says(
				EXECUTE,
				"`./zn start` opens the next layer only when this one is complete: finished, green, and for a `risk: risky` ticket reviewed."
			)
			-- zz-execute: per-layer review only when risk: risky, stamped by the tool, open list and harvest in the issue
			says(
				EXECUTE,
				"For a `risk: risky` ticket on a raft readied with `layers: reviewed`, Phase 4 runs per layer after `./zn finish` and before the next `./zn start`; non-risky layers (`easy` or `normal`) skip the per-layer code review and are reviewed in the landing's final review."
			)
			says(
				EXECUTE,
				"Its files are `review-NNN.md` and `refute-NNN.md` in the issue's folder (`<root>/issues/active/<id>/`), numbered from 001 per issue. The tool stamps them: `./zn commit` (or the dispatcher, for a dispatched review) writes `Commit: <sha>` and `Patch: <id>` on their first lines from the layer's finish commit, and a reviewer never writes them."
			)
			says(
				EXECUTE,
				"A layer's open list (`## Open to the human`) is the issue document's, and its harvest is the issue folder's `harvest.md`."
			)
			unsays(EXECUTE, "The reviewer writes `review-NNN.md` in the raft directory")
			-- zz-execute Phase 5: final review and bind per landing, shorter bind below a block, d0331 anchor kept
			says(
				EXECUTE,
				"Run the final review and `./zn done` once per landing. When a layer is blocked, the green layers below it land now: `./zn done R0010 --through <issue>` lands only the layers up to that issue's, after its own final review (`final-review-NNN.md`) and trace (`trace-NNN.md`) over exactly those layers."
			)
			says(EXECUTE, "the raft stays in `active/` until its last layer lands")
			says(
				EXECUTE,
				"The lowest layer left is judged against its fork with `main`, like layer 1, so it needs no restack, and its review stays current."
			)
			says(
				EXECUTE,
				"A layer that still sits on an older finish of the layer below (a fix made there after it was cut) is refused naming `./zn restack R0010`, which moves only its own commits onto `main`."
			)
			unsays(EXECUTE, "After an early landing run `./zn restack R0010`")
			-- d0331 pinned anchor kept verbatim, followed by c0248's sentence
			says(
				EXECUTE,
				"after the last layer is finished, and the layers above any fixed layer are restacked, print the trace skeleton with `./zn trace <R-id>` and commit that skeleton as `trace.md` with `./zn commit`. On a raft readied with `layers: reviewed`, every name in this step is the landing's: the skeleton is `./zn trace <R-id> [--through <issue>]` over the layers this landing binds, committed as `trace-NNN.md`, and the reviewer writes `final-review-NNN.md` (answered in `final-refute-NNN.md`), where NNN is one more than the highest final review on `origin/main`."
			)
			says(
				EXECUTE,
				"A raft readied without `layers: reviewed` keeps the rule it was readied under: it has one `trace.md` and one `final-review-NNN.md`, and it lands whole with one `./zn done`, which refuses `--through`."
			)
			-- zz-rules: d0331 anchor kept verbatim, followed by c0248's rule
			says(
				RULES,
				"`--abort` restores the layers not yet pushed and leaves the pushed ones). A restack keeps every commit of each layer, or refuses that layer and leaves it as it was. Layer 1 only has to sit on a commit of `main`: `main` moving past it is no reason to restack, and `./zn done` merges the stack onto the newest `main` itself."
			)
			says(
				RULES,
				"A layer is complete when it is finished, green, and—for a `risk: risky` ticket on a raft readied with `layers: reviewed`—its newest `review-NNN.md` in its issue's folder is settled and current for the layer's finish commit or its patch."
			)
			says(
				RULES,
				"The next layer waits until the one below is complete: finished, green, and (if `risk: risky`) reviewed."
			)
			says(RULES, "`--through <issue>`")
			says(RULES, "`ZN_BIND_MEMBERS`")
			-- zz-review: d0331 anchor kept verbatim, followed by c0248's per-landing clause and risky-only code mode
			says(
				REVIEW,
				"Run once per raft on the finished stack, with the layers above any fixed layer restacked, on the model `./zn model final-review --for <R-id>` prints."
			)
			says(
				REVIEW,
				"On a raft readied with `layers: reviewed`, a `final-review-NNN.md` and `trace-NNN.md` pair runs once per landing over the layers that landing binds."
			)
			says(
				REVIEW,
				"A per-layer code review (`--mode code`) runs only for a `risk: risky` ticket on a raft readied with `layers: reviewed`; non-risky layers (`easy` or `normal`) receive only the landing's final review."
			)
			-- z-work, prompt template, raft template
			says(WORK, "`layers: reviewed`")
			says(WORK, "`risk: risky`")
			says(WORK, "`trace-NNN.md`")
			says(PROMPT, "subagents committing on the layer you are on")
			unsays(PROMPT, "that work is another layer of this raft")
			says(RAFT, "The order here is the stack's order")
		end
	)

	it("AC14: the README's Stacked delivery, its Roadmap row and the raft c0248 lands in", function()
		local stacked = section(README, "Stacked delivery")
		t.expect(string.find(stacked, "*exists* (c0248)", 1, true) ~= nil).toBe(true)
		t.expect(
			string.find(stacked, "one bind", 1, true) ~= nil
				or string.find(stacked, "one `--no-ff`", 1, true) ~= nil
		).toBe(true)
		t.expect(string.find(stacked, "fork", 1, true) ~= nil).toBe(true)
		t.expect(string.find(stacked, "risk: risky", 1, true) ~= nil).toBe(true)
		local readme = read(README)
		local row = string.match(readme, "\n|[^\n]*| c0248 | ([^|\n]+) |")
		t.expect(row ~= nil).toBe(true)
		t.expect(string.find(row :: string, "exists", 1, true) ~= nil).toBe(true)
		t.expect(string.find(readme, "R0352", 1, true) ~= nil).toBe(true)
		unsays(README, "c0248 to c0254 stay one raft")
		unsays(README, "c0248 to c0254 are one raft")
		unsays(README, "bottom-up")
	end)
end)
