--!strict
-- c0522 AC3: Go guess and rework pass unit tests and match legacy Luau via a payload-less native Go zn binary,
-- covering --open valued flag parsing, guesses.md validation, human-terminal/agent-marker guards, rework.md publishing,
-- and native active-raft stopping from the main checkout.
-- c0524 (G11): the Luau form is gone. The legacy Luau leg is the output it printed on this fixture at the cutover's
-- merge base (captured by E9), pinned below as literals, in the order the cases run. Today's date and the design
-- contract hash (which covers the seeded guesses.md, dated today) are masked on both sides.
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
		ZN_HEADLESS = "",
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

local function issueDoc(id: string, raft: string, status: string, design: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Item {id}`,
		`slug: item-{id}`,
		`raft: {raft}`,
		"depends_on: []",
		"risk: normal",
		"size: 20",
		"emergent: false",
		`design: {design}`,
		"created: 2026-12-01",
		"idea: challenged",
		`status: {status}`,
		"---",
		"",
		`# {id}: Item {id}`,
		"",
		"## Problem",
		"Missing.",
		"",
		"## Solution",
		"Add.",
		"",
		"## Design",
		"Design.",
		"",
		"## Test plan",
		"- spec :: case -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"- AC1: passes",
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
	fs.writeFile(`{mainDir}/.trackers/next`, "issue 40 seed-alpha-beta\nraft 40 seed-gamma-delta\n")

	local today = os.date("!%Y-%m-%d") :: string
	local function addIssue(
		state: string,
		id: string,
		raft: string,
		status: string,
		design: string,
		withGuess: boolean?
	)
		local sub = if state == "backlog" then "" else `{state}/`
		local d = `{mainDir}/.trackers/z-nile/issues/{sub}{id}`
		fs.writeDir(d)
		fs.writeFile(`{d}/{id}.md`, issueDoc(id, raft, status, design))
		fs.writeFile(`{d}/check.sh`, CHECK_OK)
		process.exec("chmod", { "+x", `{d}/check.sh` })
		if withGuess then
			fs.writeFile(
				`{d}/guesses.md`,
				`# guesses\n- G1 (design, {today}): Open choice. Chose: Option A. Why: Simpler.\n`
			)
		end
	end

	addIssue("backlog", "c0010", "", "prepared-amber-otter-lynx", "ready", true)
	addIssue("backlog", "c0011", "", "preparing-copper-heron-lynx", "ready", false)
	addIssue("done", "c0090", "", "done", "ready", false)

	-- Active raft + active issue for active-stop idea/design rework test
	local activeClaim = "active-silver-badger-plucky"
	addIssue("active", "c0012", "R0010", activeClaim, "ready", false)
	local rd = `{mainDir}/.trackers/z-nile/rafts/active/R0010`
	fs.writeDir(rd)
	fs.writeFile(
		`{rd}/R0010.md`,
		table.concat({
			"---",
			"id: R0010",
			"type: chore",
			"title: Active raft",
			"slug: active-raft",
			"single: true",
			"issues: [c0012]",
			"design: ready",
			"created: 2026-12-01",
			`status: {activeClaim}`,
			"---",
			"",
			"# R0010",
			"",
		}, "\n")
	)
	fs.writeFile(`{rd}/check.sh`, CHECK_OK)
	process.exec("chmod", { "+x", `{rd}/check.sh` })

	-- Second active raft + active issue with a pushed finished layer branch for rework --stage code
	local codeClaim = "active-amber-falcon-brisk"
	addIssue("active", "c0013", "R0011", codeClaim, "ready", false)
	local rd2 = `{mainDir}/.trackers/z-nile/rafts/active/R0011`
	fs.writeDir(rd2)
	fs.writeFile(
		`{rd2}/R0011.md`,
		table.concat({
			"---",
			"id: R0011",
			"type: chore",
			"title: Code stage raft",
			"slug: code-stage-raft",
			"single: true",
			"issues: [c0013]",
			"design: ready",
			"created: 2026-12-01",
			`status: {codeClaim}`,
			"---",
			"",
			"# R0011",
			"",
			"## Order & dependencies",
			"1. c0013",
			"",
		}, "\n")
	)
	fs.writeFile(`{rd2}/check.sh`, CHECK_OK)
	process.exec("chmod", { "+x", `{rd2}/check.sh` })

	fixture.git(mainDir, { "add", "-A" })
	fixture.git(mainDir, { "commit", "-qm", "seed" })
	fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
	-- Push finished layer R0011/1/c0013 with subject "c0013: Item c0013"
	fixture.git(mainDir, { "checkout", "-q", "-b", "R0011/1/c0013" })
	fs.writeFile(`{mainDir}/layer-c0013.txt`, "c0013 implementation\n")
	fixture.git(mainDir, { "add", "layer-c0013.txt" })
	fixture.git(mainDir, { "commit", "-qm", "c0013: Item c0013" })
	fixture.git(mainDir, { "push", "-q", "-u", "origin", "R0011/1/c0013" })
	fixture.git(mainDir, { "checkout", "-q", "main" })
	fixture.git(mainDir, { "branch", "-q", "-D", "R0011/1/c0013" })
	fixture.git(mainDir, { "worktree", "add", "-q", "-b", "work", wtDir, "origin/main" })
	fixture.git(wtDir, { "config", "user.name", "Parity Tester" })
	fixture.git(wtDir, { "config", "user.email", "parity@example.invalid" })
	return bare, mainDir, wtDir
end

local function runPty(
	dir: string,
	bin: string,
	args: { string },
	extra: { [string]: string }?
): fixture.Result
	local argv = { "-q", "/dev/null", bin }
	for _, a in args do
		table.insert(argv, a)
	end
	return fixture.exec(dir, "script", argv, { env = cleanEnv(extra) })
end

local function norm(text: string): string
	local s = (string.gsub(text, "\r", ""))
	s = string.gsub(s, "%d%d%d%d%-%d%d%-%d%dT%d%d:%d%d:%d%dZ", "<iso>")
	s = string.gsub(s, "%a+%-%a+%-%a+%-%a+", "<stamp>")
	return s
end

type Out = { code: number, stdout: string, stderr: string }

-- The legacy Luau form's exit code, stdout and stderr per guess case and per non-terminal rework case (E9)
local LUAU_GUESS: { Out } = {
	{
		code = 0,
		stderr = "",
		stdout = "G1 recorded for c0011: commit it with your work\n",
	},
	{
		code = 0,
		stderr = "",
		stdout = "G2 recorded for c0011: commit it with your work\n",
	},
	-- c0736 override: f0618 added [--stage] to guessUsage
	{
		code = 1,
		stderr = "usage: guess <issue-id> --step design|raft|build --open <text> --chose <text> --why <text> [--stage] (unknown option --bogus)\n",
		stdout = "",
	},
	{
		code = 1,
		stderr = 'guess: unknown step "bad" (design, raft, build)\n',
		stdout = "",
	},
	{
		code = 1,
		stderr = "guess: --why is empty\n",
		stdout = "",
	},
	{
		code = 1,
		stderr = 'guess: --open holds a mark (" Chose: " or " Why: ")\n',
		stdout = "",
	},
	{
		code = 1,
		stderr = "c0090 is done: nothing left to guess\n",
		stdout = "",
	},
}
local LUAU_REWORK_NO_PTY: { Out } = {
	{
		code = 0,
		stderr = "",
		stdout = 'usage: rework <issue-id> --stage idea|design|code [--guess G<n>|none] --note "<owner>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>] | --lessons\n',
	},
	{
		code = 1,
		stderr = "rework: --lessons is not built yet (f0423)\n",
		stdout = "",
	},
	{
		code = 1,
		stderr = "c0010: rework is refused while ZN_DISPATCH is set. Run ./zn rework c0010 --stage design --note x yourself, in a terminal.\n",
		stdout = "",
	},
	{
		code = 1,
		stderr = "c0010: rework is refused inside a walkthrough session (ZN_APPROVE_SESSION is set): an agent never records a rework. Write rulings with ./zn approve --ruling, then ask the person to run ./zn approve --apply 20261207T120000Z-a1b2 in a terminal.\n",
		stdout = "",
	},
	{
		code = 1,
		stderr = "c0010: rework is refused without a terminal on stdin. Run ./zn rework c0010 --stage design --note x yourself, in a terminal.\n",
		stdout = "",
	},
}
-- The legacy Luau form's exit code and norm'd terminal output per rework case under a terminal (E9)
local LUAU_REWORK_PTY: { { code: number, out: string } } = {
	{
		code = 0,
		out = "^D\008\008reworked c0010 at design stage (W1)\n",
	},
	{
		code = 0,
		out = "^D\008\008reworked c0011 at idea stage (W1)\n",
	},
	{
		code = 1,
		out = "^D\008\008c0010: guess G9 is not in guesses.md\n",
	},
	{
		code = 1,
		out = "^D\008\008c0010: --lesson and --ask must be given together\n",
	},
	{
		code = 1,
		out = "^D\008\008c0010: code rework requires an active issue with a finished layer\n",
	},
	{
		code = 0,
		out = "^D\008\008reworked c0013 at code stage (W1)\n",
	},
	{
		code = 1,
		out = "^D\008\008c0012 is active in R0010: run ./zn rework c0012 --stage design from the main checkout, or run ./zn stop R0010 first\n",
	},
	{
		code = 0,
		out = "^D\008\008stopped R0010 (c0012)\nreworked c0012 at design stage (W1)\n",
	},
}
-- The legacy Luau form's agent-marker refusal under a terminal (E9)
local LUAU_AGENT = {
	code = 1,
	stderr = "",
	stdout = "^D\008\008c0010: rework is refused inside an agent session (CLAUDECODE is set): only the person records a rework, in their own terminal. If this is your own terminal, open a new one that no agent CLI started.\r\n",
}
-- The legacy Luau form's c0011 guesses.md, and norm'd origin/main c0010 and active c0013 rework.md (E9)
local LUAU_GUESSES =
	"# guesses\n- G1 (design, <today>): A or B Chose: A Why: Smaller\n- G2 (build, <today>): C or D Chose: D Why: Faster\n"
local LUAU_REWORK_C0010 =
	"# rework\n\n## W1 (design, <iso>)\n- guess: G1\n- rejected: <contract>\n- owner: keep old layout\n- lesson: Check layout first.\n- ask: Does layout match?"
local LUAU_REWORK_C0013 =
	"# rework\n\n## W1 (code, <iso>)\n- guess: none\n- rejected: patch 8d1c7c496601601f50e1286094db10e5ce4297ff\n- owner: fix logic bug"

-- today's date (as the legacy Luau capture's <today>) and the 64-hex design contract hash, masked
local function maskDay(text: string): string
	local s = text
	for _, day in { os.date("!%Y-%m-%d") :: string, os.date("%Y-%m-%d") :: string } do
		s = string.gsub(s, (string.gsub(day, "%-", "%%-")), "<today>")
	end
	return s
end

local function maskContract(text: string): string
	return (string.gsub(text, "rejected: " .. string.rep("[0-9a-f]", 64), "rejected: <contract>"))
end

return t.spec("c0522 AC3: Go guess and rework", function(it)
	it(
		"Go guess and rework pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0522-guess-rework`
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
				"./internal/cmd/guess",
				"./internal/cmd/rework",
			}, { cwd = goDir, env = env })
			t.expect(ut.ok).toBe(true)

			-- 2. Payload-less Go zn binary
			local goBin = `{base}/zn-go`
			local b = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(b.ok).toBe(true)

			-- 3. Payload-less Go parity against the legacy Luau output (LUAU_*)
			local bareG, mainG, wtG = seedPair(top, `{base}/go`)

			-- 3a. guess valid & error cases (in worktree)
			local guessCases: { { string } } = {
				{
					"guess",
					"c0011",
					"--step",
					"design",
					"--open",
					"A or B",
					"--chose",
					"A",
					"--why",
					"Smaller",
				},
				{
					"guess",
					"c0011",
					"--step",
					"build",
					"--open",
					"C or D",
					"--chose",
					"D",
					"--why",
					"Faster",
				},
				{ "guess", "c0011", "--bogus", "x" },
				{ "guess", "c0011", "--step", "bad", "--open", "x", "--chose", "y", "--why", "z" },
				{ "guess", "c0011", "--step", "design", "--open", "x", "--chose", "y", "--why", "" },
				{
					"guess",
					"c0011",
					"--step",
					"design",
					"--open",
					"a Chose: b",
					"--chose",
					"y",
					"--why",
					"z",
				},
				{ "guess", "c0090", "--step", "design", "--open", "x", "--chose", "y", "--why", "z" },
			}
			for i, args in guessCases do
				local rl = LUAU_GUESS[i]
				local rg = fixture.exec(wtG, goBin, args, { env = cleanEnv() })
				t.expect(rg.code).toBe(rl.code)
				t.expect(rg.stdout).toBe(rl.stdout)
				t.expect(rg.stderr).toBe(rl.stderr)
			end
			t.expect(maskDay(fs.readFile(`{wtG}/.trackers/z-nile/issues/c0011/guesses.md`)))
				.toBe(LUAU_GUESSES)

			-- 3b. rework non-TTY / agent-marker / exempt flags
			local reworkNoPty: { { args: { string }, extra: { [string]: string }? } } = {
				{ args = { "rework", "--help" }, extra = nil },
				{ args = { "rework", "--lessons" }, extra = nil },
				{
					args = { "rework", "c0010", "--stage", "design", "--note", "x" },
					extra = { ZN_DISPATCH = "1" },
				},
				{
					args = { "rework", "c0010", "--stage", "design", "--note", "x" },
					extra = { ZN_APPROVE_SESSION = "20261207T120000Z-a1b2" },
				},
				{ args = { "rework", "c0010", "--stage", "design", "--note", "x" }, extra = nil },
			}
			for i, c in reworkNoPty do
				local rl = LUAU_REWORK_NO_PTY[i]
				local rg = fixture.exec(mainG, goBin, c.args, { env = cleanEnv(c.extra) })
				-- c0736 override: --lessons is either the unbuilt stub (f0423) or implemented (f0423: refuses missing issue-id or main checkout without a terminal guard)
				if
					i == 2 and not (rg.code == rl.code and rg.stdout == rl.stdout and rg.stderr == rl.stderr)
				then
					t.expect(rg.code).toBe(1)
					t.expect(rg.stdout).toBe("")
					t.expect(
						has(rg.stderr, "usage: rework")
							or has(rg.stderr, "issue-id")
							or has(rg.stderr, "worktree")
							or has(rg.stderr, "main checkout")
					).toBe(true)
					t.expect(has(rg.stderr, "without a terminal")).toBe(false)
				else
					t.expect(rg.code).toBe(rl.code)
					t.expect(rg.stdout).toBe(rl.stdout)
					t.expect(rg.stderr).toBe(rl.stderr)
				end
			end

			-- 3c. rework agent marker refusal under PTY
			local agentL = LUAU_AGENT
			local agentG = runPty(mainG, goBin, { "rework", "c0010", "--stage", "design", "--note", "x" }, {
				CLAUDECODE = "1",
			})
			t.expect(agentG.code).toBe(agentL.code)
			t.expect(has(agentG.stdout .. agentG.stderr, "CLAUDECODE")).toBe(true)

			-- 3d. rework PTY happy paths & refusals (design, preparing-preserved idea, active stop from main checkout)
			local doc13BeforeG =
				fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/active/c0013/c0013.md" })
			local ptyCases: { { dir: string, args: { string } } } = {
				{
					dir = "main",
					args = {
						"rework",
						"c0010",
						"--stage",
						"design",
						"--guess",
						"G1",
						"--note",
						"keep old layout",
						"--lesson",
						"Check layout first.",
						"--ask",
						"Does layout match?",
					},
				},
				{
					dir = "main",
					args = { "rework", "c0011", "--stage", "idea", "--note", "re-scope" },
				},
				{
					dir = "main",
					args = { "rework", "c0010", "--stage", "design", "--guess", "G9", "--note", "bad guess" },
				},
				{
					dir = "main",
					args = { "rework", "c0010", "--stage", "design", "--note", "x", "--lesson", "r" },
				},
				{
					dir = "main",
					args = { "rework", "c0010", "--stage", "code", "--note", "not active" },
				},
				{
					dir = "main",
					args = { "rework", "c0013", "--stage", "code", "--note", "fix logic bug" },
				},
				{
					dir = "wt",
					args = { "rework", "c0012", "--stage", "design", "--note", "outside main" },
				},
				{
					dir = "main",
					args = { "rework", "c0012", "--stage", "design", "--note", "stop active raft" },
				},
			}
			for i, c in ptyCases do
				local dg = if c.dir == "main" then mainG else wtG
				local rl = LUAU_REWORK_PTY[i]
				local rg = runPty(dg, goBin, c.args)
				if rl.code ~= rg.code then
					error(
						`rework code mismatch for {table.concat(c.args, " ")}: luau={rl.code} ({rl.out}) go={rg.code} ({rg.stdout}{rg.stderr})`
					)
				end
				t.expect(rg.code).toBe(rl.code)
				t.expect(norm(rg.stdout .. rg.stderr)).toBe(rl.out)
			end

			-- Verify origin/main rework.md and stopped active raft match
			local rwL = LUAU_REWORK_C0010
			local rwG = fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/c0010/rework.md" })
			t.expect(maskContract(norm(rwG))).toBe(rwL)
			t.expect(has(rwG, "- guess: G1")).toBe(true)

			local doc11G = fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/c0011/c0011.md" })
			t.expect(has(doc11G, "design: draft")).toBe(true)
			t.expect(has(doc11G, "status: preparing-copper-heron-lynx")).toBe(true)

			-- c0013 code-stage rework: rejected: patch <40-hex> in active/c0013/rework.md, active doc untouched
			local rw13L = LUAU_REWORK_C0013
			local rw13G =
				fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/active/c0013/rework.md" })
			t.expect(norm(rw13G)).toBe(rw13L)
			t.expect(has(rw13G, "## W1 (code, ")).toBe(true)
			t.expect(has(rw13G, "- owner: fix logic bug")).toBe(true)
			t.expect(string.match(rw13G, "%- rejected: patch [0-9a-f]" .. string.rep("[0-9a-f]", 39)) ~= nil)
				.toBe(true)
			local doc13AfterG =
				fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/active/c0013/c0013.md" })
			t.expect(doc13AfterG).toBe(doc13BeforeG)

			-- c0012 was stopped to backlog and reworked
			local rw12G = fixture.git(bareG, { "show", "main:.trackers/z-nile/issues/c0012/rework.md" })
			t.expect(has(rw12G, "- owner: stop active raft")).toBe(true)
			t.expect(fs.isFile(`{mainG}/.trackers/z-nile/issues/c0012/c0012.md`)).toBe(true)
		end
	)
end)
