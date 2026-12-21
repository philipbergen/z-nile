--!strict
-- c0248 AC10 and AC16: black-box CLI acceptance specs for headless review dispatch and `./zn work next`.
-- Reaches z-nile strictly through ./zn commands and fixture files under .cache/.
-- Requires only @lune/* and @tests/lib/*.
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function issueDoc(id: string, title: string, raft: string, risk: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		`risk: {risk}`,
		"emergent: false",
		"design: ready",
		"created: 2026-12-19",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		"Missing marker.",
		"",
		"## Solution",
		"Add marker.",
		"",
		"## Acceptance criteria",
		"- AC1: ok",
		"",
	}, "\n")
end

local function raftDoc(id: string, slug: string, issues: string, order: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {slug}`,
		`slug: {slug}`,
		"single: false",
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-12-19",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Theme",
		`The {slug} theme.`,
		"",
		"## Order & dependencies",
		order,
		"",
	}, "\n")
end

local function must(r: fixture.Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function writeAndCommit(dir: string, rel: string, text: string, msg: string)
	local abs = `{dir}/{rel}`
	local parent = string.match(abs, "^(.*)/[^/]+$")
	if parent and not fs.isDir(parent) then
		fs.writeDir(parent)
	end
	fs.writeFile(abs, text)
	fixture.git(dir, { "add", "--", rel })
	fixture.git(dir, { "commit", "-q", "-m", msg })
end

local MODELS = [[
[dispatch]
stall_seconds = 120
tool_seconds = 240

[rounds]
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }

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

[roles.raft]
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
effort = "high"
fallbacks = []
]]

local function fakeEnv(h: fakecli.Harness): { [string]: string }
	return {
		FAKE_DIR = h.fakes,
		PATH = `{h.bin}:/usr/bin:/bin`,
		ZN_AGENT_TOKEN_FILE = h.token,
		GH_TOKEN = "the-users-token",
	}
end

return t.spec("c0248 dispatched reviews and work next", function(it)
	it(
		"AC10: dispatched code review files stamped review in risky issue folder, refuses unfinished or non-risky, and allows next round after settled change",
		function()
			local h = fakecli.new("c0248-dispatch-review", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc(
					"R0010",
					"disp-stack",
					"c0010, c0020",
					"c0010\nc0020"
				),
				[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc(
					"c0010",
					"risky one",
					"R0010",
					"risky"
				),
				[".trackers/pickman/issues/c0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc(
					"c0020",
					"normal two",
					"R0010",
					"normal"
				),
				[".trackers/pickman/issues/c0020/check.sh"] = CHECK,
			})
			local env = fakeEnv(h)
			must(fakecli.zn(h, { "ready", "R0010" }), "ready R0010")
			local wt = must(fakecli.zn(h, { "worktree", "R0010" }), "worktree R0010")
			must(trackerfix.tr(h.f, wt, { "start", "R0010" }, env), "start l1")
			writeAndCommit(wt, "pickman/src/r1.txt", "v1\n", "v1")

			-- Unfinished layer is refused
			local unf = trackerfix.tr(h.f, wt, { "dispatch", "zz-review", "c0010", "--mode", "code" }, env)
			t.expect(unf.ok).toBe(false)
			t.expect(string.find(unf.stderr .. unf.stdout, "not finished", 1, true) ~= nil).toBe(true)

			-- Finish layer 1, then dispatch code review -> review-001.md stamped in issue folder
			must(trackerfix.tr(h.f, wt, { "finish", "c0010" }, env), "finish c0010")
			local sha1 = (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))
			fakecli.mode(h, "claude", "script")
			fakecli.mode(
				h,
				"script.sh",
				`printf "# Review 001\\n\\nVerdict: approve\\nInputs: {sha1}\\n" > "$ZN_DISPATCH_DIR/review.md"\n`
			)
			local okRev = trackerfix.tr(h.f, wt, { "dispatch", "zz-review", "c0010", "--mode", "code" }, env)
			t.expect(okRev.ok).toBe(true)
			local revPath = `{wt}/.trackers/pickman/issues/active/c0010/review-001.md`
			t.expect(fs.isFile(revPath)).toBe(true)
			local revText = fs.readFile(revPath)
			t.expect(string.find(revText, `Commit: {sha1}`, 1, true) ~= nil).toBe(true)
			t.expect(string.find(revText, "Patch: ", 1, true) ~= nil).toBe(true)

			-- Current round refuses a second code review ("one round")
			local dup = trackerfix.tr(h.f, wt, { "dispatch", "zz-review", "c0010", "--mode", "code" }, env)
			t.expect(dup.ok).toBe(false)
			t.expect(string.find(dup.stderr .. dup.stdout, "one round", 1, true) ~= nil).toBe(true)

			-- Commit review-001, then change layer 1's patch and re-finish -> round 2 allowed
			must(
				trackerfix.tr(h.f, wt, { "commit", "-m", "c0010: review-001", "--phase", "code-review" }, env),
				"commit review-001"
			)
			writeAndCommit(wt, "pickman/src/r1.txt", "v2\n", "v2")
			must(trackerfix.tr(h.f, wt, { "finish", "c0010" }, env), "re-finish c0010")
			local sha2 = (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))
			fakecli.mode(
				h,
				"script.sh",
				`printf "# Review 002\\n\\nVerdict: approve\\nInputs: {sha2}\\n" > "$ZN_DISPATCH_DIR/review.md"\n`
			)
			local r2 = trackerfix.tr(h.f, wt, { "dispatch", "zz-review", "c0010", "--mode", "code" }, env)
			t.expect(r2.ok).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/pickman/issues/active/c0010/review-002.md`)).toBe(true)

			-- Non-risky layer c0020 refuses --mode code
			must(
				trackerfix.tr(h.f, wt, { "commit", "-m", "c0010: review-002", "--phase", "code-review" }, env),
				"commit review-002"
			)
			must(trackerfix.tr(h.f, wt, { "start", "R0010" }, env), "start l2")
			writeAndCommit(wt, "pickman/src/n2.txt", "n2\n", "n2")
			must(trackerfix.tr(h.f, wt, { "finish", "c0020" }, env), "finish c0020")
			local nonRisky =
				trackerfix.tr(h.f, wt, { "dispatch", "zz-review", "c0020", "--mode", "code" }, env)
			t.expect(nonRisky.ok).toBe(false)
			t.expect(string.find(nonRisky.stderr .. nonRisky.stdout, "risky", 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"AC10: dispatched final review with --through files final-review-NNN.md and trace-NNN.md per landing",
		function()
			local h = fakecli.new("c0248-dispatch-final", {
				[".models.toml"] = MODELS,
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc(
					"R0010",
					"final-stack",
					"c0010, c0020",
					"c0010\nc0020"
				),
				[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "one", "R0010", "normal"),
				[".trackers/pickman/issues/c0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "two", "R0010", "normal"),
				[".trackers/pickman/issues/c0020/check.sh"] = CHECK,
			})
			local env = fakeEnv(h)
			must(fakecli.zn(h, { "ready", "R0010" }), "ready R0010")
			local wt = must(fakecli.zn(h, { "worktree", "R0010" }), "worktree R0010")
			must(trackerfix.tr(h.f, wt, { "start", "R0010" }, env), "start l1")
			writeAndCommit(wt, "pickman/src/a.txt", "a\n", "a")
			must(trackerfix.tr(h.f, wt, { "finish", "c0010" }, env), "finish c0010")
			local skel = must(
				trackerfix.tr(h.f, wt, { "trace", "R0010", "--through", "c0010" }, env),
				"trace --through"
			)
			fs.writeFile(`{h.fakes}/skel.md`, skel)
			fakecli.mode(h, "claude", "script")
			fakecli.mode(
				h,
				"script.sh",
				'printf "# Final Review 001\\n\\nVerdict: approve\\n" > "$ZN_DISPATCH_DIR/review.md"\n'
					.. 'cp "$FAKE_DIR/skel.md" "$ZN_DISPATCH_DIR/trace.md"\n'
			)
			local fr = trackerfix.tr(
				h.f,
				wt,
				{ "dispatch", "zz-review", "R0010", "--mode", "final", "--through", "c0010" },
				env
			)
			t.expect(fr.ok).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/pickman/rafts/active/R0010/final-review-001.md`)).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/pickman/rafts/active/R0010/trace-001.md`)).toBe(true)
		end
	)

	it(
		"AC16: work next reviews finished risky layer before next start, skips normal layer review, skips landed layers, and names trace-NNN.md",
		function()
			local f = trackerfix.new("c0248-work-next", {
				[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc(
					"R0010",
					"work-stack",
					"c0010, c0020",
					"c0010\nc0020"
				),
				[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc(
					"c0010",
					"risky one",
					"R0010",
					"risky"
				),
				[".trackers/pickman/issues/c0010/check.sh"] = CHECK,
				[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc(
					"c0020",
					"normal two",
					"R0010",
					"normal"
				),
				[".trackers/pickman/issues/c0020/check.sh"] = CHECK,
			})
			must(trackerfix.tr(f, f.main, { "ready", "R0010" }), "ready R0010")
			local wt = must(trackerfix.tr(f, f.main, { "worktree", "R0010" }), "worktree R0010")
			must(trackerfix.tr(f, wt, { "start", "R0010" }), "start l1")
			writeAndCommit(wt, "pickman/src/r1.txt", "r1\n", "r1")
			must(trackerfix.tr(f, wt, { "finish", "c0010" }), "finish c0010")

			-- After risky c0010 finishes, work next asks for c0010's per-layer code review
			local next1 =
				must(trackerfix.tr(f, wt, { "work", "next", "R0010" }), "work next after risky finish")
			t.expect(string.find(next1, "review", 1, true) ~= nil).toBe(true)
			t.expect(string.find(next1, "c0010", 1, true) ~= nil).toBe(true)

			-- Once c0010's review is settled, work next advances to start layer 2
			local sha1 = (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))
			local revRel = ".trackers/pickman/issues/active/c0010/review-001.md"
			fs.writeFile(`{wt}/{revRel}`, `# Review 001\nVerdict: approve\nInputs: {sha1}\n`)
			must(
				trackerfix.tr(f, wt, { "commit", "-m", "c0010: review-001", "--phase", "code-review" }),
				"commit review-001"
			)
			local next2 =
				must(trackerfix.tr(f, wt, { "work", "next", "R0010" }), "work next after risky review")
			t.expect(string.find(next2, "start R0010", 1, true) ~= nil).toBe(true)

			-- After normal c0020 finishes, work next goes straight to trace-001.md (no per-layer review for normal)
			must(trackerfix.tr(f, wt, { "start", "R0010" }), "start l2")
			writeAndCommit(wt, "pickman/src/n2.txt", "n2\n", "n2")
			must(trackerfix.tr(f, wt, { "finish", "c0020" }), "finish c0020")
			local next3 =
				must(trackerfix.tr(f, wt, { "work", "next", "R0010" }), "work next after normal finish")
			t.expect(string.find(next3, "trace-001.md", 1, true) ~= nil).toBe(true)
		end
	)
end)
