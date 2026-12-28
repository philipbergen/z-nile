--!strict
-- f0421 slice 2, step 7 (C), AC26: the skills and AGENTS.md say that every activity runs on the model `./zn model <activity>
-- --for <id>` prints (a subagent with its subagent word and effort in Claude Code; the session itself, only when it is that
-- model, on a CLI with no subagents), and what to do on exit 1 and exit 2. None of them still names a role of .models.toml
-- as the one that reviews, or pins the subagents to `model: "sonnet"`.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end
local function skill(name: string): string
	return read(`z-nile/skills/{name}/SKILL.md`)
end
local function has(text: string, needle: string, where: string)
	t.assert(string.find(text, needle, 1, true) ~= nil, `{where} lacks: {needle}`)
end
local function absent(text: string, needle: string, where: string)
	t.assert(string.find(text, needle, 1, true) == nil, `{where} still contains: {needle}`)
end

return t.spec("f0421 step 7: the model of an activity is the one ./zn model names", function(it)
	it(
		"AGENTS.md: the Subagents paragraph names ./zn model, keeps no fork subagents, and says what each exit means",
		function()
			local text = read("AGENTS.md")
			has(
				text,
				"**Subagents:** don't use `fork` subagents. In an interactive session, an activity (a design, a review, a layer) runs on the model `./zn model <activity> --for <id>` prints",
				"AGENTS.md"
			)
			has(
				text,
				"start one plain subagent (general-purpose) for that activity, in Claude Code with its `subagent=` word as `model`",
				"AGENTS.md"
			)
			has(text, "Any other subagent uses `./zn model light`", "AGENTS.md")
			has(
				text,
				'On exit 1 don\'t do the activity: print the "waiting for a worker with ..." line the command gave, stop, and tell the person that a worker whose CLI has that model must take it',
				"AGENTS.md"
			)
			has(
				text,
				"(`design-answer`, `final-answer`), `trace` and `fix` use the writer's model",
				"AGENTS.md"
			)
			has(text, "a raft's design is the activity `raft`", "AGENTS.md")
			has(text, "A dispatched run is already on its model", "AGENTS.md")
			absent(text, "release it", "AGENTS.md")
			has(text, "waiting for a worker with", "AGENTS.md")
			has(text, "on exit 2 stop and show the error", "AGENTS.md")
			has(
				text,
				"a CLI with no subagent mechanism runs it in the session, and only when the line's model is the session's own",
				"AGENTS.md"
			)
			absent(text, 'model: "sonnet"', "AGENTS.md")
			absent(text, "Opus 5.5", "AGENTS.md")
		end
	)

	it("z-work rule 3 points every action that needs a model at ./zn model", function()
		local text = skill("z-work")
		has(text, "Do that one action and nothing past it. An action that needs a model", "z-work")
		has(
			text,
			"runs on the one `./zn model <activity> --for <id>` prints: in Claude Code a subagent with its `subagent=` word and `effort=`",
			"z-work"
		)
		has(
			text,
			"on a CLI with no subagents, this session, and only when that model is this session's own",
			"z-work"
		)
		has(
			text,
			-- f0459: an agy session hands a line that ends run=dispatch to ./zn dispatch instead of waiting
			'When it exits 1, or the model is not yours and the line does not end `run=dispatch`, don\'t do it: print the "waiting for a worker with ..." line the command gave, stop, and tell the person that a worker whose CLI has that model must take it',
			"z-work"
		)
	end)

	it("z-design and z-raft start the writer and the reviewer on the model ./zn model prints", function()
		local design = skill("z-design")
		has(design, "run `./zn model design --for <id>`", "z-design")
		has(design, "on the model `./zn model design-review --for <id>` prints", "z-design")
		has(design, "starts it on that model", "z-design")
		has(design, "with that line, and never on another model", "z-design")
		has(design, "`./zn model design-answer --for <id>`", "z-design")
		local raft = skill("z-raft")
		has(raft, "on the model `./zn model raft-review --for <R-id>` prints", "z-raft")
		has(raft, "run `./zn model raft --for <R-id>` first", "z-raft")
	end)

	it("zz-review and zz-execute say which model the reviewer and the builder run on", function()
		local review = skill("zz-review")
		has(
			review,
			"A review runs on the model `./zn model <activity> --for <id>` prints: design-review for design, raft-review for a raft, final-review for the final review",
			"zz-review"
		)
		has(
			review,
			"A reviewer on another model than the one that wrote the text is preferred; its own model is allowed, and the record says when it was (`same-model=yes` on `./zn model <activity> --for <id>`, and the review's spend row note). A reviewer is still a clean context: a separate session with no view of the writer's reasoning, which is unchanged and strict.",
			"zz-review"
		)
		has(review, "on the model `./zn model final-review --for <R-id>` prints", "zz-review")
		local execute = skill("zz-execute")
		has(execute, "run `./zn model code --for <issue>`", "zz-execute")
		has(execute, "`./zn model final-answer --for <R-id>`", "zz-execute")
		has(execute, "on the model `./zn model final-review --for <R-id>` prints", "zz-execute") -- c0458: the one review
		has(execute, "starts it on that model", "zz-execute")
		has(execute, "start the reviewer subagent with that line", "zz-execute")
		has(
			execute,
			"or a fresh subagent on the model `./zn model final-review --for <R-id>` prints, in final mode",
			"zz-execute"
		)
	end)

	it("c0458: zz-rules' Steps bullet names the review modes that remain and neither removed one", function()
		local rules = skill("zz-rules")
		has(
			rules,
			"(modes `design`, `raft`, `final`, plus `code` only for `risk: risky` layers on a raft readied with `layers: reviewed`; no `stream` mode)",
			"zz-rules"
		)
		absent(rules, "(modes `design`, `raft`, `code`, `stream`)", "zz-rules")
		absent(rules, "design-review, raft-review, code-review, final-review", "zz-rules")
		absent(rules, "a code or stream review's as the", "zz-rules")
	end)

	it(
		"no skill and no AGENTS.md still names a role as the reviewer or pins the subagents to Sonnet",
		function()
			local files = { "AGENTS.md" }
			for _, name in fs.readDir(`{TOP}/z-nile/skills`) do
				if
					fs.isDir(`{TOP}/z-nile/skills/{name}`)
					and fs.isFile(`{TOP}/z-nile/skills/{name}/SKILL.md`)
				then
					table.insert(files, `z-nile/skills/{name}/SKILL.md`)
				end
			end
			for _, rel in files do
				local text = read(rel)
				for _, gone in
					{
						'model: "sonnet"',
						"design-challenge role",
						"code-review role",
						"raft role",
						"the review model of the CLI",
					}
				do
					absent(text, gone, rel)
				end
			end
		end
	)
end)
