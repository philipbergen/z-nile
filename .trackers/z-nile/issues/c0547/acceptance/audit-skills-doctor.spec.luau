--!strict
-- c0547 AC1: Go guardutil, audit, skills (--check and write modes), and doctor (default, --parity, --models)
-- pass unit tests and match legacy Luau byte-for-byte via a payload-less native Go zn binary.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SELF_MODELS_TOML = table.concat({
	"[clis.agy]",
	'xlight = { model = "gemini-4-hydrogen-medium" }',
	'light = { model = "gemini-4-hydrogen-high" }',
	'heavy = { model = "gemini-4-neon-high" }',
	'ultra = { model = "gemini-4-carbon-high" }',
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
	"[activities.idea]",
	"max_tokens = 500000",
	'all = "xlight"',
	"",
	"[activities.idea-challenge]",
	"max_tokens = 500000",
	'all = "light"',
	"",
	"[activities.approve]",
	"max_tokens = 3000000",
	'all = "heavy"',
	"",
}, "\n")

local MODELS_COMPAT_GO = [==[
package guardutil_test

import (
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
)

func TestC0547ModelsReaderCompatibility(t *testing.T) {
	c0546Sample := "[catalog]\nxlight = [\n  { model = 'claude-haiku-5-5', context = 1_000_000, effort = \"low\" },\n]\n[clis.agy.review]\nlight = { model = \"gemini-4-neon-medium\" }\n[rounds]\nidea = 4\n[rounds.design]\neasy = 3\nnormal = 5\n[rounds.code]\nrisky = 7\n"

	leaves, err := query.ParseModelsRounds(c0546Sample, ".models.toml")
	if err != nil || leaves["idea"] != 4 || leaves["design.easy"] != 3 || leaves["design.normal"] != 5 || leaves["code.risky"] != 7 {
		t.Fatalf("query.ParseModelsRounds(c0546Sample) = (%v, %v)", leaves, err)
	}

	if _, err := guardutil.Parse(c0546Sample, ".models.toml"); err == nil || !strings.Contains(err.Error(), "is not a field (id, family, context)") {
		t.Fatalf("guardutil.Parse(c0546Sample) = %v, want field error (id, family, context)", err)
	}

	read := func(rel string) (string, bool) { return "", false }
	present := func(rel string) bool { return rel == ".models.toml" }
	if _, err := guardutil.WalkAt(".", read, present); err == nil || !strings.Contains(err.Error(), "is not committed: only a .models.toml on main counts") {
		t.Fatalf("guardutil.WalkAt uncommitted .models.toml = %v, want uncommitted refusal", err)
	}
}
]==]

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

local function initRepo(dir: string, identity: string)
	local r = process.exec("git", { "init", "-q", "-b", "main", dir })
	if not r.ok then
		error(`git init failed: {r.stderr}`, 2)
	end
	fixture.git(dir, { "config", "user.name", identity })
	fixture.git(dir, { "config", "user.email", `{identity}@example.invalid` })
end

local function seedBasicRepo(top: string, dir: string, identity: string)
	fs.writeDir(dir)
	copyTooling(top, dir)
	initRepo(dir, identity)
	fs.writeFile(
		`{dir}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeFile(`{dir}/.models.toml`, SELF_MODELS_TOML)
	fs.writeDir(`{dir}/.trackers/z-nile/issues/c0010`)
	fs.writeFile(`{dir}/.trackers/next`, "issue 11 alpha-beta-gamma\nraft 1 delta-echo-foxtrot\n")
	fs.writeFile(
		`{dir}/.trackers/z-nile/issues/c0010/c0010.md`,
		"---\nid: c0010\ntype: chore\ntitle: Sample\nslug: sample\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0010: Sample\n"
	)
	fs.writeDir(`{dir}/z-nile/skills/z-demo`)
	fs.writeFile(
		`{dir}/z-nile/skills/z-demo/SKILL.md`,
		"---\nname: z-demo\ndescription: Demo skill\n---\n\n# Demo\n"
	)
	fs.writeDir(`{dir}/.claude/skills`)
	process.exec("ln", { "-s", "../../z-nile/skills/z-demo", `{dir}/.claude/skills/z-demo` })
	fs.writeDir(`{dir}/.agents/agents`)
	fs.writeFile(`{dir}/.agents/skills.json`, '{\n  "entries": [\n    { "path": "z-nile/skills" }\n  ]\n}\n')
	fs.writeFile(
		`{dir}/.claude/settings.json`,
		'{"hooks":{"PreToolUse":[{"matcher":"Bash|Monitor","hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"Edit|Write|MultiEdit","hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh"}]}],"SessionEnd":[{"hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh"}]}]}}\n'
	)
	fs.writeFile(
		`{dir}/.agents/hooks.json`,
		'{"default":{"PreToolUse":[{"matcher":"run_command","hooks":[{"type":"command","command":"../scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file","hooks":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}]}],"PreInvocation":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}],"Stop":[{"type":"command","command":"../scripts/hooks/session-end.sh"}]}}\n'
	)
	fs.writeFile(
		`{dir}/.agents/agents/verifier.md`,
		"---\nname: verifier\ndescription: Read-only verifier\nsubagent: true\nmainAgent: false\ncommandExecutionPolicy: sandbox\ntools:\n  - read_file\n  - run_command\n---\n\n# Verifier\n"
	)
	fs.writeDir(`{dir}/scripts/hooks`)
	for _, script in { "pre-bash.sh", "post-edit.sh", "session-end.sh" } do
		local p = `{dir}/scripts/hooks/{script}`
		fs.writeFile(p, "#!/usr/bin/env bash\nexit 0\n")
		process.exec("chmod", { "+x", p })
	end
	fixture.git(dir, { "add", "-A" })
	fixture.git(dir, { "commit", "-q", "-m", "seed" })
end

local function compareBoth(dir: string, goBin: string, args: { string }, extraEnv: { [string]: string }?)
	local luauEnv: { [string]: string } = { ZN_LIVE = "off", ZN_GO_BIN = "" }
	local nativeEnv: { [string]: string } = { ZN_LIVE = "off" }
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

return t.spec("c0547 AC1 Go audit, skills, and doctor unit tests and native parity", function(it)
	it(
		"Go audit, skills (check and write modes), and doctor (default, parity, models) pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			for _, pkg in
				{
					"z-nile/go/internal/cmd/guardutil",
					"z-nile/go/internal/cmd/audit",
					"z-nile/go/internal/cmd/skills",
					"z-nile/go/internal/cmd/doctor",
				}
			do
				t.expect(fs.isDir(`{top}/{pkg}`)).toBe(true)
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/c0547-audit-skills-doctor`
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
				"./internal/cmd/guardutil",
				"./internal/cmd/audit",
				"./internal/cmd/skills",
				"./internal/cmd/doctor",
			}, { cwd = godir, env = env })
			if not testRes.ok then
				error(`go test failed ({testRes.code}):\n{testRes.stdout}\n{testRes.stderr}`, 2)
			end
			t.expect(string.find(testRes.stdout, "--- PASS: Test", 1, true) ~= nil).toBe(true)

			-- 1b. Sequestered compatibility & fail-closed .models.toml check (c0546 Overrides: none + models.luau parity)
			fs.writeFile(`{godir}/internal/cmd/guardutil/c0547_models_compat_test.go`, MODELS_COMPAT_GO)
			local compatRes = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0547ModelsReaderCompatibility$",
				"./internal/cmd/guardutil",
			}, { cwd = godir, env = env })
			if not compatRes.ok then
				error(
					`models compat check failed ({compatRes.code}):\n{compatRes.stdout}\n{compatRes.stderr}`,
					2
				)
			end
			t.expect(
				string.find(compatRes.stdout, "--- PASS: TestC0547ModelsReaderCompatibility ", 1, true) ~= nil
			)
				.toBe(true)

			-- 2. Build payload-less Go zn binary (proves zero Lune/embedded-payload fallback)
			local goBin = `{base}/zn-native`
			local buildRes = process.exec(
				"go",
				{ "build", "-buildvcs=false", "-o", goBin, "./cmd/zn" },
				{ cwd = godir, env = env }
			)
			if not buildRes.ok then
				error(`go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`, 2)
			end

			-- 3. Parity checks on a git-initialized fixture
			local repo = `{base}/repo`
			seedBasicRepo(top, repo, "c0547-ac1")

			-- audit clean + broken ticket + ZN_ABSOLUTE_PATHS=1
			local audOk = compareBoth(repo, goBin, { "audit" })
			t.expect(audOk.code).toBe(0)
			fs.writeDir(`{repo}/.trackers/z-nile/issues/c0011`)
			fs.writeFile(`{repo}/.trackers/z-nile/issues/c0011/c0011.md`, "---\nid: c0011\n---\n")
			local audErr = compareBoth(repo, goBin, { "audit" })
			t.expect(audErr.code).toBe(1)
			t.expect(string.find(audErr.stdout, "no-slug", 1, true) ~= nil).toBe(true)
			local audAbs = compareBoth(repo, goBin, { "audit" }, { ZN_ABSOLUTE_PATHS = "1" })
			t.expect(audAbs.code).toBe(1)
			t.expect(string.find(audAbs.stdout, `{repo}/.trackers/z-nile/issues/c0011`, 1, true) ~= nil)
				.toBe(true)
			fs.removeDir(`{repo}/.trackers/z-nile/issues/c0011`)

			-- skills --check (clean, unknown flag)
			local skOk = compareBoth(repo, goBin, { "skills", "--check" })
			t.expect(skOk.code).toBe(0)
			local skBadFlag = compareBoth(repo, goBin, { "skills", "--bogus" })
			t.expect(skBadFlag.code).toBe(1)

			-- skills write mode parity on twin repos (creating .claude/skills link and .agents/skills.json + idempotency + non-symlink refusal)
			local repoL = `{base}/skills-luau`
			local repoG = `{base}/skills-go`
			seedBasicRepo(top, repoL, "c0547-ac1-l")
			seedBasicRepo(top, repoG, "c0547-ac1-g")
			for _, d in { repoL, repoG } do
				process.exec("rm", { "-f", `{d}/.claude/skills/z-demo` })
				fs.removeFile(`{d}/.agents/skills.json`)
			end
			local wL = fixture.exec(
				repoL,
				"./zn",
				{ "skills" },
				{ env = { ZN_LIVE = "off", ZN_GO_BIN = "" } }
			)
			local wG = fixture.exec(repoG, goBin, { "skills" }, { env = { ZN_LIVE = "off" } })
			t.expect(wG.code).toBe(0)
			t.expect(wG.code).toBe(wL.code)
			t.expect(wG.stdout).toBe(wL.stdout)
			t.expect(wG.stderr).toBe(wL.stderr)
			t.expect(fs.readFile(`{repoG}/.agents/skills.json`))
				.toBe(fs.readFile(`{repoL}/.agents/skills.json`))
			local rlL = process.exec("readlink", { `{repoL}/.claude/skills/z-demo` })
			local rlG = process.exec("readlink", { `{repoG}/.claude/skills/z-demo` })
			t.expect(trim(rlG.stdout)).toBe("../../z-nile/skills/z-demo")
			t.expect(trim(rlG.stdout)).toBe(trim(rlL.stdout))
			-- Idempotent second run writes nothing
			local wL2 = fixture.exec(
				repoL,
				"./zn",
				{ "skills" },
				{ env = { ZN_LIVE = "off", ZN_GO_BIN = "" } }
			)
			local wG2 = fixture.exec(repoG, goBin, { "skills" }, { env = { ZN_LIVE = "off" } })
			t.expect(wG2.code).toBe(0)
			t.expect(wG2.stdout).toBe(wL2.stdout)
			t.expect(wG2.stderr).toBe(wL2.stderr)
			-- Non-symlink entry refused before mutating
			process.exec("rm", { "-f", `{repoL}/.claude/skills/z-demo` })
			process.exec("rm", { "-f", `{repoG}/.claude/skills/z-demo` })
			fs.writeFile(`{repoL}/.claude/skills/z-demo`, "plain file\n")
			fs.writeFile(`{repoG}/.claude/skills/z-demo`, "plain file\n")
			local wBadL = fixture.exec(
				repoL,
				"./zn",
				{ "skills" },
				{ env = { ZN_LIVE = "off", ZN_GO_BIN = "" } }
			)
			local wBadG = fixture.exec(repoG, goBin, { "skills" }, { env = { ZN_LIVE = "off" } })
			t.expect(wBadG.code).toBe(1)
			t.expect(wBadG.code).toBe(wBadL.code)
			t.expect(wBadG.stdout).toBe(wBadL.stdout)
			t.expect(wBadG.stderr).toBe(wBadL.stderr)

			-- doctor --parity (pass, conflicting flags, fail on broken verifier)
			local docOk = compareBoth(repo, goBin, { "doctor", "--parity" })
			t.expect(docOk.code).toBe(0)
			local docBad = compareBoth(repo, goBin, { "doctor", "--parity", "--models" })
			t.expect(docBad.code).toBe(1)
			-- doctor --models (pass and missing-model fail with .cache/ fake agy CLI)
			local fakeBin = `{base}/fakebin`
			fs.writeDir(fakeBin)
			fs.writeFile(
				`{fakeBin}/agy`,
				"#!/usr/bin/env bash\nprintf 'gemini-4-hydrogen-medium\\tH med\\ngemini-4-hydrogen-high\\tH high\\ngemini-4-neon-high\\tN high\\ngemini-4-carbon-high\\tC high\\n'\n"
			)
			process.exec("chmod", { "+x", `{fakeBin}/agy` })
			local origPath = process.env.PATH or "/usr/bin:/bin"
			local docModOk = compareBoth(repo, goBin, { "doctor", "--models" }, {
				PATH = `{fakeBin}:{origPath}`,
			})
			t.expect(docModOk.code).toBe(0)
			fs.writeFile(
				`{fakeBin}/agy`,
				"#!/usr/bin/env bash\nprintf 'gemini-4-hydrogen-medium\\tH med\\n'\n"
			)
			local docModFail = compareBoth(repo, goBin, { "doctor", "--models" }, {
				PATH = `{fakeBin}:{origPath}`,
			})
			t.expect(docModFail.code).toBe(1)
			-- doctor --models check-run .cache/ physical-binary confinement guard (symlink escaping .cache/ refused before spawn)
			process.exec("rm", { "-f", `{fakeBin}/agy` })
			process.exec("ln", { "-s", "/usr/bin/true", `{fakeBin}/agy` })
			local docModEscape = compareBoth(repo, goBin, { "doctor", "--models" }, {
				PATH = `{fakeBin}:{origPath}`,
			})
			t.expect(docModEscape.code).toBe(1)
			t.expect(string.find(docModEscape.stdout, "FAIL models:live:agy", 1, true) ~= nil).toBe(true)
			t.expect(
				string.find(
					docModEscape.stdout,
					"inside a check run only a CLI under this checkout's .cache may start",
					1,
					true
				) ~= nil
			).toBe(true)
			process.exec("rm", { "-f", `{fakeBin}/agy` })
			-- doctor default mode parity
			compareBoth(repo, goBin, { "doctor" })

			fs.writeFile(`{repo}/.agents/agents/verifier.md`, "---\nname: wrong\n---\n")
			local docFail = compareBoth(repo, goBin, { "doctor", "--parity" })
			t.expect(docFail.code).toBe(1)
			t.expect(string.find(docFail.stdout, "FAIL parity:verifier", 1, true) ~= nil).toBe(true)
		end
	)
end)
