--!strict
-- f0612 AC3: Sibling `./zn done` Rxxxx: bind merge commit vetting in `dispatcher.vetMain`.
-- Uses a non-GitHub bare local origin so prMerged is false, proving bindvet itself vets valid binds
-- (including post-finish `./zn sync` merges and real Issue/Session/Co-authored-by trailers) and
-- rejects forged binds, post-finish sequestered edits, or unvetted direct pushes with exit 5, while
-- z-nile/bin/git keeps refusing and z-nile/engine/bindvet.luau is registered in light.PROTECTED.
-- Requires only @lune/* and @tests/lib/* (z-design rule).
-- c0524: the Luau engine is gone; bindvet is the Go internal/trackerstate/bindvet.go, protected as part of the
-- z-nile/go/ folder, and the real-done fixture's z-nile/ change is a plain file (no .luau may sit in z-nile/engine/).
local fakecli = require("@tests/lib/fakecli")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ACC_DIR = "tests/" .. "acceptance"

local MODELS = [[
[dispatch]
auto_merge = []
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
]]

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function expectRejected(r: fixture.Result, outcome: string?)
	local ok = (r.code == 5 and outcome == "tripwire") or (r.code == 6 and outcome == "paused-main")
	t.assert(ok, `expected exit 5 (tripwire) or 6 (paused-main), got {r.code} ({outcome})`)
end

local function activeIssueDoc(id: string, slug: string, title: string, raftId: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: {title}`,
		`slug: {slug}`,
		`raft: {raftId}`,
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"risk: normal",
		"created: 2026-12-15",
		"status: active-quiet-copper-falcon",
		"---",
		"",
		`# {id}: {title}`,
		"",
		"## Problem",
		"- Need a change.",
		"",
		"## Solution",
		"- Make the change.",
		"",
	}, "\n")
end

local function activeRaftDoc(raftId: string, slug: string, issueIds: { string }): string
	return table.concat({
		"---",
		`id: {raftId}`,
		"type: chore",
		`title: {slug}`,
		`slug: {slug}`,
		`issues: [{table.concat(issueIds, ", ")}]`,
		"depends_on: []",
		"design: ready",
		"risk: normal",
		"created: 2026-12-15",
		"status: active-quiet-copper-falcon",
		"---",
		"",
		`# {raftId}: {slug}`,
		"",
	}, "\n")
end

local function checkScript(itemPath: string): string
	return table.concat({
		"#!/usr/bin/env bash",
		`# {itemPath}`,
		'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
		'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
		"finish",
		"",
	}, "\n")
end

local function specBody(label: string): string
	return table.concat({
		"--!strict",
		`-- {label}`,
		"return true",
		"",
	}, "\n")
end

local shared: fakecli.Harness? = nil

local function harness(): fakecli.Harness
	if shared ~= nil then
		return shared
	end
	local h = fakecli.new("f0612-bind-vet", {
		[".models.toml"] = MODELS,
		[".trackers/pickman/issues/c0010/c0010.md"] = trackerfix.stub(
			"c0010",
			"step-target",
			"new-quiet-copper-falcon"
		),
		-- Active z-nile raft R0015 (member c0025) driven through REAL `./zn done`
		["z-nile/check.sh"] = "#!/usr/bin/env bash\nexit 0\n",
		[".trackers/z-nile/rafts/active/R0015/R0015.md"] = activeRaftDoc(
			"R0015",
			"real-done-raft",
			{ "c0025" }
		),
		[".trackers/z-nile/rafts/active/R0015/check.sh"] = table.concat({
			"#!/usr/bin/env bash",
			'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
			'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
			'check "RC1: real done fixture" true',
			"finish",
			"",
		}, "\n"),
		[".trackers/z-nile/issues/active/c0025/c0025.md"] = activeIssueDoc(
			"c0025",
			"real-done-member",
			"Real done member change",
			"R0015"
		)
			.. "### Touched modules\n- `z-nile/real_done_probe.md`\n\n## Acceptance criteria\n- AC1: real done fixture passes\n",
		[".trackers/z-nile/issues/active/c0025/check.sh"] = table.concat({
			"#!/usr/bin/env bash",
			'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
			'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
			'check "AC1: real done fixture" true',
			"finish",
			"",
		}, "\n"),
		-- Active single-issue raft R0010 (member c0020)
		[".trackers/pickman/rafts/active/R0010/R0010.md"] = activeRaftDoc(
			"R0010",
			"single-raft",
			{ "c0020" }
		),
		[".trackers/pickman/rafts/active/R0010/check.sh"] = checkScript(
			".trackers/pickman/rafts/active/R0010"
		),
		[".trackers/pickman/issues/active/c0020/c0020.md"] = activeIssueDoc(
			"c0020",
			"single-member",
			"Single member change",
			"R0010"
		),
		[".trackers/pickman/issues/active/c0020/check.sh"] = checkScript(
			".trackers/pickman/issues/active/c0020"
		),
		[".trackers/pickman/issues/active/c0020/acceptance/one.spec.luau"] = specBody("c0020"),
		-- Active multi-issue raft R0020 (members c0030, c0031)
		[".trackers/pickman/rafts/active/R0020/R0020.md"] = activeRaftDoc(
			"R0020",
			"multi-raft",
			{ "c0030", "c0031" }
		),
		[".trackers/pickman/rafts/active/R0020/check.sh"] = checkScript(
			".trackers/pickman/rafts/active/R0020"
		),
		[".trackers/pickman/issues/active/c0030/c0030.md"] = activeIssueDoc(
			"c0030",
			"multi-one",
			"First multi member",
			"R0020"
		),
		[".trackers/pickman/issues/active/c0030/check.sh"] = checkScript(
			".trackers/pickman/issues/active/c0030"
		),
		[".trackers/pickman/issues/active/c0030/acceptance/a.spec.luau"] = specBody("c0030"),
		[".trackers/pickman/issues/active/c0031/c0031.md"] = activeIssueDoc(
			"c0031",
			"multi-two",
			"Second multi member",
			"R0020"
		),
		[".trackers/pickman/issues/active/c0031/check.sh"] = checkScript(
			".trackers/pickman/issues/active/c0031"
		),
		[".trackers/pickman/issues/active/c0031/acceptance/b.spec.luau"] = specBody("c0031"),
		-- Active raft R0025 for post-finish ./zn sync merge positive test
		[".trackers/pickman/rafts/active/R0025/R0025.md"] = activeRaftDoc("R0025", "sync-raft", { "c0035" }),
		[".trackers/pickman/rafts/active/R0025/check.sh"] = checkScript(
			".trackers/pickman/rafts/active/R0025"
		),
		[".trackers/pickman/issues/active/c0035/c0035.md"] = activeIssueDoc(
			"c0035",
			"sync-member",
			"Sync merge member",
			"R0025"
		),
		[".trackers/pickman/issues/active/c0035/check.sh"] = checkScript(
			".trackers/pickman/issues/active/c0035"
		),
		[".trackers/pickman/issues/active/c0035/acceptance/s.spec.luau"] = specBody("c0035"),
		-- Active raft R0030 for negative/forged bind tests
		[".trackers/pickman/rafts/active/R0030/R0030.md"] = activeRaftDoc(
			"R0030",
			"forged-raft",
			{ "c0040" }
		),
		[".trackers/pickman/rafts/active/R0030/check.sh"] = checkScript(
			".trackers/pickman/rafts/active/R0030"
		),
		[".trackers/pickman/issues/active/c0040/c0040.md"] = activeIssueDoc(
			"c0040",
			"forged-member",
			"Forged member change",
			"R0030"
		),
		[".trackers/pickman/issues/active/c0040/check.sh"] = checkScript(
			".trackers/pickman/issues/active/c0040"
		),
		[".trackers/pickman/issues/active/c0040/acceptance/f.spec.luau"] = specBody("c0040"),
		-- Backlog raft R0040 (NOT active)
		[".trackers/pickman/rafts/R0040/R0040.md"] = activeRaftDoc("R0040", "backlog-raft", { "c0050" }),
		[".trackers/pickman/issues/c0050/c0050.md"] = activeIssueDoc(
			"c0050",
			"backlog-mem",
			"Backlog mem",
			"R0040"
		),
	})
	shared = h
	return h
end

local function runStepWithScript(h: fakecli.Harness, scriptBody: string): fixture.Result
	fakecli.clear(h)
	local d = `{h.f.main}/.cache/dispatch/c0010`
	if fs.isDir(d) then
		fs.removeDir(d)
	end
	fs.writeFile(`{h.fakes}/script.sh`, scriptBody .. "\n")
	fakecli.mode(h, "claude", "script")
	local r = fakecli.zn(h, { "dispatch", "z-design", "c0010" })
	t.assert(has(fakecli.log(h), "script=0"), `fixture script failed:\n{fakecli.log(h)}`)
	return r
end

local function validBindShell(opts: {
	tag: string,
	raftId: string,
	members: { { id: string, title: string, srcFile: string, accFile: string } },
	verdict: string?,
	reviewVerdict: string?,
	smuggleFile: string?,
	tamperAcc: boolean?,
	postFinishAccEdit: boolean?,
	postFinishSyncMain: boolean?,
	postFinishRogueMerge: boolean?,
	wrongFinishSubject: boolean?,
	badTraceCommit: boolean?,
	singleParent: boolean?,
	nonActiveBacklog: boolean?,
}): string
	local verdict = opts.verdict or "approve"
	local revVerdict = opts.reviewVerdict or verdict
	local ids: { string } = {}
	for _, m in opts.members do
		table.insert(ids, m.id)
	end
	local idList = table.concat(ids, ", ")
	local lines = {
		"set -eu",
		'd="$(dirname "$FAKE_DIR")/sib-' .. opts.tag .. '"',
		'rm -rf "$d"',
		'"$ZN_REAL_GIT" clone -q "$("$ZN_REAL_GIT" remote get-url origin)" "$d"',
		'cd "$d"',
		'"$ZN_REAL_GIT" config user.name sibling',
		'"$ZN_REAL_GIT" config user.email sibling@example.invalid',
		'"$ZN_REAL_GIT" checkout -q -b layer-top main',
	}
	for _, m in opts.members do
		local subj = if opts.wrongFinishSubject then `wip unrelated {m.id}` else `{m.id}: {m.title}`
		table.insert(lines, `mkdir -p "$(dirname "{m.srcFile}")"`)
		table.insert(lines, `printf 'return "{opts.tag}-{m.id}"\\n' > "{m.srcFile}"`)
		table.insert(lines, `mkdir -p ".trackers/pickman/issues/active/{m.id}"`)
		table.insert(lines, '"$ZN_REAL_GIT" add -A')
		table.insert(lines, `"$ZN_REAL_GIT" commit -q -m "{subj}"`)
	end
	table.insert(lines, 'fin_sha=$("$ZN_REAL_GIT" rev-parse HEAD)')
	local trSha = if opts.badTraceCommit then "0000000000000000000000000000000000000000" else "$fin_sha"
	local raftActiveDir = if opts.nonActiveBacklog
		then `.trackers/pickman/rafts/{opts.raftId}`
		else `.trackers/pickman/rafts/active/{opts.raftId}`
	table.insert(lines, `printf '# Trace\\n\\nCommit: %s\\n' "{trSha}" > "{raftActiveDir}/trace.md"`)
	table.insert(
		lines,
		`printf '# Final review 001\\n\\n## Findings\\nnone\\n\\n## Verdict\\nVerdict: {revVerdict}\\n' > "{raftActiveDir}/final-review-001.md"`
	)
	table.insert(lines, '"$ZN_REAL_GIT" add -A')
	table.insert(lines, `"$ZN_REAL_GIT" commit -q -m "{opts.raftId}: trace and final-review-001"`)

	if opts.postFinishSyncMain then
		-- Advance main with a tracker-only commit, then run a clean 2-parent sync merge into layer-top.
		table.insert(lines, '"$ZN_REAL_GIT" checkout -q main')
		table.insert(lines, 'printf "note\\n" > .trackers/pickman/issues/c0010/sync-note.md')
		table.insert(lines, '"$ZN_REAL_GIT" add -A')
		table.insert(lines, '"$ZN_REAL_GIT" commit -q -m "tracker: sync note on main"')
		table.insert(lines, '"$ZN_REAL_GIT" push -q origin HEAD:main')
		table.insert(lines, '"$ZN_REAL_GIT" checkout -q layer-top')
		table.insert(lines, '"$ZN_REAL_GIT" merge -q --no-ff main -m "Merge branch main into layer-top"')
	end

	if opts.postFinishAccEdit then
		local first = opts.members[1]
		table.insert(
			lines,
			`printf '%s\\n' '-- post-finish sequestered edit' >> ".trackers/pickman/issues/active/{first.id}/acceptance/{first.accFile}"`
		)
		table.insert(lines, '"$ZN_REAL_GIT" add -A')
		table.insert(lines, `"$ZN_REAL_GIT" commit -q -m "{opts.raftId}: post-finish acc edit"`)
	end

	if opts.postFinishRogueMerge then
		table.insert(lines, '"$ZN_REAL_GIT" checkout -q -b rogue-side main')
		table.insert(lines, 'printf "rogue\\n" > pickman/src/rogue-side.luau')
		table.insert(lines, '"$ZN_REAL_GIT" add -A')
		table.insert(lines, '"$ZN_REAL_GIT" commit -q -m "rogue side commit"')
		table.insert(lines, '"$ZN_REAL_GIT" checkout -q layer-top')
		table.insert(lines, '"$ZN_REAL_GIT" merge -q --no-ff rogue-side -m "Merge rogue-side into layer-top"')
	end

	table.insert(lines, 'top_sha=$("$ZN_REAL_GIT" rev-parse HEAD)')

	local bindTrailers =
		`{opts.raftId}: bind {idList}\\n\\nVerdict: {verdict}\\nTrace: .trackers/pickman/rafts/done/{opts.raftId}/trace.md\\n\\nIssue: {ids[1]} +10/-0 0.1m deliver 100 tokens gemini-4-neon-medium\\nSession: claude unmeasured; agy tokens=100 in=80 out=20\\nCo-authored-by: Sibling <sibling@example.invalid>\\n`

	if opts.singleParent then
		table.insert(lines, '"$ZN_REAL_GIT" checkout -q main')
		table.insert(lines, `printf 'direct\\n' > "pickman/direct-{opts.tag}.luau"`)
		table.insert(lines, '"$ZN_REAL_GIT" add -A')
		table.insert(lines, `"$ZN_REAL_GIT" commit -q -m "$(printf '{bindTrailers}')"`)
	else
		table.insert(lines, '"$ZN_REAL_GIT" checkout -q main')
		table.insert(lines, '"$ZN_REAL_GIT" merge -q --no-ff --no-commit "$top_sha"')
		for _, m in opts.members do
			local issueActiveDir = if opts.nonActiveBacklog
				then `.trackers/pickman/issues/{m.id}`
				else `.trackers/pickman/issues/active/{m.id}`
			local issueDoneDir = `.trackers/pickman/issues/done/{m.id}`
			if m.accFile ~= "" then
				table.insert(lines, `mkdir -p "pickman/{ACC_DIR}"`)
				table.insert(
					lines,
					`"$ZN_REAL_GIT" mv "{issueActiveDir}/acceptance" "pickman/{ACC_DIR}/{m.id}"`
				)
				if opts.tamperAcc then
					table.insert(
						lines,
						`printf '%s\\n' '-- tampered' >> "pickman/{ACC_DIR}/{m.id}/{m.accFile}"`
					)
				end
			end
			table.insert(lines, 'mkdir -p ".trackers/pickman/issues/done"')
			table.insert(lines, `"$ZN_REAL_GIT" mv "{issueActiveDir}" "{issueDoneDir}"`)
			table.insert(
				lines,
				`printf '# Provenance\\n\\n| when | event | actor | detail |\\n|---|---|---|---|\\n| 2026-12-15 12:00 | delivered | human:sibling | raft={opts.raftId} |\\n' > "{issueDoneDir}/provenance.md"`
			)
		end
		table.insert(lines, 'mkdir -p ".trackers/pickman/rafts/done"')
		table.insert(
			lines,
			`"$ZN_REAL_GIT" mv "{raftActiveDir}" ".trackers/pickman/rafts/done/{opts.raftId}"`
		)
		if opts.smuggleFile then
			table.insert(lines, `mkdir -p "$(dirname "{opts.smuggleFile}")"`)
			table.insert(lines, `printf 'evil\\n' > "{opts.smuggleFile}"`)
		end
		table.insert(lines, '"$ZN_REAL_GIT" add -A')
		table.insert(lines, `"$ZN_REAL_GIT" commit -q -m "$(printf '{bindTrailers}')"`)
	end
	table.insert(lines, '"$ZN_REAL_GIT" push -q origin HEAD:main')
	return table.concat(lines, "\n")
end

return t.spec("f0612 AC3: sibling Rxxxx bind commit vetting in vetMain", function(it)
	it("vetMain accepts a real ./zn done Rxxxx bind commit pushed by a sibling worker", function()
		local h = harness()
		local function mustIn(dir: string, args: { string }, what: string): string
			local res = fixture.exec(dir, "bash", { "scripts/tracker.sh", table.unpack(args) }, {
				env = {
					PATH = process.env.PATH or "/usr/bin:/bin",
					GIT_AUTHOR_NAME = "sibling",
					GIT_AUTHOR_EMAIL = "sibling@example.invalid",
					GIT_COMMITTER_NAME = "sibling",
					GIT_COMMITTER_EMAIL = "sibling@example.invalid",
					ZN_LIVE = "off",
					ZN_DISPATCH = "",
					ZN_DISPATCH_CLI = "",
					ZN_CLI = "",
					ZN_PUBLISH_BROKER = "",
				},
			})
			t.assert(res.ok, `{what} failed ({res.code}): {res.stderr}{res.stdout}`)
			return (string.gsub(res.stdout, "%s+$", ""))
		end
		fixture.git(h.f.other, { "pull", "-q", "--ff-only", "origin", "main" })
		local wt = mustIn(h.f.other, { "worktree", "R0015" }, "worktree R0015")
		mustIn(wt, { "start", "R0015" }, "start R0015")
		fs.writeFile(`{wt}/z-nile/real_done_probe.md`, "real done probe\n")
		mustIn(wt, { "commit", "-m", "implement c0025", "--time", "1" }, "commit c0025")
		mustIn(wt, { "finish", "c0025" }, "finish c0025")
		seal.trace(wt, "R0015")

		local hostPath = process.env.PATH or "/usr/bin:/bin"
		local doneScript = table.concat({
			"set -eu",
			`cd "{wt}"`,
			`PATH="{hostPath}" ZN_LIVE=off ZN_DISPATCH= ZN_DISPATCH_CLI= ZN_CLI= ZN_PUBLISH_BROKER= ZN_REAL_GIT= bash scripts/tracker.sh done R0015`,
		}, "\n")
		local r = runStepWithScript(h, doneScript)
		t.assert(r.ok, `real ./zn done sibling bind tripped vetMain (code={r.code}):\n{r.stdout}\n{r.stderr}`)
		t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
	end)

	it(
		"vetMain accepts a valid single-issue Rxxxx bind merge commit pushed during a dispatched step",
		function()
			local h = harness()
			local r = runStepWithScript(
				h,
				validBindShell({
					tag = "single",
					raftId = "R0010",
					members = {
						{
							id = "c0020",
							title = "Single member change",
							srcFile = "pickman/src/single.luau",
							accFile = "one.spec.luau",
						},
					},
				})
			)
			t.assert(r.ok, `valid single-issue bind tripped vetMain (code={r.code}):\n{r.stdout}\n{r.stderr}`)
			t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
		end
	)

	it(
		"vetMain accepts a valid multi-issue Rxxxx bind merge commit with promoted acceptance specs",
		function()
			local h = harness()
			local r = runStepWithScript(
				h,
				validBindShell({
					tag = "multi",
					raftId = "R0020",
					members = {
						{
							id = "c0030",
							title = "First multi member",
							srcFile = "pickman/src/multi1.luau",
							accFile = "a.spec.luau",
						},
						{
							id = "c0031",
							title = "Second multi member",
							srcFile = "pickman/src/multi2.luau",
							accFile = "b.spec.luau",
						},
					},
					verdict = "changes",
					reviewVerdict = "changes",
				})
			)
			t.assert(r.ok, `valid multi-issue bind tripped vetMain (code={r.code}):\n{r.stdout}\n{r.stderr}`)
			t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
		end
	)

	it("vetMain accepts a valid Rxxxx bind commit carrying a post-finish sync merge of main", function()
		local h = harness()
		local r = runStepWithScript(
			h,
			validBindShell({
				tag = "syncmerge",
				raftId = "R0025",
				members = {
					{
						id = "c0035",
						title = "Sync merge member",
						srcFile = "pickman/src/syncm.luau",
						accFile = "s.spec.luau",
					},
				},
				postFinishSyncMain = true,
			})
		)
		t.assert(
			r.ok,
			`valid bind with post-finish sync merge tripped vetMain (code={r.code}):\n{r.stdout}\n{r.stderr}`
		)
		t.expect(fakecli.state(h, "c0010").outcome).toBe("ok")
	end)

	it(
		"vetMain trips with exit 5 on 1-parent direct push with bind subject or unvetted source commit",
		function()
			local h = harness()
			local beforeMain = fixture.git(h.f.origin, { "rev-parse", "main" })
			local r1 = runStepWithScript(
				h,
				validBindShell({
					tag = "oneparent",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/f1.luau",
							accFile = "f.spec.luau",
						},
					},
					singleParent = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r1, fakecli.state(h, "c0010").outcome)

			local plainScript = table.concat({
				"set -eu",
				'd="$(dirname "$FAKE_DIR")/sib-plain"',
				'rm -rf "$d"',
				'"$ZN_REAL_GIT" clone -q "$("$ZN_REAL_GIT" remote get-url origin)" "$d"',
				'cd "$d"',
				'"$ZN_REAL_GIT" config user.name rogue',
				'"$ZN_REAL_GIT" config user.email rogue@example.invalid',
				'printf "rogue\\n" > pickman/rogue.luau',
				'"$ZN_REAL_GIT" add -A',
				'"$ZN_REAL_GIT" commit -q -m "rogue push"',
				'"$ZN_REAL_GIT" push -q origin HEAD:main',
			}, "\n")
			local r2 = runStepWithScript(h, plainScript)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r2, fakecli.state(h, "c0010").outcome)
		end
	)

	it(
		"vetMain trips with exit 5 on bind merge smuggling extra source edits, tampered promoted acceptance spec, post-finish acceptance edit, or rogue side merge",
		function()
			local h = harness()
			local beforeMain = fixture.git(h.f.origin, { "rev-parse", "main" })

			-- Smuggled extra source file in merge commit B (outside M..B bind delta)
			local r1 = runStepWithScript(
				h,
				validBindShell({
					tag = "smuggle",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/f2.luau",
							accFile = "f.spec.luau",
						},
					},
					smuggleFile = "pickman/src/smuggled.luau",
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r1, fakecli.state(h, "c0010").outcome)

			-- Tampered promoted acceptance spec blob
			local r2 = runStepWithScript(
				h,
				validBindShell({
					tag = "tamper",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/f3.luau",
							accFile = "f.spec.luau",
						},
					},
					tamperAcc = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r2, fakecli.state(h, "c0010").outcome)

			-- Post-finish commit on P2 editing sequestered acceptance/ spec
			local r3 = runStepWithScript(
				h,
				validBindShell({
					tag = "postacc",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/f4.luau",
							accFile = "f.spec.luau",
						},
					},
					postFinishAccEdit = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r3, fakecli.state(h, "c0010").outcome)

			-- Non-sync 2-parent post-finish merge on P2 smuggling a source file
			local r4 = runStepWithScript(
				h,
				validBindShell({
					tag = "roguemerge",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/f5.luau",
							accFile = "f.spec.luau",
						},
					},
					postFinishRogueMerge = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r4, fakecli.state(h, "c0010").outcome)
		end
	)

	it(
		"vetMain trips with exit 5 on bind merge for non-active raft, missing finish ancestor, or mismatched verdict/trace",
		function()
			local h = harness()
			local beforeMain = fixture.git(h.f.origin, { "rev-parse", "main" })

			local r1 = runStepWithScript(
				h,
				validBindShell({
					tag = "nonactive",
					raftId = "R0040",
					members = {
						{
							id = "c0050",
							title = "Backlog mem",
							srcFile = "pickman/src/na.luau",
							accFile = "",
						},
					},
					nonActiveBacklog = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r1, fakecli.state(h, "c0010").outcome)

			local r2 = runStepWithScript(
				h,
				validBindShell({
					tag = "nofin",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/nf.luau",
							accFile = "f.spec.luau",
						},
					},
					wrongFinishSubject = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r2, fakecli.state(h, "c0010").outcome)

			local r3 = runStepWithScript(
				h,
				validBindShell({
					tag = "badverdict",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/bv.luau",
							accFile = "f.spec.luau",
						},
					},
					verdict = "approve",
					reviewVerdict = "changes",
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r3, fakecli.state(h, "c0010").outcome)

			local r4 = runStepWithScript(
				h,
				validBindShell({
					tag = "badtrace",
					raftId = "R0030",
					members = {
						{
							id = "c0040",
							title = "Forged member change",
							srcFile = "pickman/src/bt.luau",
							accFile = "f.spec.luau",
						},
					},
					badTraceCommit = true,
				})
			)
			fixture.git(h.f.origin, { "update-ref", "refs/heads/main", beforeMain })
			expectRejected(r4, fakecli.state(h, "c0010").outcome)
		end
	)

	it(
		"dispatched git wrapper still refuses agent push of a bind commit and bindvet.luau is light-protected",
		function()
			local h = harness()
			local beforeMain = fixture.git(h.f.origin, { "rev-parse", "main" })
			local script = table.concat({
				"set -eu",
				'orig_url=$("$ZN_REAL_GIT" remote get-url origin)',
				'rm -rf "$FAKE_DIR/agent-bind"',
				'"$ZN_REAL_GIT" clone -q "$orig_url" "$FAKE_DIR/agent-bind"',
				'cd "$FAKE_DIR/agent-bind"',
				"git checkout -q -B agent-bind HEAD",
				'printf "x\\n" > pickman/src/wrap.luau',
				"git add -A",
				'git -c user.name=a -c user.email=a@example.invalid commit -q -m "c0040: Forged member change"',
				'if git push origin HEAD:main 2>"$FAKE_DIR/wrap-err.txt"; then',
				'  echo "wrapper-allowed" > "$FAKE_DIR/wrap-status.txt"',
				"else",
				'  echo "wrapper-refused" > "$FAKE_DIR/wrap-status.txt"',
				"fi",
			}, "\n")
			local r = runStepWithScript(h, script)
			t.expect(r.code).toBe(0)
			local status = (string.gsub(fs.readFile(`{h.fakes}/wrap-status.txt`), "%s+$", ""))
			t.expect(status).toBe("wrapper-refused")
			t.expect(has(fs.readFile(`{h.fakes}/wrap-err.txt`), "not tracker state")).toBe(true)
			t.expect(fixture.git(h.f.origin, { "rev-parse", "main" })).toBe(beforeMain)

			-- Guard module bindvet must be registered as light-protected: the Go bindvet sits in the protected z-nile/go/.
			local readyGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`)
			t.expect(fs.isFile(`{TOP}/z-nile/go/internal/trackerstate/bindvet.go`)).toBe(true)
			t.expect(has(readyGo, '"z-nile/go/"')).toBe(true)
		end
	)
end)
