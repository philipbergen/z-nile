--!strict
-- f0459 AC6 (design-review-001 F4, F7): the lifecycle guard through the real commands, in tracker fixtures under .cache.
-- Each command runs with the session's variables in its own environment (the runner clears them for the spec itself) and a
-- transcript written under the fixture. A wrong model is refused before anything changes, with the dispatch line, and the
-- line itself, run with --dry-run, plans the step on agy on the model the refusal named; the right model, another CLI's
-- session, a dispatched step and a terminal run as before. The expected model comes from origin/main's .models.toml, never
-- the worktree's. Two fixtures: one with an origin for `status` (a claim is published), one with its origin removed and
-- origin/main left as a ref (a layer's `commit`, `finish` and `done` need no publish) for the raft.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local NEXT = "issue 1 fixture\nraft 1 fixture\n"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "RC1: fixture" true\nfinish\n'
local SPEC = "--!strict\nreturn {}\n"
local CONV = "0f459000-0000-4000-8000-000000000001"

-- agy's decided lineup and the root's activities (design: normal is light, code: normal light, final-review: normal heavy)
local AGY = [[
[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "xhigh", context = 1000000 }
[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 2000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]

local WRITER, REVIEWER, OTHER = "gemini-4-hydrogen-high", "gemini-4-argon-high", "gemini-4-carbon-high"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

local function ok(f: trackerfix.Fixture, cwd: string, args: { string }, env: { [string]: string }?): string
	local r = trackerfix.tr(f, cwd, args, env)
	if not r.ok then
		error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return r.stdout
end

-- An agy session's environment whose transcript's last model step is `model` (nil: the conversation has no transcript).
local function agy(f: trackerfix.Fixture, model: string?): { [string]: string }
	local dir = `{f.base}/agy-data`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	fs.writeDir(logs)
	if fs.isFile(`{logs}/transcript.jsonl`) then
		fs.removeFile(`{logs}/transcript.jsonl`)
	end
	if model then
		fs.writeFile(
			`{logs}/transcript.jsonl`,
			`\{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2}\n`
		)
	end
	return { ANTIGRAVITY_CONVERSATION_ID = CONV, ANTIGRAVITY_APP_DATA_DIR = dir }
end

local function with(env: { [string]: string }, extra: { [string]: string }): { [string]: string }
	local out = table.clone(env)
	for k, v in extra do
		out[k] = v
	end
	return out
end

-- The issue's status line on origin/main.
local function originStatus(f: trackerfix.Fixture, id: string): string
	local doc = fixture.git(f.main, { "show", `origin/main:pickman/.tracker/issues/{id}/{id}.md` })
	return string.match(doc, "\nstatus: (%a+)") or "?"
end

type Claims = { f: trackerfix.Fixture, wt: string, id: string }
local claims: Claims? = nil
-- A published issue, claimable (no idea gate), normal risk, and a prep worktree to run `status` from.
local function claimFixture(): Claims
	if claims then
		return claims :: Claims
	end
	local f = trackerfix.new("f0459-guard-status", { ["z-nile/next"] = NEXT, [".models.toml"] = AGY })
	local wt = string.gsub(ok(f, f.main, { "worktree", "prep-guarded" }), "%s+$", "")
	local id = string.match(
		ok(f, wt, { "new", "issue", "f", "guarded", "--project", "pickman" }),
		"(f%d%d%d%d)"
	) :: string
	-- the capture is on origin/main: take away its idea gate there (a ticket with no idea: key is claimable)
	fixture.git(f.other, { "pull", "-q", "origin", "main" })
	local doc = `{f.other}/pickman/.tracker/issues/{id}/{id}.md`
	fs.writeFile(doc, (string.gsub(fs.readFile(doc), "\nidea: [%w]+", "")))
	fixture.git(f.other, { "commit", "-qam", "no idea gate" })
	fixture.git(f.other, { "push", "-q", "origin", "HEAD:main" })
	fixture.git(wt, { "pull", "-q", "--rebase", "origin", "main" })
	local made: Claims = { f = f, wt = wt, id = id }
	claims = made
	return made
end

type Raft = { f: trackerfix.Fixture, id: string, raft: string }
local rafted: Raft? = nil
-- A started raft of one normal issue (its layer branch checked out), origin removed and origin/main left as a ref.
local function raftFixture(): Raft
	if rafted then
		return rafted :: Raft
	end
	local f = trackerfix.new("f0459-guard-raft", { ["z-nile/next"] = NEXT, [".models.toml"] = AGY })
	fixture.git(f.main, { "remote", "remove", "origin" })
	local id = string.match(
		ok(f, f.main, { "new", "issue", "f", "layered", "--project", "pickman" }),
		"(f%d%d%d%d)"
	) :: string
	local raft = string.match(
		ok(f, f.main, { "new", "raft", "feature", "layered", id, "--single", "--project", "pickman" }),
		"(R%d%d%d%d)"
	) :: string
	local root = "pickman/.tracker"
	for _, d in { `{root}/issues/{id}/{id}.md`, `{root}/rafts/{raft}/{raft}.md` } do
		fs.writeFile(
			`{f.main}/{d}`,
			(string.gsub(fs.readFile(`{f.main}/{d}`), "design: draft", "design: ready"))
		)
	end
	write(f.main, `{root}/issues/{id}/acceptance/layered.spec.luau`, SPEC)
	write(f.main, `{root}/issues/{id}/check.sh`, CHECK)
	write(f.main, `{root}/rafts/{raft}/check.sh`, CHECK)
	require("@tests/lib/seal").prep(f.main)
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-qm", "prep" })
	ok(f, f.main, { "start", raft })
	fixture.git(f.main, { "update-ref", "refs/remotes/origin/main", "HEAD" })
	local made: Raft = { f = f, id = id, raft = raft }
	rafted = made
	return made
end

local function head(dir: string): string
	return fixture.git(dir, { "rev-parse", "HEAD" })
end

return t.spec("f0459 the lifecycle guard through its commands", function(it)
	it(
		"AC6: status preparing from an agy session on another model is refused before the claim, naming both models and the dispatch line",
		function()
			local c = claimFixture()
			local r = trackerfix.tr(c.f, c.wt, { "status", c.id, "preparing" }, agy(c.f, OTHER))
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, `this agy session runs {OTHER}, and design for {c.id} runs on {WRITER}`))
				.toBe(true)
			t.expect(has(r.stderr, `./zn dispatch z-design {c.id} --cli agy`)).toBe(true)
			t.expect(has(r.stderr, "nothing is claimed")).toBe(true)
			fixture.git(c.f.main, { "fetch", "-q", "origin" })
			t.expect(originStatus(c.f, c.id)).toBe("new")
		end
	)

	it(
		"AC6: the worktree's own .models.toml cannot make another model the activity's: origin/main's is judged",
		function()
			local c = claimFixture()
			local mine = `{c.wt}/.models.toml`
			local was = fs.readFile(mine)
			fs.writeFile(
				mine,
				(
					string.gsub(
						was,
						'light = { model = "gemini%-4%-hydrogen%-high" }',
						`light = \{ model = "{OTHER}" }`
					)
				)
			)
			local r = trackerfix.tr(c.f, c.wt, { "status", c.id, "preparing" }, agy(c.f, OTHER))
			fs.writeFile(mine, was)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, `runs on {WRITER}`)).toBe(true)
		end
	)

	it(
		"AC6: an unreadable transcript, and agy's variable beside another CLI's, are refused with their reasons",
		function()
			local c = claimFixture()
			local unread = trackerfix.tr(c.f, c.wt, { "status", c.id, "preparing" }, agy(c.f, nil))
			t.expect(unread.ok).toBe(false)
			t.expect(has(unread.stderr, "transcript.jsonl cannot be read")).toBe(true)
			local clash = trackerfix.tr(
				c.f,
				c.wt,
				{ "status", c.id, "preparing" },
				with(agy(c.f, WRITER), { CLAUDE_CODE_SESSION_ID = "c1" })
			)
			t.expect(clash.ok).toBe(false)
			t.expect(has(clash.stderr, "CLAUDE_CODE_SESSION_ID and ANTIGRAVITY_CONVERSATION_ID are both set"))
				.toBe(true)
			fixture.git(c.f.main, { "fetch", "-q", "origin" })
			t.expect(originStatus(c.f, c.id)).toBe("new")
		end
	)

	it(
		"AC6: the refusal's dispatch line plans the step on agy on the model it named (a dry run starts nothing)",
		function()
			local c = claimFixture()
			local plan = ok(c.f, c.wt, { "dispatch", "z-design", c.id, "--cli", "agy", "--dry-run" })
			t.expect(has(plan, `cli=agy runtime=agy-cli model={WRITER}`)).toBe(true)
		end
	)

	it(
		"AC6: the right model claims; status new is not guarded; a claude session and a terminal claim as before",
		function()
			local c = claimFixture()
			ok(c.f, c.wt, { "status", c.id, "preparing" }, agy(c.f, WRITER))
			fixture.git(c.f.main, { "fetch", "-q", "origin" })
			t.expect(originStatus(c.f, c.id)).toBe("preparing")
			ok(c.f, c.wt, { "status", c.id, "new" }, agy(c.f, OTHER))
			ok(c.f, c.wt, { "status", c.id, "preparing" }, { CLAUDE_CODE_SESSION_ID = "c1" })
			ok(c.f, c.wt, { "status", c.id, "new" })
			ok(c.f, c.wt, { "status", c.id, "preparing" })
			fixture.git(c.f.main, { "fetch", "-q", "origin" })
			t.expect(originStatus(c.f, c.id)).toBe("preparing")
			ok(c.f, c.wt, { "status", c.id, "new" })
		end
	)

	it(
		"AC6: a layer's commit on another model is refused before anything is staged, naming its issue and z-code for the raft",
		function()
			local r = raftFixture()
			local before = head(r.f.main)
			write(r.f.main, "pickman/src/shared/Logic/Layered/init.luau", "return {}\n")
			local refused = trackerfix.tr(
				r.f,
				r.f.main,
				{ "commit", "-m", "the layer", "--issue", r.id },
				agy(r.f, OTHER)
			)
			t.expect(refused.ok).toBe(false)
			t.expect(
				has(
					refused.stderr,
					`commit: this agy session runs {OTHER}, and code for {r.id} runs on {WRITER}`
				)
			).toBe(true)
			t.expect(has(refused.stderr, `./zn dispatch z-code {r.raft} --cli agy`)).toBe(true)
			t.expect(has(refused.stderr, "nothing is committed")).toBe(true)
			t.expect(head(r.f.main)).toBe(before)
			t.expect(fixture.git(r.f.main, { "diff", "--cached", "--name-only" })).toBe("")
			-- a dispatched step is already on its model: the same command commits
			ok(
				r.f,
				r.f.main,
				{ "commit", "-m", "the layer", "--issue", r.id },
				with(agy(r.f, OTHER), { ZN_DISPATCH = "1" })
			)
			t.expect(head(r.f.main) ~= before).toBe(true)
		end
	)

	it("AC6: a layer's commit on the right model, and from a claude session, commits as before", function()
		local r = raftFixture()
		write(r.f.main, "pickman/src/shared/Logic/Layered/two.luau", "return {}\n")
		local before = head(r.f.main)
		ok(r.f, r.f.main, { "commit", "-m", "two", "--issue", r.id }, agy(r.f, WRITER))
		t.expect(head(r.f.main) ~= before).toBe(true)
		write(r.f.main, "pickman/src/shared/Logic/Layered/three.luau", "return {}\n")
		local mid = head(r.f.main)
		ok(r.f, r.f.main, { "commit", "-m", "three", "--issue", r.id }, { CLAUDE_CODE_SESSION_ID = "c1" })
		t.expect(head(r.f.main) ~= mid).toBe(true)
	end)

	it(
		"AC6: a commit that adds a final review's file passes only with the model the dispatcher recorded for it",
		function()
			local r = raftFixture()
			local review = `pickman/.tracker/rafts/active/{r.raft}/final-review-001.md`
			write(r.f.main, review, "# Review 001\n\nVerdict: approve\n")
			local before = head(r.f.main)
			-- no record of a dispatched review: the lead on the writer's model cannot file it
			local bare = trackerfix.tr(r.f, r.f.main, {
				"commit",
				"-m",
				`{r.raft}: final-review-001`,
				"--phase",
				"code-review",
				"--model",
				REVIEWER,
			}, agy(r.f, WRITER))
			t.expect(bare.ok).toBe(false)
			t.expect(has(bare.stderr, `./zn dispatch zz-review {r.raft} --mode final --cli agy`)).toBe(true)
			t.expect(head(r.f.main)).toBe(before)
			-- the row the dispatcher appends for its reviewer, and the --model it prints
			local buffer = require("@znile/engine/buffer")
			fs.writeDir(`{r.f.main}/.cache`)
			fs.writeFile(`{r.f.main}/.cache/measure.tsv`, buffer.render({
				ms = 1,
				kind = "row",
				phase = "code-review",
				subject = "final-review-001",
				tokens = 10,
				model = REVIEWER,
				id = r.raft,
				branch = "x",
				head = "y",
			} :: any) .. "\n")
			local wrongFlag = trackerfix.tr(
				r.f,
				r.f.main,
				{ "commit", "-m", `{r.raft}: final-review-001`, "--phase", "code-review", "--model", OTHER },
				agy(r.f, WRITER)
			)
			t.expect(wrongFlag.ok).toBe(false)
			ok(r.f, r.f.main, {
				"commit",
				"-m",
				`{r.raft}: final-review-001`,
				"--phase",
				"code-review",
				"--model",
				REVIEWER,
			}, agy(r.f, WRITER))
			t.expect(head(r.f.main) ~= before).toBe(true)
		end
	)

	it(
		"AC6: any other code-review commit is the answer, on the writer's model: the reviewer's model is refused",
		function()
			local r = raftFixture()
			write(r.f.main, `pickman/.tracker/rafts/active/{r.raft}/final-refute-001.md`, "- F1: fixed: x\n")
			local refused = trackerfix.tr(
				r.f,
				r.f.main,
				{ "commit", "-m", "answer", "--phase", "code-review" },
				agy(r.f, REVIEWER)
			)
			t.expect(refused.ok).toBe(false)
			t.expect(has(refused.stderr, `final-answer for {r.raft} runs on {WRITER}`)).toBe(true)
			t.expect(has(refused.stderr, `./zn dispatch z-code {r.raft} --cli agy`)).toBe(true)
			ok(r.f, r.f.main, { "commit", "-m", "answer", "--phase", "code-review" }, agy(r.f, WRITER))
		end
	)

	it("AC6: finish and done on another model are refused with the raft's z-code line", function()
		local r = raftFixture()
		local finish = trackerfix.tr(r.f, r.f.main, { "finish", r.id }, agy(r.f, OTHER))
		t.expect(finish.ok).toBe(false)
		t.expect(
			has(finish.stderr, `finish: this agy session runs {OTHER}, and code for {r.id} runs on {WRITER}`)
		)
			.toBe(true)
		t.expect(has(finish.stderr, `./zn dispatch z-code {r.raft} --cli agy`)).toBe(true)
		local done = trackerfix.tr(r.f, r.f.main, { "done", r.raft }, agy(r.f, OTHER))
		t.expect(done.ok).toBe(false)
		t.expect(
			has(done.stderr, `done: this agy session runs {OTHER}, and code for {r.raft} runs on {WRITER}`)
		)
			.toBe(true)
		-- the right model passes the guard (whatever finish then says of the layer, it is not the guard's refusal)
		local right = trackerfix.tr(r.f, r.f.main, { "finish", r.id }, agy(r.f, WRITER))
		t.expect(has(right.stderr, "this agy session runs")).toBe(false)
	end)
end)
