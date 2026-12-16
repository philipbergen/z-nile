--!strict
-- c0522 AC1: Go stateutil, newcmd, status, and closecmd pass unit tests and match legacy Luau
-- via a payload-less native Go zn binary across valid inputs, flags, error paths, and tracker state.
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

local function cleanEnv(extra: { [string]: string }?): { [string]: string }
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		ZN_DISPATCH = "",
		ZN_APPROVE_SESSION = "",
		ZN_APPROVE_RUN = "",
		ZN_ACTOR = "",
		ZN_VIA = "",
		ZN_GO_BIN = "",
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
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "engine", "lib", "templates", "roots.luau" } do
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

local function issueDoc(
	id: string,
	opts: {
		slug: string?,
		status: string?,
		design: string?,
		idea: string?,
		raft: string?,
		depends: string?,
		tributary: string?,
		risk: string?,
	}
): string
	local slug = opts.slug or `item-{id}`
	local lines = {
		"---",
		`id: {id}`,
		"type: chore",
		`title: Item {id}`,
		`slug: {slug}`,
		`raft: {opts.raft or ""}`,
		`depends_on: [{opts.depends or ""}]`,
		`tributary: {opts.tributary or ""}`,
		`risk: {opts.risk or "normal"}`,
		"size: 20",
		"emergent: false",
		`design: {opts.design or "draft"}`,
		"created: 2026-12-01",
		`idea: {opts.idea or "challenged"}`,
		`status: {opts.status or "new-amber-otter-lynx"}`,
		"---",
		"",
		`# {id}: Item {id}`,
		"",
		"## Problem",
		"Problem text.",
		"",
		"## Non-goals",
		"none",
		"",
		"## Solution",
		"Solution text.",
		"",
		"## Design",
		"Design text.",
		"",
		"## Unknowns & experiments",
		"- E1 (reasoned): none needed.",
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- check.sh :: AC1 -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"",
		"### Checked",
		"- AC1: passes",
		"",
		"## Open to the human",
		"none",
		"",
	}
	return table.concat(lines, "\n")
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
	fs.writeFile(`{mainDir}/.trackers/next`, "issue 20 seed-alpha-beta\nraft 20 seed-gamma-delta\n")
	fs.writeFile(
		`{mainDir}/.trackers/z-nile/tributaries.toml`,
		'[[tributary]]\nname = "core"\npurpose = "Core tooling."\n'
	)

	local function addIssue(id: string, opts: any)
		local d = `{mainDir}/.trackers/z-nile/issues/{id}`
		fs.writeDir(d)
		fs.writeFile(`{d}/{id}.md`, issueDoc(id, opts))
		fs.writeFile(`{d}/check.sh`, CHECK_OK)
		process.exec("chmod", { "+x", `{d}/check.sh` })
		fs.writeFile(
			`{d}/idea-review-001.md`,
			"# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n"
		)
	end

	addIssue("c0010", { status = "new-amber-otter-lynx", design = "draft", tributary = "core" })
	addIssue("c0011", { status = "preparing-amber-otter-lynx", design = "ready", tributary = "core" })
	addIssue("c0012", { status = "new-silver-heron-lynx", design = "draft" })
	addIssue("c0013", { status = "new-marble-falcon-lynx", design = "draft" })
	addIssue("c0014", { status = "new-copper-badger-lynx", design = "draft", depends = "c0013" })
	addIssue("c0015", { status = "prepared-quiet-otter-lynx", design = "ready", tributary = "core" })
	addIssue("c0016", { status = "prepared-brisk-heron-lynx", design = "ready", tributary = "core" })

	local rdir = `{mainDir}/.trackers/z-nile/rafts/R0010`
	fs.writeDir(rdir)
	fs.writeFile(
		`{rdir}/R0010.md`,
		"---\nid: R0010\ntype: chore\ntitle: Seed raft\nslug: seed-raft\nsingle: false\nissues: []\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-amber-otter-lynx\n---\n\n# R0010\n"
	)
	fs.writeFile(`{rdir}/check.sh`, CHECK_OK)
	process.exec("chmod", { "+x", `{rdir}/check.sh` })

	fixture.git(mainDir, { "add", "-A" })
	fixture.git(mainDir, { "commit", "-qm", "seed" })
	fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
	fixture.git(mainDir, { "worktree", "add", "-q", "-b", "work", wtDir, "origin/main" })
	fixture.git(wtDir, { "config", "user.name", "Parity Tester" })
	fixture.git(wtDir, { "config", "user.email", "parity@example.invalid" })
	return bare, mainDir, wtDir
end

local function normDynamic(text: string): string
	local s = string.gsub(text, "[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]+", "<sha>")
	s = string.gsub(s, "%a+%-%a+%-%a+%-%a+", "<stamp>")
	s = string.gsub(s, "%d%d%d%d%-%d%d%-%d%d %d%d:%d%d", "<ts>")
	return s
end

return t.spec("c0522 AC1: Go stateutil, newcmd, status, and closecmd", function(it)
	it(
		"Go stateutil, newcmd, status, and closecmd pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0522-new-status-close`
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
				"./internal/cmd/stateutil",
				"./internal/cmd/newcmd",
				"./internal/cmd/status",
				"./internal/cmd/closecmd",
			}, { cwd = goDir, env = env })
			t.expect(ut.ok).toBe(true)

			-- 2. Payload-less Go zn binary
			local goBin = `{base}/zn-go`
			local b = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(b.ok).toBe(true)

			-- 3. Side-by-side Luau vs payload-less Go parity on identical fixtures
			local bareL, _, wtL = seedPair(top, `{base}/luau`)
			local bareG, _, wtG = seedPair(top, `{base}/go`)

			local function execBoth(args: { string }): (fixture.Result, fixture.Result)
				local rl = fixture.exec(wtL, "./zn", args, { env = cleanEnv() })
				local rg = fixture.exec(wtG, goBin, args, { env = cleanEnv() })
				return rl, rg
			end

			local cmds: { { string } } = {
				{ "new", "issue", "f", "wave-one", "--desc", "First issue.", "--project", "z-nile" },
				{ "new", "issue", "d", "bad-fix", "--fixes", "notanid", "--project", "z-nile" },
				{ "new", "issue", "f", "non-defect", "--fixes", "c0010", "--project", "z-nile" },
				{ "new", "issue", "f", "bad_slug", "--project", "z-nile" },
				{ "status" },
				{ "status", "f0020" },
				{ "status", "f0020", "preparing" },
				{ "status", "c0010", "preparing" },
				{ "status", "c0010", "new" },
				{ "status", "c0010", "active" },
				{ "status", "c0010", "closed" },
				{ "new", "raft", "chore", "pair-raft", "c0015", "c0016", "--project", "z-nile" },
				{ "status", "c0011", "prepared" },
				{ "close", "c0010", "--reason", "duplicate" },
				{ "close", "c0010", "--reason", "again" },
				{ "close", "c0012", "--reason", "local close", "--carry" },
				{ "close", "c0013", "--reason", "blocked" },
				{ "close", "R0010", "--reason", "no" },
			}

			for _, args in cmds do
				local rl, rg = execBoth(args)
				if rl.code ~= rg.code then
					error(
						`code mismatch for {table.concat(args, " ")}: luau={rl.code} ({rl.stderr}) go={rg.code} ({rg.stderr})`
					)
				end
				t.expect(rg.code).toBe(rl.code)
				t.expect(normDynamic(rg.stdout)).toBe(normDynamic(rl.stdout))
				t.expect(normDynamic(rg.stderr)).toBe(normDynamic(rl.stderr))
			end

			-- Verify resulting origin/main (or refs/zn/state/status under f0617) and local tracker state match
			-- c0636 override: accept unblocked event in either main:provenance.md or refs/zn/state/status:items/c0010.json
			local provResL =
				fixture.exec(bareL, "git", { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			local provResG =
				fixture.exec(bareG, "git", { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			if provResG.ok then
				t.expect(provResL.ok).toBe(true)
				t.expect(has(provResG.stdout, "| unblocked |")).toBe(true)
				t.expect(normDynamic(provResG.stdout)).toBe(normDynamic(provResL.stdout))
			else
				local busL = fixture.exec(bareL, "git", { "show", "refs/zn/state/status:items/c0010.json" })
				local busG = fixture.exec(bareG, "git", { "show", "refs/zn/state/status:items/c0010.json" })
				t.expect(busL.ok).toBe(true)
				t.expect(busG.ok).toBe(true)
				t.expect(has(busL.stdout, '"unblocked"')).toBe(true)
				t.expect(has(busG.stdout, '"unblocked"')).toBe(true)
				local whoG = fixture.exec(wtG, goBin, { "who", "c0010" }, { env = cleanEnv() })
				t.expect(whoG.ok).toBe(true)
				t.expect(has(whoG.stdout, "unblocked")).toBe(true)
			end

			local closedL = fixture.git(bareL, { "show", "main:.trackers/z-nile/issues/c0010/c0010.md" })
			local closedG = fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/c0010/c0010.md" })
			t.expect(has(closedG, "wont_do: duplicate")).toBe(true)
			t.expect(normDynamic(closedG)).toBe(normDynamic(closedL))

			local carriedG = fs.readFile(`{wtG}/.trackers/z-nile/issues/c0012/c0012.md`)
			t.expect(has(carriedG, "wont_do: local close")).toBe(true)

			local prepG = fs.readFile(`{wtG}/.trackers/z-nile/issues/c0011/c0011.md`)
			t.expect(has(prepG, "status: prepared-")).toBe(true)

			local raftG = fs.readFile(`{wtG}/.trackers/z-nile/rafts/R0020/R0020.md`)
			t.expect(has(raftG, "tributary: core")).toBe(true)
			t.expect(has(raftG, "grouped: [c0015@")).toBe(true)
			local memProvG = fs.readFile(`{wtG}/.trackers/z-nile/issues/c0015/provenance.md`)
			t.expect(has(memProvG, "| rafted |")).toBe(true)
		end
	)
end)
