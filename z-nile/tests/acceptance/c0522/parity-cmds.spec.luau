--!strict
-- c0522 AC5: Both-form parity spec for all 9 Wave B state-mutating commands (`new`, `status`,
-- `close`, `fold`, `unfold`, `recombine`, `release`, `guess`, `rework`).
-- Reaches zero engine Luau modules. `c0447`'s go-parity ran it under both forms; since the c0524 cutover the
-- fixture's `./zn` is the Go-only launcher, so it runs once, on Go, against the same expected outputs.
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

local function parityEnv(extra: { [string]: string }?): { [string]: string }
	-- Deliberately preserve ZN_GO_BIN and ZN_CACHE from the outer go-parity runner!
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

local function runZn(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
	return fixture.exec(dir, "./zn", args, { env = parityEnv(extra) })
end

local function runZnPty(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result
	local argv = { "-q", "/dev/null", "./zn" }
	for _, a in args do
		table.insert(argv, a)
	end
	return fixture.exec(dir, "script", argv, { env = parityEnv(extra) })
end

local CHECK_OK = table.concat({
	"#!/usr/bin/env bash",
	'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
	'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
	'check "AC1: passes" true',
	"finish",
}, "\n") .. "\n"

local function issueDoc(id: string, raft: string, status: string, design: string, deps: string?): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Item {id}`,
		`slug: item-{id}`,
		`raft: {raft}`,
		`depends_on: [{deps or ""}]`,
		"tributary: core",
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
		"Problem text.",
		"",
		"## Non-goals",
		"none",
		"",
		"## Solution",
		"Solution text.",
		"",
		-- c0736 override: f0530 requires Simpler: for risk: normal designs on status prepared
		"## Steelman",
		"Simpler: Fixture design.",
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

local function makeRepo(top: string, root: string, seedFn: (mainDir: string) -> ()): (string, string, string)
	if fs.isDir(root) then
		fs.removeDir(root)
	end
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
	fs.writeFile(`{mainDir}/.trackers/next`, "issue 50 seed-alpha-beta\nraft 50 seed-gamma-delta\n")
	fs.writeFile(
		`{mainDir}/.trackers/z-nile/tributaries.toml`,
		'[[tributary]]\nname = "core"\npurpose = "Core."\n'
	)
	seedFn(mainDir)
	fixture.git(mainDir, { "add", "-A" })
	fixture.git(mainDir, { "commit", "-qm", "seed" })
	fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
	fixture.git(mainDir, { "worktree", "add", "-q", "-b", "work", wtDir, "origin/main" })
	fixture.git(wtDir, { "config", "user.name", "Parity Tester" })
	fixture.git(wtDir, { "config", "user.email", "parity@example.invalid" })
	return bare, mainDir, wtDir
end

local function seedIssue(
	mainDir: string,
	state: string,
	id: string,
	raft: string,
	status: string,
	design: string,
	deps: string?
)
	local sub = if state == "backlog" then "" else `{state}/`
	local d = `{mainDir}/.trackers/z-nile/issues/{sub}{id}`
	fs.writeDir(d)
	fs.writeFile(`{d}/{id}.md`, issueDoc(id, raft, status, design, deps))
	fs.writeFile(`{d}/check.sh`, CHECK_OK)
	process.exec("chmod", { "+x", `{d}/check.sh` })
	fs.writeFile(
		`{d}/idea-review-001.md`,
		"# Idea review 001\n\n## Findings\n- F1: none\n\n## Verdict\napprove\n"
	)
end

local function seedRaft(mainDir: string, state: string, id: string, issues: string, status: string)
	local sub = if state == "backlog" then "" else `{state}/`
	local d = `{mainDir}/.trackers/z-nile/rafts/{sub}{id}`
	fs.writeDir(d)
	fs.writeFile(`{d}/{id}.md`, raftDoc(id, issues, status))
	fs.writeFile(`{d}/check.sh`, CHECK_OK)
	process.exec("chmod", { "+x", `{d}/check.sh` })
end

return t.spec("c0522 AC5: both-form parity for all 9 Wave B state commands", function(it)
	it(
		"new, status, and close match expected outputs, exit codes, and tracker state under both forms",
		function()
			local top = checkout()
			local bare, _, wt = makeRepo(top, `{top}/z-nile/.cache/c0522-parity-cmds/nsc`, function(mainDir)
				seedIssue(mainDir, "backlog", "c0010", "", "new-amber-otter-lynx", "draft")
				seedIssue(mainDir, "backlog", "c0011", "", "preparing-copper-otter-lynx", "ready")
				seedIssue(mainDir, "backlog", "c0012", "", "new-silver-otter-lynx", "draft")
				seedIssue(mainDir, "backlog", "c0013", "", "new-marble-otter-lynx", "draft")
				seedIssue(mainDir, "backlog", "c0014", "", "new-brisk-otter-lynx", "draft", "c0013")
				seedIssue(mainDir, "backlog", "c0015", "", "prepared-quiet-otter-lynx", "ready")
			end)

			-- new issue + error path
			local created = runZn(
				wt,
				{ "new", "issue", "f", "parity-item", "--desc", "Check parity.", "--project", "z-nile" }
			)
			t.expect(created.code).toBe(0)
			t.expect(trim(created.stdout)).toBe(".trackers/z-nile/issues/f0050/f0050.md")
			t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/issues/f0050/f0050.md`), "idea: unchallenged"))
				.toBe(true)

			local badSlug = runZn(wt, { "new", "issue", "f", "Bad_Slug", "--project", "z-nile" })
			t.expect(badSlug.code).toBe(1)
			t.expect(has(badSlug.stderr, "invalid slug")).toBe(true)

			-- status list, single, preparing, unblocked new, carried prepared, active refusal
			local stAll = runZn(wt, { "status" })
			t.expect(stAll.code).toBe(0)
			t.expect(has(stAll.stdout, "f0050 new")).toBe(true)

			local stOne = runZn(wt, { "status", "c0010" })
			t.expect(stOne.code).toBe(0)
			t.expect(trim(stOne.stdout)).toBe("new")

			local stPrep = runZn(wt, { "status", "c0010", "preparing" })
			t.expect(stPrep.code).toBe(0)
			t.expect(fs.isFile(`{wt}/.cache/tracker-claim-c0010`)).toBe(true)

			local stBack = runZn(wt, { "status", "c0010", "new" })
			t.expect(stBack.code).toBe(0)
			-- c0637 override: unblocked is recorded in main's provenance.md or on refs/zn/state/status (f0617)
			local prov =
				fixture.exec(bare, "git", { "show", "main:.trackers/z-nile/issues/c0010/provenance.md" })
			if not (prov.ok and has(prov.stdout, "| unblocked |")) then
				local rec = fixture.git(bare, { "show", "refs/zn/state/status:items/c0010.json" })
				t.expect(string.match(rec, '"state"%s*:%s*"([^"]+)"')).toBe("new")
				t.expect(has(rec, '"unblocked"')).toBe(true)
				local who = runZn(wt, { "who", "c0010" })
				t.expect(who.code).toBe(0)
				t.expect(has(who.stdout, "unblocked")).toBe(true)
			end

			local stCarry = runZn(wt, { "status", "c0011", "prepared" })
			t.expect(stCarry.code).toBe(0)
			t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/issues/c0011/c0011.md`), "status: prepared-"))
				.toBe(true)

			local stActive = runZn(wt, { "status", "c0010", "active" })
			t.expect(stActive.code).toBe(1)
			t.expect(has(stActive.stderr, "only ./zn start or ./zn ready claims active")).toBe(true)

			-- close published, dependent refusal, carry
			local clBlocked = runZn(wt, { "close", "c0013", "--reason", "not needed" })
			t.expect(clBlocked.code).toBe(1)
			t.expect(has(clBlocked.stderr, "c0014")).toBe(true)

			local clPub = runZn(wt, { "close", "c0010", "--reason", "superseded" })
			t.expect(clPub.code).toBe(0)
			t.expect(has(clPub.stdout, "closed c0010 on origin/main")).toBe(true)
			t.expect(
				has(
					fixture.git(bare, { "show", "main:.trackers/z-nile/issues/c0010/c0010.md" }),
					"wont_do: superseded"
				)
			).toBe(true)

			local clCarry = runZn(wt, { "close", "c0012", "--reason", "carried close", "--carry" })
			t.expect(clCarry.code).toBe(0)
			t.expect(
				has(fs.readFile(`{wt}/.trackers/z-nile/issues/c0012/c0012.md`), "wont_do: carried close")
			)
				.toBe(true)

			-- commit dirty carried edits then create a prepared raft
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-qm", "local carried" })
			local nr = runZn(
				wt,
				{ "new", "raft", "chore", "single-raft", "c0015", "--single", "--project", "z-nile" }
			)
			t.expect(nr.code).toBe(0)
			t.expect(trim(nr.stdout)).toBe(".trackers/z-nile/rafts/R0050/R0050.md")
			t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/rafts/R0050/R0050.md`), "grouped: [c0015@"))
				.toBe(true)
		end
	)

	it(
		"fold, unfold, recombine, and release match expected outputs, exit codes, and tracker state under both forms",
		function()
			local top = checkout()
			local _, _, wt = makeRepo(top, `{top}/z-nile/.cache/c0522-parity-cmds/rafts`, function(mainDir)
				seedIssue(mainDir, "backlog", "c0010", "R0010", "prepared-amber-otter-lynx", "ready")
				seedIssue(mainDir, "backlog", "c0011", "R0020", "prepared-silver-otter-lynx", "ready")
				seedIssue(mainDir, "backlog", "c0012", "", "prepared-copper-otter-lynx", "ready")
				seedIssue(mainDir, "backlog", "c0014", "R0099", "prepared-marble-otter-lynx", "ready")
				seedRaft(mainDir, "backlog", "R0010", "c0010", "prepared-quiet-otter-lynx")
				seedRaft(mainDir, "backlog", "R0020", "c0011", "prepared-brisk-otter-lynx")
				seedRaft(mainDir, "backlog", "R0030", "", "preparing-violet-falcon-plucky")
			end)

			local fRes = runZn(wt, { "fold", "R0010", "c0012" })
			t.expect(fRes.code).toBe(0)
			t.expect(trim(fRes.stdout)).toBe("folded c0012 into R0010")
			t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/issues/c0012/provenance.md`), "| rafted |"))
				.toBe(true)

			local uRes = runZn(wt, { "unfold", "R0010", "c0012" })
			t.expect(uRes.code).toBe(0)
			t.expect(trim(uRes.stdout)).toBe("unfolded c0012 from R0010")

			local uDead = runZn(wt, { "unfold", "R0099", "c0014" })
			t.expect(uDead.code).toBe(0)
			t.expect(has(uDead.stdout, "missing: nothing to claim")).toBe(true)

			local relOwn = runZn(wt, { "release", "R0010" })
			t.expect(relOwn.code).toBe(0)
			t.expect(has(relOwn.stdout, "released R0010 (prepared)")).toBe(true)

			local relNoForce = runZn(wt, { "release", "R0030" })
			t.expect(relNoForce.code).toBe(1)
			t.expect(has(relNoForce.stderr, "--force")).toBe(true)

			local relForce = runZn(wt, { "release", "R0030", "--force" })
			t.expect(relForce.code).toBe(0)
			t.expect(has(relForce.stdout, "released R0030 (prepared)")).toBe(true)

			-- release intentionally leaves local rafting commits unmerged; reset to origin/main before recombine
			fixture.git(wt, { "fetch", "-q", "origin", "main" })
			fixture.git(wt, { "reset", "--hard", "-q", "origin/main" })

			local rec = runZn(wt, { "recombine", "R0010", "R0020" })
			t.expect(rec.code).toBe(0)
			t.expect(has(rec.stdout, "recombined R0020 into R0010: c0011")).toBe(true)
			t.expect(has(rec.stdout, "retired R0020:")).toBe(true)
			t.expect(fs.isFile(`{wt}/.trackers/z-nile/rafts/retired/R0020/R0020.md`)).toBe(true)
		end
	)

	it("guess and rework match expected outputs, exit codes, and tracker state under both forms", function()
		local top = checkout()
		local today = os.date("!%Y-%m-%d") :: string
		local bare, mainDir, wt = makeRepo(top, `{top}/z-nile/.cache/c0522-parity-cmds/gr`, function(m)
			seedIssue(m, "backlog", "c0010", "", "prepared-amber-otter-lynx", "ready")
			fs.writeFile(
				`{m}/.trackers/z-nile/issues/c0010/guesses.md`,
				`# guesses\n- G1 (design, {today}): Open choice. Chose: Option A. Why: Simpler.\n`
			)
			local claim = "active-silver-badger-plucky"
			seedIssue(m, "active", "c0012", "R0010", claim, "ready")
			seedRaft(m, "active", "R0010", "c0012", claim)
			local codeClaim = "active-amber-falcon-brisk"
			seedIssue(m, "active", "c0013", "R0011", codeClaim, "ready")
			seedRaft(m, "active", "R0011", "c0013", codeClaim)
		end)

		-- Push finished layer R0011/1/c0013 for rework --stage code
		fixture.git(mainDir, { "checkout", "-q", "-b", "R0011/1/c0013" })
		fs.writeFile(`{mainDir}/layer-c0013.txt`, "c0013 implementation\n")
		fixture.git(mainDir, { "add", "layer-c0013.txt" })
		fixture.git(mainDir, { "commit", "-qm", "c0013: Item c0013" })
		fixture.git(mainDir, { "push", "-q", "-u", "origin", "R0011/1/c0013" })
		fixture.git(mainDir, { "checkout", "-q", "main" })
		fixture.git(mainDir, { "branch", "-q", "-D", "R0011/1/c0013" })

		-- guess happy path + refusal
		local g1 = runZn(
			wt,
			{ "guess", "c0010", "--step", "build", "--open", "Cache size", "--chose", "16", "--why", "Fits" }
		)
		t.expect(g1.code).toBe(0)
		t.expect(trim(g1.stdout)).toBe("G2 recorded for c0010: commit it with your work")
		t.expect(has(fs.readFile(`{wt}/.trackers/z-nile/issues/c0010/guesses.md`), "- G2 (build, "))
			.toBe(true)

		local gBad = runZn(wt, { "guess", "c0010", "--bogus", "1" })
		t.expect(gBad.code).toBe(1)
		t.expect(has(gBad.stderr, "unknown option --bogus")).toBe(true)

		-- rework exempt flags and refusals
		local rHelp = runZn(mainDir, { "rework", "--help" })
		t.expect(rHelp.code).toBe(0)
		t.expect(has(rHelp.stdout, "usage: rework")).toBe(true)

		-- c0736 override: --lessons is either the unbuilt stub or implemented (f0423: refuses missing issue-id or main checkout without a terminal guard)
		local rLessons = runZn(mainDir, { "rework", "--lessons" })
		t.expect(rLessons.code).toBe(1)
		t.expect(
			has(rLessons.stderr, "--lessons is not built yet")
				or has(rLessons.stderr, "usage: rework")
				or has(rLessons.stderr, "issue-id")
				or has(rLessons.stderr, "worktree")
				or has(rLessons.stderr, "main checkout")
		).toBe(true)
		t.expect(has(rLessons.stderr, "without a terminal")).toBe(false)

		local rNoTty = runZn(mainDir, { "rework", "c0010", "--stage", "design", "--note", "x" })
		t.expect(rNoTty.code).toBe(1)
		t.expect(has(rNoTty.stderr, "without a terminal")).toBe(true)

		local rAgent = runZnPty(
			mainDir,
			{ "rework", "c0010", "--stage", "design", "--note", "x" },
			{ CLAUDECODE = "1" }
		)
		t.expect(rAgent.code).toBe(1)
		t.expect(has(rAgent.stdout .. rAgent.stderr, "CLAUDECODE")).toBe(true)

		-- rework design on backlog issue via PTY
		local rDesign = runZnPty(mainDir, {
			"rework",
			"c0010",
			"--stage",
			"design",
			"--guess",
			"G1",
			"--note",
			"narrow the scope",
			"--lesson",
			"Check scope first.",
			"--ask",
			"Is scope minimal?",
		})
		t.expect(rDesign.code).toBe(0)
		t.expect(has(rDesign.stdout, "reworked c0010 at design stage (W1)")).toBe(true)
		local rw = fixture.git(bare, { "show", "main:.trackers/z-nile/issues/c0010/rework.md" })
		t.expect(has(rw, "- guess: G1")).toBe(true)
		t.expect(has(rw, "- owner: narrow the scope")).toBe(true)

		-- rework active issue from main checkout stops raft and publishes rework
		local rActive =
			runZnPty(mainDir, { "rework", "c0012", "--stage", "design", "--note", "rethink active" })
		t.expect(rActive.code).toBe(0)
		t.expect(has(rActive.stdout, "reworked c0012 at design stage (W1)")).toBe(true)
		t.expect(fs.isFile(`{mainDir}/.trackers/z-nile/issues/c0012/c0012.md`)).toBe(true)

		-- rework code stage on active issue with pushed finished layer records patch <40-hex> and leaves active doc untouched
		local doc13Before =
			fixture.git(bare, { "show", "main:.trackers/z-nile/issues/active/c0013/c0013.md" })
		local rCode = runZnPty(mainDir, { "rework", "c0013", "--stage", "code", "--note", "fix logic bug" })
		t.expect(rCode.code).toBe(0)
		t.expect(has(rCode.stdout, "reworked c0013 at code stage (W1)")).toBe(true)
		local rwCode = fixture.git(bare, { "show", "main:.trackers/z-nile/issues/active/c0013/rework.md" })
		t.expect(has(rwCode, "## W1 (code, ")).toBe(true)
		t.expect(has(rwCode, "- owner: fix logic bug")).toBe(true)
		t.expect(string.match(rwCode, "%- rejected: patch [0-9a-f]" .. string.rep("[0-9a-f]", 39)) ~= nil)
			.toBe(true)
		local doc13After = fixture.git(bare, { "show", "main:.trackers/z-nile/issues/active/c0013/c0013.md" })
		t.expect(doc13After).toBe(doc13Before)
	end)
end)
