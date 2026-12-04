--!strict
-- f0421: a review on the model that wrote the text is allowed, and the record says so wherever the reviewer's model is
-- recorded: `./zn spend --phase design-review`, `./zn commit --phase code-review`, a dispatched review's row and `./zn idea`'s
-- challenge row. The writers' models are the spend rows of the item (reviewrec); the reviewer's is the `--model` recorded.
-- Fixtures under .cache; the rows are read back from the item's folder.
local buffer = require("@znile/engine/buffer")
local costrow = require("@znile/engine/costrow")
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local ledger = require("@znile/engine/ledger")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local reviewrec = require("@znile/engine/reviewrec")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ROOT = ".trackers/pickman"
local RAFT = "R0010"
local A, B = "c0010", "c0020"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

-- f0459: an agy session's model is read from its transcript.jsonl: a conversation under .cache whose last finished model
-- step names `model` (no transcript when nil). The environment names agy by its conversation.
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local CONV = "f0459-review-record"
local function agyOn(model: string?): { [string]: string }
	local dir = `{HERE}/.cache/f0459-review-record-agy/{model or "none"}`
	local logs = `{dir}/brain/{CONV}/.system_generated/logs`
	process.exec("rm", { "-rf", dir })
	fs.writeDir(logs)
	if model ~= nil then
		fs.writeFile(
			`{logs}/transcript.jsonl`,
			`\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-28T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
		)
	end
	return { ANTIGRAVITY_APP_DATA_DIR = dir, ANTIGRAVITY_CONVERSATION_ID = CONV }
end

-- agy's lineup and every activity, which a commit's guard resolves (f0459): code at normal is light, Hydrogen at high
local AGY_MODELS = [[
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

local function note(writer: string): string
	return `(same-model: reviewed on {writer}'s model, which wrote the text)`
end

local function row(phase: string, model: string): ledger.Row
	return {
		when = "2026-11-21 10:00",
		subject = phase,
		added = 0,
		removed = 0,
		minutes = 0,
		how = "explicit",
		phase = phase,
		tokens = 10,
		model = model,
	}
end

local function issue(id: string, raft: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {id}\nslug: {id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n\n### Touched modules\n- \`notes/{id}\`\n\n### Notes\nx\n`
end

-- every spend row in a folder (the ledger and the measured rows), with its phase and subject
local function rowsIn(dir: string): { ledger.Row }
	local out: { ledger.Row } = {}
	if fs.isFile(`{dir}/spend.md`) then
		local parsed = ledger.parse(fs.readFile(`{dir}/spend.md`))
		if parsed then
			for _, r in parsed.rows do
				table.insert(out, r)
			end
		end
	end
	local folder = `{dir}/spend.d`
	if fs.isDir(folder) then
		for _, name in fs.readDir(folder) do
			if string.sub(name, -4) == ".tsv" then
				local parsed = buffer.parseTsv(fs.readFile(`{folder}/{name}`))
				if parsed then
					for _, r in parsed do
						table.insert(out, r)
					end
				end
			end
		end
	end
	return out
end

local function subjectsOf(rows: { ledger.Row }, phase: string): { string }
	local out: { string } = {}
	for _, r in rows do
		if r.phase == phase then
			table.insert(out, r.subject)
		end
	end
	return out
end

return t.spec("f0421: a review on the writer's own model is recorded as such", function(it)
	it("reviewrec names the writer a review's model matches, and none for another model", function()
		local writers = { "claude-sonnet-5-5-medium", "claude-opus-5-5-high" }
		t.expect(reviewrec.matched("claude-opus-5-5-xhigh", writers)).toBe("claude-opus-5-5-high")
		t.expect(reviewrec.matched("claude-haiku-5-5-low", writers)).toBe(nil)
		t.expect(reviewrec.matched("claude-opus-5-5-high", {})).toBe(nil)
		t.expect(reviewrec.note("claude-opus-5-5-high")).toBe(note("claude-opus-5-5-high"))
	end)

	it(
		"./zn commit --phase code-review on a writer's model records the note on the row, and on another model does not",
		function()
			local seed: { [string]: string } = {
				[`{ROOT}/rafts/active/{RAFT}/{RAFT}.md`] = `---\nid: {RAFT}\ntype: chore\ntitle: Rec\nslug: rec\nsingle: false\nissues: [{A}, {B}]\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# {RAFT}\n`,
				[`{ROOT}/rafts/active/{RAFT}/check.sh`] = CHECK,
				[`{ROOT}/issues/active/{A}/{A}.md`] = issue(A, RAFT),
				[`{ROOT}/issues/active/{A}/check.sh`] = CHECK,
				[`{ROOT}/issues/active/{A}/spend.md`] = ledger.append(
					nil,
					A,
					A,
					row("build", "claude-opus-5-5-high")
				),
				[`{ROOT}/issues/active/{B}/{B}.md`] = issue(B, RAFT),
				[`{ROOT}/issues/active/{B}/check.sh`] = CHECK,
			}
			local f = trackerfix.new("review-record-commit", seed)
			fixture.git(f.main, { "checkout", "-q", "-b", `{RAFT}/1/{B}` })
			local function review(model: string, n: number): { string }
				fs.writeDir(`{f.main}/notes/{B}`)
				fs.writeFile(`{f.main}/notes/{B}/r{n}.txt`, "1\n2\n3\n")
				local r = fixture.exec(
					f.main,
					"./zn",
					{ "commit", "-m", `review {n}`, "--phase", "code-review", "--model", model }
				)
				if not r.ok then
					error(`commit failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				local all = rowsIn(`{f.main}/{ROOT}/issues/active/{A}`)
				for _, x in rowsIn(`{f.main}/{ROOT}/issues/active/{B}`) do
					table.insert(all, x)
				end
				local out: { string } = {}
				for _, s in subjectsOf(all, "code-review") do
					if has(s, `review {n}`) then
						table.insert(out, s)
					end
				end
				return out
			end
			local same = review("claude-opus-5-5-xhigh", 1) -- the writer's model at another effort: the same model
			t.expect(#same > 0).toBe(true)
			t.expect(has(same[1], note("claude-opus-5-5-high"))).toBe(true)
			local other = review("claude-sonnet-5-5-medium", 2)
			t.expect(#other > 0).toBe(true)
			t.expect(has(other[1], "same-model")).toBe(false)
		end
	)

	it(
		"f0421 slice 3, f0459: ./zn commit marks a row (declared) only when the engine neither read nor started its model",
		function()
			local seed: { [string]: string } = {
				[".models.toml"] = AGY_MODELS,
				[`{ROOT}/rafts/active/{RAFT}/{RAFT}.md`] = `---\nid: {RAFT}\ntype: chore\ntitle: Rec\nslug: rec\nsingle: false\nissues: [{A}]\ndesign: ready\ncreated: 2026-11-10\nstatus: prepared-quiet-copper-falcon\n---\n\n# {RAFT}\n`,
				[`{ROOT}/rafts/active/{RAFT}/check.sh`] = CHECK,
				[`{ROOT}/issues/active/{A}/{A}.md`] = issue(A, RAFT),
				[`{ROOT}/issues/active/{A}/check.sh`] = CHECK,
			}
			local f = trackerfix.new("review-record-declared", seed)
			fixture.git(f.main, { "checkout", "-q", "-b", `{RAFT}/1/{A}` })
			local function commit(n: number, model: string, env: { [string]: string }): string
				fs.writeDir(`{f.main}/notes/{A}`)
				fs.writeFile(`{f.main}/notes/{A}/d{n}.txt`, "1\n2\n")
				local r = fixture.exec(
					f.main,
					"./zn",
					{ "commit", "-m", `layer {n}`, "--phase", "build", "--model", model },
					{ env = env }
				)
				if not r.ok then
					error(`commit failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				for _, s in subjectsOf(rowsIn(`{f.main}/{ROOT}/issues/active/{A}`), "build") do
					if has(s, `layer {n}`) then
						return s
					end
				end
				return ""
			end
			-- an agy session's model is read from its transcript: on the model its layer's code needs, the row is bare
			local read = commit(1, "gemini-4-hydrogen-high", agyOn("gemini-4-hydrogen-high"))
			t.expect(has(read, "layer 1")).toBe(true)
			t.expect(has(read, "declared")).toBe(false)
			-- an agy session whose transcript cannot be read is refused by the model guard, and nothing is recorded
			local refused = fixture.exec(
				f.main,
				"./zn",
				{ "commit", "-m", "layer 2", "--phase", "build", "--model", "gemini-4-hydrogen-high" },
				{ env = agyOn(nil) }
			)
			t.expect(refused.code).toBe(1)
			t.expect(has(refused.stderr, "commit: agy runs more than one model")).toBe(true)
			t.expect(has(refused.stderr, "agy's transcript.jsonl cannot be read")).toBe(true)
			for _, s in subjectsOf(rowsIn(`{f.main}/{ROOT}/issues/active/{A}`), "build") do
				t.expect(has(s, "layer 2")).toBe(false)
			end
			-- a kimi session names no model the engine reads: its row is declared
			local kimi = commit(2, "kimi-code-k3.1-pro", { ZN_CLI = "kimi" })
			t.expect(has(kimi, "(declared)")).toBe(true)
			-- final-review-001 F1: a --model that is not the transcript's is recorded, and the row says what the transcript names
			local typed = commit(5, "gemini-4-carbon-high", agyOn("gemini-4-hydrogen-high"))
			t.expect(has(typed, "layer 5")).toBe(true)
			t.expect(has(typed, "(agy's transcript names gemini-4-hydrogen-high)")).toBe(true)
			t.expect(has(typed, "declared")).toBe(false)
			-- the same flag from a claude session started from that agy shell (ZN_CLI) reads no transcript
			local claudeEnv = agyOn("gemini-4-hydrogen-high")
			claudeEnv.ZN_CLI = "claude"
			t.expect(has(commit(6, "claude-opus-5-5-high", claudeEnv), "transcript")).toBe(false)
			-- a review's file is the dispatched reviewer's: its --model is the dispatcher's record, and no transcript note
			fs.writeFile(
				`{f.main}/{ROOT}/rafts/active/{RAFT}/final-review-001.md`,
				"# Review 001\n\nVerdict: approve\n"
			)
			local bufPath = costrow.bufferFile(f.main)
			fs.writeDir(`{f.main}/.cache`)
			local held = if fs.isFile(bufPath) then fs.readFile(bufPath) else ""
			fs.writeFile(bufPath, held .. buffer.render({
				ms = 1,
				kind = "row",
				phase = "code-review",
				subject = "final-review-001",
				tokens = 10,
				model = "claude-opus-5-5",
				id = RAFT,
				branch = "x",
				head = "y",
			} :: any) .. "\n")
			local filed = fixture.exec(f.main, "./zn", {
				"commit",
				"-m",
				`{RAFT}: final-review-001`,
				"--phase",
				"code-review",
				"--model",
				"claude-opus-5-5",
			}, { env = agyOn("gemini-4-hydrogen-high") })
			if not filed.ok then
				error(`review commit failed ({filed.code}): {filed.stderr}{filed.stdout}`)
			end
			local subjects = subjectsOf(rowsIn(`{f.main}/{ROOT}/rafts/active/{RAFT}`), "code-review")
			for _, sub in subjectsOf(rowsIn(`{f.main}/{ROOT}/issues/active/{A}`), "code-review") do
				table.insert(subjects, sub)
			end
			local found = false
			for _, sub in subjects do
				if has(sub, "final-review-001") then
					found = true
					t.expect(has(sub, "transcript")).toBe(false)
				end
			end
			t.expect(found).toBe(true)
			-- an agent session names no model, and the engine reads none: its row is declared
			local agent = commit(3, "claude-opus-5-5-high", { ZN_CLI = "agent" })
			t.expect(has(agent, "(declared)")).toBe(true)
			-- a claude row is never marked
			local claude = commit(4, "claude-opus-5-5-high", { ZN_CLI = "claude" })
			t.expect(has(claude, "declared")).toBe(false)
		end
	)

	it(
		"review-005 F4, f0459: ./zn spend marks a kimi session's row (declared), and an agy session's not",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				[`{ROOT}/issues/c0030/c0030.md`] = trackerfix.stub(
					"c0030",
					"thirty",
					"prepared-quiet-copper-falcon"
				),
			}
			local f = trackerfix.new("review-record-spend-declared", seed)
			local wt = trackerfix.trOk(f, f.main, { "worktree", "spend-declared" })
			trackerfix.trOk(f, wt, { "sync" })
			local function spent(n: number, env: { [string]: string }): string
				local r = trackerfix.tr(f, wt, {
					"spend",
					"c0030",
					"--phase",
					"prep",
					"--model",
					"gemini-4-neon-high",
					"--note",
					`round {n}`,
				}, env)
				if not r.ok then
					error(`spend failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				for _, s in subjectsOf(rowsIn(`{wt}/{ROOT}/issues/c0030`), "prep") do
					if has(s, `round {n}`) then
						return s
					end
				end
				return ""
			end
			t.expect(has(spent(1, { ZN_CLI = "kimi" }), "(declared)")).toBe(true)
			t.expect(has(spent(2, { ZN_CLI = "claude" }), "declared")).toBe(false)
			-- agy's model is read from its transcript (models.SESSION_READ), so its row is never declared
			t.expect(has(spent(3, agyOn("gemini-4-neon-high")), "declared")).toBe(false)
		end
	)

	it(
		"f0459 final-review-001 F1: ./zn spend from an agy session reads the span's model and tokens from its transcript",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				[`{ROOT}/issues/c0030/c0030.md`] = trackerfix.stub(
					"c0030",
					"thirty",
					"prepared-quiet-copper-falcon"
				),
			}
			local f = trackerfix.new("review-record-spend-agy", seed)
			local wt = trackerfix.trOk(f, f.main, { "worktree", "spend-agy" })
			trackerfix.trOk(f, wt, { "sync" })
			local function stepAt(at: string, model: string, inn: number, out: number): string
				return `\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"{at}","model":"{model}","input_tokens":{inn},"output_tokens":{out},"cache_read_tokens":99}`
			end
			-- the begin's second, read back from the measure buffer `--begin` appended
			local function began(env: { [string]: string }): number
				local r = trackerfix.tr(f, wt, { "spend", "c0030", "--phase", "prep", "--begin" }, env)
				if not r.ok then
					error(`spend --begin failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				local sec = 0
				for _, line in buffer.parse(fs.readFile(costrow.bufferFile(wt))) do
					if line.kind == "begin" then
						sec = math.floor(line.ms / 1000)
					end
				end
				return sec
			end
			local function spentRow(n: number, env: { [string]: string }): ledger.Row
				local r = trackerfix.tr(f, wt, {
					"spend",
					"c0030",
					"--phase",
					"prep",
					"--model",
					"gemini-4-neon-high",
					"--note",
					`round {n}`,
				}, env)
				if not r.ok then
					error(`spend failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				for _, one in rowsIn(`{wt}/{ROOT}/issues/c0030`) do
					if one.phase == "prep" and has(one.subject, `round {n}`) then
						return one
					end
				end
				error(`no row for round {n}`)
			end
			local function iso(sec: number): string
				return os.date("!%Y-%m-%dT%H:%M:%SZ", sec) :: string
			end
			local env = agyOn("gemini-4-hydrogen-high")
			local logs = `{env.ANTIGRAVITY_APP_DATA_DIR}/brain/{CONV}/.system_generated/logs`
			-- a step stamped in the span's first second counts; one stamped a second before it does not
			local sec = began(env)
			fs.writeFile(`{logs}/transcript.jsonl`, table.concat({
				stepAt(iso(sec - 1), "gemini-4-carbon-high", 100000, 9000),
				stepAt(iso(sec), "gemini-4-argon-high", 5000, 700),
			}, "\n") .. "\n")
			local read = spentRow(1, env)
			t.expect(read.model).toBe("gemini-4-argon-high")
			t.expect(read.tokens).toBe(5700)
			t.expect(has(read.subject, "agy tokens=5700 in=5000 out=700")).toBe(true)
			t.expect(has(read.subject, "declared")).toBe(false)
			-- a span with no finished step takes the transcript's live model, unmarked
			fs.writeFile(
				`{logs}/transcript.jsonl`,
				stepAt("2026-01-01T00:00:00Z", "gemini-4-hydrogen-xhigh", 10, 2) .. "\n"
			)
			began(env)
			local live = spentRow(2, env)
			t.expect(live.model).toBe("gemini-4-hydrogen-xhigh")
			t.expect(has(live.subject, "declared")).toBe(false)
			-- a transcript that cannot be read leaves the typed model, marked
			local none = agyOn(nil)
			began(none)
			local unread = spentRow(3, none)
			t.expect(unread.model).toBe("gemini-4-neon-high")
			t.expect(has(unread.subject, "(declared)")).toBe(true)
			-- a claude session started from an agy shell (ZN_CLI) reads no agy part
			local claudeEnv = agyOn("gemini-4-argon-high")
			claudeEnv.ZN_CLI = "claude"
			began(claudeEnv)
			local claude = spentRow(4, claudeEnv)
			t.expect(has(claude.subject, "agy")).toBe(false)
			t.expect(claude.model).toBe("gemini-4-neon-high")
		end
	)

	it(
		"./zn spend --phase design-review records the note on the row when the reviewer's model wrote the design",
		function()
			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				[`{ROOT}/issues/c0030/c0030.md`] = trackerfix.stub(
					"c0030",
					"thirty",
					"prepared-quiet-copper-falcon"
				),
				[`{ROOT}/issues/c0030/spend.md`] = ledger.append(
					nil,
					"c0030",
					"c0030",
					row("prep", "claude-opus-5-5-high")
				),
			}
			local f = trackerfix.new("review-record-spend", seed)
			local wt = trackerfix.trOk(f, f.main, { "worktree", "spend-run" })
			trackerfix.trOk(f, wt, { "sync" })
			local function spent(model: string, n: number): { string }
				local r = trackerfix.tr(
					f,
					wt,
					{ "spend", "c0030", "--phase", "design-review", "--model", model, "--note", `round {n}` },
					nil
				)
				if not r.ok then
					error(`spend failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				local out: { string } = {}
				for _, s in subjectsOf(rowsIn(`{wt}/{ROOT}/issues/c0030`), "design-review") do
					if has(s, `round {n}`) then
						table.insert(out, s)
					end
				end
				return out
			end
			local same = spent("claude-opus-5-5-high", 1)
			t.expect(#same > 0).toBe(true)
			t.expect(has(same[1], note("claude-opus-5-5-high"))).toBe(true)
			local other = spent("claude-sonnet-5-5-medium", 2)
			t.expect(#other > 0).toBe(true)
			t.expect(has(other[1], "same-model")).toBe(false)
		end
	)

	it(
		"a dispatched review (a real run, not --dry-run) on the writer's model records the note with the writer that matched",
		function()
			local rootRaw = fs.readFile(`{TOP}/.models.toml`)
			local rootLayers = { models.parse(rootRaw, ".models.toml") }
			models.config(rootLayers)
			local reviewSpec =
				models.resolveActivity(rootLayers, "claude", "design-review", "normal") :: models.Spec
			local reviewId = models.id(reviewSpec)
			local codeSpec = models.resolveActivity(rootLayers, "claude", "code", "normal") :: models.Spec
			local otherId = if not models.sameModel(reviewSpec.model, codeSpec.model)
				then models.id(codeSpec)
				else "claude-other-0-0-low"

			local h = fakecli.new("review-record-dispatch", {
				[".models.toml"] = rootRaw,
				[`{ROOT}/issues/c0030/c0030.md`] = trackerfix.stub(
					"c0030",
					"thirty",
					"prepared-quiet-copper-falcon"
				),
			})
			local twice = ledger.append(nil, "c0030", "c0030", row("prep", otherId))
			twice = ledger.append(twice, "c0030", "c0030", row("prep", reviewId))
			fakecli.advanceMain(h, { [`{ROOT}/issues/c0030/spend.md`] = twice })
			local wt = `{h.f.main}/.worktree/author`
			fixture.git(h.f.main, { "fetch", "-q", "origin", "main" })
			fixture.git(h.f.main, { "worktree", "add", "-q", "-b", "author", wt, "origin/main" })
			local phys = fixture.physical(wt) :: string
			fakecli.mode(h, "claude.zz-review", "script")
			fs.writeFile(
				`{h.fakes}/script.sh`,
				"printf '# Review\\n\\nInputs: x\\n\\nVerdict: approve\\n' > \"$ZN_DISPATCH_DIR/review.md\"\n"
			)
			local r = fixture.exec(phys, "bash", {
				"scripts/tracker.sh",
				"dispatch",
				"zz-review",
				"c0030",
				"--mode",
				"design",
				"--cli",
				"claude",
			}, {
				env = {
					FAKE_DIR = h.fakes,
					PATH = `{h.bin}:{process.env.PATH}`,
					ZN_AGENT_TOKEN_FILE = h.token,
					GH_TOKEN = "the-users-token",
				},
			})
			if not r.ok then
				error(r.stdout .. r.stderr)
			end
			-- the design review resolves to reviewId at normal: the writer that matched is the reviewId row, not the first
			local notes: { string } = {}
			for _, p in fakecli.state(h, "c0030").pending do
				table.insert(notes, p.note)
			end
			for _, x in (fakecli.rows(h, "c0030") or {}) :: { ledger.Row } do
				table.insert(notes, x.subject)
			end
			t.expect(#notes > 0).toBe(true)
			local named = false
			for _, n in notes do
				named = named or has(n, note(reviewId))
				t.expect(has(n, `{otherId}'s model`)).toBe(false)
			end
			t.expect(named).toBe(true)
		end
	)
end)
