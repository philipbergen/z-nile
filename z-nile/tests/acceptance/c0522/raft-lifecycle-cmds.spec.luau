--!strict
-- c0522 AC2: Go fold, unfold, recombine, and release pass unit tests and match legacy Luau
-- via a payload-less native Go zn binary across claims, dead-raft unfolds, retirement, and refusals.
-- c0524 (G11): the Luau form is gone. The legacy Luau leg is the normalised output it printed on this fixture at
-- the cutover's merge base (captured by E9), pinned below as literals.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function cleanEnv(): { [string]: string }
	return {
		ZN_LIVE = "off",
		ZN_CLI = "",
		ZN_DISPATCH = "",
		ZN_APPROVE_SESSION = "",
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDECODE = "",
		AI_AGENT = "",
		CURSOR_AGENT = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ANTIGRAVITY_AGENT = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
	}
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "lib", "templates" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
			if not cp.ok then
				error(`cp {sub} failed: {cp.stderr}`, 2)
			end
		end
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
end

local CHECK_OK = table.concat({
	"#!/usr/bin/env bash",
	'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
	'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
	'check "AC1: passes" true',
	"finish",
}, "\n") .. "\n"

local function issueDoc(id: string, raft: string, solo: boolean?): string
	local soloLine = if solo then "solo: true\n" else ""
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Item {id}`,
		`slug: item-{id}`,
		`raft: {raft}`,
		"depends_on: []",
		"tributary: core",
		"risk: normal",
		"size: 20",
		`{soloLine}emergent: false`,
		"design: ready",
		"created: 2026-12-01",
		"idea: challenged",
		"status: prepared-amber-otter-lynx",
		"---",
		"",
		`# {id}: Item {id}`,
		"",
		"## Problem",
		"Problem.",
		"",
		"## Solution",
		"Solution.",
		"",
		"## Design",
		"Design.",
		"",
		"## Acceptance criteria",
		"- AC1: passes",
		"",
	}, "\n")
end

local function raftDoc(id: string, issues: string, status: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Raft {id}`,
		`slug: raft-{id}`,
		"single: false",
		`issues: [{issues}]`,
		"tributary: core",
		"design: ready",
		"created: 2026-12-01",
		`status: {status}`,
		"---",
		"",
		`# {id}: Raft {id}`,
		"",
		"## Theme",
		"Theme.",
		"",
		"## Order & dependencies",
		issues,
		"",
	}, "\n")
end

local function seedPair(top: string, root: string): (string, string, string)
	local bare = `{root}/origin.git`
	local mainDir = `{root}/main`
	local wtDir = `{root}/wt`
	fs.writeDir(bare)
	fs.writeDir(mainDir)
	process.exec("git", { "init", "-q", "--bare", "-b", "main", bare })
	process.exec("git", { "init", "-q", "-b", "main", mainDir })
	fixture.git(mainDir, { "config", "user.name", "Parity Tester" })
	fixture.git(mainDir, { "config", "user.email", "parity@example.invalid" })
	fixture.git(mainDir, { "remote", "add", "origin", bare })
	copyTooling(top, mainDir)
	fs.writeFile(`{mainDir}/.gitignore`, ".cache/\n")
	fs.writeFile(
		`{mainDir}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeDir(`{mainDir}/.trackers/z-nile/issues`)
	fs.writeDir(`{mainDir}/.trackers/z-nile/rafts`)
	fs.writeFile(`{mainDir}/.trackers/next`, "issue 30 seed-alpha-beta\nraft 30 seed-gamma-delta\n")
	fs.writeFile(
		`{mainDir}/.trackers/z-nile/tributaries.toml`,
		'[[tributary]]\nname = "core"\npurpose = "Core."\n'
	)

	local function addIssue(id: string, raft: string, solo: boolean?)
		local d = `{mainDir}/.trackers/z-nile/issues/{id}`
		fs.writeDir(d)
		fs.writeFile(`{d}/{id}.md`, issueDoc(id, raft, solo))
		fs.writeFile(`{d}/check.sh`, CHECK_OK)
		process.exec("chmod", { "+x", `{d}/check.sh` })
	end
	local function addRaft(id: string, issues: string, status: string)
		local d = `{mainDir}/.trackers/z-nile/rafts/{id}`
		fs.writeDir(d)
		fs.writeFile(`{d}/{id}.md`, raftDoc(id, issues, status))
		fs.writeFile(`{d}/check.sh`, CHECK_OK)
		process.exec("chmod", { "+x", `{d}/check.sh` })
	end

	addIssue("c0010", "R0010")
	addIssue("c0011", "R0020")
	addIssue("c0012", "")
	addIssue("c0013", "", true)
	addIssue("c0014", "R0099")
	addRaft("R0010", "c0010", "prepared-quiet-otter-lynx")
	addRaft("R0020", "c0011", "prepared-brisk-heron-lynx")
	addRaft("R0030", "", "preparing-copper-falcon-plucky")

	fixture.git(mainDir, { "add", "-A" })
	fixture.git(mainDir, { "commit", "-qm", "seed" })
	fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
	fixture.git(mainDir, { "worktree", "add", "-q", "-b", "raft-work", wtDir, "origin/main" })
	fixture.git(wtDir, { "config", "user.name", "Parity Tester" })
	fixture.git(wtDir, { "config", "user.email", "parity@example.invalid" })
	return bare, mainDir, wtDir
end

local function normDynamic(text: string): string
	local s = string.gsub(text, "%a+%-%a+%-%a+%-%a+", "<stamp>")
	s = string.gsub(s, "%d%d%d%d%-%d%d%-%d%d %d%d:%d%d", "<ts>")
	return s
end

-- The legacy Luau form's exit code and normDynamic'd stdout and stderr per command, at the merge base (E9)
local LUAU_CMDS: { [string]: { code: number, stdout: string, stderr: string } } = {
	["fold R0010 c0012"] = {
		code = 0,
		stderr = "",
		stdout = "folded c0012 into R0010\n",
	},
	["fold R0010 c0013"] = {
		code = 1,
		stderr = "c0013 is solo: true (a recorded user decision): it is rafted alone\n",
		stdout = "",
	},
	["recombine R0010 R0010"] = {
		code = 1,
		stderr = "recombine needs two different rafts\n",
		stdout = "",
	},
	["recombine R0010 R0020"] = {
		code = 0,
		stderr = "",
		stdout = "recombined R0020 into R0010: c0011\nretired R0020: its folder moves to .trackers/z-nile/rafts/retired/R0020 in this branch\n",
	},
	["recombine R0010 R0020 c0011 c0011"] = {
		code = 1,
		stderr = "c0011 is named twice: name each member once\n",
		stdout = "",
	},
	["release R0010"] = {
		code = 0,
		stderr = "",
		stdout = "released R0010 (prepared)\nthis branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree\n",
	},
	["release R0030"] = {
		code = 1,
		stderr = "R0030's claim <stamp> is not this checkout's: give back only your own claim (--force when the user says it is abandoned)\n",
		stdout = "",
	},
	["release R0030 --force"] = {
		code = 0,
		stderr = "",
		stdout = "released R0030 (prepared)\nthis branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree\n",
	},
	["unfold R0010 c0012"] = {
		code = 0,
		stderr = "",
		stdout = "unfolded c0012 from R0010\n",
	},
	["unfold R0099 c0014"] = {
		code = 0,
		stderr = "",
		stdout = "unfolded c0014 from R0099 (missing: nothing to claim)\n",
	},
}

return t.spec("c0522 AC2: Go fold, unfold, recombine, and release", function(it)
	it(
		"Go fold, unfold, recombine, and release pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0522-raft-lifecycle`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Package unit tests
			local ut = process.exec("go", {
				"test",
				"-count=1",
				"./internal/cmd/fold",
				"./internal/cmd/unfold",
				"./internal/cmd/recombine",
				"./internal/cmd/release",
			}, { cwd = goDir, env = env })
			t.expect(ut.ok).toBe(true)

			-- 2. Payload-less Go zn binary
			local goBin = `{base}/zn-go`
			local b = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(b.ok).toBe(true)

			-- 3. Payload-less Go parity against the legacy Luau output (LUAU_CMDS)
			local _, _, wtG = seedPair(top, `{base}/go`)

			local cmdsBeforeReset: { { string } } = {
				{ "fold", "R0010", "c0013" },
				{ "fold", "R0010", "c0012" },
				{ "unfold", "R0010", "c0012" },
				{ "unfold", "R0099", "c0014" },
				{ "release", "R0010" },
				{ "release", "R0030" },
				{ "release", "R0030", "--force" },
			}
			local cmdsAfterReset: { { string } } = {
				{ "recombine", "R0010", "R0010" },
				{ "recombine", "R0010", "R0020", "c0011", "c0011" },
				{ "recombine", "R0010", "R0020" },
			}

			local function runList(list: { { string } })
				for _, args in list do
					local key = table.concat(args, " ")
					local rl = LUAU_CMDS[key]
					t.assert(rl ~= nil, `no legacy Luau output pinned for {key}`)
					local rg = fixture.exec(wtG, goBin, args, { env = cleanEnv() })
					if rl.code ~= rg.code then
						error(
							`code mismatch for {table.concat(args, " ")}: luau={rl.code} ({rl.stderr}) go={rg.code} ({rg.stderr})`
						)
					end
					t.expect(rg.code).toBe(rl.code)
					t.expect(normDynamic(rg.stdout)).toBe(rl.stdout)
					t.expect(normDynamic(rg.stderr)).toBe(rl.stderr)
				end
			end

			runList(cmdsBeforeReset)
			-- Verify dead-raft unfold cleared c0014's raft: locally before resetting for recombine
			local c14Doc = fs.readFile(`{wtG}/.trackers/z-nile/issues/c0014/c0014.md`)
			t.expect(has(c14Doc, "raft: \n") or has(c14Doc, "raft:\n")).toBe(true)

			-- release intentionally leaves local rafting commits unmerged; reset to origin/main before recombine
			fixture.git(wtG, { "fetch", "-q", "origin", "main" })
			fixture.git(wtG, { "reset", "--hard", "-q", "origin/main" })
			runList(cmdsAfterReset)

			-- Verify retired R0020, keeper R0010, and dead-raft unfold c0014 in Go fixture
			t.expect(fs.isFile(`{wtG}/.trackers/z-nile/rafts/retired/R0020/R0020.md`)).toBe(true)
			local retDoc = fs.readFile(`{wtG}/.trackers/z-nile/rafts/retired/R0020/R0020.md`)
			t.expect(has(retDoc, "retired: R0010")).toBe(true)

			local keepDoc = fs.readFile(`{wtG}/.trackers/z-nile/rafts/R0010/R0010.md`)
			t.expect(has(keepDoc, "issues: [c0010, c0011]")).toBe(true)
			t.expect(has(keepDoc, "grouped: [c0011@")).toBe(true)

			local c11Prov = fs.readFile(`{wtG}/.trackers/z-nile/issues/c0011/provenance.md`)
			t.expect(has(c11Prov, "| rafted |")).toBe(true)
		end
	)
end)
