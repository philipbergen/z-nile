--!strict
-- c0117 AC14: the skills, the README, AGENTS.md, the usage and the prompt template say what the design's Docs part
-- says: the headless rules in every model step's skill, word for word; the review model of the CLI wherever a skill
-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
-- says who reviews (no "Opus 5.5" rule is left); zz-rules' Dispatch section; z-code's end under the dispatcher; the
-- built dispatcher and .models.toml in the README; the model cell; and the template that names files.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

-- c0117 runs from its project's home, z-nile/ (c0120): every path of the real tree this spec reads is the
-- repository's, from its top
local TOP = (
	string.gsub(require("@lune/process").exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")
)
local function read(path: string): string
	return fs.readFile(if string.sub(path, 1, 1) == "/" then path else `{TOP}/{path}`)
end
local function at(text: string, needle: string, where: string)
	if not string.find(text, needle, 1, true) then
		error(`{where} does not say: {needle}`, 2)
	end
end
local function absent(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) then
		error(`{where} still says: {needle}`, 2)
	end
end
local function skill(name: string): string
	return read(`z-nile/skills/{name}/SKILL.md`)
end
local function section(text: string, heading: string): string
	local a = string.find(text, "\n" .. heading .. "\n", 1, true)
	if not a then
		error(`no {heading}`, 2)
	end
	local b = string.find(text, "\n## ", (a :: number) + #heading + 2, true)
	return string.sub(text, a :: number, (b or 0) - 1)
end

local function sectionBody(text: string, heading: string): string
	local a, b = string.find(text, "\n" .. heading .. "\n", 1, true)
	if not a then
		error(`no {heading}`, 2)
	end
	local nxt = string.find(text, "\n## ", (b :: number) + 1, true)
	return string.sub(text, (b :: number) + 1, if nxt then nxt - 1 else #text)
end

local HEADLESS_POINTER =
	"Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step."

return t.spec("c0117 docs", function(it)
	-- c0457 override: zz-rules holds the one full Headless section; the four dispatch-step skills point to it
	it("every model step's skill carries the same headless section, before its lessons", function()
		local rules = skill("zz-rules")
		local rh = section(rules, "## Headless (under `./zn dispatch`)")
		at(rh, "write the questions to `$ZN_DISPATCH_DIR/questions.md`", "zz-rules")
		at(rh, "./zn dispatch retry <id>", "zz-rules")
		at(rh, "Never `git push` to `main` and never merge a pull request", "zz-rules")
		at(rh, "the dispatcher pushes that tracker state to `main` for you", "zz-rules")
		at(rh, "with the agent's own GitHub credential", "zz-rules")
		at(rh, "Do not pass `--time` or `--tokens`", "zz-rules")
		at(rh, "`./zn dispatch zz-review <id> --mode <design|raft|final>`", "zz-rules") -- c0458: no code or stream mode
		at(rh, "give that one command a two-hour timeout", "zz-rules")
		t.expect(
			(string.find(rules, "## Headless", 1, true) :: number)
				< string.find(rules, "\n## Lessons\n", 1, true) :: number
		).toBe(true)
		-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
		for _, name in { "z-idea", "z-design", "z-raft", "z-code" } do
			local text = skill(name)
			local body = sectionBody(text, "## Headless (under `./zn dispatch`)")
			local trimmed = (string.gsub(body, "^%s+", ""):gsub("%s+$", ""))
			t.expect(trimmed).toBe(HEADLESS_POINTER)
			t.expect(
				(string.find(text, "## Headless (under `./zn dispatch`)", 1, true) :: number)
					< string.find(text, "\n## Lessons\n", 1, true) :: number
			).toBe(true)
		end
	end)

	it("who reviews is the model ./zn model names, wherever a skill says so", function()
		-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
		-- z-code's reviews are its protocol's, zz-execute's, since c0115
		at(skill("z-design"), "./zn model design-review --for <id>", "z-design")
		at(skill("z-raft"), "./zn model raft-review --for <R-id>", "z-raft")
		at(skill("zz-execute"), "./zn model final-review --for <R-id>", "zz-execute") -- c0458: the one review
		at(skill("zz-review"), "design-review", "zz-review")
		at(skill("zz-review"), "final-review", "zz-review")
		at(skill("z-design"), "`./zn dispatch zz-review <id> --mode design`", "z-design")
		at(skill("z-raft"), "`./zn dispatch zz-review <R-id> --mode raft`", "z-raft")
		-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
		-- the run's protocol is zz-execute's since c0115 (z-code hands off to it)
		at(skill("zz-execute"), "`./zn dispatch zz-review <R-id> --mode final`", "zz-execute")
		at(skill("zz-execute"), "--model <reviewer model>", "zz-execute")
		-- c0458: the modes are design, raft and final; Stream mode is gone, and Final mode applies the Code mode checks
		local zr = skill("zz-review")
		at(zr, "`./zn dispatch zz-review <id> --mode design|raft|final`", "zz-review Who reviews")
		absent(zr, "stream reviews stay on Sonnet subagents", "zz-review Who reviews")
		absent(zr, "## Stream mode", "zz-review")
		at(
			zr,
			"applies the Code mode checks to `git diff origin/main...HEAD` for every raft",
			"zz-review Final mode"
		)
		-- c0466 override: raft design-review/refute spend is written automatically by the commands
		at(
			skill("z-raft"),
			"The `<R-id> design-review-NNN` and `<R-id> design-refute-NNN` spend rows are written by the commands (c0466)",
			"z-raft"
		)
		local ze = skill("zz-execute")
		-- design review 009 F1, F2: the dispatcher places every dispatched review; a failed one's line is committed alone
		at(
			zr,
			"Under `./zn dispatch`, in every mode, write your review to `$ZN_DISPATCH_DIR/review.md` (your own state folder) and nothing else",
			"zz-review Output file"
		)
		at(ze, "Layers replace stream branches. There is no `ws-<issue>` branch", "zz-execute Phase 2B")
		at(
			ze,
			'A dispatched review that fails with "the reviewer wrote no review" still prints its `record:` line: commit that line alone (the commit is its spend row), then rerun the review, which is still the same round.',
			"zz-execute"
		)
		absent(ze, "the reviewer writes `stream-review-<issue>-NNN.md` itself", "zz-execute")
		absent(ze, "next., and", "zz-execute")
		-- design review 010: the Visible record's file is scoped too, and the failed-review rule sits in Phase 4 step 3
		at(zr, "The names above and in Visible record are the interactive path's", "zz-review Output file")
		at(
			zr,
			"Write `final-review-NNN.md` in full (under `./zn dispatch`, `$ZN_DISPATCH_DIR/review.md`, as Output file says)",
			"zz-review Visible record"
		)
		local step3 = string.match(
			ze,
			"\n3%. The reviewer fills `trace%.md` and writes `final%-review%-NNN%.md` in the raft directory[^\n]*"
		) or ""
		at(
			step3,
			'A dispatched review that fails with "the reviewer wrote no review" still prints its `record:` line',
			"zz-execute Phase 4 step 3"
		)
		at(ze, "After a fix on a lower layer, `./zn finish`", "zz-execute Phase 2B")
		at(ze, "`./zn done` already landed the stack", "zz-execute Phase 6")
		for _, name in fs.readDir(`{TOP}/z-nile/skills`) do
			if
				fs.isDir(`{TOP}/z-nile/skills/{name}`) and fs.isFile(`{TOP}/z-nile/skills/{name}/SKILL.md`)
			then
				absent(skill(name), "on **Opus 5.5**", name)
				absent(skill(name), "on Opus 5.5", name)
			end
		end
	end)

	-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
	-- c0372 override: z-idea uses publish instead of land for captures
	it("z-idea publishes without asking, and a layer is not reviewed on its own (c0458)", function()
		at(skill("z-idea"), "Under the dispatcher, publish without asking (the user started it)", "z-idea")
		-- c0372 build override (G4): align pre-existing stale pin with origin/main zz-execute/SKILL.md:68 wording (unsuspended when c0372 modified this file)
		at(
			skill("zz-execute"),
			"There is no review of a layer or of a ticket on its own (c0458).",
			"zz-execute"
		)
	end)

	-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
	it("z-code ends at Ready to merge under the dispatcher", function()
		at(
			section(skill("zz-execute"), "## Phase 6: Merge and clean up"),
			"Under `./zn dispatch` (headless) the run ends at Phase 5's `Ready to merge` comment",
			-- c0436 override: the skills read are z-idea and z-code (renamed from z-ticket and z-run)
			"z-code Phase 6"
		)
	end)

	it("zz-rules has the Dispatch section and names the dispatcher in its lists", function()
		local rules = skill("zz-rules")
		local d = section(rules, "## Dispatch")
		for _, phrase in
			{
				"- **Steps.**",
				"`z-ready` (`./zn ready`), `z-stop` (`./zn stop`), `raft-plan --apply`, `recombine`, `fold`, `release`, `spend`",
				"- **`.models.toml`.**",
				"the supported CLIs are `claude`, `grok` and `agent` (Cursor)",
				"`claude-cli`, `grok-cli` and `cursor-cli`",
				"Nothing defaults",
				"an `agent` role or fallback also `max_calls` and `max_minutes`",
				'- **What the guards are** (the user\'s "Keep same user, accept detection", 2026-10-21).',
				"none is a security boundary against a determined agent",
				"**Known limits:**",
				"A `.models.toml` is never tracker state",
				"judged per item",
				"origin's URL as the run pinned it at its start",
				"A run accepts `main` as it is when the process starts",
				"No file under the home directory",
				"another run's advance is never a trip",
				"writes a heartbeat in its parent's state folder",
				"`BASH_MAX_TIMEOUT_MS`",
				'a beat means "alive and within my limits"',
				"fetched from `refs/pull/<n>/head`",
				"calls are not tokens, so the user tunes it",
				'- **The agent credential** (the user\'s "Bot token, no bypass").',
				"can't merge, bypass `main`'s protection or write protection or rulesets",
				"Not enforceable: the agent runs as the user",
				"- **Tracker state from inside a step.**",
				"- **Tracker state** has one definition",
				'- **The tripwire** (the user\'s "Keep same user, accept detection").',
				"before every step and after every step",
				"and never prevents one",
				"`./zn dispatch retry <id>`",
				"--match-head-commit <head>`",
				"never forced",
				"stops as `cap-unknown`",
				"an uncommitted `.models.toml` on the walk is an error",
				"(exit 5, outcome `tripwire`)",
				"an unset or unreadable `auto_merge` is none",
				"Only the dispatcher merges",
				"holds a lifeline from the dispatcher",
				"Quota is only the CLI's own signals",
				"never a group id of 1 or less",
				"- **Running a model step.**",
				"One CLI runs the step (`--cli`, then `ZN_CLI`",
				"input + cache writes + output, cache reads left out",
				"- **Spend.**",
				"- **The chain.**",
				"always a human's",
				"`./zn lessons --uncovered <id>`",
				"- **Run state.**",
				"- **The wrapper.**",
				"- **Inside a check.**",
			}
		do
			at(d, phrase, "zz-rules Dispatch")
		end
		at(rules, "   - `./zn dispatch` (Dispatch, below)", "zz-rules main-checkout list")
		at(rules, "- `./zn dispatch <id>`, `./zn dispatch new", "zz-rules Other commands")
		at(rules, "and a tenth, model, once any row of the file records the model", "zz-rules Spend")
		-- c0637 override: the dispatcher's spend rows go to the `zn-dispatch` worktree or to refs/zn/state/spend (f0617)
		if not string.find(rules, "| the dispatcher's own spend rows | `zn-dispatch` |", 1, true) then
			local spendBullet = string.match(d, "\n%- %*%*Spend%.%*%*[^\n]+") or ""
			at(spendBullet, "`refs/zn/state/spend`", "zz-rules Dispatch Spend")
			absent(spendBullet, "on the `zn-dispatch` branch", "zz-rules Dispatch Spend")
		end
	end)

	it("zz-test lists a model CLI started by a check as caught only by review", function()
		at(skill("zz-test"), "  - **Starting a model CLI** (`claude`, `grok`, `agent`)", "zz-test")
	end)

	it("the README draws the dispatcher and .models.toml as built", function()
		local readme = read("z-nile/README.md")
		at(readme, 'dispatcher["dispatcher: ./zn dispatch"]', "the README picture")
		at(readme, 'models[".models.toml: the model and CLI per step"]', "the README picture")
		absent(readme, "(c0117, planned)", "the README")
		at(readme, "- **The dispatcher.** `./zn dispatch <id>`", "the README")
		at(readme, "none of them is a security boundary against a determined agent", "the README")
		at(readme, "A run accepts `main` as it is when it starts", "the README")
		at(readme, "- **`.models.toml`.**", "the README")
	end)

	it("AGENTS.md and the usage name the dispatcher", function()
		local agents = read("AGENTS.md")
		-- c0476 override: .cache/* directory inventory removed from AGENTS.md
		at(agents, "ignored state under `.cache/`", "AGENTS.md")
		at(agents, "`./zn dispatch <id>`", "AGENTS.md")
		local usage = process.exec(`{TOP}/zn`, {}, { cwd = TOP }).stdout
		for _, line in
			{
				"  dispatch <id> [--dry-run]",
				'  dispatch new "<description>" [--project <name>] [--dry-run]',
				"  dispatch <step> <id> [--mode design|raft|final] [--dry-run]",
				"  dispatch stop|retry|status <id>",
				"[--model <id>]",
			}
		do
			at(usage, line, "the usage")
		end
	end)

	-- the prompt names each file and pastes none of them (step 1.3)
	it("the raft's prompt template names skills and the architecture path and pastes neither", function()
		local p = read("z-nile/templates/prompt.md")
		at(p, "## Skills", "prompt.md")
		at(p, "{{SKILLS}}", "prompt.md")
		at(p, "{{ARCHITECTURE}}", "prompt.md")
		at(p, "None of their text is in this prompt.", "prompt.md")
		at(p, "1. **Follow `z-nile/skills/zz-execute/SKILL.md` step by step.**", "prompt.md")
		absent(p, "{{LESSONS}}", "prompt.md")
		absent(p, "{{LESSONS_COMMAND}}", "prompt.md")
		absent(p, "## Skills (verbatim", "prompt.md")
		absent(p, "## Work items (verbatim from {{ROOT}}/)", "prompt.md")
	end)
end)
