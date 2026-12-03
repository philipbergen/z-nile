--!strict
-- f0459 AC7 (design-review-001 F1, design-review-002 F1 and F4): an interactive agy session whose model is not the
-- activity's hands the activity to `./zn dispatch <step> <id> --cli agy` instead of waiting. For every activity a dispatch
-- step delivers, the answers, trace and fix included, `./zn model <activity> --for <id>` exits 0 with the activity's own
-- line and `session=<its model> run=dispatch`, and names the exact dispatch line on stderr (the raft for a raft's step);
-- when the step claims first (z-design, z-raft) and the worktree it works in remembers the item's claim, it names what to
-- commit and the claim to give back first, and following those words lets the dispatched step claim with the draft kept;
-- a claim no such worktree remembers (another terminal's; a raft's that status preparing made) stops the hand-off
-- (design-review-003 F1, F2). On the session's own model the line is as before; an activity no
-- dispatch step delivers and an alias still exit 1. `work` hands agy every activity it delivers on any of its models.
-- Through the real command and a dispatch with the fake agy, in a fixture under .cache.
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")
local workcan = require("@znile/engine/workcan")

local F: any = fakecli
local CONV = "0f459000-0000-4000-8000-000000000002"
local AGY = [[
[clis.agy]
xlight = { model = "gemini-3.8-flash-high" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-hydrogen-xhigh" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-high" }
heavy = { model = "gemini-4-argon-high" }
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

-- c0010 is in raft R0001; c0020 stands alone (an issue in a raft is not claimed by z-design)
local RAFT =
	"---\nid: R0001\ntype: chore\ntitle: Rafted\nslug: rafted\nsingle: true\nissues: [c0010]\ndesign: ready\ncreated: 2026-11-28\nstatus: new-quiet-copper-falcon\n---\n\n# R0001: Rafted\n"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local h: any = nil
local function fx(): any
	if h == nil then
		h = F.new("f0459-delegation", {
			[".models.toml"] = AGY,
			[".trackers/pickman/issues/c0010/c0010.md"] = (string.gsub(
				trackerfix.stub("c0010", "rafted-thing", "new-quiet-copper-falcon"),
				"\nraft: \n",
				"\nraft: R0001\n"
			)),
			[".trackers/pickman/issues/c0020/c0020.md"] = trackerfix.stub(
				"c0020",
				"thing",
				"new-quiet-copper-falcon"
			),
			[".trackers/pickman/issues/c0030/c0030.md"] = trackerfix.stub(
				"c0030",
				"done-thing",
				"prepared-quiet-copper-falcon"
			),
			[".trackers/pickman/issues/c0040/c0040.md"] = trackerfix.stub(
				"c0040",
				"other-thing",
				"new-quiet-copper-falcon"
			),
			[".trackers/pickman/rafts/R0001/R0001.md"] = RAFT,
		})
	end
	return h
end

-- An agy session's environment whose transcript's last model step is `model`.
local function agy(model: string, extra: { [string]: string }?): { [string]: string }
	local dir = `{fx().f.base}/agy-data`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	fs.writeDir(logs)
	fs.writeFile(
		`{logs}/transcript.jsonl`,
		`\{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2}\n`
	)
	local env = { ANTIGRAVITY_CONVERSATION_ID = CONV, ANTIGRAVITY_APP_DATA_DIR = dir }
	local more: { [string]: string } = extra or {}
	for k, v in more do
		env[k] = v
	end
	return env
end

local function model(args: { string }, env: { [string]: string })
	local argv = { "model" }
	for _, a in args do
		table.insert(argv, a)
	end
	return F.zn(fx(), argv, env)
end

-- `doc` claimed on origin/main by another terminal's push (a stamp no worktree here remembers), and the main checkout fetched.
local function claimElsewhere(x: any, doc: string)
	local other = x.f.other
	fixture.git(other, { "pull", "-q", "origin", "main" })
	local path = `{other}/{doc}`
	fs.writeFile(
		path,
		(string.gsub(fs.readFile(path), "\nstatus: [%w%-]+", "\nstatus: preparing-loud-green-heron"))
	)
	fixture.git(other, { "commit", "-qam", "claimed elsewhere" })
	fixture.git(other, { "push", "-q", "origin", "HEAD:main" })
	fixture.git(x.f.main, { "fetch", "-q", "origin" })
end

return t.spec("f0459 an agy session hands a mismatched activity to a dispatch", function(it)
	it(
		"AC7: for every activity a dispatch step delivers, on another of agy's models, ./zn model exits 0 with its line, run=dispatch and the exact dispatch line",
		function()
			local cases = {
				{ "design", "c0020", "gemini-4-hydrogen-high", "./zn dispatch z-design c0020 --cli agy" },
				{
					"design-review",
					"c0020",
					"gemini-4-argon-high",
					"./zn dispatch zz-review c0020 --mode design --cli agy",
				},
				{
					"design-answer",
					"c0020",
					"gemini-4-hydrogen-high",
					"./zn dispatch z-design c0020 --cli agy",
				},
				{ "raft", "R0001", "gemini-4-hydrogen-high", "./zn dispatch z-raft R0001 --cli agy" },
				{
					"raft-review",
					"R0001",
					"gemini-4-argon-high",
					"./zn dispatch zz-review R0001 --mode raft --cli agy",
				},
				{ "code", "c0010", "gemini-4-hydrogen-high", "./zn dispatch z-code R0001 --cli agy" },
				{
					"final-review",
					"R0001",
					"gemini-4-argon-high",
					"./zn dispatch zz-review R0001 --mode final --cli agy",
				},
				{ "final-answer", "R0001", "gemini-4-hydrogen-high", "./zn dispatch z-code R0001 --cli agy" },
				{ "trace", "R0001", "gemini-4-hydrogen-high", "./zn dispatch z-code R0001 --cli agy" },
				{ "fix", "c0010", "gemini-4-hydrogen-high", "./zn dispatch z-code R0001 --cli agy" },
			}
			for _, c in cases do
				local r = model({ c[1], "--for", c[2] }, agy("gemini-4-carbon-high"))
				if not r.ok then
					error(`{c[1]} --for {c[2]}: exit {r.code}: {r.stderr}`, 0)
				end
				local line = string.gsub(r.stdout, "%s+$", "")
				t.expect(has(line, `activity={c[1]} level=normal cli=agy`)).toBe(true)
				t.expect(has(line, ` model={c[3]} `)).toBe(true)
				t.expect(string.sub(line, -#" session=gemini-4-carbon-high run=dispatch"))
					.toBe(" session=gemini-4-carbon-high run=dispatch")
				if not has(r.stderr, `run {c[4]} in the background`) then
					error(`{c[1]} --for {c[2]}: stderr lacks {c[4]}: {r.stderr}`, 0)
				end
			end
		end
	)

	it("AC7: on the session's own model the line is as before, with no hand-off", function()
		local r = model({ "design", "--for", "c0020" }, agy("gemini-4-hydrogen-high"))
		t.expect(r.ok).toBe(true)
		t.expect(has(r.stdout, "model=gemini-4-hydrogen-high")).toBe(true)
		t.expect(has(r.stdout, "session=")).toBe(false)
		t.expect(has(r.stdout, "run=dispatch")).toBe(false)
		t.expect(has(r.stderr, "./zn dispatch")).toBe(false)
	end)

	it(
		"AC7: a dispatched agy step on another model is told the activity's line, never to dispatch again",
		function()
			local r =
				model({ "design", "--for", "c0020" }, agy("gemini-4-carbon-high", { ZN_DISPATCH = "1" }))
			t.expect(r.ok).toBe(true)
			t.expect(has(r.stdout, "run=dispatch")).toBe(false)
		end
	)

	it(
		"AC7: a claimed issue with an uncommitted draft: following the printed words (commit, give back, dispatch) every command exits 0 and the draft is kept",
		function()
			local x = fx()
			local wt = string.gsub(trackerfix.trOk(x.f, x.f.main, { "worktree", "prep-thing" }), "%s+$", "")
			trackerfix.trOk(x.f, wt, { "status", "c0020", "preparing" })
			-- z-design's order: design: ready and the Design are written before status prepared, uncommitted
			local doc = `{wt}/.trackers/pickman/issues/c0020/c0020.md`
			fs.writeFile(
				doc,
				(string.gsub(fs.readFile(doc), "design: draft", "design: ready"))
					.. "\n## Design\nthe draft\n"
			)
			fs.writeDir(`{wt}/.trackers/pickman/issues/c0020/acceptance`)
			fs.writeFile(
				`{wt}/.trackers/pickman/issues/c0020/acceptance/x.spec.luau`,
				"--!strict\nreturn {}\n"
			)
			local claimed = model({ "design", "--for", "c0020" }, agy("gemini-4-carbon-high"))
			t.expect(claimed.ok).toBe(true)
			local phys = fixture.physical(wt) :: string
			t.expect(
				has(
					claimed.stderr,
					`commit what prep-thing holds (git -C {phys} add -A && git -C {phys} commit -m "c0020: draft before the hand-off"), give the claim back with ./zn status c0020 new, then run ./zn dispatch z-design c0020 --cli agy in the background`
				)
					or has(
						claimed.stderr,
						`commit what prep-thing holds (git -C {wt} add -A && git -C {wt} commit -m "c0020: draft before the hand-off"), give the claim back with ./zn status c0020 new, then run ./zn dispatch z-design c0020 --cli agy in the background`
					)
			).toBe(true)
			-- a review's step claims nothing: no give-back for it
			local review = model({ "design-review", "--for", "c0020" }, agy("gemini-4-carbon-high"))
			t.expect(has(review.stderr, "give the claim back")).toBe(false)
			-- do only what it printed
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "c0020: draft before the hand-off" })
			local back = trackerfix.tr(x.f, wt, { "status", "c0020", "new" })
			t.expect(back.ok).toBe(true)
			F.mode(x, "agy.z-design", "claim")
			local run = F.zn(x, { "dispatch", "z-design", "c0020", "--cli", "agy" })
			local log = F.log(x)
			F.clear(x)
			t.expect(has(log, "agy step=z-design")).toBe(true)
			t.expect(has(log, "claim=0")).toBe(true)
			t.expect(has(run.stdout, "gemini-4-hydrogen-high")).toBe(true)
			fixture.git(x.f.main, { "fetch", "-q", "origin" })
			local onMain =
				fixture.git(x.f.main, { "show", "origin/main:.trackers/pickman/issues/c0020/c0020.md" })
			t.expect(string.match(onMain, "\nstatus: (%a+)")).toBe("preparing")
			t.expect(has(fs.readFile(doc), "## Design\nthe draft")).toBe(true)
		end
	)

	it(
		"AC7: an issue another terminal claimed is not handed off (exit 1, no give-back, no run=dispatch), and a prepared one names no give-back",
		function()
			local x = fx()
			claimElsewhere(x, ".trackers/pickman/issues/c0040/c0040.md")
			local held = model({ "design", "--for", "c0040" }, agy("gemini-4-carbon-high"))
			t.expect(held.code).toBe(1)
			t.expect(has(held.stdout, "run=dispatch")).toBe(false)
			t.expect(
				has(
					held.stderr,
					"c0040 is claimed on origin/main (preparing-loud-green-heron) and prep-other-thing, where a dispatched z-design works, does not hold that claim"
				)
			).toBe(true)
			t.expect(has(held.stderr, "give the claim back")).toBe(false)
			local onMain =
				fixture.git(x.f.main, { "show", "origin/main:.trackers/pickman/issues/c0040/c0040.md" })
			t.expect(has(onMain, "status: preparing-loud-green-heron")).toBe(true)
			local prepared = model({ "design", "--for", "c0030" }, agy("gemini-4-carbon-high"))
			t.expect(prepared.ok).toBe(true)
			t.expect(has(prepared.stdout, "run=dispatch")).toBe(true)
			t.expect(has(prepared.stderr, "give the claim back")).toBe(false)
		end
	)

	it(
		"AC7: a raft: claimed elsewhere it is not handed off; a claim its worktree remembers is given back with ./zn release; one status preparing made names ./zn status new, which works",
		function()
			local x = fx()
			local wt = string.gsub(trackerfix.trOk(x.f, x.f.main, { "worktree", "raft-r0001" }), "%s+$", "")
			claimElsewhere(x, ".trackers/pickman/rafts/R0001/R0001.md")
			local held = model({ "raft", "--for", "R0001" }, agy("gemini-4-carbon-high"))
			t.expect(held.code).toBe(1)
			t.expect(has(held.stdout, "run=dispatch")).toBe(false)
			t.expect(
				has(
					held.stderr,
					"if this worktree claimed it with ./zn status R0001 preparing (which no worktree remembers), give it back with ./zn status R0001 new and ask again"
				)
			).toBe(true)
			-- the claim as `new raft` leaves it: remembered in the step's worktree, so ./zn release gives it back
			fs.writeDir(`{wt}/.cache`)
			fs.writeFile(`{wt}/{"." .. "cache"}/tracker-claim-R0001`, "preparing-loud-green-heron\n")
			fixture.git(wt, { "pull", "-q", "--rebase", "origin", "main" })
			local mine = model({ "raft", "--for", "R0001" }, agy("gemini-4-carbon-high"))
			t.expect(mine.ok).toBe(true)
			t.expect(
				has(
					mine.stderr,
					"give the claim back with ./zn release R0001, then run ./zn dispatch z-raft R0001 --cli agy in the background"
				)
			).toBe(true)
			local released = trackerfix.tr(x.f, wt, { "release", "R0001" })
			if not released.ok then
				error(`release: {released.stderr}{released.stdout}`, 0)
			end
			-- a claim `status R0001 preparing` made here is remembered nowhere: the printed way out is status new
			trackerfix.trOk(x.f, wt, { "status", "R0001", "preparing" })
			local own = model({ "raft", "--for", "R0001" }, agy("gemini-4-carbon-high"))
			t.expect(own.code).toBe(1)
			t.expect(has(own.stderr, "give it back with ./zn status R0001 new and ask again")).toBe(true)
			local back = trackerfix.tr(x.f, wt, { "status", "R0001", "new" })
			t.expect(back.ok).toBe(true)
			local again = model({ "raft", "--for", "R0001" }, agy("gemini-4-carbon-high"))
			t.expect(again.ok).toBe(true)
			F.mode(x, "agy.z-raft", "claim")
			F.zn(x, { "dispatch", "z-raft", "R0001", "--cli", "agy" })
			local log = F.log(x)
			F.clear(x)
			t.expect(has(log, "agy step=z-raft")).toBe(true)
			t.expect(has(log, "claim=0")).toBe(true)
		end
	)

	it(
		"AC7: an activity no dispatch step delivers, and an alias, still wait for a worker on that model",
		function()
			local idea = model({ "idea-challenge", "--for", "c0020" }, agy("gemini-4-hydrogen-high"))
			t.expect(idea.ok).toBe(false)
			t.expect(idea.code).toBe(1)
			t.expect(has(idea.stderr, "waiting for a worker with idea-challenge/normal")).toBe(true)
			local alias = model({ "heavy" }, agy("gemini-4-hydrogen-high"))
			t.expect(alias.code).toBe(1)
		end
	)

	it(
		"AC7: --can lists every activity agy delivers on any of its models, and those no dispatch delivers on its own only",
		function()
			local r = model({ "--can" }, agy("gemini-4-hydrogen-high"))
			t.expect(r.ok).toBe(true)
			local can = string.split((string.gsub(r.stdout, "%s+$", "")), ",")
			for _, pair in
				{ "design/risky", "design-review/normal", "raft/easy", "code/risky", "final-review/risky" }
			do
				t.expect(table.find(can, pair) ~= nil).toBe(true)
			end
			t.expect(table.find(can, "idea/normal")).toBe(nil)
			t.expect(table.find(can, "approve/normal")).toBe(nil)
		end
	)

	it(
		"AC7: work's capability for an agy session hands it a review while it runs a writer's model",
		function()
			local layers = { models.parse(AGY, ".models.toml") }
			local cap = workcan.of(layers, "agy", "gemini-4-hydrogen-high")
			t.expect(cap.lacks("final-review", "normal")).toBe(nil)
			t.expect(cap.lacks("design", "risky")).toBe(nil)
			t.expect(cap.lacks("idea-challenge", "normal") ~= nil).toBe(true)
			-- and the waiting line names agy plain: what it waits for is agy, on whichever model
			t.expect(has(models.waiting(layers, "final-review", "normal"), "agy running")).toBe(false)
		end
	)
end)
