--!strict
-- c0552 AC1: Go internal/cmd/provenance and internal/cmd/who pass unit tests and payload-less
-- native Go black-box checks (refusals, origin/main CAS publishing + merge, git+record+spend who merge).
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
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDE_EFFORT = "",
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

return t.spec("c0552 AC1: Go provenance and who commands", function(it)
	it(
		"z-nile/go/internal/cmd/provenance and z-nile/go/internal/cmd/who pass Go unit tests and payload-less native Go checks for provenance record publishing/refusals and who git+record+spend merging",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0552-provenance-who`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Package unit tests must exist and pass
			local ut = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/provenance", "./internal/cmd/who" },
				{ cwd = goDir, env = env }
			)
			t.expect(ut.ok).toBe(true)

			-- 2. Build payload-less native Go binary
			local goBin = `{base}/zn-go`
			local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(build.ok).toBe(true)

			-- 3. Seed bare origin, main clone, and linked worktree
			local origin = `{base}/origin.git`
			local mainDir = `{base}/main`
			local wtDir = `{base}/wt`
			process.exec("git", { "init", "--bare", "-q", "-b", "main", origin })
			process.exec("git", { "init", "-q", "-b", "main", mainDir })
			fixture.git(mainDir, { "config", "user.name", "Ann" })
			fixture.git(mainDir, { "config", "user.email", "ann@example.invalid" })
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
				issueDoc("c0010", "", "new-a-b-c")
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/active/c0020`)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/active/c0020/c0020.md`,
				issueDoc("c0020", "R0010", "active-a-b-c")
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/done/c0030`)
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/done/c0030/c0030.md`,
				issueDoc("c0030", "R0010", "done-a-b-c")
			)
			fixture.exec(mainDir, "git", { "add", "-A" }, {
				env = cleanEnv({
					GIT_AUTHOR_NAME = "Ann",
					GIT_AUTHOR_EMAIL = "ann@example.invalid",
					GIT_COMMITTER_NAME = "Ann",
					GIT_COMMITTER_EMAIL = "ann@example.invalid",
					GIT_AUTHOR_DATE = "2026-10-01T09:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-01T09:00:00Z",
				}),
			})
			fixture.exec(mainDir, "git", { "commit", "-qm", "tracker: new c0010 c0020 c0030 seed" }, {
				env = cleanEnv({
					GIT_AUTHOR_NAME = "Ann",
					GIT_AUTHOR_EMAIL = "ann@example.invalid",
					GIT_COMMITTER_NAME = "Ann",
					GIT_COMMITTER_EMAIL = "ann@example.invalid",
					GIT_AUTHOR_DATE = "2026-10-01T09:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-01T09:00:00Z",
				}),
			})
			-- Advance c0010 status & raft, add spend.d row with deliver model, and push
			fs.writeFile(
				`{mainDir}/.trackers/z-nile/issues/c0010/c0010.md`,
				issueDoc("c0010", "R0010", "prepared-a-b-c")
			)
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues/c0010/spend.d`)
			fs.writeFile(`{mainDir}/.trackers/z-nile/issues/c0010/spend.d/host-00000001.tsv`, table.concat({
				"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured",
				"2026-10-02 10:00\tdeliver\t5\t1\tdeliver\t120\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai",
			}, "\n") .. "\n")
			fixture.exec(mainDir, "git", { "add", "-A" }, {
				env = cleanEnv({
					GIT_AUTHOR_NAME = "Bob",
					GIT_AUTHOR_EMAIL = "bob@example.invalid",
					GIT_COMMITTER_NAME = "Bob",
					GIT_COMMITTER_EMAIL = "bob@example.invalid",
					GIT_AUTHOR_DATE = "2026-10-02T10:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-02T10:00:00Z",
				}),
			})
			fixture.exec(mainDir, "git", {
				"commit",
				"-qm",
				"tracker: prep c0010\n\nCo-Authored-By: Claude Opus <noreply@anthropic.com>",
			}, {
				env = cleanEnv({
					GIT_AUTHOR_NAME = "Bob",
					GIT_AUTHOR_EMAIL = "bob@example.invalid",
					GIT_COMMITTER_NAME = "Bob",
					GIT_COMMITTER_EMAIL = "bob@example.invalid",
					GIT_AUTHOR_DATE = "2026-10-02T10:00:00Z",
					GIT_COMMITTER_DATE = "2026-10-02T10:00:00Z",
				}),
			})
			fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "work", wtDir, "origin/main" })

			-- 4. provenance record refusals
			local mainRef = fixture.exec(mainDir, goBin, { "provenance", "record", "c0010", "confirmed" }, {
				env = cleanEnv(),
			})
			t.expect(mainRef.ok).toBe(false)
			t.expect(has(mainRef.stderr, "worktree")).toBe(true)

			local badSub = fixture.exec(wtDir, goBin, { "provenance", "bogus" }, { env = cleanEnv() })
			t.expect(badSub.ok).toBe(false)
			t.expect(has(badSub.stderr, "usage: provenance record")).toBe(true)

			local offline = fixture.exec(wtDir, goBin, { "provenance", "record", "c0010", "confirmed" }, {
				env = cleanEnv({ PICKMAN_PUBLISH = "0" }),
			})
			t.expect(offline.ok).toBe(false)
			t.expect(has(offline.stderr, "origin remote")).toBe(true)

			local badEvt = fixture.exec(wtDir, goBin, { "provenance", "record", "c0010", "approved" }, {
				env = cleanEnv(),
			})
			t.expect(badEvt.ok).toBe(false)
			t.expect(has(badEvt.stderr, "record publishes unblocked, confirmed, ranked only")).toBe(true)

			local doneRef = fixture.exec(wtDir, goBin, { "provenance", "record", "c0030", "confirmed" }, {
				env = cleanEnv(),
			})
			t.expect(doneRef.ok).toBe(false)
			t.expect(has(doneRef.stderr, "is done")).toBe(true)

			local activeConfirmed = fixture.exec(
				wtDir,
				goBin,
				{ "provenance", "record", "c0020", "confirmed" },
				{
					env = cleanEnv(),
				}
			)
			t.expect(activeConfirmed.ok).toBe(false)
			t.expect(has(activeConfirmed.stderr, "only an unblocked row")).toBe(true)

			-- 5. provenance record publishes confirmed on backlog and unblocked on active
			local pubOk = fixture.exec(wtDir, goBin, {
				"provenance",
				"record",
				"c0010",
				"confirmed",
				"--actor",
				"human:Ann",
				"--detail",
				"note=ok",
			}, { env = cleanEnv() })
			t.expect(pubOk.ok).toBe(true)
			local recPath = `{wtDir}/.trackers/z-nile/issues/c0010/provenance.md`
			t.expect(fs.isFile(recPath)).toBe(true)
			local recText = fs.readFile(recPath)
			t.expect(has(recText, "| confirmed | human:Ann | note=ok |")).toBe(true)

			local pubAct = fixture.exec(
				wtDir,
				goBin,
				{ "provenance", "record", "c0020", "unblocked", "--actor", "human:Ann" },
				{ env = cleanEnv() }
			)
			t.expect(pubAct.ok).toBe(true)

			-- 6. who merges git history + provenance.md record, refuses unknown/malformed
			local whoUsage = fixture.exec(wtDir, goBin, { "who" }, { env = cleanEnv() })
			t.expect(whoUsage.ok).toBe(false)
			t.expect(has(whoUsage.stderr, "usage: who <id>")).toBe(true)

			local whoMissing = fixture.exec(wtDir, goBin, { "who", "c9999" }, { env = cleanEnv() })
			t.expect(whoMissing.ok).toBe(false)
			t.expect(has(whoMissing.stderr, "who: no such tracker item: c9999")).toBe(true)

			local whoOk = fixture.exec(wtDir, goBin, { "who", "c0010" }, { env = cleanEnv() })
			t.expect(whoOk.ok).toBe(true)
			t.expect(has(whoOk.stdout, "idea  human:Ann (from git)  (git)")).toBe(true)
			t.expect(has(whoOk.stdout, "status:prepared  agent:claude-opus effort unknown (from git)  (git)"))
				.toBe(true)
			t.expect(has(whoOk.stdout, "confirmed  human:Ann  note=ok  (record)")).toBe(true)

			-- Malformed provenance.md fails closed
			fs.writeFile(recPath, "not a provenance record\n")
			local whoBad = fixture.exec(wtDir, goBin, { "who", "c0010" }, { env = cleanEnv() })
			t.expect(whoBad.ok).toBe(false)
			t.expect(has(whoBad.stderr, "who:")).toBe(true)
		end
	)
end)
