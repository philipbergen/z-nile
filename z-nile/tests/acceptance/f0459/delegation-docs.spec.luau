--!strict
-- f0459 AC7 (design-review-001 F8, F11): the documents say, in the Design's own sentences, what an interactive agy session
-- does when `./zn model` names another of agy's models (hand the activity to `./zn dispatch <step> <id> --cli agy`), where
-- its model is read from, and what the guard refuses; the sentences they replace are gone; and the daemon's refusal after a
-- `/model` names a way out that needs no variable. Each assertion is a whole sentence (or clause) that today's files lack.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local top = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{top}/{rel}`)
end

local function has(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) == nil then
		error(`{where} lacks: {needle}`, 2)
	end
end

local function absent(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) ~= nil then
		error(`{where} still says: {needle}`, 2)
	end
end

return t.spec("f0459 delegation docs", function(it)
	it(
		"AC7: AGENTS.md hands a mismatched activity of an agy session to a dispatch and names the guard",
		function()
			local text = read("AGENTS.md")
			has(
				text,
				"A CLI whose table holds several models (agy) runs one per session, and z-nile reads which one from the session's own transcript (the `transcript.jsonl` that `ANTIGRAVITY_CONVERSATION_ID` names): nobody declares it.",
				"AGENTS.md"
			)
			has(
				text,
				"When an interactive agy session's line ends `run=dispatch`, the activity runs on another of agy's models: hand it to `./zn dispatch <step> <id> --cli agy` (the line the command printed on stderr, after doing what it names first, the commit of the worktree's draft and the claim to give back, when it names them), run it in the background, follow it with `./zn dispatch status <id>` and report how it ended; a step that stops at `questions.md`, or a dispatch refused for want of the agent's credential, goes to the person as it stands.",
				"AGENTS.md"
			)
			has(
				text,
				"`./zn status <id> preparing`, `status <id> prepared`, `commit` and `finish` refuse an agy session whose transcript's model is not the one the activity they record needs, and print the dispatch line to run instead. That guard is a check of the environment, not a lock:",
				"AGENTS.md"
			)
			absent(text, "is told which one its session runs by", "AGENTS.md")
			absent(text, "ZN_" .. "MODEL", "AGENTS.md")
		end
	)

	it("AC7: z-work's step 3 says the same, and an exit 1 still waits", function()
		local text = read("z-nile/skills/z-work/SKILL.md")
		has(
			text,
			"(a CLI whose table holds several models, agy, has this session's model read from its transcript; when the line ends `run=dispatch` the activity runs on another of agy's models, so hand it to `./zn dispatch <step> <id> --cli agy`, the line the command printed (after doing what it names first, the commit of the worktree's draft and the claim to give back, when it names them), in the background, follow it with `./zn dispatch status <id>`, and report how it ended;",
			"z-work"
		)
		has(
			text,
			'When it exits 1, or the model is not yours and the line does not end `run=dispatch`, don\'t do it: print the "waiting for a worker with ..." line the command gave',
			"z-work"
		)
		absent(text, "is handed only that model's work", "z-work")
	end)

	it(
		"AC7: zz-rules states the runtime, the transcript as the model's source, the hand-off and the guard",
		function()
			local text = read("z-nile/skills/zz-rules/SKILL.md")
			has(
				text,
				"`kimi-cli` and `agy-cli` (agy runs headless as `agy -p <prompt> --output-format stream-json --model <id> --dangerously-skip-permissions`, its ids carrying their effort)",
				"zz-rules"
			)
			has(
				text,
				"a CLI with no subagents whose table holds several models (agy) runs one per session, and the engine reads it from the session's transcript (`$ANTIGRAVITY_APP_DATA_DIR/brain/$ANTIGRAVITY_CONVERSATION_ID/.system_generated/logs/transcript.jsonl`, the model of its last finished model step, read at each command so a `/model` change is seen)",
				"zz-rules"
			)
			has(
				text,
				"an interactive agy session hands one on another of its models to `./zn dispatch <step> <id> --cli agy` (`./zn model` ends its line `session=<model> run=dispatch` and names on stderr the line and, for a z-design or z-raft step whose worktree remembers the item's claim, the draft to commit and the claim to give back first, and exits 1 when no such worktree holds the claim); a commit or `finish` on a layer branch passes on the layer issue's model or the raft's, and a commit that adds a `final-review-NNN.md` passes, with `--phase code-review`, on the model the dispatcher recorded for that review;",
				"zz-rules"
			)
			has(
				text,
				"`modelguard` makes `status <id> preparing`, `status <id> prepared`, `commit` and `finish` refuse an interactive agy session whose transcript's model is not the one the activity they record needs, or whose transcript cannot be read",
				"zz-rules"
			)
			absent(text, "agy has no adapter yet", "zz-rules")
			absent(text, "agy writes with Gemini 4 Neon", "zz-rules")
		end
	)

	it(
		"AC7: the root .models.toml's comment states the lineup and the transcript, and no xhigh id is left",
		function()
			local text = read(".models.toml")
			-- owner ruling (2026-12-20): agy uses Gemini Helium (low/medium/high/xhigh) for writing/design and Neon for reviews
			has(
				text,
				"# agy (Antigravity) runs writing on Gemini Helium (low/medium/high/xhigh) and reviews on Gemini 4 Neon (low/medium/high):",
				".models.toml"
			)
			has(
				text,
				"# agy runs several models and a session runs one: z-nile reads the session's model from the transcript.jsonl that",
				".models.toml"
			)
			absent(text, "runs every Gemini model at medium effort", ".models.toml")
			absent(text, "gemini-3.8-flash-high", ".models.toml")
			absent(text, "gemini-4-argon-high", ".models.toml")
			absent(text, "gemini-4-hydrogen-xhigh", ".models.toml")
		end
	)

	it("AC7: after a /model the daemon's refusal names a way out that needs no variable", function()
		local text = read("z-nile/go/internal/live/ops.go")
		has(
			text,
			[[": a session's model is fixed when it registers; switch the session back to "+prev.Model+]],
			"ops.go"
		)
		has(text, [[", or start a new terminal on "+model]], "ops.go")
		local test = read("z-nile/go/internal/live/live_test.go")
		has(
			test,
			"switch the session back to gemini-4-neon-high, or start a new terminal on gemini-4-argon-high",
			"live_test.go"
		)
	end)
end)
