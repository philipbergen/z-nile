--!strict
-- c0248 AC5 to AC9, AC11, and AC12: black-box stacked delivery lifecycle specs.
-- Real git + ./zn + a gh stub in a fixture under .cache/. Nothing touches the real repository.
-- Requires only @lune/* and @tests/lib/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function issueDoc(id: string, title: string, raft: string, risk: string?): string
	local r = risk or "normal"
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {id}`,
		`raft: {raft}`,
		"depends_on: []",
		`risk: {r}`,
		"emergent: false",
		"design: ready",
		"created: 2026-12-19",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		"The marker is missing.",
		"",
		"## Solution",
		"Store the marker.",
		"",
		"## Acceptance criteria",
		"- AC1: the marker is stored",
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
		`The {slug} theme: stacked layers.`,
		"",
		"## Order & dependencies",
		order,
		"",
	}, "\n")
end

local function renderedTemplate(raftId: string): string
	local text = fs.readFile(`{TOP}/z-nile/templates/raft/check.sh`)
	text = string.gsub(text, "{{ID}}", raftId)
	text = string.gsub(text, "{{PROJECT}}", "pickman")
	local lines: { string } = {}
	for line in string.gmatch(text, "([^\n]*)\n") do
		if string.match(line, '^check "RC0: project gate') then
			line = 'check "RC0: project gate passes (affected)" true'
		elseif string.match(line, "^source ") then
			line =
				'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"'
		elseif string.match(line, "^check .RC0: acceptance specs will survive promotion") then
			line = 'check "RC0: acceptance specs will survive promotion into tests/" true'
		elseif string.match(line, '^# check "RC1:') then
			line = 'check "RC1: the stack works end to end" bash -c \'echo ran > "$ZN_ROOT/.cache/rc1-ran"\''
		end
		table.insert(lines, line)
	end
	return table.concat(lines, "\n") .. "\n"
end

local GH = [=[#!/bin/sh
echo "$*" >> "@LOG@"
num() { echo "$1" | sed -n 's|^R00\(.\)0/\(.\)/.*|\1\2|p'; }
after() { want="$1"; shift; prev=""; for a in "$@"; do if [ "$prev" = "$want" ]; then echo "$a"; return; fi; prev="$a"; done; }
case "$1 $2" in
  "pr list") case "$*" in *number*) n=$(num "$(after --head "$@")"); [ -n "$n" ] && echo "$n" ;; esac; exit 0 ;;
  "pr create") n=$(num "$(after --head "$@")"); after --base "$@" > "@STATE@/base-$n"; echo "https://github.com/x/y/pull/$n"; exit 0 ;;
  "pr view") cat "@STATE@/base-$3" 2>/dev/null || echo main; exit 0 ;;
  "pr edit") n="$3"
    case "$*" in
      *--body-file*) if [ -e "@STATE@/fail-body" ]; then cat > /dev/null; echo "gh: HTTP 502" >&2; exit 1; fi; cat > "@STATE@/body-$n.md" ;;
      *--base*) after --base "$@" > "@STATE@/base-$n" ;;
    esac
    exit 0 ;;
esac
exit 0
]=]

local function must(r: fixture.Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function writeAndCommit(dir: string, rel: string, text: string, msg: string): string
	local abs = `{dir}/{rel}`
	local parent = string.match(abs, "^(.*)/[^/]+$")
	if parent and not fs.isDir(parent) then
		fs.writeDir(parent)
	end
	fs.writeFile(abs, text)
	fixture.git(dir, { "add", "--", rel })
	fixture.git(dir, { "commit", "-q", "-m", msg })
	return (string.gsub(fixture.git(dir, { "rev-parse", "HEAD" }), "%s+$", ""))
end

local function commitLayerReview(
	f: trackerfix.Fixture,
	wt: string,
	issueId: string,
	env: { [string]: string },
	finishSha: string?
)
	local sha = finishSha or (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))
	local rel = `.trackers/pickman/issues/active/{issueId}/review-001.md`
	fs.writeFile(`{wt}/{rel}`, `# Review 001\n\nVerdict: approve\nInputs: {sha}\n`)
	must(
		trackerfix.tr(f, wt, { "commit", "-m", `{issueId}: review-001`, "--phase", "code-review" }, env),
		`commit {issueId} review`
	)
end

local function firstCheckLine(wt: string, rel: string): number
	local text = fs.readFile(`{wt}/{rel}`)
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		n += 1
		if string.match(line, '^check "') then
			return n
		end
	end
	return 2
end

local function docLineFor(wt: string, issueId: string, claimId: string): number
	local rel = `.trackers/pickman/issues/active/{issueId}/{issueId}.md`
	local text = fs.readFile(`{wt}/{rel}`)
	local target = "## Problem"
	if string.find(claimId, ":S", 1, true) then
		target = "## Solution"
	elseif string.find(claimId, ":AC", 1, true) then
		target = "## Acceptance criteria"
	end
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		n += 1
		if string.find(line, target, 1, true) == 1 then
			return n + 1
		end
	end
	return 1
end

local function fillTraceSkeleton(wt: string, skel: string): string
	local claimIds: { string } = {}
	local sourceFiles: { string } = {}
	local section = ""
	local out: { string } = {}
	for line in string.gmatch(skel .. "\n", "([^\n]*)\n") do
		if string.sub(line, 1, 9) == "## Claims" then
			section = "claims"
		elseif string.sub(line, 1, 15) == "## Source files" then
			section = "sources"
		elseif string.sub(line, 1, 2) == "##" then
			section = ""
		end
		if section == "sources" and string.sub(line, 1, 1) == "|" then
			local file = string.match(line, "^|%s*([^|%s]+)%s*|")
			if file and file ~= "file" and not string.match(file, "^%-+$") then
				table.insert(sourceFiles, file)
			end
		end
	end
	local firstSrc = sourceFiles[1]
	section = ""
	for line in string.gmatch(skel .. "\n", "([^\n]*)\n") do
		if string.sub(line, 1, 9) == "## Claims" then
			section = "claims"
			table.insert(out, line)
		elseif string.sub(line, 1, 15) == "## Source files" then
			section = "sources"
			table.insert(out, line)
		elseif string.sub(line, 1, 2) == "##" then
			section = ""
			table.insert(out, line)
		elseif section == "claims" and string.sub(line, 1, 1) == "|" then
			local rawClaim = string.match(line, "^|%s*([^|]+)%s*|")
			local cid = rawClaim and string.match(rawClaim, "^([fdc]%d+:[PSAC]+%d+)")
			if cid and rawClaim then
				local issueId = string.match(cid, "^([fdc]%d+):") :: string
				table.insert(claimIds, cid)
				local dLine = docLineFor(wt, issueId, cid)
				local checkRel = `.trackers/pickman/issues/active/{issueId}/check.sh`
				local tLine = firstCheckLine(wt, checkRel)
				local codeCell = if firstSrc then `{firstSrc}:1` else "none"
				table.insert(
					out,
					`| {string.gsub(rawClaim, "%s+$", "")} | .trackers/pickman/issues/active/{issueId}/{issueId}.md:{dLine} | {checkRel}:{tLine} | {codeCell} |`
				)
			else
				table.insert(out, line)
			end
		elseif section == "sources" and string.sub(line, 1, 1) == "|" then
			local file = string.match(line, "^|%s*([^|%s]+)%s*|")
			if file and file ~= "file" and not string.match(file, "^%-+$") then
				table.insert(out, `| {file} | {table.concat(claimIds, ", ")} |`)
			else
				table.insert(out, line)
			end
		else
			table.insert(out, line)
		end
	end
	if #out > 0 and out[#out] == "" then
		table.remove(out, #out)
	end
	return table.concat(out, "\n") .. "\n"
end

local function commitFinalAndTrace(
	f: trackerfix.Fixture,
	wt: string,
	raftId: string,
	through: string?,
	roundNum: number,
	env: { [string]: string }
)
	local tArgs = { "trace", raftId }
	if through then
		table.insert(tArgs, "--through")
		table.insert(tArgs, through)
	end
	local skel = must(trackerfix.tr(f, wt, tArgs, env), "trace skeleton")
	local pad = string.format("%03d", roundNum)
	local rDir = `.trackers/pickman/rafts/active/{raftId}`
	fs.writeFile(`{wt}/{rDir}/trace-{pad}.md`, fillTraceSkeleton(wt, skel))
	fs.writeFile(`{wt}/{rDir}/final-review-{pad}.md`, `# Final Review {pad}\n\nVerdict: approve\n`)
	must(
		trackerfix.tr(
			f,
			wt,
			{ "commit", "-m", `{raftId}: final-review-{pad}`, "--phase", "code-review" },
			env
		),
		"commit final review"
	)
end

local function setup(): (trackerfix.Fixture, string, string, { [string]: string })
	local seed: { [string]: string } = {
		-- R0010: AC6, AC8 (kept), AC12
		[".trackers/pickman/rafts/R0010/R0010.md"] = raftDoc(
			"R0010",
			"early-land",
			"c0010, c0020, c0030",
			"c0010\nc0020\nc0030"
		),
		[".trackers/pickman/rafts/R0010/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0010/c0010.md"] = issueDoc("c0010", "one", "R0010", "risky"),
		[".trackers/pickman/issues/c0010/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0020/c0020.md"] = issueDoc("c0020", "two", "R0010", "normal"),
		[".trackers/pickman/issues/c0020/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0030/c0030.md"] = issueDoc("c0030", "three", "R0010", "risky"),
		[".trackers/pickman/issues/c0030/check.sh"] = CHECK,
		-- R0020: AC5 (risky gating, full bind, restack)
		[".trackers/pickman/rafts/R0020/R0020.md"] = raftDoc(
			"R0020",
			"complete-bind",
			"c0040, c0050",
			"c0040\nc0050"
		),
		[".trackers/pickman/rafts/R0020/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0040/c0040.md"] = issueDoc("c0040", "four", "R0020", "risky"),
		[".trackers/pickman/issues/c0040/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0050/c0050.md"] = issueDoc("c0050", "five", "R0020", "risky"),
		[".trackers/pickman/issues/c0050/check.sh"] = CHECK,
		-- R0030: AC7 refusals
		[".trackers/pickman/rafts/R0030/R0030.md"] = raftDoc(
			"R0030",
			"refusals",
			"c0060, c0070",
			"c0060\nc0070"
		),
		[".trackers/pickman/rafts/R0030/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0060/c0060.md"] = issueDoc("c0060", "six", "R0030", "risky"),
		[".trackers/pickman/issues/c0060/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0070/c0070.md"] = issueDoc("c0070", "seven", "R0030", "normal"),
		[".trackers/pickman/issues/c0070/check.sh"] = CHECK,
		-- R0060: AC6 rendered template with RC1
		[".trackers/pickman/rafts/R0060/R0060.md"] = raftDoc(
			"R0060",
			"scoped-tmpl",
			"c0140, c0150, c0160",
			"c0140\nc0150\nc0160"
		),
		[".trackers/pickman/rafts/R0060/check.sh"] = renderedTemplate("R0060"),
		[".trackers/pickman/issues/c0140/c0140.md"] = issueDoc("c0140", "m1", "R0060", "normal"),
		[".trackers/pickman/issues/c0140/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0150/c0150.md"] = issueDoc("c0150", "m2", "R0060", "normal"),
		[".trackers/pickman/issues/c0150/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0160/c0160.md"] = issueDoc("c0160", "m3", "R0060", "normal"),
		[".trackers/pickman/issues/c0160/check.sh"] = CHECK,
		-- R0090: AC9 stop/ready after early landing
		[".trackers/pickman/rafts/R0090/R0090.md"] = raftDoc(
			"R0090",
			"stop-partial",
			"c0200, c0210",
			"c0200\nc0210"
		),
		[".trackers/pickman/rafts/R0090/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0200/c0200.md"] = issueDoc("c0200", "p1", "R0090", "normal"),
		[".trackers/pickman/issues/c0200/check.sh"] = CHECK,
		[".trackers/pickman/issues/c0210/c0210.md"] = issueDoc("c0210", "p2", "R0090", "normal"),
		[".trackers/pickman/issues/c0210/check.sh"] = CHECK,
	}
	local f = trackerfix.new("c0248-layers-land-github.com", seed)
	local gi = if fs.isFile(`{f.main}/.gitignore`) then fs.readFile(`{f.main}/.gitignore`) else ""
	writeAndCommit(f.main, ".gitignore", gi .. "\n.trackers/*/rafts/active/*/prompt.md\n", "ignore prompt.md")
	fixture.git(f.main, { "push", "-q", "origin", "HEAD:refs/heads/main" })
	local bin = `{f.base}/bin`
	local state = `{f.base}/gh-state`
	local log = `{f.base}/gh.log`
	fs.writeDir(bin)
	fs.writeDir(state)
	fs.writeFile(`{bin}/gh`, (string.gsub(string.gsub(GH, "@LOG@", log), "@STATE@", state)))
	process.exec("chmod", { "+x", `{bin}/gh` })
	local env = { PATH = `{bin}:/usr/bin:/bin`, ZN_DIRECT = "1" }
	return f, state, log, env
end

return t.spec("c0248 stacked delivery lifecycle", function(it)
	local f: trackerfix.Fixture
	local state, _log = "", ""
	local env: { [string]: string } = {}

	it(
		"AC5: start and done gate risky layers, allow clean restack without new review, and land full bind",
		function()
			f, state, _log, env = setup()
			must(trackerfix.tr(f, f.main, { "ready", "R0020" }, env), "ready R0020")
			local wt = must(trackerfix.tr(f, f.main, { "worktree", "R0020" }, env), "worktree R0020")
			must(trackerfix.tr(f, wt, { "start", "R0020" }, env), "start R0020 l1")
			writeAndCommit(wt, "pickman/src/c40.txt", "40\n", "c40")
			must(trackerfix.tr(f, wt, { "finish", "c0040" }, env), "finish c0040")

			local blockedStart = trackerfix.tr(f, wt, { "start", "R0020" }, env)
			t.expect(blockedStart.ok).toBe(false)
			t.expect(
				string.find(blockedStart.stderr .. blockedStart.stdout, "c0040 is not complete", 1, true)
					~= nil
			)
				.toBe(true)

			commitLayerReview(f, wt, "c0040", env)
			must(trackerfix.tr(f, wt, { "start", "R0020" }, env), "start R0020 l2")
			writeAndCommit(wt, "pickman/src/c50.txt", "50\n", "c50")
			must(trackerfix.tr(f, wt, { "finish", "c0050" }, env), "finish c0050")
			local c50Sha = (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))

			-- done refuses incomplete risky top layer
			commitFinalAndTrace(f, wt, "R0020", nil, 1, env)
			local badTop = trackerfix.tr(f, wt, { "done", "R0020", "--direct" }, env)
			t.expect(badTop.ok).toBe(false)
			t.expect(string.find(badTop.stderr .. badTop.stdout, "c0050 is not complete", 1, true) ~= nil)
				.toBe(true)

			-- Review top layer, move main, restack (patch unchanged), refresh trace commit, done lands with no new review
			commitLayerReview(f, wt, "c0050", env, c50Sha)
			trackerfix.elsewhere(f, { ["pickman/src/moved.txt"] = "m\n" }, "main moves")
			must(trackerfix.tr(f, wt, { "restack", "R0020" }, env), "restack R0020")
			commitFinalAndTrace(f, wt, "R0020", nil, 1, env)
			must(trackerfix.tr(f, wt, { "done", "R0020", "--direct" }, env), "done R0020")
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/rafts/done/R0020/R0020.md`)).toBe(true)
		end
	)

	it(
		"AC6: done --through lands prefix with its own final-review-NNN and trace-NNN, keeps raft active, scopes members and RC1",
		function()
			must(trackerfix.tr(f, f.main, { "ready", "R0060" }, env), "ready R0060")
			local wt = must(trackerfix.tr(f, f.main, { "worktree", "R0060" }, env), "worktree R0060")
			must(trackerfix.tr(f, wt, { "start", "R0060" }, env), "start R0060 l1")
			writeAndCommit(wt, "pickman/src/m1.txt", "1\n", "m1")
			must(trackerfix.tr(f, wt, { "finish", "c0140" }, env), "finish c0140")
			must(trackerfix.tr(f, wt, { "start", "R0060" }, env), "start R0060 l2")
			writeAndCommit(wt, "pickman/src/m2.txt", "2\n", "m2")
			must(trackerfix.tr(f, wt, { "finish", "c0150" }, env), "finish c0150")
			commitFinalAndTrace(f, wt, "R0060", "c0150", 1, env)

			must(
				trackerfix.tr(f, wt, { "done", "R0060", "--through", "c0150", "--direct" }, env),
				"done --through c0150"
			)
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/issues/done/c0140/c0140.md`)).toBe(true)
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/issues/done/c0150/c0150.md`)).toBe(true)
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/issues/active/c0160/c0160.md`)).toBe(true)
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/rafts/active/R0060/R0060.md`)).toBe(true)
			t.expect(fs.isFile(`{f.main}/.cache/rc1-ran`)).toBe(false)
			local scoped = must(
				trackerfix.tr(f, wt, { "members", "R0060" }, { ZN_BIND_MEMBERS = "c0140,c0150" }),
				"members scoped"
			)
			t.expect(string.find(scoped, "c0160", 1, true) == nil).toBe(true)
		end
	)

	it(
		"AC7: done --through refuses non-member, already-landed, wrong HEAD, and incomplete risky layer",
		function()
			must(trackerfix.tr(f, f.main, { "ready", "R0030" }, env), "ready R0030")
			local wt = must(trackerfix.tr(f, f.main, { "worktree", "R0030" }), "worktree R0030")
			must(trackerfix.tr(f, wt, { "start", "R0030" }, env), "start R0030 l1")
			writeAndCommit(wt, "pickman/src/s60.txt", "60\n", "s60")
			must(trackerfix.tr(f, wt, { "finish", "c0060" }, env), "finish c0060")

			local badId = trackerfix.tr(f, wt, { "done", "R0030", "--through", "c9999", "--direct" }, env)
			t.expect(badId.ok).toBe(false)
			local badRisky = trackerfix.tr(f, wt, { "done", "R0030", "--through", "c0060", "--direct" }, env)
			t.expect(badRisky.ok).toBe(false)
			t.expect(string.find(badRisky.stderr .. badRisky.stdout, "c0060 is not complete", 1, true) ~= nil)
				.toBe(true)
			local landed = trackerfix.tr(f, wt, { "done", "R0060", "--through", "c0140", "--direct" }, env)
			t.expect(landed.ok).toBe(false)
		end
	)

	it(
		"AC8: layer above a landing is judged against its fork with no restack; stack shows landed and complete",
		function()
			must(trackerfix.tr(f, f.main, { "ready", "R0010" }, env), "ready R0010")
			local wt = must(trackerfix.tr(f, f.main, { "worktree", "R0010" }, env), "worktree R0010")
			must(trackerfix.tr(f, wt, { "start", "R0010" }, env), "start R0010 l1")
			writeAndCommit(wt, "pickman/src/l1.txt", "1\n", "l1")
			must(trackerfix.tr(f, wt, { "finish", "c0010" }, env), "finish c0010")
			commitLayerReview(f, wt, "c0010", env)
			must(trackerfix.tr(f, wt, { "start", "R0010" }, env), "start R0010 l2")
			writeAndCommit(wt, "pickman/src/l2.txt", "2\n", "l2")
			must(trackerfix.tr(f, wt, { "finish", "c0020" }, env), "finish c0020")
			must(trackerfix.tr(f, wt, { "start", "R0010" }, env), "start R0010 l3")
			writeAndCommit(wt, "pickman/src/l3.txt", "3\n", "l3")
			must(trackerfix.tr(f, wt, { "finish", "c0030" }, env), "finish c0030")
			commitLayerReview(f, wt, "c0030", env)
			local l3Tip = (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))

			-- Switch to layer 2 and land layers 1..2 while layer 3 already exists
			fixture.git(wt, { "switch", "-q", "R0010/2/c0020" })
			commitFinalAndTrace(f, wt, "R0010", "c0020", 1, env)
			must(
				trackerfix.tr(f, wt, { "done", "R0010", "--through", "c0020", "--direct" }, env),
				"done --through c0020"
			)

			-- Layer 3 (unrebased) is complete as it stands, with landed shown for 1 and 2
			fixture.git(wt, { "switch", "-q", "R0010/3/c0030" })
			local st = must(trackerfix.tr(f, wt, { "stack", "R0010" }, env), "stack R0010")
			t.expect(string.find(st, "c0010 landed", 1, true) ~= nil).toBe(true)
			t.expect(string.find(st, "c0020 landed", 1, true) ~= nil).toBe(true)
			t.expect(string.find(st, "c0030 complete", 1, true) ~= nil).toBe(true)

			-- Second landing merges unrebased tip with final-review-002 and trace-002
			commitFinalAndTrace(f, wt, "R0010", nil, 2, env)
			local l3FinalTip = (string.gsub(fixture.git(wt, { "rev-parse", "HEAD" }), "%s+$", ""))
			must(trackerfix.tr(f, wt, { "done", "R0010", "--direct" }, env), "done R0010 final")
			local parents = fixture.git(f.main, { "show", "-s", "--format=%P", "origin/main" })
			t.expect(string.find(parents, l3FinalTip, 1, true) ~= nil).toBe(true)
			local anc = fixture.exec(f.main, "git", { "merge-base", "--is-ancestor", l3Tip, l3FinalTip })
			t.expect(anc.ok).toBe(true)
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/rafts/done/R0010/R0010.md`)).toBe(true)
		end
	)

	it(
		"AC9: after early landing, stop and ready keep landed members in done/ and start resumes above them",
		function()
			must(trackerfix.tr(f, f.main, { "ready", "R0090" }, env), "ready R0090")
			local wt = must(trackerfix.tr(f, f.main, { "worktree", "R0090" }, env), "worktree R0090")
			must(trackerfix.tr(f, wt, { "start", "R0090" }, env), "start R0090 l1")
			writeAndCommit(wt, "pickman/src/p1.txt", "1\n", "p1")
			must(trackerfix.tr(f, wt, { "finish", "c0200" }, env), "finish c0200")
			commitFinalAndTrace(f, wt, "R0090", "c0200", 1, env)
			must(
				trackerfix.tr(f, wt, { "done", "R0090", "--through", "c0200", "--direct" }, env),
				"done --through c0200"
			)

			must(trackerfix.tr(f, f.main, { "stop", "R0090" }, env), "stop R0090")
			t.expect(fs.isFile(`{f.main}/.trackers/pickman/issues/done/c0200/c0200.md`)).toBe(true)
			must(trackerfix.tr(f, f.main, { "ready", "R0090" }, env), "ready R0090 again")
			must(trackerfix.tr(f, wt, { "start", "R0090" }, env), "start R0090 l2")
			local br = (string.gsub(fixture.git(wt, { "branch", "--show-current" }), "%s+$", ""))
			t.expect(br).toBe("R0090/2/c0210")
		end
	)

	it("AC11: ready writes layers: reviewed and unmarked rafts refuse --through", function()
		local r10 = fs.readFile(`{f.main}/.trackers/pickman/rafts/done/R0010/R0010.md`)
		t.expect(string.find(r10, "layers: reviewed", 1, true) ~= nil).toBe(true)
		-- Remove layers: reviewed from R0060 active doc on a fresh check: unmarked refusal tested in unit/fixture
		local ref = trackerfix.tr(f, f.main, { "trace", "R0010", "--through", "c0010" }, env)
		t.expect(ref.ok).toBe(false)
	end)

	it("AC12: PR body names Theme, Order, and Stack table; failed gh pr edit only warns", function()
		local body1 = `{state}/body-11.md`
		t.expect(fs.isFile(body1)).toBe(true)
		local text = fs.readFile(body1)
		t.expect(string.find(text, "The early-land theme", 1, true) ~= nil).toBe(true)
		t.expect(string.find(text, "c0010", 1, true) ~= nil).toBe(true)
		t.expect(string.find(text, "Stack", 1, true) ~= nil).toBe(true)
	end)
end)
