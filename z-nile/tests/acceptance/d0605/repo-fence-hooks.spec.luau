--!strict
-- d0605 AC3: repo-fence.spec.luau probes git hook configuration inside its own fixture when jailed
-- so a developer's host .git/config does not break fence.spec.luau, while keeping ref-hook checks,
-- env hook checks, unjailed guard-hook checks, narrow ALLOWED rules, identity scans, and all guard cases active.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/d0605-repo-fence-hooks`
local REQ = "req" .. "uire"
local OWN_FIXTURE_REL = ".ca" .. "che/repo-fence-own"
local TARGET_CASE = "every git this run starts refuses ref updates in this repository"
local BANNED_CASE = "no spec, check.sh or script switches a guard off or points git elsewhere"
local IDENTITY_CASE = "every fixture commits as <name>@example.invalid"

local REQUIRED_CASES = {
	"this run is guarded for this checkout",
	"git finds no repository in .cache, nor in a folder below it that has none",
	TARGET_CASE,
	"on macOS this run can write nothing in the checkout outside .cache",
	"when jailed, a spec can't signal the run's top process",
	"specs have no GitHub credentials and push only into fixtures",
	BANNED_CASE,
	"every allow-list key names a file, or an unfinished item's spec where done will promote it",
	"every caller of the fence outside fence.sh takes its folders from pickman_fence_all",
	IDENTITY_CASE,
}

local function copyTree(dest: string, rels: { string })
	for _, rel in rels do
		local parent = string.match(`{dest}/{rel}`, "^(.*)/[^/]+$")
		if parent then
			fs.writeDir(parent)
		end
		local r = process.exec("cp", { "-R", `{TOP}/{rel}`, `{dest}/{rel}` })
		t.expect(r.ok).toBe(true)
	end
end

-- Builds a throwaway fixture checkout holding repo-fence.spec.luau, the test helpers folder, git-hooks,
-- and a tiny driver script that either runs one named case or prints all case names.
local function makeRepo(name: string): string
	local repo = `{BASE}/{name}`
	if fs.isDir(repo) then
		fs.removeDir(repo)
	end
	fs.writeDir(repo)
	copyTree(repo, {
		"z-nile/tests/tooling/repo-fence.spec.luau",
		-- the helpers folder, not each helper the spec requires (R0310 final-review-002 F1: its rules moved to
		-- tests/lib/fencerules.luau, and the next helper it requires needs no edit here)
		"z-nile/tests/lib",
		"z-nile/lib/git-hooks",
		"z-nile/.luaurc",
		".luaurc",
	})
	if fs.isFile(`{TOP}/.trackers/compaction.txt`) then
		copyTree(repo, { ".trackers/compaction.txt" })
	end
	t.expect(process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` }).ok).toBe(true)
	t.expect(process.exec("git", { "init", "-q", "-b", "main", repo }).ok).toBe(true)
	fixture.check(repo)
	fs.writeDir(`{repo}/z-nile/.cache`)
	local driver = table.concat({
		"--!strict",
		`local process = {REQ}("@lune/process")`,
		`local spec = {REQ}("./tests/tooling/repo-fence.spec")`,
		'local want = if process.args[1] == "--" then process.args[2] else process.args[1]',
		'if want == "--list" then',
		"	for _, c in spec.cases do",
		"		print(c.name)",
		"	end",
		"	return",
		"end",
		"for _, c in spec.cases do",
		"	if c.name == want then",
		"		c.fn()",
		"		return",
		"	end",
		"end",
		'error("target case not found: " .. tostring(want))',
	}, "\n") .. "\n"
	fs.writeFile(`{repo}/z-nile/drive.luau`, driver)
	return fixture.physical(repo) :: string
end

-- Builds a child env for `drive.luau` that keeps every outer fence GIT_CONFIG_* entry except
-- `core.hooksPath` (so Linux outer runs do not leak their non-jailed hooksPath into jailed cases),
-- optionally appends one `core.hooksPath` entry, and appends `{repo}/.git` to PICKMAN_FENCE_REAL_GIT.
local function childEnv(repo: string, jail: string, envHooksPath: string?): { [string]: string }
	local env: { [string]: string } = {}
	local kept: { { key: string, value: string } } = {}
	local count = tonumber(process.env.GIT_CONFIG_COUNT or "0") or 0
	for i = 0, count - 1 do
		local k = process.env[`GIT_CONFIG_KEY_{i}`]
		local v = process.env[`GIT_CONFIG_VALUE_{i}`] or ""
		if k and string.lower(k) ~= "core.hookspath" then
			table.insert(kept, { key = k, value = v })
		end
	end
	if envHooksPath ~= nil then
		table.insert(kept, { key = "core.hooksPath", value = envHooksPath })
	end
	for idx, entry in kept do
		env[`GIT_CONFIG_KEY_{idx - 1}`] = entry.key
		env[`GIT_CONFIG_VALUE_{idx - 1}`] = entry.value
	end
	env.GIT_CONFIG_COUNT = tostring(#kept)
	local outerReal = process.env.PICKMAN_FENCE_REAL_GIT or ""
	env.PICKMAN_FENCE_REAL_GIT = if outerReal ~= "" then `{outerReal}:{repo}/.git` else `{repo}/.git`
	env.PICKMAN_TEST_JAIL = jail
	return env
end

local function runNamedCase(repo: string, caseName: string, jail: string, envHooksPath: string?)
	fixture.check(repo)
	return process.exec("lune", { "run", "drive", "--", caseName }, {
		cwd = `{repo}/z-nile`,
		env = childEnv(repo, jail, envHooksPath),
	})
end

local function runCase(repo: string, jail: string, envHooksPath: string?)
	return runNamedCase(repo, TARGET_CASE, jail, envHooksPath)
end

-- Reads this spec's own source from its sequestered or promoted path in the real checkout.
local function thisSpecText(id: string): string
	local candidates = {
		`{TOP}/.trackers/z-nile/issues/{id}/acceptance/repo-fence-hooks.spec.luau`,
		`{TOP}/.trackers/z-nile/issues/active/{id}/acceptance/repo-fence-hooks.spec.luau`,
		`{TOP}/z-nile/tests/acceptance/{id}/repo-fence-hooks.spec.luau`,
	}
	for _, p in candidates do
		if fs.isFile(p) then
			return fs.readFile(p)
		end
	end
	error(`cannot locate repo-fence-hooks.spec.luau for {id}`)
end

return t.spec("d0605 repo-fence probes hooksPath inside its fixture when jailed", function(it)
	it("passes when jailed even if host checkout .git/config defines core.hooksPath", function()
		local repo = makeRepo("jailed-host-hooks")
		fixture.git(repo, { "config", "core.hooksPath", "/nonexistent/dev-hooks" })
		local r = runCase(repo, "sandbox-exec", nil)
		local ownExists = fs.isDir(`{repo}/z-nile/{OWN_FIXTURE_REL}`)
		fs.removeDir(repo)
		t.assert(r.ok, `expected pass when jailed with host core.hooksPath: {r.stderr}{r.stdout}`)
		t.expect(ownExists).toBe(false)
	end)

	it("still fails when jailed if GIT_CONFIG_* injects core.hooksPath into the run environment", function()
		local repo = makeRepo("jailed-env-hooks")
		local r = runCase(repo, "sandbox-exec", "/nonexistent/env-hooks")
		local ownExists = fs.isDir(`{repo}/z-nile/{OWN_FIXTURE_REL}`)
		fs.removeDir(repo)
		t.expect(r.ok).toBe(false)
		t.assert(
			string.find(r.stderr .. r.stdout, "/nonexistent/env-hooks", 1, true) ~= nil,
			`expected failure naming injected env hooksPath: {r.stderr}{r.stdout}`
		)
		t.expect(ownExists).toBe(false)
	end)

	it("still checks guard hooks outside the jail when host .git/config defines another hooksPath", function()
		local repo = makeRepo("unjailed-hooks")
		fixture.git(repo, { "config", "core.hooksPath", "/nonexistent/dev-hooks" })
		local passRun = runCase(repo, "none", `{repo}/z-nile/lib/git-hooks`)
		local passOwnExists = fs.isDir(`{repo}/z-nile/{OWN_FIXTURE_REL}`)
		local failRun = runCase(repo, "none", nil)
		local failOwnExists = fs.isDir(`{repo}/z-nile/{OWN_FIXTURE_REL}`)
		fs.removeDir(repo)
		t.assert(passRun.ok, `expected pass outside jail with guard hooks: {passRun.stderr}{passRun.stdout}`)
		t.expect(passOwnExists).toBe(false)
		t.expect(failRun.ok).toBe(false)
		t.assert(
			string.find(failRun.stderr .. failRun.stdout, "expected true, got false", 1, true) ~= nil,
			`expected unjailed guard-hook assertion failure: {failRun.stderr}{failRun.stdout}`
		)
		t.expect(failOwnExists).toBe(false)
	end)

	it("keeps reference-transaction checkout refusal and fixture acceptance active with cleanup", function()
		local repo = makeRepo("ref-hook-probes")
		local hook = `{repo}/z-nile/lib/git-hooks/reference-transaction`
		-- Hook that allows everything must fail the checkout refusal check and still clean up the fixture.
		fs.writeFile(hook, "#!/usr/bin/env sh\nexit 0\n")
		t.expect(process.exec("chmod", { "+x", hook }).ok).toBe(true)
		local allowAll = runCase(repo, "sandbox-exec", nil)
		local allowOwnExists = fs.isDir(`{repo}/z-nile/{OWN_FIXTURE_REL}`)
		-- Hook that refuses checkout (printing "refused") AND refuses the fixture must fail the own-ref check.
		fs.writeFile(hook, '#!/usr/bin/env sh\necho "refused" >&2\nexit 1\n')
		t.expect(process.exec("chmod", { "+x", hook }).ok).toBe(true)
		local refuseAll = runCase(repo, "sandbox-exec", nil)
		local refuseOwnExists = fs.isDir(`{repo}/z-nile/{OWN_FIXTURE_REL}`)
		fs.removeDir(repo)
		t.expect(allowAll.ok).toBe(false)
		t.assert(
			string.find(allowAll.stderr .. allowAll.stdout, "expected false, got true", 1, true) ~= nil,
			`expected checkout ref-hook refusal assertion failure: {allowAll.stderr}{allowAll.stdout}`
		)
		t.expect(allowOwnExists).toBe(false)
		t.expect(refuseAll.ok).toBe(false)
		t.assert(
			string.find(refuseAll.stderr .. refuseAll.stdout, "expected true, got false", 1, true) ~= nil,
			`expected fixture ref-hook acceptance assertion failure: {refuseAll.stderr}{refuseAll.stdout}`
		)
		t.expect(refuseOwnExists).toBe(false)
	end)

	it("enforces narrow ALLOWED, identity scan, all guard cases, and renamed.id for d0605", function()
		local id = renamed.id("d0605")
		local repo = makeRepo("allowed-and-cases")
		local promotedPath = `{repo}/z-nile/tests/acceptance/{id}/repo-fence-hooks.spec.luau`
		fs.writeDir(`{repo}/z-nile/tests/acceptance/{id}`)
		local selfText = thisSpecText(id)
		fs.writeFile(promotedPath, selfText)

		local listed = runNamedCase(repo, "--list", "sandbox-exec", nil)
		t.assert(listed.ok, `failed to list repo-fence cases: {listed.stderr}{listed.stdout}`)
		local names: { [string]: boolean } = {}
		local count = 0
		for line in string.gmatch(listed.stdout, "[^\n]+") do
			names[line] = true
			count += 1
		end
		t.expect(count >= #REQUIRED_CASES).toBe(true)
		for _, want in REQUIRED_CASES do
			t.assert(names[want] == true, `repo-fence.spec.luau missing guard case: {want}`)
		end

		-- Clean promoted copy passes both banned-name scan (via narrow ALLOWED) and identity scan.
		local bannedOk = runNamedCase(repo, BANNED_CASE, "sandbox-exec", nil)
		local identOk = runNamedCase(repo, IDENTITY_CASE, "sandbox-exec", nil)

		-- Adding an unallowed banned token fails banned-name scan (proving narrow ALLOWED, not EXEMPT).
		fs.writeFile(promotedPath, selfText .. "\n-- git push --no-" .. "verify\n")
		local bannedFail = runNamedCase(repo, BANNED_CASE, "sandbox-exec", nil)

		-- Adding a non-@example.invalid identity fails identity scan (proving not EXEMPT).
		fs.writeFile(promotedPath, selfText .. "\n-- git -c user.em" .. "ail=bad" .. "@" .. "example.com\n")
		local identFail = runNamedCase(repo, IDENTITY_CASE, "sandbox-exec", nil)

		-- Proves runtime renamed.id("d0605") keying under a synthetic compaction map (zz-test, Survive a compaction).
		fs.removeDir(`{repo}/z-nile/tests/acceptance/{id}`)
		local movedId = if id == "d9999" then "d9998" else "d9999"
		fs.writeDir(`{repo}/.trackers`)
		fs.writeFile(`{repo}/.trackers/compaction.txt`, `# compact\nd0605 {movedId}\n`)
		fs.writeDir(`{repo}/z-nile/tests/acceptance/{movedId}`)
		fs.writeFile(`{repo}/z-nile/tests/acceptance/{movedId}/repo-fence-hooks.spec.luau`, selfText)
		local compactedOk = runNamedCase(repo, BANNED_CASE, "sandbox-exec", nil)

		fs.removeDir(repo)
		t.assert(
			bannedOk.ok,
			`expected clean promoted spec to pass banned-name scan: {bannedOk.stderr}{bannedOk.stdout}`
		)
		t.assert(
			identOk.ok,
			`expected clean promoted spec to pass identity scan: {identOk.stderr}{identOk.stdout}`
		)
		t.expect(bannedFail.ok).toBe(false)
		t.expect(identFail.ok).toBe(false)
		t.assert(
			compactedOk.ok,
			`expected compacted promoted spec ({movedId}) to pass banned-name scan via renamed.id("d0605"): {compactedOk.stderr}{compactedOk.stdout}`
		)

		-- the fence's rules must register d0605 through renamed.id("d0605"), never a hardcoded id path; they live in
		-- tests/lib/fencerules.luau, which repo-fence.spec.luau reads, since R0310 (final-review-002 F1)
		local repoFenceSrc = fs.readFile(`{TOP}/z-nile/tests/lib/fencerules.luau`)
		t.assert(
			string.find(repoFenceSrc, 'renamed.id("d0605")', 1, true) ~= nil,
			'tests/lib/fencerules.luau must key d0605 ALLOWED via renamed.id("d0605")'
		)
		t.expect(
			(
				string.find(
					repoFenceSrc,
					"z-nile/tests/" .. "acceptance/" .. id .. "/repo-fence-hooks.spec.luau",
					1,
					true
				)
			)
		).toBe(nil)
	end)
end)
