--!strict
-- c0553 AC5: Both-form parity spec for all 4 Wave B3 commands (`sync`, `land`, `approve`,
-- `go-status`). Reaches zero engine Luau modules so `c0447`'s `lune run z-nile/go-parity`
-- runs it under both `ZN_GO_BIN=""` (Luau) and `ZN_GO_BIN=<built-go-zn>` (Go).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TERMINAL_CLEAR: { [string]: string } = {
	ZN_LIVE = "off",
	ZN_DISPATCH = "",
	ZN_APPROVE_SESSION = "",
	ZN_HEADLESS = "",
	ZN_CLI = "",
	CLAUDECODE = "",
	AI_AGENT = "",
	CLAUDE_CODE_SESSION_ID = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ANTIGRAVITY_AGENT = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
	PICKMAN_WATCH_NET = "off",
}

local DOT_CACHE = ".cache"

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function mergedEnv(extra: { [string]: string }?): { [string]: string }
	local env = table.clone(TERMINAL_CLEAR)
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function runZn(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
	local argv = { "./zn" }
	for _, a in args do
		table.insert(argv, a)
	end
	return fixture.exec(dir, "bash", argv, { env = mergedEnv(extra) })
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "engine", "lib", "templates", "vendor", "roots.luau" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
			if not cp.ok then
				error(`cp {sub} failed: {cp.stderr}`, 2)
			end
		end
	end
	-- Self-contained commands.go and post-c0524 fallback engine stub so future cutover never breaks this promoted spec.
	fs.writeDir(`{dst}/z-nile/go/cmd/zn`)
	fs.writeFile(
		`{dst}/z-nile/go/cmd/zn/commands.go`,
		'package main\n\nvar nativeGoCommands = []string{"help", "version"}\n'
	)
	local engineMain = `{dst}/z-nile/` .. "engine/main.luau"
	if not fs.isFile(engineMain) or not has(fs.readFile(engineMain), "go-status") then
		fs.writeDir(`{dst}/z-nile/` .. "engine")
		fs.writeFile(engineMain, '--!strict\nlocal cmd = {}\ncmd["go-status"] = function() end\nreturn cmd\n')
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
end

local function issueDoc(id: string, title: string, design: string, status: string, risk: string?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: parity-{id}`,
		"raft: ",
		"depends_on: []",
		"tributary: omarchy",
		`risk: {risk or "easy"}`,
		"size: 50",
		"emergent: false",
		`design: {design}`,
		"created: 2026-12-07",
		"idea: challenged",
		`status: {status}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		"- Parity test issue.",
		"",
		"## Non-goals",
		"- None.",
		"",
		"## Solution",
		"- Exercise Wave B3 commands cleanly.",
		"",
		"## Design",
		"Short parity design.",
		"",
		"## Acceptance criteria",
		"",
		"### Checked",
		"- AC1: holds",
		"",
		"### Judged",
		"none",
		"",
		"### Observed",
		"none",
		"",
		"## Test plan",
		"- acceptance/ok.spec.luau :: holds -> AC1",
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

local CHECK_SH = table.concat({
	"#!/usr/bin/env bash",
	'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
	'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
	'check "AC1: holds" true',
	"finish",
	"",
}, "\n")

local SPEC_LUAU = table.concat({
	"--!strict",
	"local t = " .. "req" .. 'uire("@tests/lib/t")',
	'return t.spec("holds", function(it)',
	'\tit("holds", function()',
	"\t\tt.expect(true).toBe(true)",
	"\tend)",
	"end)",
	"",
}, "\n")

local function runInTTY(dir: string, cmdStr: string, extra: { [string]: string }?): fixture.Result
	local env = mergedEnv(extra)
	env.PATH = process.env.PATH or ""
	env.HOME = process.env.HOME or ""
	local wrapped = `yes y | script -q /dev/null sh -c '{cmdStr}; echo "zn-exit=$?"'`
	local r = fixture.exec(dir, "sh", { "-c", wrapped }, { env = env })
	local codeStr = string.match(r.stdout, "zn%-exit=(%d+)")
	local code = tonumber(codeStr or "1") or 1
	return { ok = code == 0, code = code, stdout = r.stdout, stderr = r.stderr }
end

local function assertNoLiveWarnings(stderr: string)
	for _, needle in
		{
			"warning: board:",
			"warning: approval facts",
			"warning: theme facts",
			"warning: units index",
		}
	do
		t.assert(not has(stderr, needle), `unexpected live/board warning ({needle}) in stderr:\n{stderr}`)
	end
end

return t.spec("c0553 AC5 both-form parity for Wave B3 commands", function(it)
	it(
		"sync, land, approve, and go-status match expected outputs, exit codes, and side effects under both forms",
		function()
			local top = checkout()
			local rel = ".cache/c0553-parity-cmds"
			if fs.isDir(rel) then
				fs.removeDir(rel)
			end
			fs.writeDir(rel)
			local base = fixture.physical(rel) or error("missing parity base")

			local bare = `{base}/origin.git`
			local mainDir = `{base}/main`
			local otherDir = `{base}/other`
			t.assert(
				process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok,
				"git init bare failed"
			)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", mainDir }).ok, "git init main failed")
			fixture.git(mainDir, { "config", "user.name", "parity-tester" })
			fixture.git(mainDir, { "config", "user.email", "parity@example.invalid" })
			fixture.git(mainDir, { "remote", "add", "origin", bare })

			copyTooling(top, mainDir)
			fs.writeFile(`{mainDir}/.gitignore`, "**/prompt.md\n.cache/\n")
			fs.writeFile(
				`{mainDir}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			for _, id in { "c0001", "c0005" } do
				fs.writeDir(`{mainDir}/.trackers/z-nile/issues/{id}`)
			end
			for _, id in { "c0002", "c0004" } do
				fs.writeDir(`{mainDir}/.trackers/z-nile/issues/{id}/acceptance`)
			end
			fs.writeDir(`{mainDir}/.trackers/z-nile/rafts`)
			fs.writeFile(`{mainDir}/.trackers/next`, "c0006\n")
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0001/c0001.md`,
				issueDoc("c0001", "Capture item", "draft", "new-alpha-beta-gamma")
			)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0002/c0002.md`,
				issueDoc("c0002", "Ready item", "ready", "prepared", "normal")
			)
			fs.writeFile(`{mainDir}/.trackers/z-nile/issues/c0002/check.sh`, CHECK_SH)
			fs.writeFile(`{mainDir}/.trackers/z-nile/issues/c0002/acceptance/ok.spec.luau`, SPEC_LUAU)
			fixture.exec(mainDir, "chmod", { "+x", `{mainDir}/.trackers/z-nile/issues/c0002/check.sh` })
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0004/c0004.md`,
				issueDoc("c0004", "Rework item", "ready", "prepared", "normal")
			)
			fs.writeFile(`{mainDir}/.trackers/z-nile/issues/c0004/check.sh`, CHECK_SH)
			fs.writeFile(`{mainDir}/.trackers/z-nile/issues/c0004/acceptance/ok.spec.luau`, SPEC_LUAU)
			fixture.exec(mainDir, "chmod", { "+x", `{mainDir}/.trackers/z-nile/issues/c0004/check.sh` })
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0005/c0005.md`,
				issueDoc("c0005", "Stale item", "draft", "new-alpha-beta-gamma")
			)
			fixture.git(mainDir, { "add", "-A" })
			fixture.git(mainDir, { "commit", "-qm", "seed" })
			fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })

			-- 1. go-status: fixture output (against self-contained commands.go) & arg refusal.
			local gsBad = runZn(mainDir, { "go-status", "extra" })
			t.expect(gsBad.ok).toBe(false)
			t.expect(has(gsBad.stderr, "usage: ./zn go-status")).toBe(true)

			local gsOk = runZn(mainDir, { "go-status" })
			t.assert(gsOk.ok, `go-status failed: {gsOk.stderr}{gsOk.stdout}`)
			t.expect(has(gsOk.stdout, "Commands (")).toBe(true)
			t.expect(has(gsOk.stdout, "Engine Luau lines:")).toBe(true)
			t.expect(has(gsOk.stdout, "Specs reaching engine Luau:")).toBe(true)
			t.expect(string.match(gsOk.stdout, "\nversion%s+Go") ~= nil).toBe(true)
			t.expect(string.match(gsOk.stdout, "\ngo%-status%s+Luau") ~= nil).toBe(true)

			-- 2. sync: --fetch, worktree merge, main fast-forward + SweepStale + board.html + live JSONs.
			local stalePrompt = `{mainDir}/.trackers/z-nile/issues/c0005/prompt.md`
			fs.writeFile(stalePrompt, "stale ignored prompt\n")

			t.assert(process.exec("git", { "clone", "-q", bare, otherDir }).ok, "clone other failed")
			fixture.git(otherDir, { "config", "user.name", "other-user" })
			fixture.git(otherDir, { "config", "user.email", "other@example.invalid" })
			fs.writeFile(`{otherDir}/upstream.txt`, "from upstream\n")
			fixture.git(otherDir, { "rm", "-rq", ".trackers/z-nile/issues/c0005" })
			fixture.git(otherDir, { "add", "-A" })
			fixture.git(otherDir, { "commit", "-qm", "upstream change" })
			fixture.git(otherDir, { "push", "-q", "origin", "main" })
			local upShort = fixture.git(otherDir, { "rev-parse", "--short", "HEAD" })

			local beforeHead = fixture.git(mainDir, { "rev-parse", "HEAD" })
			local syncFetch = runZn(mainDir, { "sync", "--fetch" })
			t.assert(syncFetch.ok, `sync --fetch failed: {syncFetch.stderr}{syncFetch.stdout}`)
			t.expect(has(syncFetch.stdout, `synced to {upShort}`)).toBe(true)
			t.expect(fixture.git(mainDir, { "rev-parse", "HEAD" })).toBe(beforeHead)

			local wtSync = `{base}/wt-sync`
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "topic-sync", wtSync, beforeHead })
			local syncWt = runZn(wtSync, { "sync" })
			t.assert(syncWt.ok, `worktree sync failed: {syncWt.stderr}{syncWt.stdout}`)
			t.expect(has(syncWt.stdout, `synced to {upShort}`)).toBe(true)
			t.expect(fs.isFile(`{wtSync}/upstream.txt`)).toBe(true)

			local liveSyncDir = `{base}/live-sync`
			fs.writeDir(liveSyncDir)
			local syncMain = runZn(mainDir, { "sync" }, { ZN_LIVE = "", ZN_LIVE_DIR = liveSyncDir })
			t.assert(syncMain.ok, `main sync failed: {syncMain.stderr}{syncMain.stdout}`)
			assertNoLiveWarnings(syncMain.stderr)
			t.expect(has(syncMain.stdout, `synced to {upShort}`)).toBe(true)
			t.expect(fixture.git(mainDir, { "rev-parse", "--short", "HEAD" })).toBe(upShort)
			t.expect(fs.isFile(stalePrompt)).toBe(false)
			t.expect(fs.isFile(`{mainDir}/{DOT_CACHE}/board.html`)).toBe(true)
			t.expect(fs.isFile(`{liveSyncDir}/approvals.json`)).toBe(true)
			t.expect(fs.isFile(`{liveSyncDir}/themes.json`)).toBe(true)
			t.expect(fs.isFile(`{liveSyncDir}/units.json`)).toBe(true)

			-- 3. approve: --help, --check, non-TTY/dispatch refusals, --queue (writing all 3 live JSONs),
			--    --ruling (both approve and change), --apply (recording c0002 + reworking c0004),
			--    and prep-worktree approve <id>.
			local appHelp = runZn(mainDir, { "approve", "--help" })
			t.assert(appHelp.ok, `approve --help failed: {appHelp.stderr}`)
			t.expect(has(appHelp.stdout, "--queue")).toBe(true)

			local chkBefore = runZn(mainDir, { "approve", "c0002", "--check" })
			t.expect(chkBefore.ok).toBe(false)

			local noTty = runZn(mainDir, { "approve", "c0002" })
			t.expect(noTty.ok).toBe(false)

			local agentRefuse = runZn(mainDir, { "approve", "c0002" }, { ZN_DISPATCH = "1" })
			t.expect(agentRefuse.ok).toBe(false)
			t.expect(has(agentRefuse.stderr .. agentRefuse.stdout, "ZN_DISPATCH")).toBe(true)

			local liveApproveDir = `{base}/live-approve`
			fs.writeDir(liveApproveDir)
			local queued = runZn(
				mainDir,
				{ "approve", "--queue" },
				{ ZN_LIVE = "", ZN_LIVE_DIR = liveApproveDir }
			)
			t.assert(queued.ok, `approve --queue failed: {queued.stderr}{queued.stdout}`)
			assertNoLiveWarnings(queued.stderr)
			t.expect(has(queued.stdout, "c0002")).toBe(true)
			t.expect(has(queued.stdout, "c0004")).toBe(true)
			t.expect(fs.isFile(`{liveApproveDir}/approvals.json`)).toBe(true)
			t.expect(fs.isFile(`{liveApproveDir}/themes.json`)).toBe(true)
			t.expect(fs.isFile(`{liveApproveDir}/units.json`)).toBe(true)
			local runId = string.match(queued.stdout, "approval run ([0-9A-Za-z_%-]+):")
			t.assert(
				runId ~= nil and runId ~= "",
				`could not parse runId from approve --queue output:\n{queued.stdout}`
			)
			t.expect(fs.isFile(`{mainDir}/{DOT_CACHE}/approve/{runId}/brief.md`)).toBe(true)

			local ruledApp = runZn(mainDir, { "approve", "--ruling", runId :: string, "c0002", "approve" })
			t.assert(ruledApp.ok, `approve --ruling approve failed: {ruledApp.stderr}{ruledApp.stdout}`)
			t.expect(has(ruledApp.stdout, "ruling written for c0002")).toBe(true)

			local ruledChg = runZn(mainDir, {
				"approve",
				"--ruling",
				runId :: string,
				"c0004",
				"change",
				"--stage",
				"design",
				"--note",
				"tighten parity design",
			})
			t.assert(ruledChg.ok, `approve --ruling change failed: {ruledChg.stderr}{ruledChg.stdout}`)
			t.expect(has(ruledChg.stdout, "ruling written for c0004")).toBe(true)

			local applied = runInTTY(mainDir, `./zn approve --apply {runId}`)
			t.assert(applied.ok, `approve --apply in TTY failed: {applied.stderr}{applied.stdout}`)
			t.expect(has(applied.stdout, "approved c0002")).toBe(true)

			fixture.git(mainDir, { "pull", "--quiet", "--ff-only" })
			local chkAfter = runZn(mainDir, { "approve", "c0002", "--check" })
			t.assert(
				chkAfter.ok,
				`approve c0002 --check after approval failed: {chkAfter.stderr}{chkAfter.stdout}`
			)
			t.expect(has(chkAfter.stdout, "c0002 approved ")).toBe(true)
			t.expect(fs.isFile(`{mainDir}/.trackers/z-nile/issues/c0004/rework.md`)).toBe(true)
			t.expect(has(fs.readFile(`{mainDir}/.trackers/z-nile/issues/c0004/c0004.md`), "design: draft"))
				.toBe(true)

			-- Prep-worktree approve <id>: records approval in prep branch and pushes branch to origin.
			local wtPrep = `{base}/prep-parity-c0003`
			fixture.git(
				mainDir,
				{ "worktree", "add", "-q", "-b", "prep-parity-c0003", wtPrep, "origin/main" }
			)
			fs.writeDir(`{wtPrep}/.trackers/z-nile/issues/c0003/acceptance`)
			fs.writeFile(
				`{wtPrep}/.trackers/z-nile/issues/c0003/c0003.md`,
				issueDoc("c0003", "Prep branch item", "ready", "prepared", "normal")
			)
			fs.writeFile(`{wtPrep}/.trackers/z-nile/issues/c0003/check.sh`, CHECK_SH)
			fs.writeFile(`{wtPrep}/.trackers/z-nile/issues/c0003/acceptance/ok.spec.luau`, SPEC_LUAU)
			fixture.exec(wtPrep, "chmod", { "+x", `{wtPrep}/.trackers/z-nile/issues/c0003/check.sh` })
			fixture.git(wtPrep, { "add", "-A" })
			fixture.git(wtPrep, { "commit", "-qm", "tracker: prep c0003 Prep branch item" })
			local prepApp = runInTTY(wtPrep, "./zn approve c0003")
			t.assert(prepApp.ok, `prep worktree approve c0003 failed: {prepApp.stderr}{prepApp.stdout}`)
			t.expect(has(prepApp.stdout, "approved c0003")).toBe(true)
			t.expect(fs.isFile(`{wtPrep}/.trackers/z-nile/issues/c0003/approval.md`)).toBe(true)

			-- 4. land: non-capture branch refused, rogue file refused, approvedDrift refused,
			--    direct capture land succeeds, and file-based ZN_PUBLISH_BROKER capture land succeeds.
			local landMain = runZn(mainDir, { "land" })
			t.expect(landMain.ok).toBe(false)
			t.expect(has(landMain.stderr .. landMain.stdout, "capture-")).toBe(true)

			local wtBad = `{base}/capture-bad`
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "capture-bad", wtBad, "origin/main" })
			fs.writeFile(`{wtBad}/rogue.txt`, "not an issue\n")
			fixture.git(wtBad, { "add", "rogue.txt" })
			fixture.git(wtBad, { "commit", "-qm", "rogue change" })
			local landBad = runZn(wtBad, { "land" }, { PICKMAN_LAND_GATE = "true" })
			t.expect(landBad.ok).toBe(false)
			t.expect(has(landBad.stderr .. landBad.stdout, "rogue.txt")).toBe(true)

			-- approvedDrift: editing approved c0002 on a capture branch is refused before the gate.
			local wtDrift = `{base}/capture-drift`
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "capture-drift", wtDrift, "origin/main" })
			fs.writeFile(
				`{wtDrift}/.trackers/z-nile/issues/c0002/c0002.md`,
				issueDoc("c0002", "Drifted approved item", "ready", "prepared", "normal")
			)
			fixture.git(wtDrift, { "add", "-A" })
			fixture.git(wtDrift, { "commit", "-qm", "drift approved c0002" })
			local landDrift = runZn(wtDrift, { "land" }, { PICKMAN_LAND_GATE = "true" })
			t.expect(landDrift.ok).toBe(false)
			t.expect(has(landDrift.stderr .. landDrift.stdout, "c0002")).toBe(true)

			-- Direct push capture land.
			local wtGood = `{base}/capture-good`
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "capture-good", wtGood, "origin/main" })
			fs.writeFile(
				`{wtGood}/.trackers/z-nile/issues/c0001/c0001.md`,
				issueDoc("c0001", "Capture item renamed", "draft", "new-alpha-beta-gamma")
			)
			fixture.git(wtGood, { "add", "-A" })
			fixture.git(wtGood, { "commit", "-qm", "tracker: new c0001 Capture item renamed" })
			local landGood = runZn(wtGood, { "land" }, { PICKMAN_LAND_GATE = "true" })
			t.assert(landGood.ok, `land good failed: {landGood.stderr}{landGood.stdout}`)
			t.expect(has(landGood.stdout, "landed ")).toBe(true)
			t.expect(has(landGood.stdout, "on main")).toBe(true)
			fixture.git(mainDir, { "pull", "--quiet", "--ff-only" })
			t.expect(
				has(fs.readFile(`{mainDir}/.trackers/z-nile/issues/c0001/c0001.md`), "Capture item renamed")
			)
				.toBe(true)

			-- File-based ZN_PUBLISH_BROKER capture land (bounded helper process owns and exits cleanly).
			local brokerDir = `{base}/broker`
			fs.writeDir(brokerDir)
			local wtBroker = `{base}/capture-broker`
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "capture-broker", wtBroker, "origin/main" })
			fs.writeFile(
				`{wtBroker}/.trackers/z-nile/issues/c0001/c0001.md`,
				issueDoc("c0001", "Capture item brokered", "draft", "new-alpha-beta-gamma")
			)
			fixture.git(wtBroker, { "add", "-A" })
			fixture.git(wtBroker, { "commit", "-qm", "tracker: new c0001 Capture item brokered" })
			local brokerCmd = table.concat({
				"(for i in $(seq 1 150); do",
				`  for f in "{brokerDir}"/*.req; do`,
				'    [ -f "$f" ] || continue',
				'    sha=$(sed -n \'s/.*"sha":"\\([^"]*\\)".*/\\1/p\' "$f")',
				'    rm -f "$f"',
				'    rtmp="${f%.req}.rtmp"',
				'    res="${f%.req}.res"',
				'    if git push -q origin "$sha:refs/heads/main"; then',
				'      printf \'{"ok":true,"message":""}\\n\' > "$rtmp" && mv "$rtmp" "$res"',
				"    else",
				'      printf \'{"ok":false,"message":"push failed"}\\n\' > "$rtmp" && mv "$rtmp" "$res"',
				"    fi",
				"    exit 0",
				"  done",
				"  sleep 0.1",
				"done) &",
				"bpid=$!",
				"./zn land",
				"rc=$?",
				'kill "$bpid" 2>/dev/null || true',
				'wait "$bpid" 2>/dev/null || true',
				"exit $rc",
			}, "\n")
			local landBroker = fixture.exec(wtBroker, "sh", { "-c", brokerCmd }, {
				env = mergedEnv({
					PICKMAN_LAND_GATE = "true",
					ZN_PUBLISH_BROKER = brokerDir,
					ZN_PUBLISH_TOKEN = "tok-parity",
				}),
			})
			t.assert(landBroker.ok, `broker land failed: {landBroker.stderr}{landBroker.stdout}`)
			t.expect(has(landBroker.stdout, "landed ")).toBe(true)
			fixture.git(mainDir, { "pull", "--quiet", "--ff-only" })
			t.expect(
				has(fs.readFile(`{mainDir}/.trackers/z-nile/issues/c0001/c0001.md`), "Capture item brokered")
			)
				.toBe(true)
		end
	)
end)
