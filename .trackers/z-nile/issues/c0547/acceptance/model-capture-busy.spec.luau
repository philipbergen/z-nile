--!strict
-- c0547 AC2: Go model, capture, and busy pass unit tests and match legacy Luau byte-for-byte
-- via a payload-less native Go zn binary.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SELF_MODELS_TOML = table.concat({
	"[clis.claude]",
	'xlight = { model = "claude-haiku-5-5", effort = "low" }',
	'light = { model = "claude-sonnet-5-5", effort = "medium" }',
	'heavy = { model = "claude-opus-5-5", effort = "high" }',
	'ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }',
	"",
	"[clis.grok]",
	'light = { model = "grok-4.7", effort = "high" }',
	"",
	"[activities.idea]",
	"max_tokens = 500000",
	'all = "xlight"',
	"",
	"[activities.idea-challenge]",
	"max_tokens = 500000",
	'all = "light"',
	"",
	"[activities.design]",
	"max_tokens = 3000000",
	'easy = "xlight"',
	'normal = "heavy"',
	'risky = "heavy"',
	"",
	"[activities.design-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.raft]",
	"max_tokens = 3000000",
	'easy = "xlight"',
	'normal = "light"',
	'risky = "heavy"',
	"",
	"[activities.raft-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.code]",
	"max_tokens = 12000000",
	'easy = "xlight"',
	'normal = "light"',
	'risky = "heavy"',
	"",
	"[activities.final-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.approve]",
	"max_tokens = 3000000",
	'all = "heavy"',
	"",
}, "\n")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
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

local function compareBoth(dir: string, goBin: string, args: { string }, extraEnv: { [string]: string }?)
	local luauEnv: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_GO_BIN = "",
		ZN_CLI = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
	}
	local nativeEnv: { [string]: string } = {
		ZN_LIVE = "off",
		ZN_CLI = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
	}
	if extraEnv then
		for k, v in extraEnv do
			luauEnv[k] = v
			nativeEnv[k] = v
		end
	end
	local luauRes = fixture.exec(dir, "./zn", args, { env = luauEnv })
	local goRes = fixture.exec(dir, goBin, args, { env = nativeEnv })
	t.expect(goRes.code).toBe(luauRes.code)
	t.expect(goRes.stdout).toBe(luauRes.stdout)
	t.expect(goRes.stderr).toBe(luauRes.stderr)
	return goRes
end

return t.spec("c0547 AC2 Go model, capture, and busy unit tests and native parity", function(it)
	it(
		"Go model, capture, and busy pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			for _, pkg in
				{
					"z-nile/go/internal/cmd/model",
					"z-nile/go/internal/cmd/capture",
					"z-nile/go/internal/cmd/busy",
				}
			do
				t.expect(fs.isDir(`{top}/{pkg}`)).toBe(true)
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0547-model-capture-busy`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)
			local env = goEnv(base)

			-- 1. Package unit tests pass
			local testRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"./internal/cmd/model",
				"./internal/cmd/capture",
				"./internal/cmd/busy",
			}, { cwd = godir, env = env })
			if not testRes.ok then
				error(`go test failed ({testRes.code}):\n{testRes.stdout}\n{testRes.stderr}`, 2)
			end
			t.expect(string.find(testRes.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			-- 2. Build payload-less Go zn binary
			local goBin = `{base}/zn-native`
			local buildRes = process.exec(
				"go",
				{ "build", "-buildvcs=false", "-o", goBin, "./cmd/zn" },
				{ cwd = godir, env = env }
			)
			if not buildRes.ok then
				error(`go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`, 2)
			end

			-- 3. Seed repo with bare origin remote and self-contained .models.toml
			local origin = `{base}/origin.git`
			local repo = `{base}/repo`
			process.exec("git", { "init", "-q", "--bare", origin })
			fs.writeDir(repo)
			copyTooling(top, repo)
			process.exec("git", { "init", "-q", "-b", "main", repo })
			fixture.git(repo, { "config", "user.name", "c0547-ac2" })
			fixture.git(repo, { "config", "user.email", "c0547-ac2@example.invalid" })
			fixture.git(repo, { "remote", "add", "origin", origin })
			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeDir(`{repo}/.trackers`)
			fs.writeFile(`{repo}/.trackers/next`, "issue 12 a-b-c\nraft 2 d-e-f\n")
			fs.writeFile(`{repo}/.models.toml`, SELF_MODELS_TOML)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "seed" })

			-- Add c0010 via tracker: new, then edit it; add c0011 without tracker: new (first-add fallback)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0010`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0010/c0010.md`,
				"---\nid: c0010\ntype: chore\ntitle: Cap test\nslug: cap-test\nraft:\ndepends_on: []\nemergent: false\nrisk: risky\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0010: Cap test\n\n## Problem\nOriginal captured text.\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "tracker: new c0010 cap-test" })
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0010/c0010.md`,
				"---\nid: c0010\ntype: chore\ntitle: Cap test\nslug: cap-test\nraft:\ndepends_on: []\nemergent: false\nrisk: risky\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0010: Cap test\n\n## Problem\nEdited later text.\n"
			)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0011`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/issues/c0011/c0011.md`,
				"---\nid: c0011\ntype: chore\ntitle: First add\nslug: first-add\nraft:\ndepends_on: []\nemergent: false\nrisk: normal\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0011: First add\n\n## Problem\nAdded without capture subject.\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "edit c0010 and add c0011" })
			fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

			-- model: --can, activity --for, undeliverable CLI (exit 1), usage error (exit 2), missing CLI (exit 2)
			local mCan = compareBoth(repo, goBin, { "model", "--can", "--cli", "claude" })
			t.expect(mCan.code).toBe(0)
			local mFor = compareBoth(repo, goBin, { "model", "design", "--for", "c0010", "--cli", "claude" })
			t.expect(mFor.code).toBe(0)
			t.expect(string.find(mFor.stdout, "level=risky", 1, true) ~= nil).toBe(true)
			local mUndel =
				compareBoth(repo, goBin, { "model", "design-review", "--risk", "risky", "--cli", "grok" })
			t.expect(mUndel.code).toBe(1)
			local mBad =
				compareBoth(repo, goBin, { "model", "--risk", "easy", "--for", "c0010", "--cli", "claude" })
			t.expect(mBad.code).toBe(2)
			local mNoCli = compareBoth(repo, goBin, { "model", "design" })
			t.expect(mNoCli.code).toBe(2)

			-- capture: valid capture (original text, not edited), first-add fallback, bad id, missing id
			local capOk = compareBoth(repo, goBin, { "capture", "c0010" })
			t.expect(capOk.code).toBe(0)
			t.expect(string.find(capOk.stdout, "Original captured text.", 1, true) ~= nil).toBe(true)
			t.expect(string.find(capOk.stdout, "Edited later text.", 1, true) == nil).toBe(true)
			local capFirst = compareBoth(repo, goBin, { "capture", "c0011" })
			t.expect(capFirst.code).toBe(0)
			t.expect(string.find(capFirst.stdout, "(no capture commit: first add)", 1, true) ~= nil)
				.toBe(true)
			local capBad = compareBoth(repo, goBin, { "capture", "notanid" })
			t.expect(capBad.code).toBe(1)
			local capMiss = compareBoth(repo, goBin, { "capture", "c9999" })
			t.expect(capMiss.code).toBe(1)

			-- busy: clean, dirty branch touching .trackers/z-nile, active raft on origin/main
			local busyClean = compareBoth(repo, goBin, { "busy" })
			t.expect(busyClean.code).toBe(0)
			fixture.git(repo, { "checkout", "-q", "-b", "other-branch" })
			fs.writeFile(`{repo}/.trackers/z-nile/issues/c0010/note.txt`, "touch\n")
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "touch tracker" })
			fixture.git(repo, { "checkout", "-q", "main" })
			local busyDirty = compareBoth(repo, goBin, { "busy" })
			t.expect(busyDirty.code).toBe(1)
			t.expect(string.find(busyDirty.stdout, "branch other-branch changes", 1, true) ~= nil).toBe(true)
			fixture.git(repo, { "branch", "-D", "other-branch" })
			fs.writeDir(`{repo}/.trackers/z-nile/rafts/active/R0001`)
			fs.writeFile(
				`{repo}/.trackers/z-nile/rafts/active/R0001/R0001.md`,
				"---\nid: R0001\ntype: chore\ntitle: Active raft\nslug: active-raft\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# R0001\n"
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-q", "-m", "active raft" })
			fixture.git(repo, { "push", "-q", "origin", "main" })
			local busyRaft = compareBoth(repo, goBin, { "busy" })
			t.expect(busyRaft.code).toBe(1)
			t.expect(string.find(busyRaft.stdout, "R0001", 1, true) ~= nil).toBe(true)
		end
	)
end)
