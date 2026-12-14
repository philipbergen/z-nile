--!strict
-- c0523 AC5: Both-form parity spec for all 13 Wave C delivery lifecycle commands
-- (`worktree`, `worktree-prune`, `focus`, `check`, `promote-check`, `ready`, `stop`,
-- `start`, `commit`, `finish`, `restack`, `salvage`, `done`).
-- Exercises positive end-to-end flows AND error/refusal paths for all 13 commands, including
-- promote-check with real specs (pass & fail cleanup), stop <issue>, raise-stop, salvage
-- cherry-pick with excluded-path stripping, restack conflict exit 3 + --continue + --abort,
-- and full done landing (spec promotion, done/ moves, delivered provenance, bind commit).
-- Reaches zero engine Luau modules so `c0447`'s `lune run z-nile/go-parity` runs it under both
-- `ZN_GO_BIN=""` (Luau) and `ZN_GO_BIN=<built-go-zn>` (Go).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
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

-- Pure SHA-256 contract approval builder matching z-nile/engine/contract.luau (zero engine-Luau imports).
local function buildApprovalMd(
	doc: string,
	checkSh: string,
	specs: { [string]: string },
	risk: string?
): string
	local function norm(s: string): string
		local n = (string.gsub(s, "\r\n", "\n"))
		n = (string.gsub(n, "\r", "\n"))
		if n ~= "" and string.sub(n, -1) ~= "\n" then
			n ..= "\n"
		end
		return n
	end
	local function linesOf(s: string): { string }
		local out = {}
		for l in string.gmatch(s .. "\n", "(.-)\n") do
			table.insert(out, l)
		end
		if #out > 0 and out[#out] == "" then
			table.remove(out)
		end
		return out
	end
	local function bodyOf(s: string, h: string): string
		local lines = linesOf(s)
		local start: number? = nil
		for i, l in lines do
			if l == "## " .. h then
				start = i
				break
			end
		end
		if not start then
			return ""
		end
		local acc = {}
		for i = start + 1, #lines do
			if string.sub(lines[i], 1, 3) == "## " then
				break
			end
			table.insert(acc, lines[i])
		end
		return table.concat(acc, "\n")
	end
	local ndoc = norm(doc)
	local chunks = {}
	for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do
		table.insert(chunks, `## {h}\n{bodyOf(ndoc, h)}`)
	end
	local canonCheck = norm(checkSh)
	canonCheck = (string.gsub(canonCheck, "/issues/active/", "/issues/"))
	canonCheck = (string.gsub(canonCheck, "/issues/done/", "/issues/"))
	canonCheck = (string.gsub(canonCheck, "/rafts/active/", "/rafts/"))
	canonCheck = (string.gsub(canonCheck, "/rafts/done/", "/rafts/"))
	local parts: { [string]: string } = {
		design = norm(table.concat(chunks, "\n")),
		["check.sh"] = canonCheck,
	}
	if risk and risk ~= "" and risk ~= "normal" then
		parts.risk = risk
	end
	for k, v in specs do
		parts[k] = norm(v)
	end
	local function rank(k: string): number
		if k == "design" then
			return 0
		elseif k == "check.sh" then
			return 1
		elseif k == "guesses" then
			return 2
		elseif k == "risk" then
			return 2.5
		end
		return 3
	end
	local names = {}
	for k in parts do
		table.insert(names, k)
	end
	table.sort(names, function(a, b)
		local ra, rb = rank(a), rank(b)
		if ra ~= rb then
			return ra < rb
		end
		return a < b
	end)
	local blobs, pcells = {}, {}
	for _, k in names do
		local v = parts[k]
		table.insert(blobs, `{k}\n{#v}\n{v}`)
		table.insert(pcells, `{k}={serde.hash("sha256", v)}`)
	end
	local fullHash = serde.hash("sha256", table.concat(blobs, "\n"))
	return `# approval\nwhen\twho\thash\tparts\n2026-12-06T12:00:00Z\tc0523-parity\t{fullHash}\t{table.concat(
		pcells,
		";"
	)}\n`
end

local function copyTooling(top: string, dst: string)
	local cpZn = process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	if not cpZn.ok then
		error(`cp zn failed: {cpZn.stderr}`, 2)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in
		{ "engine", "lib", "templates", "roots.luau", "affected.luau", "specs.luau", "watch-check.luau" }
	do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			local cp = process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
			if not cp.ok then
				error(`cp {sub} failed: {cp.stderr}`, 2)
			end
		end
	end
	for _, rootFile in { ".luaurc", "selene.toml", "stylua.toml" } do
		if fs.isFile(`{top}/{rootFile}`) then
			process.exec("cp", { `{top}/{rootFile}`, `{dst}/{rootFile}` })
		end
	end
	-- Minimal z-nile home test harness so promote-check and done promoted checks can run cleanly.
	fs.writeDir(`{dst}/z-nile/tests/meta`)
	fs.writeDir(`{dst}/z-nile/tests/lib`)
	fs.writeDir(`{dst}/z-nile/tests/` .. "acceptance/c0049")
	fs.writeFile(`{dst}/z-nile/.luaurc`, '{\n  "aliases": { "tests": "./tests", "znile": "." }\n}\n')
	fs.writeFile(`{dst}/z-nile/tests/run.luau`, "--!strict\nprint('ok')\n")
	fs.writeFile(`{dst}/z-nile/tests/meta/architecture.spec.luau`, "--!strict\n")
	fs.writeFile(`{dst}/z-nile/tests/` .. "acceptance/c0049/spec-isolation.spec.luau", "--!strict\n")
	fs.writeDir(`{dst}/z-nile/skills/zz-execute`)
	fs.writeFile(`{dst}/z-nile/skills/zz-execute/SKILL.md`, "---\nname: zz-execute\ndescription: x\n---\n")
end

local function writeExec(path: string, content: string)
	fs.writeFile(path, content)
	process.exec("chmod", { "+x", path })
end

local function runZn(dir: string, args: { string }, extraEnv: { [string]: string }?): fixture.Result
	local env: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
		AC_LIST = "",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	return fixture.exec(dir, "./zn", args, { env = env })
end

local function passCheckSh(id: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		`check "AC1: {id} ok" true`,
		"finish",
		"",
	}, "\n")
end

local function failCheckSh(id: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		`check "AC1: {id} fails" false`,
		"finish",
		"",
	}, "\n")
end

local function badLintCheckSh(): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		'check "AC1: bad path" test -f z-nile/does-not-exist-anywhere.luau',
		"finish",
		"",
	}, "\n")
end

local function raftCheckSh(raftId: string, memberCheck: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		`check "RC0: {raftId} member" bash "$ZN_ROOT/{memberCheck}"`,
		"finish",
		"",
	}, "\n")
end

local function issueDoc(
	id: string,
	title: string,
	slug: string,
	raft: string,
	status: string,
	touched: string?
): string
	local filePath = touched or "z-nile/marker.txt"
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {slug}`,
		`raft: {raft}`,
		"depends_on: []",
		"risk: easy",
		"emergent: false",
		"design: ready",
		"created: 2026-12-06",
		`status: {status}`,
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		`- Fix {slug} in fixture.`,
		"",
		"## Solution",
		`- Update {slug} cleanly.`,
		"",
		"## Design",
		"### Short note",
		`Problem: {slug} needs update.`,
		"Change: write a marker file.",
		`Files: \`{filePath}\``,
		"Test: `tests/meta/architecture.spec.luau`",
		"Risk: low.",
		"",
		"### Touched modules",
		`- \`{filePath}\``,
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- tests/meta/architecture.spec.luau :: ok -> AC1",
		"",
		"## Acceptance criteria",
		"",
		"### Checked",
		`- AC1: {id} ok`,
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

local function raftDoc(
	id: string,
	title: string,
	slug: string,
	issues: string,
	status: string,
	single: boolean?
): string
	local lines = {
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {slug}`,
		`issues: [{issues}]`,
		"design: ready",
		"created: 2026-12-06",
		`status: {status}`,
	}
	if single then
		table.insert(lines, "single: true")
	end
	for _, l in
		{
			"---",
			"",
			`# {id}: {title}`,
			"",
			"## Theme",
			"Parity test raft.",
			"",
			"## Order & dependencies",
			issues,
			"",
			"## Whole-raft design",
			"Single layer.",
			"",
			"## Open to the human",
			"none",
			"",
		}
	do
		table.insert(lines, l)
	end
	return table.concat(lines, "\n")
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

local function seedDeliveryRepo(top: string, base: string, name: string): (string, string)
	local bare = `{base}/{name}.git`
	local repo = `{base}/{name}`
	fs.writeDir(bare)
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok, "git init failed")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
	fixture.git(repo, { "config", "user.name", "c0523-parity" })
	fixture.git(repo, { "config", "user.email", "c0523-parity@example.invalid" })
	copyTooling(top, repo)

	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	for _, d in
		{
			".trackers/z-nile/issues/c0001/acceptance",
			".trackers/z-nile/issues/c0002",
			".trackers/z-nile/issues/c0003",
			".trackers/z-nile/issues/c0004",
			".trackers/z-nile/issues/c0008/acceptance",
			".trackers/z-nile/issues/active/c0005",
			".trackers/z-nile/issues/active/c0006",
			".trackers/z-nile/issues/active/c0007",
			".trackers/z-nile/rafts/R0001",
			".trackers/z-nile/rafts/active/R0002",
			".trackers/z-nile/rafts/done/R0009",
			".trackers/z-nile/issues/done/c0009",
		}
	do
		fs.writeDir(`{repo}/{d}`)
	end
	fs.writeFile(`{repo}/.trackers/next`, "issue 20 alpha-bravo-charlie\nraft 10 delta-echo-foxtrot\n")

	-- c0001: carries a real acceptance spec + valid approval.md (for promote-check copy/cleanup + full done landing).
	local c1Doc = issueDoc(
		"c0001",
		"First chore",
		"first-chore",
		"R0001",
		"prepared-alpha-beta-gamma",
		"z-nile/marker.txt"
	)
	local c1Check = passCheckSh("c0001")
	local c1Spec = "--!strict\nlocal ok: boolean = true\nreturn ok\n"
	fs.writeFile(`{repo}/.trackers/z-nile/issues/c0001/c0001.md`, c1Doc)
	writeExec(`{repo}/.trackers/z-nile/issues/c0001/check.sh`, c1Check)
	fs.writeFile(`{repo}/.trackers/z-nile/issues/c0001/acceptance/smoke.spec.luau`, c1Spec)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/approval.md`,
		buildApprovalMd(c1Doc, c1Check, { ["smoke.spec.luau"] = c1Spec }, "easy")
	)

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0002/c0002.md`,
		issueDoc("c0002", "Failing check", "failing-check", "", "prepared-alpha-beta-delta")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/c0002/check.sh`, failCheckSh("c0002"))

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0003/c0003.md`,
		issueDoc("c0003", "Bad lint check", "bad-lint-check", "", "prepared-alpha-beta-echo")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/c0003/check.sh`, badLintCheckSh())

	-- c0008: carries a type-broken acceptance spec so promote-check fails and must still clean up copied files.
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0008/c0008.md`,
		issueDoc("c0008", "Bad spec type", "bad-spec-type", "", "prepared-alpha-beta-india")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/c0008/check.sh`, passCheckSh("c0008"))
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0008/acceptance/broken.spec.luau`,
		'--!strict\nlocal n: number = "not-a-number"\nreturn n\n'
	)

	local c0004Check = table.concat({
		"#!/usr/bin/env bash",
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		'check "AC1: c0004 ok" test -f tests/meta/architecture.spec.luau',
		"finish",
		"",
	}, "\n")
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0004/c0004.md`,
		issueDoc("c0004", "Easy solo ticket", "easy-solo-ticket", "", "prepared-alpha-beta-foxtrot")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/c0004/check.sh`, c0004Check)

	-- c0007: orphan active issue (no raft) for `stop c0007`.
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0007/c0007.md`,
		issueDoc("c0007", "Orphan active", "orphan-active", "", "active-orphan-claim-stamp")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0007/check.sh`, passCheckSh("c0007"))

	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/R0001/R0001.md`,
		raftDoc("R0001", "First raft", "first-raft", "c0001", "prepared-alpha-beta-golf", true)
	)
	writeExec(
		`{repo}/.trackers/z-nile/rafts/R0001/check.sh`,
		raftCheckSh("R0001", ".trackers/z-nile/issues/c0001/check.sh")
	)

	-- Active 2-member raft R0002 (c0005, c0006) for raise-stop + salvage end-to-end.
	local claim2 = "active-raise-salvage-claim"
	local c5Doc =
		issueDoc("c0005", "Unraised sibling", "unraised-sibling", "R0002", claim2, "z-nile/salvaged.txt")
	local c5Check = passCheckSh("c0005")
	fs.writeFile(`{repo}/.trackers/z-nile/issues/active/c0005/c0005.md`, c5Doc)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0005/check.sh`, c5Check)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0005/approval.md`,
		buildApprovalMd(c5Doc, c5Check, {}, "easy")
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0006/c0006.md`,
		issueDoc("c0006", "Raised sibling", "raised-sibling", "R0002", claim2, "z-nile/other.txt")
	)
	writeExec(`{repo}/.trackers/z-nile/issues/active/c0006/check.sh`, passCheckSh("c0006"))
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/active/R0002/R0002.md`,
		raftDoc("R0002", "Two member raft", "two-member-raft", "c0005, c0006", claim2, false)
	)
	writeExec(`{repo}/.trackers/z-nile/rafts/active/R0002/check.sh`, passCheckSh("R0002"))

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/done/c0009/c0009.md`,
		issueDoc("c0009", "Done chore", "done-chore", "R0009", "done-alpha-beta-hotel")
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/done/R0009/R0009.md`,
		raftDoc("R0009", "Done raft", "done-raft", "c0009", "done-alpha-beta-hotel", true)
	)
	fs.writeFile(`{repo}/z-nile/marker.txt`, "seed\n")
	fs.writeFile(`{repo}/z-nile/salvaged.txt`, "seed\n")
	fs.writeFile(`{repo}/.gitignore`, ".cache/\n.worktree/\n.trackers/**/prompt.md\n")

	fixture.git(repo, { "add", "-A" })
	fixture.git(
		repo,
		{ "commit", "-qm", "tracker: new c0001 c0002 c0003 c0004 c0005 c0006 c0007 c0008 first-chore" }
	)
	fixture.git(repo, { "remote", "add", "origin", bare })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

	-- Push finished layer R0002/1/c0005 carrying code + excluded R0002 final-review raising c0006.
	fixture.git(repo, { "branch", "R0002/1/c0005", "main" })
	local wt2 = `{base}/{name}-wt2`
	fixture.git(repo, { "worktree", "add", "--quiet", wt2, "R0002/1/c0005" })
	fs.writeFile(`{wt2}/z-nile/salvaged.txt`, "seed\nsalvaged-payload\n")
	fs.writeFile(
		`{wt2}/.trackers/z-nile/rafts/active/R0002/final-review-001.md`,
		"# Final review 001\n\nLevel: c0006 risky\n\n## Verdict\n\nVerdict: changes\n"
	)
	fixture.git(wt2, { "add", "-A" })
	fixture.git(wt2, { "commit", "-qm", "c0005: Unraised sibling" })
	fixture.git(wt2, { "push", "-q", "-u", "origin", "R0002/1/c0005" })
	fixture.git(repo, { "worktree", "remove", "--force", wt2 })
	return repo, bare
end

return t.spec("c0523 parity-cmds", function(it)
	it(
		"worktree, worktree-prune, focus, check, and promote-check match expected outputs and exit codes under both forms",
		function()
			local top = checkout()
			local base = freshDir(".cache/c0523-parity/wfc")
			local repo = seedDeliveryRepo(top, base, "repo")

			-- worktree refusals & create/reuse
			local rNoArg = runZn(repo, { "worktree" })
			t.expect(rNoArg.code).toBe(1)
			t.assert(has(rNoArg.stderr, "usage: worktree <R-id|name>"), rNoArg.stderr)

			local rIssueId = runZn(repo, { "worktree", "c0001" })
			t.expect(rIssueId.code).toBe(1)
			t.assert(has(rIssueId.stderr, "give a raft id or a name"), rIssueId.stderr)

			local rBadName = runZn(repo, { "worktree", "Bad_Name" })
			t.expect(rBadName.code).toBe(1)
			t.assert(has(rBadName.stderr, "invalid worktree name: Bad_Name"), rBadName.stderr)

			local rRaftFrom = runZn(repo, { "worktree", "R0001", "--from", "main" })
			t.expect(rRaftFrom.code).toBe(1)
			t.assert(has(rRaftFrom.stderr, "--from is for named worktrees"), rRaftFrom.stderr)

			local rDoneWt = runZn(repo, { "worktree", "R0009" })
			t.expect(rDoneWt.code).toBe(1)
			t.assert(has(rDoneWt.stderr, "R0009 is done"), rDoneWt.stderr)

			local rCreate = runZn(repo, { "worktree", "demo-wt" })
			t.assert(rCreate.ok, `worktree demo-wt failed: {rCreate.stderr}`)
			local wtPath = trim(rCreate.stdout)
			t.assert(has(wtPath, "/.worktree/demo-wt"), wtPath)
			t.assert(fs.isDir(wtPath), "demo-wt dir missing")

			local rReuse = runZn(repo, { "worktree", "demo-wt" })
			t.assert(rReuse.ok, rReuse.stderr)
			t.expect(trim(rReuse.stdout)).toBe(wtPath)

			-- Create a stale done-raft worktree R0009 and verify worktree-prune removes it while keeping demo-wt.
			fixture.git(
				repo,
				{ "worktree", "add", "--quiet", "--detach", `{repo}/.worktree/R0009`, "origin/main" }
			)
			local rPrune = runZn(repo, { "worktree-prune" })
			t.assert(rPrune.ok, `worktree-prune failed: {rPrune.stderr}`)
			t.assert(has(rPrune.stdout, "kept") and has(rPrune.stdout, "demo-wt"), rPrune.stdout)
			t.assert(has(rPrune.stdout, "removed") and has(rPrune.stdout, "R0009"), rPrune.stdout)
			t.assert(not fs.isDir(`{repo}/.worktree/R0009`), "R0009 worktree not removed")
			t.assert(fs.isDir(wtPath), "demo-wt should be kept")

			-- focus
			local rFocusUsage = runZn(repo, { "focus" })
			t.expect(rFocusUsage.code).toBe(1)
			t.assert(has(rFocusUsage.stderr, "usage: focus <issue-id>"), rFocusUsage.stderr)

			local rFocusOk = runZn(repo, { "focus", "c0001" })
			t.assert(rFocusOk.ok, rFocusOk.stderr)
			t.expect(trim(rFocusOk.stdout)).toBe("focus: c0001")
			local dotCache = ".cache"
			t.expect(trim(fs.readFile(`{repo}/{dotCache}/tracker-focus`))).toBe("c0001")

			-- check
			local rCheckUsage = runZn(repo, { "check" })
			t.expect(rCheckUsage.code).toBe(1)
			t.assert(has(rCheckUsage.stderr, "usage: check <id>"), rCheckUsage.stderr)

			local rAcList = runZn(repo, { "check", "c0001" }, { AC_LIST = "1" })
			t.expect(rAcList.code).toBe(1)
			t.assert(has(rAcList.stderr, "AC_LIST is set"), rAcList.stderr)

			local rCheckPass = runZn(repo, { "check", "c0001" })
			t.assert(rCheckPass.ok, `check c0001 failed: {rCheckPass.stdout}\n{rCheckPass.stderr}`)
			t.assert(has(rCheckPass.stdout, "=== c0001 check.sh"), rCheckPass.stdout)

			local rCheckFail = runZn(repo, { "check", "c0002" })
			t.expect(rCheckFail.code).toBe(1)

			local rCheckLint = runZn(repo, { "check", "c0003" })
			t.expect(rCheckLint.code).toBe(1)
			t.assert(has(rCheckLint.stderr, "check.sh lint:"), rCheckLint.stderr)

			-- promote-check: usage, lint fail, 1 real spec pass + cleanup, 1 broken spec fail + cleanup
			local accBase = "tests/" .. "acceptance"
			local rPromoUsage = runZn(repo, { "promote-check" })
			t.expect(rPromoUsage.code).toBe(1)
			t.assert(has(rPromoUsage.stderr, "usage: promote-check <R-id|issue-id>"), rPromoUsage.stderr)

			local rPromoLint = runZn(repo, { "promote-check", "c0003" })
			t.expect(rPromoLint.code).toBe(1)
			t.assert(has(rPromoLint.stderr, "check.sh static lint failed"), rPromoLint.stderr)

			local rPromoOk = runZn(repo, { "promote-check", "c0001" })
			t.assert(rPromoOk.ok, `promote-check c0001 failed:\n{rPromoOk.stdout}\n{rPromoOk.stderr}`)
			t.assert(has(rPromoOk.stdout, "copied 1 acceptance specs"), rPromoOk.stdout)
			t.assert(has(rPromoOk.stdout, "promote-check OK"), rPromoOk.stdout)
			t.assert(not fs.isDir(`{repo}/z-nile/{accBase}/c0001`), "c0001 transient copy not cleaned up")

			local rPromoBad = runZn(repo, { "promote-check", "c0008" })
			t.expect(rPromoBad.code).toBe(1)
			t.assert(has(rPromoBad.stdout, "copied 1 acceptance specs"), rPromoBad.stdout)
			t.assert(has(rPromoBad.stderr, "promoted acceptance specs would break"), rPromoBad.stderr)
			t.assert(
				not fs.isDir(`{repo}/z-nile/{accBase}/c0008`),
				"c0008 transient copy not cleaned up on failure"
			)
		end
	)

	it("ready, stop, and start match expected outputs and exit codes under both forms", function()
		local top = checkout()
		local base = freshDir(".cache/c0523-parity/rss")
		local repo = seedDeliveryRepo(top, base, "repo")

		-- ready usage & unknown option
		local rReadyUsage = runZn(repo, { "ready" })
		t.expect(rReadyUsage.code).toBe(1)
		t.assert(has(rReadyUsage.stderr, "usage: ready <R-id|issue-id> [--on <R-id>]"), rReadyUsage.stderr)

		local rReadyOpt = runZn(repo, { "ready", "R0001", "--bogus", "1" })
		t.expect(rReadyOpt.code).toBe(1)
		t.assert(has(rReadyOpt.stderr, "unknown option --bogus"), rReadyOpt.stderr)

		-- ready <R-id> in main checkout
		local rReady = runZn(repo, { "ready", "R0001" })
		t.assert(rReady.ok, `ready R0001 failed:\n{rReady.stdout}\n{rReady.stderr}`)
		t.assert(has(rReady.stdout, "readied R0001"), rReady.stdout)
		t.assert(has(rReady.stdout, "prompt for R0001 (c0001):"), rReady.stdout)
		t.assert(fs.isFile(`{repo}/.trackers/z-nile/rafts/active/R0001/prompt.md`), "prompt.md missing")
		local readyMsg = fixture.git(repo, { "log", "-1", "--format=%B", "origin/main" })
		t.assert(has(readyMsg, "Lands: approved"), `missing Lands: approved trailer:\n{readyMsg}`)

		-- Re-ready regenerates prompt
		local rRegen = runZn(repo, { "ready", "R0001" })
		t.assert(rRegen.ok, rRegen.stderr)
		t.assert(has(rRegen.stdout, "regenerated R0001"), rRegen.stdout)

		-- ready <issue-id> single light raft (f0464/f0420)
		local rLight = runZn(repo, { "ready", "c0004" })
		t.assert(rLight.ok, `ready c0004 failed:\n{rLight.stdout}\n{rLight.stderr}`)
		t.assert(has(rLight.stdout, "readied R0010"), rLight.stdout)
		local lightDoc = fs.readFile(`{repo}/.trackers/z-nile/rafts/active/R0010/R0010.md`)
		t.assert(has(lightDoc, "single: true") and has(lightDoc, "light: true"), lightDoc)

		-- stop usage, stop <issue> (orphan active c0007), raise-stop R0002, plain stop R0001
		local rStopUsage = runZn(repo, { "stop" })
		t.expect(rStopUsage.code).toBe(1)
		t.assert(has(rStopUsage.stderr, "usage: stop <R-id> | stop <issue>"), rStopUsage.stderr)

		local rStopOrphan = runZn(repo, { "stop", "c0007" })
		t.assert(rStopOrphan.ok, `stop c0007 failed:\n{rStopOrphan.stdout}\n{rStopOrphan.stderr}`)
		t.assert(
			has(rStopOrphan.stdout, "gave back c0007 (no raft): it is in the backlog, prepared"),
			rStopOrphan.stdout
		)
		t.assert(fs.isDir(`{repo}/.trackers/z-nile/issues/c0007`), "c0007 not moved to backlog")

		local rStopRaise = runZn(repo, { "stop", "R0002" })
		t.assert(rStopRaise.ok, `raise-stop R0002 failed:\n{rStopRaise.stdout}\n{rStopRaise.stderr}`)
		t.assert(has(rStopRaise.stdout, "c0006 raised to risky"), rStopRaise.stdout)
		t.assert(has(rStopRaise.stdout, "c0005 is prepared with no raft"), rStopRaise.stdout)
		t.assert(
			has(fs.readFile(`{repo}/.trackers/z-nile/issues/c0006/c0006.md`), "risk: risky"),
			"c0006 risk not raised"
		)
		t.assert(
			has(fs.readFile(`{repo}/.trackers/z-nile/issues/c0006/c0006.md`), "design: draft"),
			"c0006 design not draft"
		)
		t.assert(
			has(fs.readFile(`{repo}/.trackers/z-nile/rafts/R0002/R0002.md`), "issues: []"),
			"R0002 issues not emptied"
		)

		local rStop = runZn(repo, { "stop", "R0001" })
		t.assert(rStop.ok, `stop R0001 failed:\n{rStop.stdout}\n{rStop.stderr}`)
		t.assert(has(rStop.stdout, "stopped R0001 (c0001)"), rStop.stdout)
		t.assert(
			not fs.isFile(`{repo}/.trackers/z-nile/rafts/active/R0001/prompt.md`),
			"prompt.md still exists"
		)
		t.assert(fs.isDir(`{repo}/.trackers/z-nile/rafts/R0001`), "R0001 not back in backlog")

		-- Re-ready R0001, open raft worktree, verify start refusals + success
		t.assert(runZn(repo, { "ready", "R0001" }).ok, "re-ready R0001 failed")
		local rWt = runZn(repo, { "worktree", "R0001" })
		t.assert(rWt.ok, rWt.stderr)
		local raftWt = trim(rWt.stdout)

		-- ready and stop refused inside linked worktree
		local rReadyWt = runZn(raftWt, { "ready", "R0001" })
		t.expect(rReadyWt.code).toBe(1)
		t.assert(has(rReadyWt.stderr, "ready runs in the main checkout"), rReadyWt.stderr)
		local rStopWt = runZn(raftWt, { "stop", "R0001" })
		t.expect(rStopWt.code).toBe(1)
		t.assert(has(rStopWt.stderr, "stop runs in the main checkout"), rStopWt.stderr)

		-- start refusals in main checkout & on issue id
		local rStartUsage = runZn(raftWt, { "start" })
		t.expect(rStartUsage.code).toBe(1)
		t.assert(has(rStartUsage.stderr, "usage: start <R-id>"), rStartUsage.stderr)

		local rStartIssue = runZn(raftWt, { "start", "c0001" })
		t.expect(rStartIssue.code).toBe(1)
		t.assert(has(rStartIssue.stderr, "only rafts are started"), rStartIssue.stderr)

		local rStartMain = runZn(repo, { "start", "R0001" })
		t.expect(rStartMain.code).toBe(1)
		t.assert(has(rStartMain.stderr, "start must run inside a worktree"), rStartMain.stderr)

		local rStart = runZn(raftWt, { "start", "R0001" })
		t.assert(rStart.ok, `start R0001 failed:\n{rStart.stdout}\n{rStart.stderr}`)
		t.assert(
			has(rStart.stdout, "on branch R0001/1/c0001; R0001 and 1 issue(s) are active"),
			rStart.stdout
		)
		t.assert(has(rStart.stdout, "origin is not GitHub: skipped draft PR"), rStart.stdout)
		t.expect(fixture.git(raftWt, { "branch", "--show-current" })).toBe("R0001/1/c0001")
	end)

	it(
		"commit, finish, restack, salvage, and done match expected outputs and exit codes under both forms",
		function()
			local top = checkout()
			local base = freshDir(".cache/c0523-parity/cfrsd")
			local repo = seedDeliveryRepo(top, base, "repo")

			-- Ready R0001 and start layer 1 in raft worktree.
			t.assert(runZn(repo, { "ready", "R0001" }).ok, "ready R0001 failed")
			local raftWt = trim(runZn(repo, { "worktree", "R0001" }).stdout)
			t.assert(runZn(raftWt, { "start", "R0001" }).ok, "start R0001 failed")

			-- commit refusals & real commit
			local rComUsage = runZn(raftWt, { "commit" })
			t.expect(rComUsage.code).toBe(1)
			t.assert(has(rComUsage.stderr, "usage: commit -m <msg>"), rComUsage.stderr)

			local rComPrep = runZn(raftWt, { "commit", "-m", "x", "--phase", "prep" })
			t.expect(rComPrep.code).toBe(1)
			t.assert(has(rComPrep.stderr, "prep is recorded with ./zn spend"), rComPrep.stderr)

			fs.writeFile(`{raftWt}/z-nile/marker.txt`, "seed\nlayer-1-change\n")
			local rCom = runZn(raftWt, { "commit", "-m", "implement c0001", "--time", "5" })
			t.assert(rCom.ok, `commit failed:\n{rCom.stdout}\n{rCom.stderr}`)
			t.assert(has(rCom.stderr, "commit: --time and --tokens are ignored"), rCom.stderr)
			t.assert(has(rCom.stdout, "committed: implement c0001"), rCom.stdout)
			t.assert(has(rCom.stdout, "Issue: c0001"), rCom.stdout)

			-- finish
			local rFinUsage = runZn(raftWt, { "finish" })
			t.expect(rFinUsage.code).toBe(1)
			t.assert(has(rFinUsage.stderr, "usage: finish <issue-id>"), rFinUsage.stderr)

			local rFin = runZn(raftWt, { "finish", "c0001" })
			t.assert(rFin.ok, `finish c0001 failed:\n{rFin.stdout}\n{rFin.stderr}`)
			t.assert(has(rFin.stdout, "finished R0001/1/c0001: c0001: First chore"), rFin.stdout)
			local finishSha = fixture.git(raftWt, { "rev-parse", "HEAD" })

			-- restack refusals + already stacked + non-conflicting rebase + conflict exit 3 + --abort + --continue
			local rResUsage = runZn(raftWt, { "restack" })
			t.expect(rResUsage.code).toBe(1)
			t.assert(has(rResUsage.stderr, "usage: restack <R-id> [--continue | --abort]"), rResUsage.stderr)

			local rResBoth = runZn(raftWt, { "restack", "R0001", "--continue", "--abort" })
			t.expect(rResBoth.code).toBe(1)
			t.assert(has(rResBoth.stderr, "usage: restack <R-id> [--continue | --abort]"), rResBoth.stderr)

			local rResMain = runZn(repo, { "restack", "R0001" })
			t.expect(rResMain.code).toBe(1)
			t.assert(has(rResMain.stderr, "restack must run inside a worktree"), rResMain.stderr)

			local rResNoop = runZn(raftWt, { "restack", "R0001" })
			t.assert(rResNoop.ok, `restack noop failed:\n{rResNoop.stdout}\n{rResNoop.stderr}`)
			t.assert(has(rResNoop.stdout, "R0001 is already stacked"), rResNoop.stdout)

			fs.writeFile(`{repo}/unrelated.txt`, "main moved\n")
			fixture.git(repo, { "add", "unrelated.txt" })
			fixture.git(repo, { "commit", "-qm", "main advance" })
			fixture.git(repo, { "push", "-q", "origin", "main" })

			local rResMove = runZn(raftWt, { "restack", "R0001" })
			t.assert(rResMove.ok, `restack move failed:\n{rResMove.stdout}\n{rResMove.stderr}`)
			t.assert(has(rResMove.stdout, "restacked R0001"), rResMove.stdout)
			local newFinishSha = fixture.git(raftWt, { "rev-parse", "HEAD" })
			t.assert(newFinishSha ~= finishSha, "restack should have moved HEAD onto new origin/main")

			-- Conflicting origin/main edit -> exit 3 -> --abort restores -> re-run conflict -> resolve -> --continue succeeds!
			fs.writeFile(`{repo}/z-nile/marker.txt`, "seed\nconflicting-main-line\n")
			fixture.git(repo, { "add", "z-nile/marker.txt" })
			fixture.git(repo, { "commit", "-qm", "conflicting main edit" })
			fixture.git(repo, { "push", "-q", "origin", "main" })
			local rConflict1 = runZn(raftWt, { "restack", "R0001" })
			t.expect(rConflict1.code).toBe(3)
			local rAbort = runZn(raftWt, { "restack", "R0001", "--abort" })
			t.assert(rAbort.ok, `restack --abort failed:\n{rAbort.stdout}\n{rAbort.stderr}`)
			t.expect(fixture.git(raftWt, { "rev-parse", "HEAD" })).toBe(newFinishSha)

			local rConflict2 = runZn(raftWt, { "restack", "R0001" })
			t.expect(rConflict2.code).toBe(3)
			fs.writeFile(`{raftWt}/z-nile/marker.txt`, "seed\nconflicting-main-line\nlayer-1-change\n")
			fixture.git(raftWt, { "add", "z-nile/marker.txt" })
			local rContinue = runZn(raftWt, { "restack", "R0001", "--continue" })
			t.assert(rContinue.ok, `restack --continue failed:\n{rContinue.stdout}\n{rContinue.stderr}`)
			t.assert(has(rContinue.stdout, "restacked R0001"), rContinue.stdout)

			-- salvage refusals + positive end-to-end raise-stop & cherry-pick salvage
			local rSalUsage = runZn(raftWt, { "salvage" })
			t.expect(rSalUsage.code).toBe(1)
			t.assert(has(rSalUsage.stderr, "usage: salvage <R-id> --from <stopped-R-id>"), rSalUsage.stderr)

			local rSalOpt = runZn(raftWt, { "salvage", "R0001", "--bogus", "1" })
			t.expect(rSalOpt.code).toBe(1)
			t.assert(has(rSalOpt.stderr, "salvage: unknown option --bogus"), rSalOpt.stderr)

			local rSalSelf = runZn(raftWt, { "salvage", "R0001", "--from", "R0001" })
			t.expect(rSalSelf.code).toBe(1)
			t.assert(has(rSalSelf.stderr, "cannot salvage R0001 from itself"), rSalSelf.stderr)

			local rSalMain = runZn(repo, { "salvage", "R0001", "--from", "R0009" })
			t.expect(rSalMain.code).toBe(1)
			t.assert(has(rSalMain.stderr, "salvage must run inside a worktree"), rSalMain.stderr)

			t.assert(runZn(repo, { "stop", "R0002" }).ok, "raise-stop R0002 failed")
			local rReady5 = runZn(repo, { "ready", "c0005" })
			t.assert(rReady5.ok, `ready c0005 failed:\n{rReady5.stdout}\n{rReady5.stderr}`)
			t.assert(has(rReady5.stdout, "readied R0010"), rReady5.stdout)
			local swt = trim(runZn(repo, { "worktree", "R0010" }).stdout)
			local rSalvage = runZn(swt, { "salvage", "R0010", "--from", "R0002" })
			t.assert(rSalvage.ok, `salvage R0010 --from R0002 failed:\n{rSalvage.stdout}\n{rSalvage.stderr}`)
			t.assert(has(rSalvage.stdout, "salvaged 1 layer(s) into R0010 from R0002"), rSalvage.stdout)
			t.expect(fs.readFile(`{swt}/z-nile/salvaged.txt`)).toBe("seed\nsalvaged-payload\n")
			t.assert(
				not fs.isFile(`{swt}/.trackers/z-nile/rafts/active/R0002/final-review-001.md`),
				"excluded old-raft file leaked into salvaged layer"
			)

			-- done refusals (usage, AC_LIST, missing final-review) + full positive end-to-end landing!
			local rDoneUsage = runZn(raftWt, { "done" })
			t.expect(rDoneUsage.code).toBe(1)
			t.assert(has(rDoneUsage.stderr, "usage: done <R-id>"), rDoneUsage.stderr)

			local rDoneAc = runZn(raftWt, { "done", "R0001" }, { AC_LIST = "1" })
			t.expect(rDoneAc.code).toBe(1)
			t.assert(has(rDoneAc.stderr, "AC_LIST is set"), rDoneAc.stderr)

			local rDoneNoRev = runZn(raftWt, { "done", "R0001" })
			t.expect(rDoneNoRev.code).toBe(1)
			t.assert(has(rDoneNoRev.stderr, "no final-review-NNN.md"), rDoneNoRev.stderr)

			local headFinish = fixture.git(raftWt, { "rev-parse", "HEAD" })
			fs.writeFile(
				`{raftWt}/.trackers/z-nile/rafts/active/R0001/final-review-001.md`,
				"# Final review 001\n\n## Findings\n\nnone\n\n## Verdict\n\nVerdict: approve\n"
			)
			local docP = ".trackers/z-nile/issues/active/c0001/c0001.md"
			local chkP = ".trackers/z-nile/issues/active/c0001/check.sh"
			local traceMd = table.concat({
				"# Trace: R0001",
				"",
				`Commit: {headFinish}`,
				"",
				"## Claims",
				"",
				"| claim | design | test | code |",
				"|---|---|---|---|",
				`| c0001:P1 | {docP}:18 | {chkP}:4 | z-nile/marker.txt:1 |`,
				`| c0001:S1 | {docP}:21 | {chkP}:4 | z-nile/marker.txt:1 |`,
				`| c0001:AC1 | {docP}:26 | {chkP}:4 | z-nile/marker.txt:1 |`,
				"",
				"## Source files",
				"",
				"| file | claims |",
				"|---|---|",
				"| z-nile/marker.txt | c0001:P1, c0001:S1, c0001:AC1 |",
				"",
			}, "\n")
			fs.writeFile(`{raftWt}/.trackers/z-nile/rafts/active/R0001/trace.md`, traceMd)
			fixture.git(raftWt, { "add", "-A" })
			fixture.git(raftWt, { "commit", "-qm", "R0001: final review and trace" })
			fixture.git(raftWt, { "push", "-q", "origin", "R0001/1/c0001" })

			local rDone = runZn(raftWt, { "done", "R0001" })
			t.assert(rDone.ok, `done R0001 failed:\n{rDone.stdout}\n{rDone.stderr}`)
			t.assert(has(rDone.stdout, "landed R0001"), rDone.stdout)
			local accBase = "tests/" .. "acceptance"
			t.assert(
				fs.isFile(`{repo}/z-nile/{accBase}/c0001/smoke.spec.luau`),
				"c0001 acceptance spec not promoted"
			)
			t.assert(fs.isDir(`{repo}/.trackers/z-nile/rafts/done/R0001`), "R0001 not in done/")
			t.assert(fs.isDir(`{repo}/.trackers/z-nile/issues/done/c0001`), "c0001 not in done/")
			t.assert(
				not fs.isFile(`{repo}/.trackers/z-nile/rafts/active/R0001/prompt.md`),
				"prompt.md not swept"
			)
			t.assert(
				has(fs.readFile(`{repo}/.trackers/z-nile/issues/done/c0001/provenance.md`), "delivered"),
				"missing delivered row"
			)
			t.assert(
				has(
					fs.readFile(`{repo}/.trackers/z-nile/rafts/done/R0001/check.sh`),
					"/issues/done/c0001/check.sh"
				),
				"raft check.sh not rewritten to done/"
			)
			t.assert(
				has(fixture.git(repo, { "log", "-1", "--format=%s", "origin/main" }), "R0001: bind c0001"),
				"missing bind commit"
			)
		end
	)
end)
