--!strict
-- c0552 AC2: Go internal/cmd/spendutil, internal/cmd/record, and internal/cmd/spend pass unit tests
-- and payload-less native Go black-box checks (measure.tsv recording, --begin, session span folding,
-- prepStats, DJB2 writer naming, isolated --only commit without origin push, and raft sharing).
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

local function readSpendFiles(wtDir: string, issueDir: string, id: string): { string }
	local spendDir = `{issueDir}/spend.d`
	if fs.isDir(spendDir) then
		local names = fs.readDir(spendDir)
		table.sort(names)
		local out: { string } = {}
		for _, name in names do
			table.insert(out, fs.readFile(`{spendDir}/{name}`))
		end
		return out
	end
	local listed =
		fixture.exec(wtDir, "git", { "ls-tree", "-r", "--name-only", "refs/zn/state/spend", `items/{id}` })
	if not listed.ok then
		return {}
	end
	local paths: { string } = {}
	for line in string.gmatch(listed.stdout, "[^\n]+") do
		table.insert(paths, line)
	end
	table.sort(paths)
	local out: { string } = {}
	for _, p in paths do
		local shown = fixture.exec(wtDir, "git", { "show", `refs/zn/state/spend:{p}` })
		if shown.ok then
			table.insert(out, shown.stdout)
		end
	end
	return out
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
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
		ANTIGRAVITY_APP_DATA_DIR = "",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	return env
end

local function issueDoc(id: string, raft: string, status: string): string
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
		"emergent: false",
		"design: ready",
		"created: 2026-12-01",
		`status: {status}`,
		"---",
		"",
		`# {id}: Item {id}`,
		"",
		"## Problem",
		"Problem.",
		"",
		"## Solution",
		"Solution.",
	}, "\n") .. "\n"
end

local function raftDoc(id: string, members: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: chore",
		`title: Raft {id}`,
		`slug: raft-{id}`,
		`issues: [{members}]`,
		"tributary: core",
		"design: ready",
		"created: 2026-12-01",
		"status: prepared-a-b-c",
		"---",
		"",
		`# {id}: Raft {id}`,
	}, "\n") .. "\n"
end

return t.spec("c0552 AC2: Go spendutil, record, and spend commands", function(it)
	it(
		"z-nile/go/internal/cmd/spendutil, z-nile/go/internal/cmd/record, and z-nile/go/internal/cmd/spend pass Go unit tests and payload-less native Go checks for measure.tsv recording, --begin, session span folding, prepStats, raft sharing, and commit rollback",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0552-record-spend`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Go package unit tests (including TestAutospendPrepStatsVsCommittedPrepStats)
			local ut = process.exec("go", {
				"test",
				"-count=1",
				"./internal/cmd/spendutil",
				"./internal/cmd/record",
				"./internal/cmd/spend",
			}, { cwd = goDir, env = env })
			t.expect(ut.ok).toBe(true)

			local ps = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestAutospendPrepStatsVsCommittedPrepStats",
				"./internal/cmd/spendutil",
			}, { cwd = goDir, env = env })
			t.expect(ps.ok).toBe(true)
			t.expect(has(ps.stdout, "TestAutospendPrepStatsVsCommittedPrepStats")).toBe(true)

			-- 2. Build payload-less Go binary
			local goBin = `{base}/zn-go`
			local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(build.ok).toBe(true)

			-- 3. Seed bare origin, main, and prep worktree
			local origin = `{base}/origin.git`
			local mainDir = `{base}/main`
			local wtDir = `{base}/wt`
			local fakeHome = `{base}/fake-home`
			fs.writeDir(fakeHome)
			process.exec("git", { "init", "--bare", "-q", "-b", "main", origin })
			process.exec("git", { "init", "-q", "-b", "main", mainDir })
			fixture.git(mainDir, { "config", "user.name", "Spend Tester" })
			fixture.git(mainDir, { "config", "user.email", "spend@example.invalid" })
			fixture.git(mainDir, { "remote", "add", "origin", origin })
			fs.writeDir(`{mainDir}/z-nile/lib`)
			fs.writeFile(
				`{mainDir}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{mainDir}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
			fs.writeFile(`{mainDir}/z-nile/lib/fence.sh`, "pickman_guarded() { echo unguarded; return 0; }\n")
			fs.writeFile(`{mainDir}/.gitignore`, ".cache/\n.worktree/\n")
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/c0010`)
			fs.writeFile(`{mainDir}/.trackers/next`, "100\n")
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0010/c0010.md`,
				issueDoc("c0010", "R0010", "prepared-a-b-c")
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/c0011`)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0011/c0011.md`,
				issueDoc("c0011", "R0010", "prepared-a-b-c")
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/rafts/R0010`)
			fs.writeFile(`{mainDir}/.trackers/z-nile/rafts/R0010/R0010.md`, raftDoc("R0010", "c0010, c0011"))
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/active/c0020`)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/active/c0020/c0020.md`,
				issueDoc("c0020", "R0020", "active-a-b-c")
			)
			fixture.git(mainDir, { "add", "-A" })
			fixture.git(mainDir, { "commit", "-qm", "seed" })
			fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "prep-c0010", wtDir, "origin/main" })

			local originBefore = trim(fixture.git(origin, { "rev-parse", "main" }))

			-- 4. record: --report parsing, test=wall default, unmeasured fields, native append
			local reportFile = `{base}/report.txt`
			fs.writeFile(reportFile, "wall=1.250 cpu=0.350\n")
			local rec = fixture.exec(wtDir, goBin, {
				"record",
				"--id",
				"c0010",
				"--phase",
				"test",
				"--subject",
				"unit-suite",
				"--report",
				reportFile,
			}, { env = cleanEnv({ HOME = fakeHome }) })
			t.expect(rec.ok).toBe(true)
			local bufPath = trim(rec.stdout)
			t.expect(has(bufPath, wtDir)).toBe(true)
			t.expect(has(bufPath, "measure.tsv")).toBe(true)
			t.expect(fs.isFile(bufPath)).toBe(true)
			local bufText = fs.readFile(bufPath)
			t.expect(has(bufText, "\ttest\ttest\tunit-suite\t1.250\t0.350\t\t1.250\t")).toBe(true)

			-- 5. spend refusals: main checkout, offline, build phase, active item, bad model
			local mainRef = fixture.exec(mainDir, goBin, { "spend", "c0010", "--phase", "prep" }, {
				env = cleanEnv({ HOME = fakeHome }),
			})
			t.expect(mainRef.ok).toBe(false)
			t.expect(has(mainRef.stderr, "not the main checkout")).toBe(true)

			local offRef = fixture.exec(wtDir, goBin, { "spend", "c0010", "--phase", "prep" }, {
				env = cleanEnv({ HOME = fakeHome, PICKMAN_PUBLISH = "0" }),
			})
			t.expect(offRef.ok).toBe(false)
			t.expect(has(offRef.stderr, "origin remote")).toBe(true)

			local buildRef = fixture.exec(wtDir, goBin, { "spend", "c0010", "--phase", "build" }, {
				env = cleanEnv({ HOME = fakeHome }),
			})
			t.expect(buildRef.ok).toBe(false)
			t.expect(has(buildRef.stderr, "recorded with ./zn commit --phase")).toBe(true)

			local actRef = fixture.exec(wtDir, goBin, { "spend", "c0020", "--phase", "prep" }, {
				env = cleanEnv({ HOME = fakeHome }),
			})
			t.expect(actRef.ok).toBe(false)
			t.expect(has(actRef.stderr, "was readied before its prep spend")).toBe(true)

			local badModel = fixture.exec(
				wtDir,
				goBin,
				{ "spend", "c0010", "--phase", "prep", "--model", "bad model!" },
				{ env = cleanEnv({ HOME = fakeHome }) }
			)
			t.expect(badModel.ok).toBe(false)
			t.expect(has(badModel.stderr, "spend --model takes one model id")).toBe(true)

			-- 6. spend --begin + prepStats + ignored --time/--tokens warning + commit (without pushing origin)
			fs.writeFile(`{wtDir}/.trackers/z-nile/issues/c0010/check.sh`, "#!/usr/bin/env bash\necho ok\n")
			fixture.git(wtDir, { "add", ".trackers/z-nile/issues/c0010/check.sh" })
			fixture.git(wtDir, { "commit", "-qm", "prep check.sh" })

			local began = fixture.exec(wtDir, goBin, { "spend", "c0010", "--phase", "prep", "--begin" }, {
				env = cleanEnv({ HOME = fakeHome }),
			})
			t.expect(began.ok).toBe(true)
			t.expect(has(began.stdout, "c0010 prep +2/-0 began")).toBe(true)

			local spent = fixture.exec(wtDir, goBin, {
				"spend",
				"c0010",
				"--phase",
				"prep",
				"--time",
				"5",
				"--tokens",
				"999",
				"--model",
				"claude-opus-4-6",
			}, { env = cleanEnv({ HOME = fakeHome }) })
			t.expect(spent.ok).toBe(true)
			t.expect(has(spent.stderr, "spend: --time and --tokens are ignored; cost is measured")).toBe(true)
			t.expect(has(spent.stdout, "c0010 prep +2/-0 measured")).toBe(true)
			-- Origin must NOT have moved
			t.expect(trim(fixture.git(origin, { "rev-parse", "main" }))).toBe(originBefore)
			-- c0636 override: accept spend rows in spend.d/*.tsv or refs/zn/state/spend:items/c0010/*.tsv (f0617)
			local files = readSpendFiles(wtDir, `{wtDir}/.trackers/z-nile/issues/c0010`, "c0010")
			t.expect(#files).toBe(1)
			local tsv = files[1]
			t.expect(
				has(
					tsv,
					"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured"
				)
			)
				.toBe(true)
			t.expect(has(tsv, "\tunit-suite\t0\t0\ttest\t")).toBe(true)
			t.expect(
				has(
					tsv,
					"\tprep claude unmeasured; grok unmeasured; agent unmeasured; kimi unmeasured\t2\t0\tprep\t\tclaude-opus-4-6\t"
				)
			).toBe(true)

			-- 7. Raft-level design-review spend shares across c0010 & c0011 with raftSubject prefix and same-model note
			local raftSpent = fixture.exec(wtDir, goBin, {
				"spend",
				"R0010",
				"--phase",
				"design-review",
				"--model",
				"claude-opus-4-6",
				"--note",
				"design-review-001",
			}, { env = cleanEnv({ HOME = fakeHome }) })
			t.expect(raftSpent.ok).toBe(true)
			t.expect(has(raftSpent.stdout, "c0010 design-review +0/-0 measured")).toBe(true)
			t.expect(has(raftSpent.stdout, "c0011 design-review +0/-0 measured")).toBe(true)
			-- c0636 override: accept raft-shared spend row in spend.d/*.tsv or refs/zn/state/spend (f0617)
			local c11Files = readSpendFiles(wtDir, `{wtDir}/.trackers/z-nile/issues/c0011`, "c0011")
			t.expect(#c11Files).toBe(1)
			t.expect(has(c11Files[1], "R0010 design-review-001")).toBe(true)
		end
	)
end)
