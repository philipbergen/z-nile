--!strict
-- f0421 slice 2, step 6 (B) + f0612: a dispatched step and `./zn idea` run on their primary CLI through
-- models.resolveActivity; on verified quota only, the delivering siblings are tried in order.
-- AC24's dispatch case (today's legacy file starts what it starts today when the first try succeeds) and AC25 (a CLI that
-- fails ends the step and starts no other; quota falls back across delivering siblings and ends quota on exhaustion; --cli
-- names the CLI; a CLI that cannot deliver starts nothing, spends zero tokens and names the need; ./zn idea behaves the same way).
-- Fake CLIs (@tests/lib/fakecli) in fixtures under .cache; the idea cases use stub CLIs on PATH.
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local ledger = require("@znile/engine/ledger")
local legacyroot = require("@tests/lib/legacyroot")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

-- claude has all four aliases, grok only light, agent and kimi only heavy
local SEED = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "xhigh" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agent]
heavy = { model = "claude-opus-5-5", effort = "high" }
max_calls = 30
max_minutes = 60
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[activities.idea]
max_tokens = 300000
all = "heavy"
[activities.idea-challenge]
max_tokens = 300000
all = "ultra"
[activities.design]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 5000
all = "heavy"
]]

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
local function count(text: string, needle: string): number
	local n, i = 0, 1
	while true do
		local a, b = string.find(text, needle, i, true)
		if not a then
			return n
		end
		n += 1
		i = (b :: number) + 1
	end
end
local function issue(id: string, slug: string, risk: string?): string
	local text = trackerfix.stub(id, slug, "new-quiet-copper-falcon")
	if risk then
		text = string.gsub(text, "\nstatus:", `\nrisk: {risk}\nstatus:`, 1)
	end
	return text
end
local function lines(out: string): { string }
	return string.split((string.gsub(out, "%s+$", "")), "\n")
end

local h: fakecli.Harness
local function zn(args: { string }, extra: { [string]: string }?): fixture.Result
	return fakecli.zn(h, args, extra)
end
local function log(): string
	return fakecli.log(h)
end

local IDEA_DRAFT = [[## Problem
- The board hides a finished card before a person can read it.

## Solution
- A finished card stays visible until the person dismisses it.

## Non-goals
- The board does not change how a card is scored.

## Open
- none
]]
-- fable (the challenger here) approves; any other model drafts
local IDEA_CLAUDE = string.gsub(
	[=[#!/bin/bash
echo "$*" >> "$IDEA_STUB_LOG"
if [[ "$*" == *fable* ]]; then
  printf '## Findings\n- none\n\n## Verdict\napprove\n'
else
  cat <<'EOF'
@DRAFT@EOF
fi
echo '{"type":"result","subtype":"success","usage":{"input_tokens":10,"cache_creation_input_tokens":0,"output_tokens":5}}'
exit 0
]=],
	"@DRAFT@",
	function()
		return IDEA_DRAFT
	end
)

return t.spec(
	"f0421 step 6 + f0612: one primary CLI per activity; on verified quota only, the delivering siblings are tried in order",
	function(it)
		it("sets up a tracker with a new-shape .models.toml, issues and the fake CLIs", function()
			h = fakecli.new("f0421-models-dispatch", {
				[".models.toml"] = SEED,
				[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "first-thing"),
				[".trackers/pickman/issues/c0020/c0020.md"] = issue("c0020", "second-thing", "risky"),
				[".trackers/pickman/issues/c0030/c0030.md"] = issue("c0030", "third-thing"),
				[".trackers/pickman/issues/c0040/c0040.md"] = issue("c0040", "fourth-thing"),
				[".trackers/pickman/issues/c0050/c0050.md"] = issue("c0050", "fifth-thing"),
				[".trackers/pickman/issues/c0060/c0060.md"] = issue("c0060", "sixth-thing"),
				[".trackers/pickman/issues/c0070/c0070.md"] = issue("c0070", "seventh-thing"),
				[".trackers/pickman/issues/c0080/c0080.md"] = issue("c0080", "eighth-thing"),
				[".trackers/pickman/issues/c0090/c0090.md"] = issue("c0090", "ninth-thing"),
			})
			t.assert(fs.isDir(h.f.main), "setup fakecli fixture")
		end)

		it(
			"AC25: a new-shape walk with no --cli and no ZN_CLI names no CLI: an error, and nothing starts",
			function()
				fakecli.clear(h)
				local r = zn({ "dispatch", "z-design", "c0010" })
				t.expect(r.ok).toBe(false)
				t.expect(has(r.stderr, "dispatch: which CLI runs design? pass --cli <name> or set ZN_CLI"))
					.toBe(true)
				t.expect(log()).toBe("")
				local dry = zn({ "dispatch", "z-design", "c0010", "--dry-run" })
				t.expect(dry.ok).toBe(false)
				t.expect(has(dry.stderr, "dispatch: which CLI runs design? pass --cli <name> or set ZN_CLI"))
					.toBe(true)
			end
		)

		it("AC25: --cli names the CLI that runs the step, and so does ZN_CLI; --cli wins", function()
			fakecli.clear(h)
			local r = zn({ "dispatch", "z-design", "c0010", "--cli", "claude" })
			if not r.ok then
				error(r.stdout .. r.stderr)
			end
			t.expect(count(log(), "claude step=z-design mode=ok")).toBe(1)
			t.expect(has(log(), "--model claude-sonnet-5-5")).toBe(true)
			local row = fakecli.rows(h, "c0010")
			t.expect((row :: any)[#(row :: any)].model).toBe("claude-sonnet-5-5-medium")
			fakecli.clear(h)
			local g = zn({ "dispatch", "z-design", "c0030" }, { ZN_CLI = "grok" })
			if not g.ok then
				error(g.stdout .. g.stderr)
			end
			t.expect(count(log(), "grok step=z-design mode=ok")).toBe(1)
			t.expect(count(log(), "claude step=")).toBe(0)
			local rows = fakecli.rows(h, "c0030") :: any
			t.expect(rows[#rows].model).toBe("grok-4.7-high")
			fakecli.clear(h)
			local both = zn({ "dispatch", "z-design", "c0040", "--cli", "claude" }, { ZN_CLI = "grok" })
			t.expect(both.ok).toBe(true)
			t.expect(count(log(), "claude step=z-design")).toBe(1)
			t.expect(count(log(), "grok step=")).toBe(0)
		end)

		it("AC25: a CLI that fails ends the step, and no other CLI starts", function()
			fakecli.clear(h)
			fakecli.mode(h, "claude", "fail")
			fakecli.mode(h, "grok", "ok")
			fakecli.mode(h, "agent", "ok")
			local r = zn({ "dispatch", "z-design", "c0050", "--cli", "claude" })
			t.expect(r.code).toBe(1)
			t.expect(count(log(), "claude step=")).toBe(1)
			t.expect(count(log(), "grok step=")).toBe(0)
			t.expect(count(log(), "agent step=")).toBe(0)
			t.expect(fakecli.state(h, "c0050").outcome).toBe("failed")
		end)

		it(
			"AC25: a CLI on quota falls back to a delivering sibling and ends quota when all delivering siblings exhaust",
			function()
				fakecli.clear(h)
				fakecli.mode(h, "claude", "quota")
				fakecli.mode(h, "grok", "ok")
				-- c0060 is normal (design needs light): claude hits quota and falls back to grok.
				local fb = zn({ "dispatch", "z-design", "c0060", "--cli", "claude" })
				t.assert(fb.ok, `expected quota fallback to grok:\n{fb.stdout}\n{fb.stderr}`)
				t.expect(count(log(), "claude step=")).toBe(1)
				t.expect(count(log(), "grok step=")).toBe(1)
				t.expect(fakecli.state(h, "c0060").outcome).toBe("ok")
				t.expect(fakecli.state(h, "c0060").cli).toBe("grok")

				-- When all delivering siblings hit quota, the step ends with outcome quota and primary detail.
				fakecli.clear(h)
				fakecli.mode(h, "claude", "quota")
				fakecli.mode(h, "grok", "quota")
				local r = zn({ "dispatch", "z-design", "c0060", "--cli", "claude" })
				t.expect(r.ok).toBe(false)
				t.expect(count(log(), "claude step=")).toBe(1)
				t.expect(count(log(), "grok step=")).toBe(1)
				local s = fakecli.state(h, "c0060")
				t.expect(s.outcome).toBe("quota")
				t.expect(string.sub(s.detail, 1, 22)).toBe("claude is out of quota")
				t.expect(#s.detail > 22).toBe(true) -- the CLI's own detail stays as a suffix
				t.expect(has(r.stderr, "dispatch: claude is out of quota; rerun with --cli <name>"))
					.toBe(true)
			end
		)

		it(
			"AC25: a CLI that is not installed ends the step naming the activity, the CLI and the model",
			function()
				fakecli.clear(h)
				fs.move(`{h.bin}/claude`, `{h.bin}/claude.off`)
				local r = zn(
					{ "dispatch", "z-design", "c0010", "--cli", "claude" },
					{ PATH = `{h.bin}:/usr/bin:/bin` }
				)
				fs.move(`{h.bin}/claude.off`, `{h.bin}/claude`)
				t.expect(r.ok).toBe(false)
				t.expect(
					has(
						r.stderr,
						"claude is not installed (the claude CLI), so design/normal on claude-sonnet-5-5-medium cannot run"
					)
				).toBe(true)
				t.expect(log()).toBe("")
				local s = fakecli.state(h, "c0010")
				t.expect(s.outcome).toBe("failed")
				t.expect(s.history[#s.history].outcome).toBe("missing")
			end
		)

		it(
			"AC25: a CLI that cannot deliver the step starts nothing, spends zero tokens and names the need",
			function()
				fakecli.clear(h)
				-- c0020 is risky: design needs heavy, which grok does not define
				local r = zn({ "dispatch", "z-design", "c0020", "--cli", "grok" })
				t.expect(r.code).toBe(1)
				t.expect(
					has(
						r.stderr,
						"grok cannot deliver design/risky (heavy): grok does not define heavy; start a worker whose CLI has heavy (claude, agent, kimi), or set --cli"
					)
				).toBe(true)
				t.expect(log()).toBe("")
				local s = fakecli.state(h, "c0020")
				t.expect(s.outcome).toBe("undeliverable")
				t.expect(s.tokens).toBe(0)
				t.expect(s.history[#s.history].tokens).toBe(0)
				t.expect(fakecli.rows(h, "c0020")).toBe(nil)
			end
		)

		it(
			"AC25: --dry-run prints the one line the step would start, or the refusal, and starts nothing",
			function()
				fakecli.clear(h)
				local claude = zn({ "dispatch", "z-design", "c0010", "--dry-run", "--cli", "claude" })
				t.expect(lines(claude.stdout)).toEqual({
					"step=z-design id=c0010 kind=model",
					"cli=claude runtime=claude-cli model=claude-sonnet-5-5-medium max_tokens=5000",
				})
				local grok = zn({ "dispatch", "z-design", "c0010", "--dry-run", "--cli", "grok" })
				t.expect(lines(grok.stdout)[2])
					.toBe("cli=grok runtime=grok-cli model=grok-4.7-high max_tokens=5000")
				local refused = zn({ "dispatch", "z-design", "c0020", "--dry-run", "--cli", "grok" })
				t.expect(refused.ok).toBe(true)
				t.expect(lines(refused.stdout)[2]).toBe(
					"refused: grok cannot deliver design/risky (heavy): grok does not define heavy; start a worker whose CLI has heavy (claude, agent, kimi), or set --cli"
				)
				local bogus = zn({ "dispatch", "z-design", "c0010", "--dry-run", "--cli", "opencode" })
				t.expect(bogus.ok).toBe(false)
				t.expect(
					has(
						bogus.stderr,
						"--cli opencode is not a supported CLI (claude, grok, agent, kimi, agy)"
					)
				)
					.toBe(true)
				t.expect(log()).toBe("")
				t.expect(fs.isFile(`{h.f.main}/.cache/dispatch/c0010/state.json`)).toBe(true) -- the earlier cases' runs; no new one
			end
		)

		it(
			"AC25: a reviewer on the model the item's latest writer row names is allowed and marked, and a missing row is said",
			function()
				fakecli.clear(h)
				-- c0010's prep rows say the design was written by claude-opus-5-5-high; design-review normal is heavy: the same model
				local dir = `{h.f.main}/.trackers/pickman/issues/c0010`
				local row: ledger.Row = {
					when = "2026-11-21 10:00",
					subject = "design",
					added = 0,
					removed = 0,
					minutes = 0,
					how = "explicit",
					phase = "prep",
					tokens = 10,
					model = "claude-opus-5-5-high",
				}
				fs.writeFile(`{dir}/spend.md`, ledger.append(nil, "c0010", "first-thing", row))
				local same = zn({
					"dispatch",
					"zz-review",
					"c0010",
					"--mode",
					"design",
					"--dry-run",
					"--cli",
					"claude",
				})
				fs.removeFile(`{dir}/spend.md`)
				t.expect(same.ok).toBe(true)
				-- the writer's own model is allowed, not preferred (owner, 2026-11-24): the review is not refused and says so
				t.expect(has(same.stdout, "refused:")).toBe(false)
				t.expect(has(same.stdout, "same-model=yes")).toBe(true)
				t.expect(has(same.stdout, "note:")).toBe(false)
				-- no row: it proceeds, and says it could not read the writer's model
				local none = zn({
					"dispatch",
					"zz-review",
					"c0030",
					"--mode",
					"design",
					"--dry-run",
					"--cli",
					"claude",
				})
				t.expect(none.ok).toBe(true)
				t.expect(has(none.stdout, "cli=claude runtime=claude-cli model=claude-opus-5-5-high"))
					.toBe(true)
				t.expect(
					has(
						none.stdout,
						"note: the writer's model could not be read (c0030 has no prep spend row with a model)"
					)
				).toBe(true)
				t.expect(log()).toBe("")
			end
		)

		it("F11: the step's environment carries ZN_CLI, the CLI that runs it", function()
			fakecli.clear(h)
			local r = zn({ "dispatch", "z-design", "c0070", "--cli", "claude" })
			if not r.ok then
				error(r.stdout .. r.stderr)
			end
			t.expect(has(log(), "zncli=claude zndcli=claude")).toBe(true)
		end)

		it("F8: a step that cannot be delivered is refused before its worktree is made", function()
			fakecli.clear(h)
			local r = zn({ "dispatch", "z-design", "c0020", "--cli", "grok" })
			t.expect(r.code).toBe(1)
			t.expect(fs.isDir(`{h.f.main}/.worktree/prep-second-thing`)).toBe(false)
			t.expect(log()).toBe("")
		end)

		-- a state.json the dispatcher kept for an item's z-run: its deliver rows are pending until the item is done
		local function deliverState(id: string, model: string): string
			local dir = `{h.f.main}/.cache/dispatch/{id}`
			fs.writeDir(dir)
			fs.writeFile(
				`{dir}/state.json`,
				serde.encode("json", {
					id = id,
					dir = dir,
					mode = "step",
					history = {},
					merged = {},
					pushed = {},
					pending = {
						{
							id = id,
							phase = "deliver",
							tokens = 10,
							model = model,
							minutes = 0,
							note = "dispatch z-run",
						},
					},
				})
			)
			return dir
		end
		local function buildRow(id: string, model: string): string
			local dir = `{h.f.main}/.trackers/pickman/issues/{id}`
			local row: ledger.Row = {
				when = "2026-11-21 10:00",
				subject = "build",
				added = 0,
				removed = 0,
				minutes = 0,
				how = "explicit",
				phase = "build",
				tokens = 10,
				model = model,
			}
			fs.writeFile(`{dir}/spend.md`, ledger.append(nil, id, id, row))
			return `{dir}/spend.md`
		end
		-- c0458: the final review is the one review that reads the build rows (there is no code review mode)
		local function codeReview(id: string): string
			local r = zn({ "dispatch", "zz-review", id, "--mode", "final", "--dry-run", "--cli", "claude" })
			return r.stdout
		end

		it(
			"F4: a final review on the model of the item's z-run, read from the dispatcher's own state, is allowed and marked",
			function()
				fakecli.clear(h)
				-- final-review normal is heavy: claude-opus-5-5. Only a deliver row names it (no build row): refused
				local dir = deliverState("c0080", "claude-opus-5-5-high")
				local out = codeReview("c0080")
				fs.removeDir(dir)
				t.expect(has(out, "refused:")).toBe(false)
				t.expect(has(out, "same-model=yes")).toBe(true)
				-- a deliver row on another model is not the same model
				local other = deliverState("c0080", "claude-sonnet-5-5-medium")
				local fine = codeReview("c0080")
				fs.removeDir(other)
				t.expect(has(fine, "cli=claude runtime=claude-cli model=claude-opus-5-5-high")).toBe(true)
				t.expect(has(fine, "same-model=no")).toBe(true)
				t.expect(has(fine, "note:")).toBe(false)
			end
		)

		it(
			"F4: a final review on a build row's model, or on any distinct writer's, is allowed and says same-model=yes",
			function()
				fakecli.clear(h)
				local spendPath = buildRow("c0090", "claude-opus-5-5-high")
				local out = codeReview("c0090")
				t.expect(has(out, "refused:")).toBe(false)
				t.expect(has(out, "same-model=yes")).toBe(true)
				-- the build row is sonnet but the z-run's deliver row is opus: the deliver writer is excluded as well
				fs.removeFile(spendPath)
				buildRow("c0090", "claude-sonnet-5-5-medium")
				local dir = deliverState("c0090", "claude-opus-5-5-high")
				local both = codeReview("c0090")
				fs.removeDir(dir)
				fs.removeFile(spendPath)
				t.expect(has(both, "refused:")).toBe(false)
				t.expect(has(both, "same-model=yes")).toBe(true)
				t.expect(has(both, "writer=claude-opus-5-5-high")).toBe(true) -- the one that matched, not the sonnet build row
				-- neither names a model: it proceeds and says so
				local none = codeReview("c0090")
				t.expect(has(none, "cli=claude runtime=claude-cli model=claude-opus-5-5-high")).toBe(true)
				t.expect(has(none, "note: the writer's model could not be read")).toBe(true)
			end
		)

		it(
			"F2: a review the author starts takes the top run's --cli, and ZN_CLI of the step is never its CLI",
			function()
				fakecli.clear(h)
				fakecli.mode(h, "claude.z-design", "author")
				fakecli.mode(h, "claude.zz-review", "reviewer")
				local r = zn({ "dispatch", "z-design", "c0010", "--cli", "claude" })
				if not r.ok then
					error(r.stdout .. r.stderr .. log())
				end
				t.expect(has(log(), "review=0")).toBe(true)
				local nested = fakecli.state(h, "c0010", "zz-review-design-c0010-1")
				t.expect(nested.cli).toBe("claude")
				t.expect(nested.outcome).toBe("ok")
				-- F10: the author's row is on the dispatch branch, so the writer's model could not be read: the trail says so
				local trail =
					fs.readFile(`{h.f.main}/.cache/dispatch/c0010/zz-review-design-c0010-1/trail.log`)
				t.expect(has(trail, "the writer's model could not be read")).toBe(true)
			end
		)

		it(
			"F2: with --cli grok at the top, the nested review resolves on grok: the refusal is the CLI's",
			function()
				fakecli.clear(h)
				fakecli.mode(h, "grok.z-design", "author")
				local r = zn({ "dispatch", "z-design", "c0030", "--cli", "grok" })
				t.expect(r.ok).toBe(true)
				t.expect(has(log(), "review=1")).toBe(true) -- the nested review failed
				local nested = fakecli.state(h, "c0030", "zz-review-design-c0030-1")
				t.expect(nested.cli).toBe("grok")
				t.expect(nested.outcome).toBe("undeliverable")
			end
		)

		it("D2: another item's pending rows in an item's state folder are not that item's writers", function()
			fakecli.clear(h)
			local dir = `{h.f.main}/.cache/dispatch/c0080`
			fs.writeDir(dir)
			fs.writeFile(
				`{dir}/state.json`,
				serde.encode("json", {
					id = "c0080",
					dir = dir,
					mode = "step",
					history = {},
					merged = {},
					pushed = {},
					pending = {
						{
							id = "c0081",
							phase = "deliver",
							tokens = 10,
							model = "claude-opus-5-5-high",
							minutes = 0,
							note = "x",
						},
					},
				})
			)
			local out = codeReview("c0080")
			fs.removeDir(dir)
			t.expect(has(out, "refused:")).toBe(false)
			t.expect(has(out, "cli=claude runtime=claude-cli model=claude-opus-5-5-high")).toBe(true)
		end)

		it("D3: every distinct model of the item's spend rows is a writer, not only the latest", function()
			fakecli.clear(h)
			local path = `{h.f.main}/.trackers/pickman/issues/c0070/spend.md`
			local function row(when: string, model: string): ledger.Row
				return {
					when = when,
					subject = "build",
					added = 0,
					removed = 0,
					minutes = 0,
					how = "explicit",
					phase = "build",
					tokens = 10,
					model = model,
				}
			end
			local older =
				ledger.append(nil, "c0070", "c0070", row("2026-11-21 09:00", "claude-opus-5-5-high"))
			fs.writeFile(
				path,
				ledger.append(older, "c0070", "c0070", row("2026-11-21 10:00", "claude-sonnet-5-5-medium"))
			)
			local out = codeReview("c0070")
			fs.removeFile(path)
			t.expect(has(out, "refused:")).toBe(false)
			t.expect(has(out, "same-model=yes")).toBe(true)
		end)

		it("D1: a nested run never reads ZN_CLI: the review runs on the review role's CLI", function()
			local legacy = fakecli.new("f0421-models-dispatch-nested", {
				[".models.toml"] = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240

[fallback.claude]
model = "claude-opus-5-5"
runtime = "claude-cli"

[fallback.grok]
model = "grok-4.7"
runtime = "grok-cli"

[roles.design]
model = "grok-4.7"
cli = "grok"
runtime = "grok-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = ["claude"]

[roles.design-challenge]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 5000
effort = "xhigh"
fallbacks = ["grok"]
]],
				[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "first-thing"),
			})
			fakecli.mode(legacy, "grok.z-design", "author")
			fakecli.mode(legacy, "claude.zz-review", "reviewer")
			local r = fakecli.zn(legacy, { "dispatch", "z-design", "c0010" })
			if not r.ok then
				error(r.stdout .. r.stderr .. fakecli.log(legacy))
			end
			local nested = fakecli.state(legacy, "c0010", "zz-review-design-c0010-1")
			t.expect(nested.cli).toBe("claude")
			t.expect(nested.outcome).toBe("ok")
		end)

		it("F9: a review on the author's model is not refused: the spec comes back marked", function()
			local models = require("@znile/engine/models")
			local layers = { models.parse(legacyroot.text(TOP), ".models.toml") }
			local spec =
				models.resolveActivity(layers, "claude", "design-review", "normal", "claude-opus-5-5-high")
			t.expect(spec ~= nil and spec.sameAsAuthor).toBe(true)
		end)

		it(
			"AC24: today's legacy file starts what it starts today on the role's own CLI, and --cli names another",
			function()
				local legacy = fakecli.new("f0421-models-dispatch-legacy", {
					[".models.toml"] = legacyroot.text(TOP),
					[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "first-thing"),
				})
				local function dry(args: { string }): { string }
					local argv = { "dispatch" }
					for _, a in args do
						table.insert(argv, a)
					end
					table.insert(argv, "--dry-run")
					return lines(fakecli.zn(legacy, argv).stdout)
				end
				t.expect(dry({ "z-design", "c0010" })[2])
					.toBe("cli=claude runtime=claude-cli model=claude-opus-5-5-high max_tokens=3000000")
				t.expect(dry({ "z-run", "c0010" })[2])
					.toBe("cli=claude runtime=claude-cli model=claude-sonnet-5-5-high max_tokens=12000000")
				t.expect(dry({ "zz-review", "c0010", "--mode", "final" })[2])
					.toBe("cli=claude runtime=claude-cli model=claude-fable-5-2-high max_tokens=2000000")
				-- a fallback of the role names a CLI that can deliver it
				t.expect(dry({ "z-design", "c0010", "--cli", "grok" })[2])
					.toBe("cli=grok runtime=grok-cli model=grok-4.7-high max_tokens=3000000")
				t.expect(dry({ "z-design", "c0010", "--cli", "kimi" })[2])
					.toBe("cli=kimi runtime=kimi-cli model=kimi-code-k3.1-pro-high max_tokens=3000000")
				fakecli.clear(legacy)
			end
		)

		it(
			"AC25: ./zn idea runs on one CLI: a new-shape walk needs --cli, and a CLI that cannot deliver starts nothing",
			function()
				local f = trackerfix.new("f0421-idea", { [".models.toml"] = SEED })
				local bin = `{f.base}/bin`
				fs.writeDir(bin)
				fs.writeFile(`{bin}/claude`, IDEA_CLAUDE)
				process.exec("chmod", { "+x", `{bin}/claude` })
				local logPath = `{f.base}/idea-stub.log`
				local wt = trackerfix.trOk(f, f.main, { "worktree", "idea-run" })
				trackerfix.trOk(f, wt, { "sync" })
				local id = string.match(
					trackerfix.trOk(f, wt, { "new", "issue", "c", "one-cli-idea", "--project", "pickman" }),
					"(c%d+)"
				) :: string
				local env = { PATH = `{bin}:{process.env.PATH or ""}`, IDEA_STUB_LOG = logPath, ZN_CLI = "" }
				local none = trackerfix.tr(f, wt, { "idea", id, "--text", "The board hides a card." }, env)
				t.expect(none.ok).toBe(false)
				t.expect(has(none.stderr, "idea: which CLI runs idea? pass --cli <name> or set ZN_CLI"))
					.toBe(true)
				t.expect(fs.isFile(logPath)).toBe(false)
				-- grok defines light only: idea needs heavy, so grok starts nothing, before the draft spends a token
				local grok = trackerfix.tr(
					f,
					wt,
					{ "idea", id, "--text", "The board hides a card.", "--cli", "grok" },
					env
				)
				t.expect(grok.ok).toBe(false)
				t.expect(
					has(
						grok.stderr,
						"grok cannot deliver idea/normal (heavy): grok does not define heavy; start a worker whose CLI has heavy (claude, agent, kimi), or set --cli"
					)
				).toBe(true)
				t.expect(fs.isFile(logPath)).toBe(false)
				-- claude delivers both: the draft on heavy, the challenge on ultra
				local ran = trackerfix.tr(
					f,
					wt,
					{ "idea", id, "--text", "The board hides a card.", "--cli", "claude" },
					env
				)
				if not ran.ok then
					error(`idea failed ({ran.code}): {ran.stderr}{ran.stdout}`, 0)
				end
				t.expect(has(ran.stdout, "idea: idea model claude-opus-5-5-high")).toBe(true)
				t.expect(has(ran.stdout, "idea: idea-challenge model claude-fable-5-2-xhigh")).toBe(true)
				t.expect(count(fs.readFile(logPath), "--model claude-opus-5-5")).toBe(1)
				t.expect(count(fs.readFile(logPath), "--model claude-fable-5-2")).toBe(1)
			end
		)

		it(
			"F7: ./zn idea refuses the challenge on the draft's own model before the draft spends a token",
			function()
				local same = [[
[roles.idea]
model = "claude-fable-5-2"
cli = "claude"
runtime = "claude-cli"
rank = 2
max_tokens = 300000
fallbacks = []

[roles.idea-challenge]
model = "claude-fable-5-2"
cli = "claude"
runtime = "claude-cli"
rank = 4
max_tokens = 300000
fallbacks = []
]]
				local f = trackerfix.new("f0421-idea-same", { [".models.toml"] = same })
				local bin = `{f.base}/bin`
				fs.writeDir(bin)
				fs.writeFile(`{bin}/claude`, IDEA_CLAUDE)
				process.exec("chmod", { "+x", `{bin}/claude` })
				local logPath = `{f.base}/idea-stub.log`
				local wt = trackerfix.trOk(f, f.main, { "worktree", "idea-run" })
				trackerfix.trOk(f, wt, { "sync" })
				local id = string.match(
					trackerfix.trOk(f, wt, { "new", "issue", "c", "same-idea", "--project", "pickman" }),
					"(c%d+)"
				) :: string
				local env = { PATH = `{bin}:{process.env.PATH or ""}`, IDEA_STUB_LOG = logPath, ZN_CLI = "" }
				local ran = trackerfix.tr(f, wt, { "idea", id, "--text", "The board hides a card." }, env)
				-- allowed, not preferred (owner, 2026-11-24): no refusal, and the note says the challenge is on the author's model
				t.expect(has(ran.stderr, "the only model left is the author's")).toBe(false)
				t.expect(
					has(ran.stderr, "idea-challenge runs on the model that wrote the text (same-model=yes)")
				)
					.toBe(true)
			end
		)

		it(
			"f0612: bindvet accepts multi-issue order/emergent binds, rejects foreign-raft members, and wrapper refuses valid binds",
			function()
				local bindvet = require("@znile/engine/bindvet")
				local projects = require("@znile/engine/projects")
				local function raftDoc(id: string, issuesList: string): string
					return `---\nid: {id}\ntype: chore\ntitle: {id}\nslug: {id}\nissues: [{issuesList}]\nstatus: active-a-b-c\n---\n# {id}\n`
				end
				local function memDoc(id: string, title: string, raftId: string, emergent: boolean): string
					return `---\nid: {id}\ntype: chore\ntitle: {title}\nslug: {id}\nraft: {raftId}\nemergent: {if emergent
						then "true"
						else "false"}\nstatus: active-a-b-c\n---\n# {id}: {title}\n`
				end
				local bf = fakecli.new("f0612-bindvet-extra", {
					[".models.toml"] = SEED,
					[".trackers/pickman/issues/c0010/c0010.md"] = issue("c0010", "wrap-target"),
					[".trackers/pickman/rafts/active/R0091/R0091.md"] = raftDoc("R0091", "c0091"),
					[".trackers/pickman/issues/active/c0091/c0091.md"] = memDoc(
						"c0091",
						"Single wrap",
						"R0091",
						false
					),
					[".trackers/pickman/rafts/active/R0092/R0092.md"] = raftDoc("R0092", "c0092, c0093"),
					[".trackers/pickman/issues/active/c0092/c0092.md"] = memDoc(
						"c0092",
						"Order one",
						"R0092",
						false
					),
					[".trackers/pickman/issues/active/c0093/c0093.md"] = memDoc(
						"c0093",
						"Order two",
						"R0092",
						false
					),
					[".trackers/pickman/rafts/active/R0093/R0093.md"] = raftDoc("R0093", "c0094"),
					[".trackers/pickman/issues/active/c0094/c0094.md"] = memDoc(
						"c0094",
						"Em after base",
						"R0093",
						false
					),
					[".trackers/pickman/rafts/active/R0094/R0094.md"] = raftDoc("R0094", "c0095"),
					[".trackers/pickman/issues/active/c0095/c0095.md"] = memDoc(
						"c0095",
						"Em before base",
						"R0094",
						false
					),
					[".trackers/pickman/rafts/active/R0095/R0095.md"] = raftDoc("R0095", "c0096"),
					[".trackers/pickman/issues/active/c0096/c0096.md"] = memDoc(
						"c0096",
						"Own mem",
						"R0095",
						false
					),
					[".trackers/pickman/issues/active/c0097/c0097.md"] = memDoc(
						"c0097",
						"Foreign mem",
						"R0099",
						true
					),
				})
				local function gitInOther(args: { string }): (boolean, string)
					local r = fixture.exec(bf.f.other, "git", args)
					return r.ok, r.stdout
				end
				local function regInOther(ref: string): projects.Registry?
					return projects.at(ref, bf.f.other)
				end
				local function makeBind(
					raftId: string,
					members: { { id: string, title: string, src: string, createDoc: string? } },
					pushMain: boolean
				): string
					fixture.git(bf.f.other, { "fetch", "-q", "origin", "main" })
					fixture.git(bf.f.other, { "checkout", "-q", "-B", `layer-{raftId}`, "FETCH_HEAD" })
					local ids: { string } = {}
					for _, m in members do
						table.insert(ids, m.id)
						if m.createDoc then
							local p = `{bf.f.other}/.trackers/pickman/issues/active/{m.id}`
							fs.writeDir(p)
							fs.writeFile(`{p}/{m.id}.md`, m.createDoc)
						end
						fs.writeDir(`{bf.f.other}/pickman/src`)
						fs.writeFile(`{bf.f.other}/{m.src}`, `return "{m.id}"\n`)
						fixture.git(bf.f.other, { "add", "-A" })
						fixture.git(bf.f.other, { "commit", "-q", "-m", `{m.id}: {m.title}` })
					end
					local finSha = fixture.git(bf.f.other, { "rev-parse", "HEAD" })
					fs.writeFile(
						`{bf.f.other}/.trackers/pickman/rafts/active/{raftId}/trace.md`,
						`# Trace\n\nCommit: {finSha}\n`
					)
					fs.writeFile(
						`{bf.f.other}/.trackers/pickman/rafts/active/{raftId}/final-review-001.md`,
						"# Final\n\nVerdict: approve\n"
					)
					fixture.git(bf.f.other, { "add", "-A" })
					fixture.git(bf.f.other, { "commit", "-q", "-m", `{raftId}: trace and review` })
					local topSha = fixture.git(bf.f.other, { "rev-parse", "HEAD" })
					fixture.git(bf.f.other, { "checkout", "-q", "-B", "main", "FETCH_HEAD" })
					fixture.git(bf.f.other, { "merge", "-q", "--no-ff", "--no-commit", topSha })
					fs.writeDir(`{bf.f.other}/.trackers/pickman/issues/done`)
					fs.writeDir(`{bf.f.other}/.trackers/pickman/rafts/done`)
					for _, m in members do
						fixture.git(bf.f.other, {
							"mv",
							`.trackers/pickman/issues/active/{m.id}`,
							`.trackers/pickman/issues/done/{m.id}`,
						})
					end
					fixture.git(bf.f.other, {
						"mv",
						`.trackers/pickman/rafts/active/{raftId}`,
						`.trackers/pickman/rafts/done/{raftId}`,
					})
					fixture.git(bf.f.other, { "add", "-A" })
					local msg =
						`{raftId}: bind {table.concat(ids, ", ")}\n\nVerdict: approve\nTrace: .trackers/pickman/rafts/done/{raftId}/trace.md\n`
					fixture.git(bf.f.other, { "commit", "-q", "-m", msg })
					local bindSha = fixture.git(bf.f.other, { "rev-parse", "HEAD" })
					if pushMain then
						fixture.git(bf.f.other, { "push", "-q", "origin", "HEAD:main" })
					end
					return bindSha
				end

				-- 1. Subject order differs from issues: [c0092, c0093] -> accepted
				local sha1 = makeBind("R0092", {
					{ id = "c0093", title = "Order two", src = "pickman/src/o2.luau" },
					{ id = "c0092", title = "Order one", src = "pickman/src/o1.luau" },
				}, true)
				local ok1, why1 = bindvet.vet(gitInOther, sha1, regInOther)
				t.assert(ok1, `multi-issue reordered bind rejected: {why1 or "?"}`)

				-- 2. Emergent member absent from issues: placed after listed member -> accepted
				local sha2 = makeBind("R0093", {
					{ id = "c0094", title = "Em after base", src = "pickman/src/ea1.luau" },
					{
						id = "d0094",
						title = "Em after",
						src = "pickman/src/ea2.luau",
						createDoc = memDoc("d0094", "Em after", "R0093", true),
					},
				}, true)
				local ok2, why2 = bindvet.vet(gitInOther, sha2, regInOther)
				t.assert(ok2, `emergent-after bind rejected: {why2 or "?"}`)

				-- 3. Emergent member absent from issues: placed before listed member -> accepted
				local sha3 = makeBind("R0094", {
					{
						id = "d0095",
						title = "Em before",
						src = "pickman/src/eb1.luau",
						createDoc = memDoc("d0095", "Em before", "R0094", true),
					},
					{ id = "c0095", title = "Em before base", src = "pickman/src/eb2.luau" },
				}, true)
				local ok3, why3 = bindvet.vet(gitInOther, sha3, regInOther)
				t.assert(ok3, `emergent-before bind rejected: {why3 or "?"}`)

				-- 4. Subject id whose P2 document names another raft -> rejected
				local sha4 = makeBind("R0095", {
					{ id = "c0096", title = "Own mem", src = "pickman/src/f1.luau" },
					{ id = "c0097", title = "Foreign mem", src = "pickman/src/f2.luau" },
				}, false)
				local ok4, why4 = bindvet.vet(gitInOther, sha4, regInOther)
				t.expect(ok4).toBe(false)
				t.expect(has(why4 or "", "does not name raft R0095")).toBe(true)

				-- 5. Verifier-valid 2-parent bind pushed through dispatched git wrapper must be refused
				local validSha = makeBind("R0091", {
					{ id = "c0091", title = "Single wrap", src = "pickman/src/wrap_ok.luau" },
				}, false)
				local okV, whyV = bindvet.vet(gitInOther, validSha, regInOther)
				t.assert(okV, `wrapper test bind commit was not verifier-valid: {whyV or "?"}`)
				local beforeMain = fixture.git(bf.f.origin, { "rev-parse", "main" })
				local pushScript = table.concat({
					"set -eu",
					`git fetch -q "{bf.f.other}" {validSha}`,
					-- on a branch of its own: the wrapper's own fetch of main rewrites FETCH_HEAD before the real push
					"git checkout -q -B agent-bind FETCH_HEAD",
					`test "$(git rev-parse HEAD)" = {validSha}`,
					'if git push origin HEAD:main 2>"$FAKE_DIR/wrap-bind-err.txt"; then',
					'  echo "allowed" > "$FAKE_DIR/wrap-bind-status.txt"',
					"else",
					'  echo "refused" > "$FAKE_DIR/wrap-bind-status.txt"',
					"fi",
				}, "\n")
				fs.writeFile(`{bf.fakes}/script.sh`, pushScript .. "\n")
				fakecli.mode(bf, "claude", "script")
				local r = fakecli.zn(bf, { "dispatch", "z-design", "c0010", "--cli", "claude" })
				t.assert(r.ok, `wrapper bind test step failed: {r.stdout}\n{r.stderr}`)
				local status = (string.gsub(fs.readFile(`{bf.fakes}/wrap-bind-status.txt`), "%s+$", ""))
				t.expect(status).toBe("refused")
				t.expect(has(fs.readFile(`{bf.fakes}/wrap-bind-err.txt`), "not tracker state")).toBe(true)
				t.expect(fixture.git(bf.f.origin, { "rev-parse", "main" })).toBe(beforeMain)
			end
		)
	end
)
