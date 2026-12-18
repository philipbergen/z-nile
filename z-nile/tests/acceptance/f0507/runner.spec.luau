--!strict
-- f0507 end-to-end runner acceptance spec: exercises z-nile/tests/run.luau caching across
-- working-tree edits, git index transitions, blast-radius/watch/inputs tiers, PICKMAN_RESULTS,
-- spec-durations.tsv, nested tests/run isolation, cross-worktree sharing, warm preflight guards,
-- fail-closed corrupt/symlink/oversized entries, single-miss crash isolation, ZN_SPEC_CACHE=off,
-- and documentation/registry/structural invariants.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local schedule = require("@tests/lib/schedule")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local REAL_HOME = string.gsub(process.env.HOME or "", "/+$", "")
local REQ = "req" .. "uire"
local DUR_FILE = "." .. "cache/" .. "spec-durations.tsv"
local MEASURE_FILE = "." .. "cache/" .. "measure.tsv"
local NESTED_BASE = `{HERE}/.cache/f0507-nested`

type ExecResult = { ok: boolean, code: number, stdout: string, stderr: string }
type CountOpts = {
	sleep: number?,
	extraComment: string?,
	extraCode: string?,
	fail: boolean?,
	noAssert: boolean?,
}

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function lastLine(s: string): string
	local last = ""
	for line in string.gmatch(s, "[^\n]+") do
		last = line
	end
	return last
end

local function physical(path: string): string
	local r = process.exec("sh", { "-c", 'cd "$1" && pwd -P', "_", path })
	t.assert(r.ok, `physical({path}) failed: {r.stderr}`)
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function makeTempDir(prefix: string): string
	local base = string.gsub(process.env.TMPDIR or "", "/+$", "")
	if base == "" then
		base = "/tmp"
	end
	local physBase = if fs.isDir(base) then physical(base) else "/tmp"
	if physBase == TOP or string.sub(physBase, 1, #TOP + 1) == TOP .. "/" then
		base = "/tmp"
	end
	local r = process.exec("mktemp", { "-d", `{base}/{prefix}.XXXXXX` })
	t.assert(r.ok, `mktemp failed: {r.stderr}`)
	local made = physical((string.gsub(r.stdout, "%s+$", "")))
	t.assert(made ~= TOP and string.sub(made, 1, #TOP + 1) ~= TOP .. "/", `temp dir inside TOP: {made}`)
	return made
end

local function writeAt(root: string, rel: string, text: string)
	local full = `{root}/{rel}`
	local parent = string.match(full, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(full, text)
end

local function copyTree(srcRoot: string, dstRoot: string, rel: string)
	local src = `{srcRoot}/{rel}`
	if not fs.isFile(src) and not fs.isDir(src) then
		return
	elseif fs.isDir(src) then
		for _, name in fs.readDir(src) do
			copyTree(srcRoot, dstRoot, `{rel}/{name}`)
		end
	else
		writeAt(dstRoot, rel, fs.readFile(src))
	end
end

-- Guarded git helper for fresh $TMPDIR fixture repos only: refuses redirect flags and verifies toplevel == physical(repo).
local function tmpGit(tmpBase: string, repo: string, args: { string }): string
	for _, a in args do
		t.assert(
			a ~= "-C"
				and a ~= "--git-dir"
				and a ~= "--work-tree"
				and string.sub(a, 1, 10) ~= "--git-dir="
				and string.sub(a, 1, 12) ~= "--work-tree=",
			`refusing redirecting git flag: {a}`
		)
	end
	local physRepo = physical(repo)
	t.assert(
		string.sub(physRepo, 1, #tmpBase + 1) == tmpBase .. "/"
			and (fs.isDir(`{physRepo}/.git`) or fs.isFile(`{physRepo}/.git`)),
		`refusing git outside tmp fixture: {physRepo}`
	)
	local topCheck = process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = physRepo })
	t.assert(
		topCheck.ok and (string.gsub(topCheck.stdout, "%s+$", "")) == physRepo,
		`git toplevel mismatch for {physRepo}: {topCheck.stdout}`
	)
	local r = process.exec("git", args, { cwd = physRepo })
	t.assert(r.ok, `git {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
	return r.stdout
end

local function commitTmp(tmpBase: string, repo: string, msg: string)
	tmpGit(tmpBase, repo, { "add", "-A" })
	tmpGit(tmpBase, repo, {
		"-c",
		"user.name=f0507",
		"-c",
		"user.email=f0507@example.invalid",
		"commit",
		"-qm",
		msg,
	})
end

-- Generates a spec that increments a counter file each time it executes, optionally sleeping briefly so duration > 0.
local function countingSpec(name: string, counterPath: string, opts: CountOpts?): string
	local o: CountOpts = opts or {}
	local lines = {
		"--!strict",
		`-- {o.extraComment or "counter spec"}`,
		`local fs = {REQ}("@lune/fs")`,
		`local task = {REQ}("@lune/task")`,
		`local t = {REQ}("@tests/lib/t")`,
		`return t.spec("{name}", function(it)`,
		`\tit("runs {name}", function()`,
		`\t\tlocal p = "{counterPath}"`,
		`\t\tlocal cur = if fs.isFile(p) then (tonumber(fs.readFile(p)) or 0) else 0`,
		`\t\tfs.writeFile(p, tostring(cur + 1))`,
	}
	if o.sleep and o.sleep > 0 then
		table.insert(lines, `\t\ttask.wait({o.sleep})`)
	end
	if o.extraCode then
		table.insert(lines, o.extraCode)
	end
	if o.fail then
		table.insert(lines, "\t\tt.expect(1).toBe(2)")
	elseif not o.noAssert then
		table.insert(lines, "\t\tt.expect(1).toBe(1)")
	end
	table.insert(lines, "\tend)")
	table.insert(lines, "end)")
	return table.concat(lines, "\n") .. "\n"
end

local function readCount(path: string): number
	if not fs.isFile(path) then
		return 0
	end
	return tonumber(fs.readFile(path)) or 0
end

local function listCacheFiles(fakeHome: string): { string }
	local dir = `{fakeHome}/.cache/zn/spec-pass`
	if not fs.isDir(dir) then
		return {}
	end
	local out: { string } = {}
	for _, name in fs.readDir(dir) do
		if string.sub(name, -5) == ".json" then
			table.insert(out, name)
		end
	end
	table.sort(out)
	return out
end

-- Builds a standalone $TMPDIR repo with a copied runner (its fence.enter line and preflightJail call stubbed only
-- because this spec runs inside the outer jail; preflightGuards runs live, and check.sh AC3 tests the unmodified runner).
local function buildEnv(tag: string): { tmp: string, repo: string, fakeHome: string, counters: string }
	local tmp = makeTempDir(`f0507-{tag}`)
	local repo = `{tmp}/repo`
	local fakeHome = `{tmp}/home`
	local counters = `{tmp}/counters`
	fs.writeDir(repo)
	fs.writeDir(fakeHome)
	fs.writeDir(counters)
	if fs.isDir(`{REAL_HOME}/.rokit`) then
		t.assert(process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{fakeHome}/.rokit` }).ok, "link .rokit")
	end
	for _, rel in
		{
			"z-nile/tests/run.luau",
			"z-nile/tests/lib",
			"z-nile/tests/vacuous-exempt.txt",
			"zn",
			"z-nile/lib",
			"z-nile/projects.toml",
			"z-nile/.luaurc",
			"pickman/tests/run.luau",
			"pickman/tests/lib/t.luau",
			"pickman/.luaurc",
			"portal/tests/run.luau",
			"portal/tests/lib/t.luau",
			"portal/.luaurc",
			".luaurc",
			"rokit.toml",
			".gitignore",
		}
	do
		copyTree(TOP, repo, rel)
	end
	-- c0524: the fixture's ./zn (the shim, which runs the outer runner's prebuilt Go zn) replaces the Luau engine files
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod the fixture's ./zn")
	if fs.isDir(`{repo}/z-nile/lib/git-hooks`) then
		process.exec("chmod", { "-R", "+x", `{repo}/z-nile/lib/git-hooks` })
	end
	local runPath = `{repo}/z-nile/tests/run.luau`
	local stripped, count = string.gsub(fs.readFile(runPath), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
	t.assert(count == 1, "expected exactly one fence.enter() line in z-nile/tests/run.luau")
	stripped = string.gsub(stripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
	fs.writeFile(runPath, stripped)

	writeAt(repo, ".models.toml", "[dispatch]\nstall_seconds = 120\n")
	writeAt(repo, ".github/workflows/deploy.yml", "name: deploy\n")
	writeAt(repo, ".trackers/compaction.txt", "# map\n")
	writeAt(repo, ".trackers/z-nile/issues/f0001/results.txt", "initial\n")
	writeAt(repo, ".trackers/z-nile/issues/f0001/spend.d/dev.tsv", "row1\n")
	writeAt(repo, ".trackers/z-nile/rafts/R0001/trace.md", "trace1\n")
	writeAt(repo, ".trackers/pickman/.gitkeep", "")
	writeAt(repo, ".trackers/portal/.gitkeep", "")
	writeAt(repo, "z-nile/skills/zz-test/SKILL.md", "---\nname: zz-test\ndescription: x\n---\n")
	writeAt(repo, "z-nile/skills/zz-test/lessons/sample.md", "---\ntitle: x\n---\n")
	writeAt(repo, "pickman/src/Sample.luau", "--!strict\nreturn { value = 1 }\n")
	writeAt(repo, "arcade/src/Shared.luau", "--!strict\nreturn { version = 1 }\n")
	writeAt(repo, "snake/src/Other.luau", "--!strict\nreturn { other = 1 }\n")
	writeAt(repo, "portal/default.project.json", '{"name":"portal"}\n')
	writeAt(repo, "z-nile/tests/vacuous-exempt.txt", "# fixture\nc9999\n")

	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	t.assert(init.ok, `git init failed: {init.stderr}`)
	commitTmp(tmp, repo, "seed")
	return { tmp = tmp, repo = repo, fakeHome = fakeHome, counters = counters }
end

local function runRunner(
	cwd: string,
	fakeHome: string,
	args: { string },
	extraEnv: { [string]: string }?
): ExecResult
	local argv = { "run", "tests/run", "--" }
	for _, a in args do
		table.insert(argv, a)
	end
	-- Default ZN_SPEC_CACHE and PICKMAN_RESULTS to empty so outer ZN_SPEC_CACHE=off or PICKMAN_RESULTS never leaks.
	local env: { [string]: string } = {
		HOME = fakeHome,
		ZN_MEASURED = "1",
		ZN_SPEC_CACHE = "",
		PICKMAN_RESULTS = "",
		PICKMAN_JOBS = "",
	}
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	local r = process.exec("lune", argv, { cwd = cwd, env = env })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

return t.spec("f0507 spec pass cache end-to-end", function(it)
	it(
		"AC1: working-tree edits, git add and rm --cached index transitions, untracked/deleted files, commit continuity, mode flags, outer ZN_MEASURED path, and tracker vs non-tracker/watch/inputs blast radius govern cache hits and misses",
		function()
			local e = buildEnv("ac1")
			local ok, err = pcall(function()
				local cUnit = `{e.counters}/unit`
				local cWatch = `{e.counters}/watch`
				local cStar = `{e.counters}/star`
				local cSeq = `{e.counters}/seq`
				local cRead = `{e.counters}/read`
				writeAt(e.repo, "pickman/tests/unit/sample.spec.luau", countingSpec("unit", cUnit))
				writeAt(e.repo, "pickman/tests/unit/watched.spec.luau", countingSpec("watched", cWatch))
				writeAt(e.repo, "pickman/tests/unit/watched.watch.txt", "portal/default.project.json\n")
				writeAt(e.repo, "z-nile/tests/tooling/star.spec.luau", countingSpec("star", cStar))
				writeAt(e.repo, "z-nile/tests/inputs.tsv", "tests/tooling/star.spec.luau\t*\n")
				writeAt(
					e.repo,
					".trackers/portal/issues/f0002/acceptance/seq.spec.luau",
					countingSpec("seq", cSeq)
				)
				writeAt(
					e.repo,
					"z-nile/tests/tooling/reads-tracker.spec.luau",
					countingSpec("read", cRead, { extraComment = "reads .trackers and skills/ and lessons/" })
				)
				commitTmp(e.tmp, e.repo, "add specs")

				local pickmanHome = `{e.repo}/pickman`
				local portalHome = `{e.repo}/portal`
				local znileHome = `{e.repo}/z-nile`

				-- Cold runs populate cache (count = 1 each)
				local r1 = runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" })
				t.expect(r1.ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(1)
				t.expect(has(r1.stdout, "spec-cache: 0 cached, 1 executed")).toBe(true)

				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/watched.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cWatch)).toBe(1)
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/tooling/star.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cStar)).toBe(1)
				t.expect(
					runRunner(
						portalHome,
						e.fakeHome,
						{ "../.trackers/portal/issues/f0002/acceptance/seq.spec.luau" }
					).ok
				).toBe(true)
				t.expect(readCount(cSeq)).toBe(1)
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/tooling/reads-tracker.spec.luau" }).ok)
					.toBe(true)
				t.expect(readCount(cRead)).toBe(1)

				-- Editing tracker-only metadata (trace.md, spend.d, results.txt) and skills/lessons:
				-- non-tracker pickman spec STILL hits; sequestered, tracker-reading, and inputs "*" specs MISS!
				writeAt(e.repo, ".trackers/z-nile/issues/f0001/results.txt", "updated\n")
				writeAt(e.repo, ".trackers/z-nile/issues/f0001/spend.d/dev.tsv", "row2\n")
				writeAt(e.repo, ".trackers/z-nile/rafts/R0001/trace.md", "trace2\n")
				writeAt(e.repo, "z-nile/skills/zz-test/lessons/sample.md", "---\ntitle: updated\n---\n")

				local rUnitHit = runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" })
				t.expect(rUnitHit.ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(1)
				t.expect(has(rUnitHit.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)

				t.expect(runRunner(znileHome, e.fakeHome, { "tests/tooling/star.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cStar)).toBe(2)
				t.expect(
					runRunner(
						portalHome,
						e.fakeHome,
						{ "../.trackers/portal/issues/f0002/acceptance/seq.spec.luau" }
					).ok
				).toBe(true)
				t.expect(readCount(cSeq)).toBe(2)
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/tooling/reads-tracker.spec.luau" }).ok)
					.toBe(true)
				t.expect(readCount(cRead)).toBe(2)

				-- Cross-home watch.txt dependency: editing portal/default.project.json busts watched.spec (count = 2)
				-- while leaving plain sample.spec cached (count = 1)!
				writeAt(e.repo, "portal/default.project.json", '{"name":"portal-v2"}\n')
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(1)
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/watched.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cWatch)).toBe(2)

				-- Editing .models.toml, .github/workflows/deploy.yml, or .trackers/compaction.txt invalidates project specs
				writeAt(e.repo, ".models.toml", "[dispatch]\nstall_seconds = 240\n")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(2)

				writeAt(e.repo, ".github/workflows/deploy.yml", "name: deploy-v2\n")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(3)

				-- Sequestered portal spec also invalidates on cross-home pickman/src edit
				writeAt(e.repo, "pickman/src/Sample.luau", "--!strict\nreturn { value = 2 }\n")
				t.expect(
					runRunner(
						portalHome,
						e.fakeHome,
						{ "../.trackers/portal/issues/f0002/acceptance/seq.spec.luau" }
					).ok
				).toBe(true)
				t.expect(readCount(cSeq)).toBe(3)

				-- Working-tree edit on tracked pickman/src/Sample.luau misses (count = 4), then committing preserves hit!
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(4)
				commitTmp(e.tmp, e.repo, "commit sample edit")
				local rCommitted = runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" })
				t.expect(rCommitted.ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(4)
				t.expect(has(rCommitted.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)

				-- Index transition: untracked file -> cache (count = 5), git add -> MUST MISS (count = 6),
				-- git commit -> MUST HIT (count = 6), git rm --cached -> MUST MISS (count = 7)!
				writeAt(e.repo, "arcade/src/Added.luau", "--!strict\nreturn 1\n")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(5)
				tmpGit(e.tmp, e.repo, { "add", "arcade/src/Added.luau" })
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(6)
				commitTmp(e.tmp, e.repo, "commit added")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(6)
				tmpGit(e.tmp, e.repo, { "rm", "-q", "--cached", "arcade/src/Added.luau" })
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(7)
				fs.removeFile(`{e.repo}/arcade/src/Added.luau`)
				commitTmp(e.tmp, e.repo, "cleanup added")

				-- Rename (git mv) coverage: cross-home git mv invalidates, intra-home git mv -> git commit preserves
				-- continuity, git mv + untracked replacement at origPath invalidates, staged symlink -> commit preserves continuity
				local moveHome = `{e.tmp}/home-move`
				fs.writeDir(moveHome)
				if fs.isDir(`{REAL_HOME}/.rokit`) then
					t.assert(
						process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{moveHome}/.rokit` }).ok,
						"link .rokit"
					)
				end
				writeAt(e.repo, "pickman/src/Moved.luau", "--!strict\nreturn 1\n")
				commitTmp(e.tmp, e.repo, "add Moved")
				t.expect(runRunner(pickmanHome, moveHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				local beforeMove = readCount(cUnit)
				tmpGit(e.tmp, e.repo, { "mv", "pickman/src/Moved.luau", "snake/src/Moved.luau" })
				t.expect(runRunner(pickmanHome, moveHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(beforeMove + 1)
				commitTmp(e.tmp, e.repo, "commit cross-home move")

				writeAt(e.repo, "pickman/src/Before.luau", "--!strict\nreturn 2\n")
				commitTmp(e.tmp, e.repo, "add Before")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				local beforeIntra = readCount(cUnit)
				tmpGit(e.tmp, e.repo, { "mv", "pickman/src/Before.luau", "pickman/src/After.luau" })
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(beforeIntra + 1)
				commitTmp(e.tmp, e.repo, "commit intra-home move")
				local rAfterCommit = runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" })
				t.expect(rAfterCommit.ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(beforeIntra + 1)
				t.expect(has(rAfterCommit.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)

				-- git mv + replacement untracked file at origPath must invalidate cleanly (two-pass status overlay)
				tmpGit(e.tmp, e.repo, { "mv", "pickman/src/After.luau", "pickman/src/After2.luau" })
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				local beforeReplace = readCount(cUnit)
				writeAt(e.repo, "pickman/src/After.luau", "--!strict\nreturn 99\n")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(beforeReplace + 1)
				commitTmp(e.tmp, e.repo, "commit move plus replacement")

				-- Staged symlink -> git commit preserves commit continuity (git blob framing on readlink target)
				t.assert(
					process.exec("ln", { "-s", "Sample.luau", `{e.repo}/pickman/src/SampleLink.luau` }).ok,
					"create staged symlink"
				)
				tmpGit(e.tmp, e.repo, { "add", "pickman/src/SampleLink.luau" })
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				local beforeSymCommit = readCount(cUnit)
				commitTmp(e.tmp, e.repo, "commit symlink")
				local rSymHit = runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" })
				t.expect(rSymHit.ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(beforeSymCommit)
				t.expect(has(rSymHit.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)

				-- Malformed inputs.tsv fails closed (runs uncached rather than caching under "project")
				writeAt(e.repo, "z-nile/tests/inputs.tsv", "tests/tooling/star.spec.luau  *\n")
				local beforeBadIn = readCount(cStar)
				local rBadIn1 = runRunner(znileHome, e.fakeHome, { "tests/tooling/star.spec.luau" })
				local rBadIn2 = runRunner(znileHome, e.fakeHome, { "tests/tooling/star.spec.luau" })
				t.expect(rBadIn1.ok and rBadIn2.ok).toBe(true)
				t.expect(readCount(cStar)).toBe(beforeBadIn + 2)
				t.expect(has(rBadIn1.stdout .. rBadIn2.stdout, "spec-cache:")).toBe(false)
				writeAt(e.repo, "z-nile/tests/inputs.tsv", "tests/tooling/star.spec.luau\t*\n")

				-- Partial runner copy without ./zn, z-nile/projects.toml or the rest of z-nile/lib loads and runs cleanly
				local partialRoot = `{e.tmp}/partial`
				fs.writeDir(partialRoot)
				for _, rel in
					{
						"z-nile/tests/run.luau",
						"z-nile/tests/lib",
						"z-nile/tests/vacuous-exempt.txt",
						"z-nile/lib/fence.sh",
						"z-nile/.luaurc",
						".luaurc",
						"rokit.toml",
					}
				do
					copyTree(TOP, partialRoot, rel)
				end
				local pRun = `{partialRoot}/z-nile/tests/run.luau`
				local pStripped = string.gsub(fs.readFile(pRun), REQ .. '%("%./lib/fence"%)%.enter%(%)\n', "")
				pStripped = string.gsub(pStripped, "fenceLib%.preflightJail%([^%)]*%)", '"outer-jail-test"')
				fs.writeFile(pRun, pStripped)
				writeAt(partialRoot, ".trackers/z-nile/.gitkeep", "")
				local cPart = `{e.counters}/partial`
				writeAt(partialRoot, "z-nile/tests/p.spec.luau", countingSpec("partial", cPart))
				local rPartial = runRunner(`{partialRoot}/z-nile`, e.fakeHome, { "tests/p.spec.luau" })
				t.expect(rPartial.ok).toBe(true)
				t.expect(readCount(cPart)).toBe(1)

				-- Editing unrelated game home (snake/) or .cache/ leaves pickman spec cached
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				local stableCount = readCount(cUnit)
				writeAt(e.repo, "snake/src/Other.luau", "--!strict\nreturn { other = 2 }\n")
				writeAt(e.repo, "pickman/." .. "cache/f0507-scratch.txt", "ignored\n")
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(stableCount)

				-- Mode flag (--require-assertions) misses cache
				t.expect(
					runRunner(
						pickmanHome,
						e.fakeHome,
						{ "--require-assertions", "tests/unit/sample.spec.luau" }
					).ok
				).toBe(true)
				t.expect(readCount(cUnit)).toBe(stableCount + 1)

				-- Outer ZN_MEASURED ~= "1" wrapper still runs on warm hits (records measure.tsv and strips ZN_VACUOUS_PARENT)
				local measurePath = `{e.repo}/{MEASURE_FILE}`
				if fs.isFile(measurePath) then
					fs.removeFile(measurePath)
				end
				local rOuter = runRunner(pickmanHome, e.fakeHome, { "tests/unit/sample.spec.luau" }, {
					ZN_MEASURED = "",
					ZN_GATE_QUEUE = "off",
					ZN_VACUOUS_PARENT = "c9999",
				})
				t.expect(rOuter.ok).toBe(true)
				t.expect(readCount(cUnit)).toBe(stableCount + 1)
				t.expect(has(rOuter.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)
				t.expect(has(rOuter.stdout .. rOuter.stderr, "started by exempt")).toBe(false)
				t.expect(fs.isFile(measurePath)).toBe(true)
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"AC2: cache hits skip worker execution, emit PASS, populate PICKMAN_RESULTS and specs --out, preserve spec-durations.tsv on multi-file runs only, keep nested tests/run unpolluted, handle partial hits and duplicates, and print spec-cache summary",
		function()
			local e = buildEnv("ac2")
			local ok, err = pcall(function()
				local cA = `{e.counters}/a`
				local cB = `{e.counters}/b`
				local cInner = `{e.counters}/inner`
				writeAt(e.repo, "z-nile/tests/a.spec.luau", countingSpec("a", cA, { sleep = 0.12 }))
				writeAt(e.repo, "z-nile/tests/b.spec.luau", countingSpec("b", cB, { sleep = 0.12 }))
				writeAt(e.repo, "pickman/tests/unit/inner.spec.luau", countingSpec("inner", cInner))
				local nestedCode = table.concat({
					`\t\tlocal process = {REQ}("@lune/process")`,
					`\t\tlocal r = process.exec("lune", \{ "run", "tests/run", "--", "--jobs", "2", "tests/unit/inner.spec.luau", "tests/unit/inner.spec.luau" \}, \{ cwd = "{e.repo}/pickman" \})`,
					`\t\tt.assert(r.ok, "nested runner failed: " .. r.stdout .. r.stderr)`,
					`\t\tt.assert(string.find(r.stdout, "slowest:", 1, true) ~= nil, "nested missing slowest: " .. r.stdout)`,
					`\t\tt.assert(string.find(r.stdout, "spec-cache:", 1, true) ~= nil, "nested missing spec-cache: " .. r.stdout)`,
					`\t\tt.assert(string.find(r.stdout, "2 passed, 0 failed, 2 spec files", 1, true) ~= nil, "nested missing summary: " .. r.stdout)`,
				}, "\n")
				writeAt(
					e.repo,
					"z-nile/tests/spawns-nested.spec.luau",
					countingSpec("spawns-nested", `{e.counters}/outer`, { extraCode = nestedCode })
				)
				commitTmp(e.tmp, e.repo, "add ac2 specs")

				local znileHome = `{e.repo}/z-nile`
				local resCold = `{znileHome}/.` .. "cache/f0507-res-cold.json"
				local resWarm = `{znileHome}/.` .. "cache/f0507-res-warm.json"
				local resOuter = `{znileHome}/.` .. "cache/f0507-res-outer.json"
				local durPath = `{znileHome}/{DUR_FILE}`

				-- Cold concurrent run
				local cold = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/a.spec.luau", "tests/b.spec.luau" },
					{ PICKMAN_RESULTS = resCold }
				)
				t.expect(cold.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(readCount(cB)).toBe(1)
				t.expect(has(cold.stdout, "spec-cache: 0 cached, 2 executed")).toBe(true)
				t.expect(lastLine(cold.stdout)).toBe("2 passed, 0 failed, 2 spec files")

				local coldDur = schedule.parse(fs.readFile(durPath)) :: schedule.Durations
				t.assert(coldDur ~= nil, "cold spec-durations.tsv must parse")
				t.expect((coldDur["tests/a.spec.luau"] :: number) >= 0.05).toBe(true)
				local origA = coldDur["tests/a.spec.luau"] :: number

				-- Single-file warm hit does NOT write spec-durations.tsv (preserves c0154 single-file rule)
				fs.removeFile(durPath)
				local singleWarm = runRunner(znileHome, e.fakeHome, { "tests/a.spec.luau" })
				t.expect(singleWarm.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(fs.isFile(durPath)).toBe(false)

				-- Warm concurrent run (100% cache hit) writes original duration back into spec-durations.tsv
				local warm = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/a.spec.luau", "tests/b.spec.luau" },
					{ PICKMAN_RESULTS = resWarm }
				)
				t.expect(warm.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(readCount(cB)).toBe(1)
				t.expect(has(warm.stdout, "PASS tests/a.spec.luau: 1 passed, 0 failed")).toBe(true)
				t.expect(has(warm.stdout, "PASS tests/b.spec.luau: 1 passed, 0 failed")).toBe(true)
				t.expect(has(warm.stdout, "spec-cache: 2 cached, 0 executed")).toBe(true)
				t.expect(lastLine(warm.stdout)).toBe("2 passed, 0 failed, 2 spec files")

				local docCold = serde.decode("json", fs.readFile(resCold)) :: any
				local docWarm = serde.decode("json", fs.readFile(resWarm)) :: any
				t.expect(#docWarm.files).toBe(2)
				t.expect(docWarm.files[1].file).toBe("tests/a.spec.luau")
				t.expect(docWarm.files[1].loaded).toBe(true)
				t.expect(docWarm.files[1].cases).toEqual(docCold.files[1].cases)
				t.expect(docWarm.files[2].file).toBe("tests/b.spec.luau")
				t.expect(docWarm.files[2].cases).toEqual(docCold.files[2].cases)

				local warmDur = schedule.parse(fs.readFile(durPath)) :: schedule.Durations
				t.assert(warmDur ~= nil, "warm spec-durations.tsv must parse")
				t.expect(warmDur["tests/a.spec.luau"]).toBe(origA)

				-- z-nile/specs -- run --out works cleanly on cache hit (c0524: through the fixture's ./zn specs, the Go
				-- command that replaced z-nile/specs.luau)
				local outTxt = `{e.tmp}/results.txt`
				local sp = process.exec(`{e.repo}/zn`, {
					"specs",
					"run",
					"--project",
					"z-nile",
					"--out",
					outTxt,
					"--",
					"tests/a.spec.luau",
				}, {
					cwd = e.repo,
					env = { HOME = e.fakeHome, ZN_MEASURED = "1", ZN_SPEC_CACHE = "", PICKMAN_JOBS = "" },
				})
				t.expect(sp.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(has(fs.readFile(outTxt), "z-nile/tests/a.spec.luau")).toBe(true)

				-- Duplicate spec argument reports both positions on cache hit
				local dup = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/a.spec.luau", "tests/a.spec.luau" }
				)
				t.expect(dup.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(has(dup.stdout, "spec-cache: 2 cached, 0 executed")).toBe(true)
				t.expect(lastLine(dup.stdout)).toBe("2 passed, 0 failed, 2 spec files")

				-- In-process (--jobs 1) and single-miss concurrent (--jobs 2) outer cached runs keep nested tests/run
				-- unpolluted (internal CLI flags never leak into OS env or clobber outer PICKMAN_RESULTS)
				local nest1 = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "1", "tests/spawns-nested.spec.luau" },
					{ PICKMAN_RESULTS = resOuter }
				)
				t.expect(nest1.ok).toBe(true)
				local outerDoc = serde.decode("json", fs.readFile(resOuter)) :: any
				t.expect(#outerDoc.files).toBe(1)
				t.expect(outerDoc.files[1].file).toBe("tests/spawns-nested.spec.luau")

				-- Edit spawns-nested so it is a single miss alongside warm tests/a.spec.luau under --jobs 2
				writeAt(
					e.repo,
					"z-nile/tests/spawns-nested.spec.luau",
					countingSpec(
						"spawns-nested",
						`{e.counters}/outer`,
						{ extraComment = "v2", extraCode = nestedCode }
					)
				)
				local nest2 = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/a.spec.luau", "tests/spawns-nested.spec.luau" },
					{ PICKMAN_RESULTS = resOuter }
				)
				t.expect(nest2.ok).toBe(true)
				t.expect(has(nest2.stdout, "spec-cache: 1 cached, 1 executed")).toBe(true)
				local outerDoc2 = serde.decode("json", fs.readFile(resOuter)) :: any
				t.expect(#outerDoc2.files).toBe(2)

				-- Partial hit: edit b.spec.luau -> a hits cache (count 1), b misses (count 2)
				writeAt(
					e.repo,
					"z-nile/tests/b.spec.luau",
					countingSpec("b", cB, { extraComment = "edited b" })
				)
				local partial = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/a.spec.luau", "tests/b.spec.luau" }
				)
				t.expect(partial.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(readCount(cB)).toBe(2)
				t.expect(has(partial.stdout, "spec-cache: 1 cached, 1 executed")).toBe(true)
				t.expect(lastLine(partial.stdout)).toBe("2 passed, 0 failed, 2 spec files")
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"AC3: cache entries in HOME/.cache/zn/spec-pass are shared across worktrees on identical trees",
		function()
			local e = buildEnv("ac3")
			local ok, err = pcall(function()
				local cShared = `{e.counters}/shared`
				writeAt(e.repo, "pickman/tests/unit/shared.spec.luau", countingSpec("shared", cShared))
				commitTmp(e.tmp, e.repo, "add shared spec")

				local wt2 = `{e.tmp}/wt2`
				tmpGit(e.tmp, e.repo, { "worktree", "add", "-q", "--detach", wt2, "HEAD" })

				local r1 = runRunner(`{e.repo}/pickman`, e.fakeHome, { "tests/unit/shared.spec.luau" })
				t.expect(r1.ok).toBe(true)
				t.expect(readCount(cShared)).toBe(1)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(1)

				local r2 = runRunner(`{wt2}/pickman`, e.fakeHome, { "tests/unit/shared.spec.luau" })
				t.expect(r2.ok).toBe(true)
				t.expect(readCount(cShared)).toBe(1)
				t.expect(has(r2.stdout, "spec-cache: 1 cached, 0 executed")).toBe(true)
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"AC4: corrupt, schema-mismatched, symlinked, and oversized cache entries, symlinked cache directories, and warm all-hit preflight guards fail closed",
		function()
			local e = buildEnv("ac4")
			local ok, err = pcall(function()
				local cA = `{e.counters}/a`
				writeAt(e.repo, "pickman/tests/unit/a.spec.luau", countingSpec("a", cA))
				commitTmp(e.tmp, e.repo, "add a")
				local pickmanHome = `{e.repo}/pickman`

				-- Cold run creates one entry
				t.expect(runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" }).ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				local entries = listCacheFiles(e.fakeHome)
				t.expect(#entries).toBe(1)
				local entryPath = `{e.fakeHome}/.cache/zn/spec-pass/{entries[1]}`

				-- 1. Corrupt JSON -> ignored, re-executes (count = 2), atomically repaired
				fs.writeFile(entryPath, "{corrupt json")
				local rCorrupt = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(rCorrupt.ok).toBe(true)
				t.expect(readCount(cA)).toBe(2)
				t.expect(has(rCorrupt.stdout, "spec-cache: 0 cached, 1 executed")).toBe(true)

				-- 2. Schema-mismatched entry (wrong file) -> ignored, re-executes (count = 3)
				local parsed = serde.decode("json", fs.readFile(entryPath)) :: any
				parsed.file = "tests/unit/other.spec.luau"
				fs.writeFile(entryPath, serde.encode("json", parsed))
				local rBadSchema = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(rBadSchema.ok).toBe(true)
				t.expect(readCount(cA)).toBe(3)

				-- 3. Oversized entry (> 256 KiB) -> ignored, re-executes (count = 4)
				fs.writeFile(entryPath, string.rep(" ", 300000))
				local rBig = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(rBig.ok).toBe(true)
				t.expect(readCount(cA)).toBe(4)

				-- 4. Symlinked entry -> ignored, re-executes (count = 5), symlink target untouched
				local target = `{e.tmp}/secret-target.json`
				fs.writeFile(target, fs.readFile(entryPath))
				fs.removeFile(entryPath)
				t.assert(process.exec("ln", { "-s", target, entryPath }).ok, "symlink cache entry")
				local beforeTarget = fs.readFile(target)
				local rLink = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(rLink.ok).toBe(true)
				t.expect(readCount(cA)).toBe(5)
				t.expect(fs.readFile(target)).toBe(beforeTarget)

				-- 5. Symlinked cache dir -> fails closed, executes (count = 6), target dir untouched
				local symHome = `{e.tmp}/sym-home`
				local targetDir = `{e.tmp}/target-cache-dir`
				fs.writeDir(`{symHome}/.cache/zn`)
				fs.writeDir(targetDir)
				if fs.isDir(`{REAL_HOME}/.rokit`) then
					process.exec("ln", { "-s", `{REAL_HOME}/.rokit`, `{symHome}/.rokit` })
				end
				t.assert(
					process.exec("ln", { "-s", targetDir, `{symHome}/.cache/zn/spec-pass` }).ok,
					"symlink cache dir"
				)
				local rSymDir = runRunner(pickmanHome, symHome, { "tests/unit/a.spec.luau" })
				t.expect(rSymDir.ok).toBe(true)
				t.expect(readCount(cA)).toBe(6)
				t.expect(#fs.readDir(targetDir)).toBe(0)

				-- 6. Warm all-hit preflight guards still refuse invalid PICKMAN_SPEC_CPU, fixture user.email, and symlinked .cache
				local rBadCpu = runRunner(
					pickmanHome,
					e.fakeHome,
					{ "tests/unit/a.spec.luau" },
					{ PICKMAN_SPEC_CPU = "0" }
				)
				t.expect(rBadCpu.code).toBe(2)

				tmpGit(e.tmp, e.repo, { "config", "user.email", "f0507@example.invalid" })
				local rBadEmail = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(rBadEmail.ok).toBe(false)
				t.expect(has(rBadEmail.stdout, "PASS ")).toBe(false)
				tmpGit(e.tmp, e.repo, { "config", "--unset", "user.email" })

				local homeCache = `{pickmanHome}/.` .. "cache"
				if fs.isDir(homeCache) then
					fs.removeDir(homeCache)
				end
				t.assert(process.exec("ln", { "-s", targetDir, homeCache }).ok, "symlink home .cache")
				local rBadCache = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(rBadCache.ok).toBe(false)
				t.expect(has(rBadCache.stdout, "PASS ")).toBe(false)
				process.exec("rm", { "-f", homeCache })
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"AC5: failing, unloaded, crashed (including single-miss crash isolation in concurrent runs), .cache fixture spec paths, and nested .cache fixture repos are never cached while passing siblings still cache",
		function()
			local e = buildEnv("ac5")
			local ok, err = pcall(function()
				local cFail = `{e.counters}/fail`
				local cPass = `{e.counters}/pass`
				local cFix = `{e.counters}/fix`
				writeAt(e.repo, "z-nile/tests/fail.spec.luau", countingSpec("fail", cFail, { fail = true }))
				writeAt(e.repo, "z-nile/tests/pass.spec.luau", countingSpec("pass", cPass))
				writeAt(e.repo, "z-nile/tests/unload.spec.luau", "--!strict\nreturn 42\n")
				writeAt(
					e.repo,
					"z-nile/tests/crash.spec.luau",
					`--!strict\nlocal p = {REQ}("@lune/process")\np.exit(3)\nreturn nil\n`
				)
				commitTmp(e.tmp, e.repo, "add ac5 specs")
				local znileHome = `{e.repo}/z-nile`

				-- Failing spec never caches (runs twice, 0 cache entries)
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/fail.spec.luau" }).ok).toBe(false)
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/fail.spec.luau" }).ok).toBe(false)
				t.expect(readCount(cFail)).toBe(2)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(0)

				-- Unloaded and crashed specs never cache
				t.expect(runRunner(znileHome, e.fakeHome, { "tests/unload.spec.luau" }).ok).toBe(false)
				t.expect(
					runRunner(
						znileHome,
						e.fakeHome,
						{ "--jobs", "2", "tests/crash.spec.luau", "tests/unload.spec.luau" }
					).ok
				).toBe(false)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(0)

				-- Partial failure run: passing sibling IS cached, failing sibling is NOT
				local mix = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/pass.spec.luau", "tests/fail.spec.luau" }
				)
				t.expect(mix.ok).toBe(false)
				t.expect(readCount(cPass)).toBe(1)
				t.expect(readCount(cFail)).toBe(3)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(1)

				-- Single-miss crash isolation in concurrent run: pass.spec is warm, crash.spec is the ONLY miss!
				local resCrash = `{znileHome}/.` .. "cache/f0507-res-crash.json"
				local crashMix = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/pass.spec.luau", "tests/crash.spec.luau" },
					{ PICKMAN_RESULTS = resCrash }
				)
				t.expect(crashMix.code).toBe(1)
				t.expect(readCount(cPass)).toBe(1)
				t.expect(has(crashMix.stdout, "FAIL tests/crash.spec.luau: worker exited with code 3"))
					.toBe(true)
				t.expect(has(crashMix.stdout, "spec-cache: 1 cached, 1 executed")).toBe(true)
				t.expect(lastLine(crashMix.stdout)).toBe("1 passed, 1 failed, 2 spec files")
				local crashDoc = serde.decode("json", fs.readFile(resCrash)) :: any
				t.expect(#crashDoc.files).toBe(2)
				t.expect(crashDoc.files[1].file).toBe("tests/crash.spec.luau")
				t.expect(crashDoc.files[1].loaded).toBe(false)
				t.expect(crashDoc.files[2].file).toBe("tests/pass.spec.luau")
				t.expect(crashDoc.files[2].loaded).toBe(true)

				-- Single-miss assertion failure in concurrent run also emits per-file FAIL line
				local failMix = runRunner(
					znileHome,
					e.fakeHome,
					{ "--jobs", "2", "tests/pass.spec.luau", "tests/fail.spec.luau" }
				)
				t.expect(failMix.code).toBe(1)
				t.expect(readCount(cPass)).toBe(1)
				t.expect(has(failMix.stdout, "FAIL tests/fail.spec.luau: 0 passed, 1 failed")).toBe(true)
				t.expect(has(failMix.stdout, "spec-cache: 1 cached, 1 executed")).toBe(true)

				-- .cache/ fixture spec path never caches (runs twice, count = 2, no new entry)
				local fixRel = "." .. "cache/f0507-local-fix/f.spec.luau"
				writeAt(e.repo, `z-nile/{fixRel}`, countingSpec("fix", cFix))
				t.expect(runRunner(znileHome, e.fakeHome, { fixRel }).ok).toBe(true)
				t.expect(runRunner(znileHome, e.fakeHome, { fixRel }).ok).toBe(true)
				t.expect(readCount(cFix)).toBe(2)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(1)

				-- Nested .cache/ fixture repo (vacuous.inCache(ROOT)) never caches
				if fs.isDir(NESTED_BASE) then
					fs.removeDir(NESTED_BASE)
				end
				local nestedRepo = `{NESTED_BASE}/repo`
				local cNested = `{e.counters}/nested`
				fs.writeDir(nestedRepo)
				for _, rel in
					{
						"z-nile/tests/run.luau",
						"z-nile/tests/lib",
						"z-nile/tests/vacuous-exempt.txt",
						"zn",
						"z-nile/lib",
						"z-nile/projects.toml",
						"z-nile/.luaurc",
						".luaurc",
						"rokit.toml",
						".gitignore",
					}
				do
					copyTree(TOP, nestedRepo, rel)
				end
				t.assert(process.exec("chmod", { "+x", `{nestedRepo}/zn` }).ok, "chmod the nested ./zn")
				writeAt(nestedRepo, ".trackers/z-nile/.gitkeep", "")
				writeAt(nestedRepo, "z-nile/tests/n.spec.luau", countingSpec("nested", cNested))
				t.assert(process.exec("git", { "init", "-q", "-b", "main", nestedRepo }).ok, "init nested")
				fixture.git(nestedRepo, { "add", "-A" })
				fixture.git(nestedRepo, {
					"-c",
					"user.name=f0507",
					"-c",
					"user.email=f0507@example.invalid",
					"commit",
					"-qm",
					"nested",
				})
				local n1 = runRunner(`{nestedRepo}/z-nile`, e.fakeHome, { "tests/n.spec.luau" })
				local n2 = runRunner(`{nestedRepo}/z-nile`, e.fakeHome, { "tests/n.spec.luau" })
				t.expect(n1.ok and n2.ok).toBe(true)
				t.expect(readCount(cNested)).toBe(2)
				t.expect(has(n1.stdout .. n2.stdout, "spec-cache:")).toBe(false)
				pcall(fs.removeDir, NESTED_BASE)
			end)
			pcall(fs.removeDir, e.tmp)
			pcall(fs.removeDir, NESTED_BASE)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"AC6: ZN_SPEC_CACHE=off bypasses cache reads and writes and propagates through nested gate runs",
		function()
			local e = buildEnv("ac6")
			local ok, err = pcall(function()
				local cA = `{e.counters}/a`
				writeAt(e.repo, "pickman/tests/unit/a.spec.luau", countingSpec("a", cA))
				commitTmp(e.tmp, e.repo, "add a")
				local pickmanHome = `{e.repo}/pickman`

				-- Cold run with ZN_SPEC_CACHE=off: executes, writes NO cache entry, omits spec-cache: line
				local offCold = runRunner(
					pickmanHome,
					e.fakeHome,
					{ "tests/unit/a.spec.luau" },
					{ ZN_SPEC_CACHE = "off" }
				)
				t.expect(offCold.ok).toBe(true)
				t.expect(readCount(cA)).toBe(1)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(0)
				t.expect(has(offCold.stdout, "spec-cache:")).toBe(false)

				-- Populate cache normally (count = 2)
				local pop = runRunner(pickmanHome, e.fakeHome, { "tests/unit/a.spec.luau" })
				t.expect(pop.ok).toBe(true)
				t.expect(readCount(cA)).toBe(2)
				t.expect(#listCacheFiles(e.fakeHome)).toBe(1)

				-- Warm run with ZN_SPEC_CACHE=off bypasses cache (count = 3)
				local offWarm = runRunner(
					pickmanHome,
					e.fakeHome,
					{ "tests/unit/a.spec.luau" },
					{ ZN_SPEC_CACHE = "off" }
				)
				t.expect(offWarm.ok).toBe(true)
				t.expect(readCount(cA)).toBe(3)
				t.expect(has(offWarm.stdout, "spec-cache:")).toBe(false)

				-- Nested gate/runner invocation inherits ZN_SPEC_CACHE=off
				local nested = process.exec("bash", {
					"-c",
					'cd "$1" && lune run tests/run -- tests/unit/a.spec.luau',
					"_",
					pickmanHome,
				}, {
					env = {
						HOME = e.fakeHome,
						ZN_MEASURED = "1",
						ZN_SPEC_CACHE = "off",
						PICKMAN_JOBS = "",
					},
				})
				t.expect(nested.ok).toBe(true)
				t.expect(readCount(cA)).toBe(4)
				t.expect(has(nested.stdout, "spec-cache:")).toBe(false)
			end)
			pcall(fs.removeDir, e.tmp)
			if not ok then
				error(err)
			end
		end
	)

	it(
		"AC7: z-nile/check.sh, z-nile/specs.luau, zz-test/SKILL.md, light.PROTECTED, scanners.luau, fence.enter line, and strict module rules hold",
		function()
			local checkSh = fs.readFile(`{TOP}/z-nile/check.sh`)
			local header = string.sub(checkSh, 1, 2000)
			t.expect(has(header, "~/.cache/zn/spec-pass/")).toBe(true)
			t.expect(has(header, "ZN_SPEC_CACHE=off")).toBe(true)
			t.expect(has(checkSh, "CI")).toBe(false)
			t.expect(has(checkSh, "a stored pass never skips the gate")).toBe(false)

			-- c0524: z-nile/specs.luau is the Go `zn specs` (internal/cmd/specs); light.luau is deliveryutil/readycheck.go
			local specsText = fs.readFile(`{TOP}/z-nile/go/internal/cmd/specs/specs.go`)
			t.expect(has(specsText, "Nothing is reused")).toBe(false)

			local skill = fs.readFile(`{TOP}/z-nile/skills/zz-test/SKILL.md`)
			t.expect(has(skill, "~/.cache/zn/spec-pass/")).toBe(true)
			t.expect(has(skill, "ZN_SPEC_CACHE=off")).toBe(true)
			t.expect(has(skill, "trace.md")).toBe(true)

			local lightText = fs.readFile(`{TOP}/z-nile/go/internal/cmd/deliveryutil/readycheck.go`)
			t.expect(has(lightText, '"z-nile/tests/lib/speccache.luau"')).toBe(true)

			local scannersText = fs.readFile(`{TOP}/z-nile/tests/lib/scanners.luau`)
			t.expect(has(scannersText, '"speccache.parseLsTree"')).toBe(true)
			t.expect(has(scannersText, '"speccache.parseStatus"')).toBe(true)
			t.expect(has(scannersText, '"speccache.parseInputs"')).toBe(true)
			t.expect(has(scannersText, '["speccache.parseLsTree"]')).toBe(true)
			t.expect(has(scannersText, '["speccache.parseStatus"]')).toBe(true)
			t.expect(has(scannersText, '["speccache.parseInputs"]')).toBe(true)

			local runText = fs.readFile(`{TOP}/z-nile/tests/run.luau`)
			local foundEnter = false
			local enterLine = REQ .. '("./lib/fence").enter()'
			for line in string.gmatch(runText, "[^\n]+") do
				if line == enterLine then
					foundEnter = true
				end
			end
			t.expect(foundEnter).toBe(true)

			local cacheMod = fs.readFile(`{TOP}/z-nile/tests/lib/speccache.luau`)
			t.expect(string.match(cacheMod, "^%-%-!strict") ~= nil).toBe(true)
		end
	)
end)
