--!strict
-- c0466 executor CLI fixture specs: every caller wiring and end-to-end flow for automatic spend rows and preflight.
-- Reuses @tests/lib/fakecli and @tests/lib/trackerfix under .cache/c0466-autospend-cli.
local buffer = require("@znile/engine/buffer")
local costrow = require("@znile/engine/costrow")
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local ledger = require("@znile/engine/ledger")
local preflight = require("@znile/engine/preflight")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local R = "req" .. "uire"

local MODELS = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = []

[roles.design-challenge]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "xhigh"
fallbacks = []

[roles.final-review]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "xhigh"
fallbacks = []

[roles.raft]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "xhigh"
fallbacks = []
]]

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function issueDoc(id: string, status: string, design: string, extraFront: string?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id}`,
		`slug: {id}`,
		extraFront or "raft: ",
		"depends_on: []",
		"emergent: false",
		`design: {design}`,
		"created: 2026-01-01",
		`status: {status}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Problem",
		"- one",
		"",
		"## Solution",
		"- two",
		"",
		"## Acceptance criteria",
		"- AC1: ok",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
	}, "\n")
end

local function raftDoc(id: string, members: string, status: string, design: string, grouped: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {id}`,
		`slug: {id}`,
		`issues: [{members}]`,
		`grouped: {grouped}`,
		`design: {design}`,
		"created: 2026-01-01",
		`status: {status}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Theme",
		"demo",
		"",
		"## Order & dependencies",
		members,
		"",
	}, "\n")
end

local function localRows(dir: string): { ledger.Row }
	return costrow.readMeasured(dir)
end

local function countRows(rows: { ledger.Row }, phase: string, prefix: string): number
	local n = 0
	for _, r in rows do
		if
			r.phase == phase
			and (
				prefix == ""
				or r.subject == prefix
				or string.sub(r.subject, 1, #prefix + 1) == prefix .. " "
			)
		then
			n += 1
		end
	end
	return n
end

local function findRows(rows: { ledger.Row }, phase: string, prefix: string): { ledger.Row }
	local out: { ledger.Row } = {}
	for _, r in rows do
		if
			r.phase == phase
			and (
				prefix == ""
				or r.subject == prefix
				or string.sub(r.subject, 1, #prefix + 1) == prefix .. " "
			)
		then
			table.insert(out, r)
		end
	end
	return out
end

local function znIn(
	h: fakecli.Harness,
	cwd: string,
	args: { string },
	extraEnv: { [string]: string }?
): fixture.Result
	local argv = { "scripts/tracker.sh" }
	for _, a in args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = {
		FAKE_DIR = h.fakes,
		PATH = `{h.bin}:{process.env.PATH}`,
		ZN_AGENT_TOKEN_FILE = h.token,
		GH_TOKEN = "the-users-token",
		ZN_CLI = "claude",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	return fixture.exec(cwd, "bash", argv, { env = env })
end

local function addWorktree(h: fakecli.Harness, name: string): string
	local wt = `{h.f.main}/.worktree/{name}`
	fixture.git(h.f.main, { "fetch", "-q", "origin", "main" })
	fixture.git(h.f.main, { "worktree", "add", "-q", "-b", name, wt, "origin/main" })
	return fixture.physical(wt) :: string
end

local function mustOk(r: fixture.Result, label: string): fixture.Result
	if not r.ok then
		error(`{label} failed ({r.code}): {r.stdout}\n{r.stderr}`, 2)
	end
	return r
end

local CHECK_OK =
	'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'

return t.spec("c0466 autospend and preflight CLI", function(it)
	it("dispatched stand-alone review writes filed.log; model design-answer writes no row", function()
		local h = fakecli.new("c0466-autospend-cli-standalone", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "reviewed"),
		})
		local wt = addWorktree(h, "prep-c0010")
		fakecli.clear(h)
		fakecli.mode(h, "claude.zz-review", "script")
		fs.writeFile(
			`{h.fakes}/script.sh`,
			'printf "# Review 001\\n\\nVerdict: approve\\n" > "$ZN_DISPATCH_DIR/review.md"\n'
		)
		mustOk(znIn(h, wt, { "dispatch", "zz-review", "c0010", "--mode", "design" }), "dispatch zz-review")
		local filedPath = `{h.f.main}/.cache/dispatch/c0010/filed.log`
		t.expect(fs.isFile(filedPath)).toBe(true)
		t.expect(has(fs.readFile(filedPath), "design-review-001.md")).toBe(true)
		mustOk(znIn(h, wt, { "model", "design-answer", "--for", "c0010" }), "model design-answer")
		local rows = localRows(`{wt}/.trackers/pickman/issues/c0010`)
		t.expect(countRows(rows, "design-review", "design-review-001")).toBe(0)
	end)

	it(
		"dispatched nested review for a member writes filed.log only under that item id, never step folder or raft id; model writes no row",
		function()
			local h = fakecli.new("c0466-autospend-cli-nested", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc(
					"c0010",
					"preparing-a-b-c",
					"reviewed",
					"raft: R0158"
				),
				[".trackers/pickman/rafts/R0158/R0158.md"] = raftDoc(
					"R0158",
					"c0010",
					"preparing-a-b-c",
					"draft",
					"[]"
				),
			})
			local wt = addWorktree(h, "prep-c0010")
			local parent = `{h.f.main}/.cache/dispatch/R0158`
			fs.writeDir(parent)
			fakecli.clear(h)
			fakecli.mode(h, "claude.zz-review", "script")
			fs.writeFile(
				`{h.fakes}/script.sh`,
				'printf "# Review 001\\n\\nVerdict: approve\\n" > "$ZN_DISPATCH_DIR/review.md"\n'
			)
			mustOk(
				znIn(
					h,
					wt,
					{ "dispatch", "zz-review", "c0010", "--mode", "design" },
					{ ZN_DISPATCH_DIR = parent }
				),
				"nested dispatch zz-review"
			)
			local nested = `{parent}/zz-review-design-c0010-1`
			t.expect(fs.isFile(`{h.f.main}/.cache/dispatch/c0010/filed.log`)).toBe(true)
			t.expect(has(fs.readFile(`{h.f.main}/.cache/dispatch/c0010/filed.log`), "design-review-001.md"))
				.toBe(true)
			t.expect(fs.isFile(`{nested}/filed.log`)).toBe(false)
			t.expect(fs.isFile(`{parent}/filed.log`)).toBe(false)
			mustOk(znIn(h, wt, { "model", "design-answer", "--for", "c0010" }), "model design-answer")
			local rows = localRows(`{wt}/.trackers/pickman/issues/c0010`)
			t.expect(countRows(rows, "design-review", "design-review-001")).toBe(0)
		end
	)

	it("status prepared with design-review-001 and -002 in filed.log writes no design-review row", function()
		local h = fakecli.new("c0466-autospend-cli-filed2", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
			[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
			[".trackers/pickman/issues/c0010/design-review-001.md"] = "# R1\n\n### F1 [medium] m\n\nVerdict: changes\n",
			[".trackers/pickman/issues/c0010/design-refute-001.md"] = "- F1: fixed: x; consequences: none\n",
			[".trackers/pickman/issues/c0010/design-review-002.md"] = "# R2\n\nVerdict: approve\n",
		})
		local wt = addWorktree(h, "prep-c0010")
		local d = `{h.f.main}/.cache/dispatch/c0010`
		fs.writeDir(d)
		fs.writeFile(
			`{d}/filed.log`,
			"dispatch: the review is .trackers/pickman/issues/c0010/design-review-001.md\n"
				.. "dispatch: the review is .trackers/pickman/issues/c0010/design-review-002.md\n"
		)
		mustOk(znIn(h, wt, { "status", "c0010", "prepared" }), "status prepared")
		local rows = localRows(`{wt}/.trackers/pickman/issues/c0010`)
		t.expect(countRows(rows, "design-review", "design-review-001")).toBe(0)
		t.expect(countRows(rows, "design-review", "design-review-002")).toBe(0)
	end)

	it(
		"a piece, then a typed spend, then status prepared gives one prep row and drops pieces from the buffer",
		function()
			local h = fakecli.new("c0466-autospend-cli-piece-typed", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
				[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
			})
			local wt = addWorktree(h, "prep-c0010")
			fs.writeDir(`{wt}/.cache`)
			fs.writeFile(
				costrow.bufferFile(wt),
				buffer.renderLines({
					{
						ms = 1000,
						kind = "piece",
						phase = "prep",
						subject = "30",
						id = "c0010",
						branch = "prep-c0010",
						head = "h",
					},
					{
						ms = 2000,
						kind = "piece",
						phase = "prep",
						subject = "10",
						id = "c0999",
						branch = "other",
						head = "h",
					},
				})
			)
			mustOk(znIn(h, wt, { "spend", "c0010", "--phase", "prep" }), "typed spend prep")
			mustOk(znIn(h, wt, { "status", "c0010", "prepared" }), "status prepared")
			local rows = localRows(`{wt}/.trackers/pickman/issues/c0010`)
			t.expect(countRows(rows, "prep", "")).toBe(1)
			local remaining = buffer.parse(fs.readFile(costrow.bufferFile(wt)))
			local c0010Pieces, c0999Pieces = 0, 0
			for _, l in remaining do
				if l.kind == "piece" and l.id == "c0010" then
					c0010Pieces += 1
				elseif l.kind == "piece" and l.id == "c0999" then
					c0999Pieces += 1
				end
			end
			t.expect(c0010Pieces).toBe(0)
			t.expect(c0999Pieces).toBe(1)
		end
	)

	it("pieces fold into one prep row and are dropped when prepared runs without typed spend", function()
		local h = fakecli.new("c0466-autospend-cli-piece-fold", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
			[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
		})
		local wt = addWorktree(h, "prep-c0010")
		fs.writeDir(`{wt}/.cache`)
		fs.writeFile(
			costrow.bufferFile(wt),
			buffer.renderLines({
				{
					ms = 1000,
					kind = "piece",
					phase = "prep",
					subject = "30",
					tokens = 30,
					id = "c0010",
					branch = "prep-c0010",
					head = "h",
				},
				{
					ms = 2000,
					kind = "piece",
					phase = "prep",
					subject = "12",
					tokens = 12,
					id = "c0010",
					branch = "prep-c0010",
					head = "h",
				},
			})
		)
		mustOk(znIn(h, wt, { "status", "c0010", "prepared" }), "status prepared")
		local rows = findRows(localRows(`{wt}/.trackers/pickman/issues/c0010`), "prep", "")
		t.expect(#rows).toBe(1)
		t.expect(rows[1].tokens).toBe(42)
		local bufAfter: { buffer.Line } = if fs.isFile(costrow.bufferFile(wt))
			then buffer.parse(fs.readFile(costrow.bufferFile(wt)))
			else {}
		for _, l in bufAfter do
			t.expect(l.kind == "piece" and l.id == "c0010").toBe(false)
		end
	end)

	it("settling round 2 with no refute gets its design-review-002 row at status prepared", function()
		local h = fakecli.new("c0466-autospend-cli-settling", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
			[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
			[".trackers/pickman/issues/c0010/design-review-001.md"] = "# R1\n\n### F1 [medium] m\n\nVerdict: changes\n",
			[".trackers/pickman/issues/c0010/design-refute-001.md"] = "- F1: fixed: x; consequences: none\n",
			[".trackers/pickman/issues/c0010/design-review-002.md"] = "# R2\n\nVerdict: approve\n",
		})
		local wt = addWorktree(h, "prep-c0010")
		mustOk(
			znIn(h, wt, { "spend", "c0010", "--phase", "design-review", "--note", "design-review-001" }),
			"typed r1"
		)
		mustOk(
			znIn(h, wt, { "spend", "c0010", "--phase", "design-review", "--note", "design-refute-001" }),
			"typed rf1"
		)
		mustOk(znIn(h, wt, { "status", "c0010", "prepared" }), "status prepared")
		local rows = localRows(`{wt}/.trackers/pickman/issues/c0010`)
		t.expect(countRows(rows, "design-review", "design-review-001")).toBe(1)
		t.expect(countRows(rows, "design-review", "design-review-002")).toBe(1)
	end)

	it("ZN_DISPATCH=1 with an uncommitted 6-line acceptance spec gives added = 6 and no tokens", function()
		local h = fakecli.new("c0466-autospend-cli-dispatch-lines", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
			[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
		})
		local wt = addWorktree(h, "prep-c0010")
		fs.writeDir(`{wt}/.trackers/pickman/issues/c0010/acceptance`)
		fs.writeFile(`{wt}/.trackers/pickman/issues/c0010/acceptance/a.spec.luau`, "1\n2\n3\n4\n5\n6\n")
		mustOk(
			znIn(h, wt, { "status", "c0010", "prepared" }, { ZN_DISPATCH = "1" }),
			"status prepared dispatch"
		)
		local rows = findRows(localRows(`{wt}/.trackers/pickman/issues/c0010`), "prep", "")
		t.expect(#rows).toBe(1)
		t.expect(rows[1].added).toBe(6)
		t.expect(rows[1].tokens).toBe(nil)
		t.expect(has(rows[1].subject, "measure in dispatch row")).toBe(true)
	end)

	it("an uncommitted 6-line acceptance spec outside dispatch gives added = 6 on the prep row", function()
		local h = fakecli.new("c0466-autospend-cli-prep-lines", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
			[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
		})
		local wt = addWorktree(h, "prep-c0010")
		fs.writeDir(`{wt}/.trackers/pickman/issues/c0010/acceptance`)
		fs.writeFile(`{wt}/.trackers/pickman/issues/c0010/acceptance/a.spec.luau`, "1\n2\n3\n4\n5\n6\n")
		mustOk(znIn(h, wt, { "status", "c0010", "prepared" }), "status prepared")
		local rows = findRows(localRows(`{wt}/.trackers/pickman/issues/c0010`), "prep", "")
		t.expect(#rows).toBe(1)
		t.expect(rows[1].added).toBe(6)
	end)

	it(
		"two-member raft through raft-review, design-answer and status prepared gives prefixed rows with measure on lowest id",
		function()
			local h = fakecli.new("c0466-autospend-cli-raft", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/c0030/c0030.md"] = issueDoc(
					"c0030",
					"prepared-a-b-c",
					"ready",
					"raft: "
				),
				[".trackers/pickman/issues/c0040/c0040.md"] = issueDoc(
					"c0040",
					"prepared-a-b-c",
					"ready",
					"raft: "
				),
			})
			local wt = addWorktree(h, "raft-r0010")
			mustOk(
				znIn(h, wt, { "new", "raft", "chore", "demo", "c0030", "c0040", "--project", "pickman" }),
				"new raft"
			)
			local raftDocPath = `{wt}/.trackers/pickman/rafts/R0010/R0010.md`
			local rawRaft = fs.readFile(raftDocPath)
			local groupedVal = string.match(rawRaft, "grouped: (%b[])") or "[]"
			local readyRaft = string.gsub(rawRaft, "design: draft", "design: ready")
			readyRaft = string.gsub(readyRaft, "## Theme\n<!%-%-.-%-%->", "## Theme\ndemo")
			readyRaft = string.gsub(
				readyRaft,
				"## Order & dependencies\n<!%-%-.-%-%->",
				"## Order & dependencies\nc0030, c0040"
			)
			fs.writeFile(raftDocPath, readyRaft)
			local kimiRoot = `{h.f.base}/kimi`
			local wireDir = `{kimiRoot}/ws/s1/agents/main`
			fs.writeDir(wireDir)
			fs.writeFile(`{kimiRoot}/ws/s1/state.json`, `\{"cwd":"{wt}"\}`)
			fs.writeFile(`{wireDir}/wire.jsonl`, '{"type":"usage.record","inputOther":100,"output":0}\n')
			mustOk(
				znIn(
					h,
					wt,
					{ "model", "raft-review", "--for", "R0010" },
					{ PICKMAN_KIMI_SESSIONS = kimiRoot }
				),
				"raft-review"
			)
			fs.writeFile(
				`{wt}/.trackers/pickman/rafts/R0010/design-review-001.md`,
				`# Review\n\nGrouped: {groupedVal}\n\n### F1 [medium] m\n\nVerdict: changes\n`
			)
			fs.writeFile(
				`{wireDir}/wire.jsonl`,
				'{"type":"usage.record","inputOther":100,"output":0}\n{"type":"usage.record","inputOther":60,"output":0}\n'
			)
			mustOk(
				znIn(
					h,
					wt,
					{ "model", "design-answer", "--for", "R0010" },
					{ PICKMAN_KIMI_SESSIONS = kimiRoot }
				),
				"design-answer"
			)
			fs.writeFile(
				`{wt}/.trackers/pickman/rafts/R0010/design-refute-001.md`,
				"- F1: fixed: x; consequences: none\n"
			)
			fs.writeFile(
				`{wireDir}/wire.jsonl`,
				'{"type":"usage.record","inputOther":100,"output":0}\n{"type":"usage.record","inputOther":60,"output":0}\n{"type":"usage.record","inputOther":25,"output":0}\n'
			)
			mustOk(
				znIn(h, wt, { "status", "R0010", "prepared" }, { PICKMAN_KIMI_SESSIONS = kimiRoot }),
				"status R0010 prepared"
			)
			local r30 = localRows(`{wt}/.trackers/pickman/issues/c0030`)
			local r40 = localRows(`{wt}/.trackers/pickman/issues/c0040`)
			local rev30 = findRows(r30, "design-review", "R0010 design-review-001")
			local rev40 = findRows(r40, "design-review", "R0010 design-review-001")
			local ref30 = findRows(r30, "design-review", "R0010 design-refute-001")
			local ref40 = findRows(r40, "design-review", "R0010 design-refute-001")
			t.expect(#rev30).toBe(1)
			t.expect(#rev40).toBe(1)
			t.expect(countRows(r30, "design-review", "")).toBe(2)
			t.expect(countRows(r40, "design-review", "")).toBe(2)
			t.expect(#ref30).toBe(1)
			t.expect(#ref40).toBe(1)
			t.expect(rev30[1].tokens).toBe(60)
			t.expect(rev40[1].tokens).toBe(nil)
			t.expect(ref30[1].tokens).toBe(25)
			t.expect(ref40[1].tokens).toBe(nil)
		end
	)

	it("a typed row then a trigger gives one row, and design-answer twice gives one row", function()
		local h = fakecli.new("c0466-autospend-cli-skip", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "reviewed"),
			[".trackers/pickman/issues/c0010/design-review-001.md"] = "# R1\n\n### F1 [medium] m\n\nVerdict: changes\n",
			[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "preparing-a-b-c", "reviewed"),
			[".trackers/pickman/issues/c0020/design-review-001.md"] = "# R1\n\n### F1 [medium] m\n\nVerdict: changes\n",
		})
		local wt = addWorktree(h, "prep-both")
		mustOk(
			znIn(h, wt, { "spend", "c0010", "--phase", "design-review", "--note", "design-review-001" }),
			"typed"
		)
		mustOk(znIn(h, wt, { "model", "design-answer", "--for", "c0010" }), "trigger after typed")
		t.expect(
			countRows(localRows(`{wt}/.trackers/pickman/issues/c0010`), "design-review", "design-review-001")
		)
			.toBe(1)
		mustOk(znIn(h, wt, { "model", "design-answer", "--for", "c0020" }), "first design-answer")
		mustOk(znIn(h, wt, { "model", "design-answer", "--for", "c0020" }), "second design-answer")
		t.expect(
			countRows(localRows(`{wt}/.trackers/pickman/issues/c0020`), "design-review", "design-review-001")
		)
			.toBe(1)
	end)

	it(
		"main checkout writes nothing and prints one line on stderr while stdout keeps the model line",
		function()
			local h = fakecli.new("c0466-autospend-cli-main", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc(
					"c0010",
					"preparing-a-b-c",
					"reviewed"
				),
				[".trackers/pickman/issues/c0010/design-review-001.md"] = "# R1\n\nVerdict: approve\n",
			})
			local r =
				mustOk(znIn(h, h.f.main, { "model", "design-answer", "--for", "c0010" }), "model in main")
			t.expect(has(r.stdout, "activity=design-answer")).toBe(true)
			t.expect(has(r.stderr, "spend: not recorded (main checkout")).toBe(true)
			t.expect(#localRows(`{h.f.main}/.trackers/pickman/issues/c0010`)).toBe(0)
		end
	)

	it(
		"finish with a failing static step prints finish: preflight static failed; not finished before any affected spec",
		function()
			local h = fakecli.new("c0466-autospend-cli-finish", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/active/c0010/c0010.md"] = issueDoc(
					"c0010",
					"active-a-b-c",
					"ready",
					"raft: R0010"
				),
				[".trackers/pickman/issues/active/c0010/check.sh"] = CHECK_OK,
				[".trackers/pickman/rafts/active/R0010/R0010.md"] = raftDoc(
					"R0010",
					"c0010",
					"active-a-b-c",
					"ready",
					"[]"
				),
				[".trackers/pickman/rafts/active/R0010/check.sh"] = CHECK_OK,
			})
			local wt = `{h.f.main}/.worktree/R0010`
			fixture.git(h.f.main, { "fetch", "-q", "origin", "main" })
			fixture.git(h.f.main, { "worktree", "add", "-q", "--detach", wt, "origin/main" })
			wt = fixture.physical(wt) :: string
			mustOk(znIn(h, wt, { "start", "R0010" }), "start")
			local logFile = `{h.f.base}/preflight-finish.log`
			fs.writeFile(
				`{wt}/z-nile/check.sh`,
				`#!/usr/bin/env bash\necho "check:$*" >> "{logFile}"\nexit 1\n`
			)
			process.exec("chmod", { "+x", `{wt}/z-nile/check.sh` })
			fs.writeFile(`{wt}/z-nile/engine/dummy_c0466.txt`, "change\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "wip" })
			local res = znIn(
				h,
				wt,
				{ "finish", "c0010" },
				{ PICKMAN_DONE_GATE = "1", PICKMAN_PREFLIGHT = "1" }
			)
			t.expect(res.ok).toBe(false)
			t.expect(has(res.stdout .. res.stderr, "finish: preflight static failed; not finished"))
				.toBe(true)
			t.expect(has(fs.readFile(logFile), "check:--static")).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/active/c0010/results.txt`)).toBe(false)
		end
	)

	it("land writes a capture row for each issue in the capture", function()
		local h = fakecli.new("c0466-autospend-cli-land", {
			[".models.toml"] = MODELS,
			[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "new-a-b-c", "draft"),
			[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "new-a-b-c", "draft"),
		})
		local wt = addWorktree(h, "capture-both")
		fs.writeFile(
			`{wt}/.trackers/pickman/issues/c0010/c0010.md`,
			issueDoc("c0010", "new-a-b-c", "draft") .. "\n- extra1\n"
		)
		fs.writeFile(
			`{wt}/.trackers/pickman/issues/c0020/c0020.md`,
			issueDoc("c0020", "new-a-b-c", "draft") .. "\n- extra2\n"
		)
		fixture.git(wt, { "add", "-A" })
		fixture.git(wt, { "commit", "-qm", "tracker: new c0010 c0020 demo" })
		mustOk(znIn(h, wt, { "land" }, { PICKMAN_LAND_GATE = "true" }), "land")
		fixture.git(h.f.main, { "pull", "-q", "origin", "main" })
		t.expect(countRows(localRows(`{h.f.main}/.trackers/pickman/issues/c0010`), "capture", "capture"))
			.toBe(1)
		t.expect(countRows(localRows(`{h.f.main}/.trackers/pickman/issues/c0020`), "capture", "capture"))
			.toBe(1)
	end)

	it(
		"F2: legacy spend.md rows prevent duplicate automatic capture, review, refute and prep rows",
		function()
			local legacyIssueSpend = table.concat({
				"# Spend: c0010 c0010",
				"",
				ledger.HEADER_MEASURED,
				"| 1 | 2026-01-01 00:00 | capture | 0 | 0 | 0.0 | measured | capture | 100 | claude-opus-5-5 | 1 | 1 | 1 | 0 |",
				"| 2 | 2026-01-01 00:01 | design-review-001 claude unmeasured; ok | 0 | 0 | 0.0 | measured | design-review | 50 | claude-opus-5-5 | 1 | 1 | 1 | 0 |",
				"| 3 | 2026-01-01 00:02 | design-refute-001 | 0 | 0 | 0.0 | measured | design-review | 25 | claude-opus-5-5 | 1 | 1 | 1 | 0 |",
				"| 4 | 2026-01-01 00:03 | prep | 10 | 0 | 0.0 | measured | prep | 200 | claude-opus-5-5 | 1 | 1 | 1 | 0 |",
				"",
			}, "\n")
			local legacyCaptureSpend = table.concat({
				"# Spend: c0020 c0020",
				"",
				ledger.HEADER_MEASURED,
				"| 1 | 2026-01-01 00:00 | capture | 0 | 0 | 0.0 | measured | capture | 100 | claude-opus-5-5 | 1 | 1 | 1 | 0 |",
				"",
			}, "\n")
			local h = fakecli.new("c0466-autospend-cli-legacy-spend", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "preparing-a-b-c", "ready"),
				[".trackers/pickman/issues/c0010/check.sh"] = CHECK_OK,
				[".trackers/pickman/issues/c0010/design-review-001.md"] = "# R1\n\n### F1 [medium] m\n\nVerdict: changes\n",
				[".trackers/pickman/issues/c0010/design-refute-001.md"] = "- F1: fixed: x; consequences: none\n",
				[".trackers/pickman/issues/c0010/spend.md"] = legacyIssueSpend,
				[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "new-a-b-c", "draft"),
				[".trackers/pickman/issues/c0020/spend.md"] = legacyCaptureSpend,
			})
			local wt = addWorktree(h, "prep-legacy")
			mustOk(znIn(h, wt, { "model", "design-answer", "--for", "c0010" }), "model design-answer legacy")
			mustOk(znIn(h, wt, { "status", "c0010", "prepared" }), "status prepared legacy")
			t.expect(fs.isDir(`{wt}/.trackers/pickman/issues/c0010/spend.d`)).toBe(false)

			local capWt = addWorktree(h, "capture-legacy")
			fs.writeFile(
				`{capWt}/.trackers/pickman/issues/c0020/c0020.md`,
				issueDoc("c0020", "new-a-b-c", "draft") .. "\n- extra\n"
			)
			fixture.git(capWt, { "add", "-A" })
			fixture.git(capWt, { "commit", "-qm", "tracker: new c0020 legacy" })
			mustOk(znIn(h, capWt, { "land" }, { PICKMAN_LAND_GATE = "true" }), "land legacy")
			fixture.git(h.f.main, { "pull", "-q", "origin", "main" })
			t.expect(fs.isDir(`{h.f.main}/.trackers/pickman/issues/c0020/spend.d`)).toBe(false)
		end
	)

	it(
		"F1: preflight.split and preflight.mergeResults carry forward only satisfied affected specs",
		function()
			local splitFn = (preflight :: any).split
			local mergeFn = (preflight :: any).mergeResults
			t.expect(type(splitFn)).toBe("function")
			t.expect(type(mergeFn)).toBe("function")
			local rem, sat = splitFn(
				{ "tests/tooling/gatequeue.spec.luau", "tests/tooling/other.spec.luau" },
				{ "gatequeue", "repo-fence" },
				"z-nile/"
			)
			t.expect(#rem).toBe(1)
			t.expect(rem[1]).toBe("tests/tooling/other.spec.luau")
			t.expect(#sat).toBe(1)
			t.expect(sat[1]).toBe("z-nile/tests/tooling/gatequeue.spec.luau")

			local preflightText = table.concat({
				"z-nile/tests/tooling/gatequeue.spec.luau",
				"\tgatequeue guard passes",
				"z-nile/tests/tooling/repo-fence.spec.luau",
				"\trepo fence passes",
				"",
			}, "\n")
			local merged = mergeFn(preflightText, "", sat)
			t.expect(merged).toBe("z-nile/tests/tooling/gatequeue.spec.luau\n\tgatequeue guard passes\n")

			local existing = "z-nile/tests/tooling/other.spec.luau\n\tother passes\n"
			local mergedBoth = mergeFn(preflightText, existing, sat)
			t.expect(mergedBoth).toBe(
				"z-nile/tests/tooling/gatequeue.spec.luau\n\tgatequeue guard passes\n"
					.. "z-nile/tests/tooling/other.spec.luau\n\tother passes\n"
			)
		end
	)

	it(
		"F1: finish runs an affected guard spec once in preflight and carries its green cases into results.txt",
		function()
			local passSpec = function(name: string, caseName: string, extraBody: string?): string
				return "--!strict\nlocal t = "
					.. R
					.. '("@tests/lib/t")\n'
					.. (extraBody or "")
					.. `return t.spec("{name}", function(it)\n\tit("{caseName}", function()\n\t\tt.expect(true).toBe(true)\n\tend)\nend)\n`
			end
			local h = fakecli.new("c0466-autospend-cli-preflight-results", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/active/c0010/c0010.md"] = issueDoc(
					"c0010",
					"active-a-b-c",
					"ready",
					"raft: R0010"
				),
				[".trackers/pickman/issues/active/c0010/check.sh"] = CHECK_OK,
				[".trackers/pickman/rafts/active/R0010/R0010.md"] = raftDoc(
					"R0010",
					"c0010",
					"active-a-b-c",
					"ready",
					"[]"
				),
				[".trackers/pickman/rafts/active/R0010/check.sh"] = CHECK_OK,
				["z-nile/check.sh"] = "#!/usr/bin/env bash\nexit 0\n",
				["z-nile/tests/meta/scanning-loops.spec.luau"] = passSpec("loops", "loops ok"),
				["z-nile/tests/meta/scanning-loops.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/acceptance/c0193/tree.spec.luau"] = passSpec("tree", "tree ok"),
				["z-nile/tests/acceptance/c0193/tree.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/acceptance/c0077/cache-paths.spec.luau"] = passSpec("cache", "cache ok"),
				["z-nile/tests/acceptance/c0077/cache-paths.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/tooling/repo-fence.spec.luau"] = passSpec("fence", "fence ok"),
				["z-nile/tests/tooling/repo-fence.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/tooling/gatequeue.watch.txt"] = "z-nile/engine/dummy_c0466_gatequeue.txt\n",
				["z-nile/tests/tooling/autospend-cli.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["pickman/src/alpha.luau"] = "--!strict\nreturn { alpha = 1 }\n",
				["pickman/tests/unit/alpha.spec.luau"] = passSpec("alpha", "alpha ok"),
				["pickman/tests/unit/alpha.watch.txt"] = "pickman/src/alpha.luau\n",
			})
			local runsLog = `{h.f.base}/gatequeue-runs.log`
			local gateSpec = "--!strict\nlocal fs = "
				.. R
				.. '("@lune/fs")\nlocal t = '
				.. R
				.. '("@tests/lib/t")\nreturn t.spec("gatequeue", function(it)\n\tit("gatequeue guard passes", function()\n\t\tlocal prev = if fs.isFile("'
				.. runsLog
				.. '") then fs.readFile("'
				.. runsLog
				.. '") else ""\n\t\tfs.writeFile("'
				.. runsLog
				.. '", prev .. "ran\\n")\n\t\tt.expect(true).toBe(true)\n\tend)\nend)\n'
			local function copyToMain(rel: string)
				local parent = string.match(rel, "^(.*)/[^/]+$")
				if parent then
					fs.writeDir(`{h.f.main}/{parent}`)
				end
				local copied = process.exec("cp", { "-R", `{TOP}/{rel}`, `{h.f.main}/{rel}` })
				if not copied.ok then
					error(`cp {rel}: {copied.stderr}`)
				end
			end
			for _, rel in
				{
					".luaurc",
					"pickman/.luaurc",
					"pickman/tests/run.luau",
					"pickman/tests/lib",
					"z-nile/tests/run.luau",
					"z-nile/tests/lib",
				}
			do
				copyToMain(rel)
			end
			fs.writeFile(`{h.f.main}/z-nile/tests/tooling/gatequeue.spec.luau`, gateSpec)
			fixture.git(h.f.main, { "add", "-A" })
			fixture.git(h.f.main, { "commit", "-qm", "seed test runners and guard specs" })
			fixture.git(h.f.main, { "push", "-q", "origin", "main" })

			local wt = `{h.f.main}/.worktree/R0010`
			fixture.git(h.f.main, { "fetch", "-q", "origin", "main" })
			fixture.git(h.f.main, { "worktree", "add", "-q", "--detach", wt, "origin/main" })
			wt = fixture.physical(wt) :: string
			mustOk(znIn(h, wt, { "start", "R0010" }), "start")

			-- (a) Sole affected spec is a preflight guard spec: runs once and appears in results.txt
			fs.writeFile(`{wt}/z-nile/engine/dummy_c0466_gatequeue.txt`, "change\n")
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "touch gatequeue trigger" })
			mustOk(
				znIn(h, wt, { "finish", "c0010" }, { PICKMAN_DONE_GATE = "1", PICKMAN_PREFLIGHT = "1" }),
				"finish sole guard spec"
			)
			local runLines = 0
			for line in string.gmatch(fs.readFile(runsLog), "[^\n]+") do
				if line == "ran" then
					runLines += 1
				end
			end
			t.expect(runLines).toBe(1)
			local resA = fixture.git(wt, { "show", "HEAD:.trackers/pickman/issues/active/c0010/results.txt" })
			t.expect(resA).toBe("z-nile/tests/tooling/gatequeue.spec.luau\n\tgatequeue guard passes")

			-- (b) Game-only change (z-nile affected list is empty): no z-nile guard spec in results.txt
			local hGame = fakecli.new("c0466-autospend-cli-preflight-game", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/issues/active/c0010/c0010.md"] = issueDoc(
					"c0010",
					"active-a-b-c",
					"ready",
					"raft: R0010"
				),
				[".trackers/pickman/issues/active/c0010/check.sh"] = CHECK_OK,
				[".trackers/pickman/rafts/active/R0010/R0010.md"] = raftDoc(
					"R0010",
					"c0010",
					"active-a-b-c",
					"ready",
					"[]"
				),
				[".trackers/pickman/rafts/active/R0010/check.sh"] = CHECK_OK,
				["z-nile/check.sh"] = "#!/usr/bin/env bash\nexit 0\n",
				["z-nile/tests/meta/scanning-loops.spec.luau"] = passSpec("loops", "loops ok"),
				["z-nile/tests/meta/scanning-loops.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/acceptance/c0193/tree.spec.luau"] = passSpec("tree", "tree ok"),
				["z-nile/tests/acceptance/c0193/tree.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/acceptance/c0077/cache-paths.spec.luau"] = passSpec("cache", "cache ok"),
				["z-nile/tests/acceptance/c0077/cache-paths.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/tooling/repo-fence.spec.luau"] = passSpec("fence", "fence ok"),
				["z-nile/tests/tooling/repo-fence.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["z-nile/tests/tooling/gatequeue.spec.luau"] = passSpec("gatequeue", "gatequeue ok"),
				["z-nile/tests/tooling/gatequeue.watch.txt"] = "z-nile/engine/autospend.luau\n",
				["pickman/src/alpha.luau"] = "--!strict\nreturn { alpha = 1 }\n",
				["pickman/tests/unit/alpha.spec.luau"] = passSpec("alpha", "alpha ok"),
				["pickman/tests/unit/alpha.watch.txt"] = "pickman/src/alpha.luau\n",
			})
			for _, rel in
				{
					".luaurc",
					"pickman/.luaurc",
					"pickman/tests/run.luau",
					"pickman/tests/lib",
					"z-nile/tests/run.luau",
					"z-nile/tests/lib",
				}
			do
				local parent = string.match(rel, "^(.*)/[^/]+$")
				if parent then
					fs.writeDir(`{hGame.f.main}/{parent}`)
				end
				local copied = process.exec("cp", { "-R", `{TOP}/{rel}`, `{hGame.f.main}/{rel}` })
				if not copied.ok then
					error(`cp {rel}: {copied.stderr}`)
				end
			end
			fixture.git(hGame.f.main, { "add", "-A" })
			fixture.git(hGame.f.main, { "commit", "-qm", "seed test runners" })
			fixture.git(hGame.f.main, { "push", "-q", "origin", "main" })

			local wtGame = `{hGame.f.main}/.worktree/R0010`
			fixture.git(hGame.f.main, { "fetch", "-q", "origin", "main" })
			fixture.git(hGame.f.main, { "worktree", "add", "-q", "--detach", wtGame, "origin/main" })
			wtGame = fixture.physical(wtGame) :: string
			mustOk(znIn(hGame, wtGame, { "start", "R0010" }), "start game")
			fs.writeFile(`{wtGame}/pickman/src/alpha.luau`, "--!strict\nreturn { alpha = 2 }\n")
			fixture.git(wtGame, { "add", "-A" })
			fixture.git(wtGame, { "commit", "-qm", "touch pickman only" })
			mustOk(
				znIn(
					hGame,
					wtGame,
					{ "finish", "c0010" },
					{ PICKMAN_DONE_GATE = "1", PICKMAN_PREFLIGHT = "1" }
				),
				"finish game only"
			)
			local resB =
				fixture.git(wtGame, { "show", "HEAD:.trackers/pickman/issues/active/c0010/results.txt" })
			t.expect(resB).toBe("pickman/tests/unit/alpha.spec.luau\n\talpha ok")
		end
	)
end)
