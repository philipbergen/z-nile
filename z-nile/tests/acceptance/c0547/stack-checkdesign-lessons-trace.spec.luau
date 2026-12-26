--!strict
-- c0547 AC3: Go stack, check-design, lessons, and trace pass unit tests and match legacy Luau
-- byte-for-byte via a payload-less native Go zn binary.
-- c0524 (G11): the Luau form is gone. The legacy Luau leg is the output it printed on this fixture at the cutover's
-- merge base (captured by E9), pinned below as literals in the order the runs happen. maskRun masks the fixture's
-- root as <REPO> and commit hashes (12+ hex) as <sha>, on the literal and the Go output alike.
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

-- the fixture's root as <REPO>, and commit hashes (12 or more hex digits) as <sha>
local function maskRun(s: string, dir: string): string
	local escaped = string.gsub(dir, "([%(%)%.%%%+%-%*%?%[%]%^%$])", "%%%1")
	local out = string.gsub(s, escaped, "<REPO>")
	out = string.gsub(out, string.rep("[0-9a-f]", 12) .. "[0-9a-f]*", "<sha>")
	return out
end

-- The legacy Luau form's exit code and masked stdout and stderr per compareBoth run, in order (E9)
local LUAU_RUNS: { { args: string, code: number, stdout: string, stderr: string } } = {
	{
		args = "stack R0001",
		code = 0,
		stderr = "",
		stdout = "R0001\n1 R0001/1/c0010 c0010 missing -\n",
	},
	{
		args = "stack c0010",
		code = 1,
		stderr = "c0010 is not a raft\n",
		stdout = "",
	},
	{
		args = "stack R0001",
		code = 0,
		stderr = "",
		stdout = "R0001\n1 R0001/1/c0010 c0010 finished <sha>\n",
	},
	{
		args = "check-design c0010",
		code = 0,
		stderr = "",
		stdout = "",
	},
	{
		args = "check-design R0001",
		code = 0,
		stderr = "",
		stdout = "",
	},
	{
		args = "check-design c0011",
		code = 1,
		stderr = "",
		stdout = '(a) AC1 is under ### Checked but check.sh has no check "AC1: ..." line\n(c) Regression guard: has no Regression guard section\nSteelman: a normal design needs a "Simpler:" line under "## Steelman": the simpler architecture you would choose if the project were your own (z-design step 3)\n',
	},
	{
		args = "check-design",
		code = 1,
		stderr = "usage: zn check-design <id|R-id>\n",
		stdout = "",
	},
	{
		args = "lessons --check",
		code = 0,
		stderr = "",
		stdout = "lessons: 1 lessons, 1 harvest entries, ok\n",
	},
	{
		args = "lessons --tags",
		code = 0,
		stderr = "",
		stdout = "guard 1\nparity 1\n",
	},
	{
		args = "lessons --graduate",
		code = 0,
		stderr = "",
		stdout = "(none)\n",
	},
	{
		args = "lessons --uncovered c0010",
		code = 0,
		stderr = "",
		stdout = "harvest: every finding is covered\n",
	},
	{
		args = "lessons --unattributed c0010",
		code = 0,
		stderr = "",
		stdout = "harvest: every entry names its step\n",
	},
	{
		args = "lessons --check-review .trackers/z-nile/issues/active/c0010/design-review-001.md",
		code = 0,
		stderr = "",
		stdout = ".trackers/z-nile/issues/active/c0010/design-review-001.md: step lines ok\n",
	},
	{
		args = "lessons --skill z-design --when design parity",
		code = 0,
		stderr = "",
		stdout = "- z-design/sample-rule (design, 1 source): Does the sample rule hold?\n",
	},
	{
		args = "lessons --check --tags",
		code = 2,
		stderr = "--tags, --check, --graduate, --check-review, --uncovered and --unattributed take no other option\nusage: zn lessons [--skill <s>]... [--when design|build] [--tag <t>]... [--full] [<word>...]\n       zn lessons --tags | --check | --graduate | --check-review <review.md> | --uncovered [<id>...] | --unattributed [<id>...]\n",
		stdout = "",
	},
	{
		args = "lessons --check",
		code = 1,
		stderr = "",
		stdout = "z-design/bad-rule: check must be one line ending in ?\n",
	},
	{
		args = "trace R0001",
		code = 0,
		stderr = "",
		stdout = "# Trace: R0001\n\nCommit: <sha>\n\n## Claims\n\n| claim | design | test | code |\n|---|---|---|---|\n| c0010:P1: Something must work. |  |  |  |\n| c0010:S1: Make it work. |  |  |  |\n| c0010:AC1: works as expected |  |  |  |\n\n## Source files\n\n| file | claims |\n|---|---|\n| z-nile/demo.txt |  |\n",
	},
	{
		args = "trace R0001 --check",
		code = 1,
		stderr = "no .trackers/z-nile/rafts/active/R0001/trace.md: run zn trace R0001 and fill the table\n",
		stdout = "",
	},
	{
		args = "trace R0001 --check",
		code = 0,
		stderr = "",
		stdout = "ok: R0001\n",
	},
	{
		args = "trace c0010",
		code = 1,
		stderr = "c0010 is not a raft\n",
		stdout = "",
	},
}
local luauRuns = 0

local function compareBoth(dir: string, goBin: string, args: { string })
	luauRuns += 1
	local luauRes = LUAU_RUNS[luauRuns]
	t.assert(
		luauRes ~= nil and luauRes.args == table.concat(args, " "),
		`no legacy Luau output pinned for run {luauRuns}: {table.concat(args, " ")}`
	)
	local goRes = fixture.exec(dir, goBin, args, { env = { ZN_LIVE = "off" } })
	t.expect(goRes.code).toBe(luauRes.code)
	t.expect(maskRun(goRes.stdout, dir)).toBe(luauRes.stdout)
	t.expect(maskRun(goRes.stderr, dir)).toBe(luauRes.stderr)
	return goRes
end

return t.spec(
	"c0547 AC3 Go stack, check-design, lessons, and trace unit tests and native parity",
	function(it)
		it(
			"Go stack, check-design, lessons, and trace pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
			function()
				local top = checkout()
				for _, pkg in
					{
						"z-nile/go/internal/cmd/stack",
						"z-nile/go/internal/cmd/checkdesign",
						"z-nile/go/internal/cmd/lessons",
						"z-nile/go/internal/cmd/trace",
					}
				do
					t.expect(fs.isDir(`{top}/{pkg}`)).toBe(true)
				end

				local home = fixture.physical(".") :: string
				local base = `{home}/.cache/c0547-stack-checkdesign-lessons-trace`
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
					"./internal/cmd/stack",
					"./internal/cmd/checkdesign",
					"./internal/cmd/lessons",
					"./internal/cmd/trace",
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

				-- 3. Seed repo with origin remote, raft, issue, layers, lesson, review, and harvest
				local origin = `{base}/origin.git`
				local repo = `{base}/repo`
				process.exec("git", { "init", "-q", "--bare", origin })
				fs.writeDir(repo)
				copyTooling(top, repo)
				process.exec("git", { "init", "-q", "-b", "main", repo })
				fixture.git(repo, { "config", "user.name", "c0547-ac3" })
				fixture.git(repo, { "config", "user.email", "c0547-ac3@example.invalid" })
				fixture.git(repo, { "remote", "add", "origin", origin })
				fs.writeFile(
					`{repo}/z-nile/projects.toml`,
					'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
				)
				fs.writeDir(`{repo}/.trackers`)
				fs.writeFile(`{repo}/.trackers/next`, "issue 12 a-b-c\nraft 2 d-e-f\n")
				fs.writeDir(`{repo}/z-nile/skills/z-design/lessons`)
				fs.writeFile(
					`{repo}/z-nile/skills/z-design/SKILL.md`,
					"---\nname: z-design\ndescription: Design skill\n---\n\n# Design\n"
				)
				fs.writeFile(`{repo}/z-nile/skills/graduated.tsv`, "")
				fs.writeFile(`{repo}/z-nile/skills/legacy-lessons.txt`, "z-design/sample-rule\n")
				fs.writeFile(
					`{repo}/z-nile/skills/z-design/lessons/sample-rule.md`,
					"---\ntitle: Sample rule\nwhen: design\ntags: [guard, parity]\ncheck: Does the sample rule hold?\n---\n\nBody.\n"
				)

				-- Issue c0010 (passing check-design) + active raft R0001
				fs.writeDir(`{repo}/.trackers/z-nile/issues/active/c0010/acceptance`)
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/active/c0010/c0010.md`,
					"---\nid: c0010\ntype: chore\ntitle: Demo layer\nslug: demo-layer\nraft: R0001\ndepends_on: []\nemergent: false\nrisk: normal\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# c0010: Demo layer\n\n## Problem\n- Something must work.\n\n## Solution\n- Make it work.\n\n## Steelman\nSimpler: none — demo fixture.\n\n## Design\nDetails.\n\n## Unknowns & experiments\n- E1 (read): inspected repo.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- acceptance/demo.spec.luau :: works as expected -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: works as expected\n"
				)
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/active/c0010/check.sh`,
					'#!/usr/bin/env bash\ncheck "AC1: works as expected" true\nfinish\n'
				)
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau`,
					'--!strict\nit("works as expected", function() end)\n'
				)
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/active/c0010/design-review-001.md`,
					"# Review 001: c0010 (design mode)\n\n### F1 [low] Minor wording.\nErred: z-design\nUpstream: none\n\nVerdict: approve\n"
				)
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/active/c0010/harvest.md`,
					"- design-review-001 F1 (erred z-design): z-design/sample-rule\n"
				)
				fs.writeDir(`{repo}/.trackers/z-nile/rafts/active/R0001`)
				fs.writeFile(
					`{repo}/.trackers/z-nile/rafts/active/R0001/R0001.md`,
					"---\nid: R0001\ntype: chore\ntitle: Demo raft\nslug: demo-raft\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# R0001: Demo raft\n\n## Order & dependencies\n1. c0010\n"
				)

				-- Issue c0011 (intentionally failing check-design)
				fs.writeDir(`{repo}/.trackers/z-nile/issues/c0011`)
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/c0011/c0011.md`,
					"---\nid: c0011\ntype: chore\ntitle: Broken design\nslug: broken-design\nraft:\ndepends_on: []\nemergent: false\nrisk: normal\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0011: Broken design\n\n## Acceptance criteria\n\n### Checked\n- AC1: missing check\n"
				)
				fs.writeFile(`{repo}/.trackers/z-nile/issues/c0011/check.sh`, "#!/usr/bin/env bash\nfinish\n")

				fixture.git(repo, { "add", "-A" })
				fixture.git(repo, { "commit", "-q", "-m", "tracker: new c0010 demo-layer" })
				fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

				-- stack: missing layer, then finished layer, plus non-raft refusal
				local stMiss = compareBoth(repo, goBin, { "stack", "R0001" })
				t.expect(stMiss.code).toBe(0)
				t.expect(string.find(stMiss.stdout, "missing", 1, true) ~= nil).toBe(true)
				local stNotRaft = compareBoth(repo, goBin, { "stack", "c0010" })
				t.expect(stNotRaft.code).toBe(1)

				-- Create finished layer R0001/1/c0010 with passing results.txt
				fixture.git(repo, { "checkout", "-q", "-b", "R0001/1/c0010" })
				fs.writeFile(`{repo}/z-nile/demo.txt`, "hello\n")
				fs.writeFile(
					`{repo}/.trackers/z-nile/issues/active/c0010/results.txt`,
					".trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau\n\tworks as expected\n"
				)
				fixture.git(repo, { "add", "-A" })
				fixture.git(repo, { "commit", "-q", "-m", "c0010: Demo layer" })
				local finishSha = fixture.git(repo, { "rev-parse", "HEAD" })
				fixture.git(repo, { "push", "-q", "origin", "R0001/1/c0010" })
				local stFin = compareBoth(repo, goBin, { "stack", "R0001" })
				t.expect(stFin.code).toBe(0)
				t.expect(string.find(stFin.stdout, "finished", 1, true) ~= nil).toBe(true)

				-- check-design: pass on c0010 and R0001, fail on c0011, usage on empty
				local cdOk = compareBoth(repo, goBin, { "check-design", "c0010" })
				t.expect(cdOk.code).toBe(0)
				local cdRaft = compareBoth(repo, goBin, { "check-design", "R0001" })
				t.expect(cdRaft.code).toBe(0)
				local cdBad = compareBoth(repo, goBin, { "check-design", "c0011" })
				t.expect(cdBad.code).toBe(1)
				t.expect(string.find(cdBad.stdout, "(a) AC1", 1, true) ~= nil).toBe(true)
				local cdUsage = compareBoth(repo, goBin, { "check-design" })
				t.expect(cdUsage.code).toBe(1)

				-- lessons: --check (pass + fail), --tags, --graduate, --uncovered, --unattributed, --check-review, search, exit-2 conflict
				local lChk = compareBoth(repo, goBin, { "lessons", "--check" })
				t.expect(lChk.code).toBe(0)
				local lTags = compareBoth(repo, goBin, { "lessons", "--tags" })
				t.expect(lTags.code).toBe(0)
				local lGrad = compareBoth(repo, goBin, { "lessons", "--graduate" })
				t.expect(lGrad.code).toBe(0)
				local lUnc = compareBoth(repo, goBin, { "lessons", "--uncovered", "c0010" })
				t.expect(lUnc.code).toBe(0)
				local lUna = compareBoth(repo, goBin, { "lessons", "--unattributed", "c0010" })
				t.expect(lUna.code).toBe(0)
				local lRev = compareBoth(repo, goBin, {
					"lessons",
					"--check-review",
					".trackers/z-nile/issues/active/c0010/design-review-001.md",
				})
				t.expect(lRev.code).toBe(0)
				local lSearch = compareBoth(
					repo,
					goBin,
					{ "lessons", "--skill", "z-design", "--when", "design", "parity" }
				)
				t.expect(lSearch.code).toBe(0)
				local lConflict = compareBoth(repo, goBin, { "lessons", "--check", "--tags" })
				t.expect(lConflict.code).toBe(2)
				-- Fail side of lessons --check (broken lesson lacking check: question mark)
				fs.writeFile(
					`{repo}/z-nile/skills/z-design/lessons/bad-rule.md`,
					"---\ntitle: Bad rule\nwhen: design\ntags: [guard]\ncheck: Not a question\n---\n\nBody.\n"
				)
				local lBad = compareBoth(repo, goBin, { "lessons", "--check" })
				t.expect(lBad.code).toBe(1)
				fs.removeFile(`{repo}/z-nile/skills/z-design/lessons/bad-rule.md`)

				-- trace: skeleton generation, --check missing trace.md failure, valid trace.md pass, non-raft refusal
				local trSkel = compareBoth(repo, goBin, { "trace", "R0001" })
				t.expect(trSkel.code).toBe(0)
				t.expect(string.find(trSkel.stdout, "c0010:AC1", 1, true) ~= nil).toBe(true)
				local trChkFail = compareBoth(repo, goBin, { "trace", "R0001", "--check" })
				t.expect(trChkFail.code).toBe(1)
				-- Write valid trace.md post-finish commit and verify --check passes
				local traceDoc = table.concat({
					"# Trace: R0001",
					"",
					`Commit: {finishSha}`,
					"",
					"## Claims",
					"",
					"| claim | design | test | code |",
					"|---|---|---|---|",
					"| c0010:P1: Something must work. | .trackers/z-nile/issues/active/c0010/c0010.md:24 | .trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau:2 | z-nile/demo.txt:1 |",
					"| c0010:S1: Make it work. | .trackers/z-nile/issues/active/c0010/c0010.md:24 | .trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau:2 | z-nile/demo.txt:1 |",
					"| c0010:AC1: works as expected | .trackers/z-nile/issues/active/c0010/c0010.md:24 | .trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau:2 | z-nile/demo.txt:1 |",
					"",
					"## Source files",
					"",
					"| file | claims |",
					"|---|---|",
					"| z-nile/demo.txt | c0010:P1, c0010:S1, c0010:AC1 |",
					"",
				}, "\n")
				fs.writeFile(`{repo}/.trackers/z-nile/rafts/active/R0001/trace.md`, traceDoc)
				fixture.git(repo, { "add", ".trackers/z-nile/rafts/active/R0001/trace.md" })
				fixture.git(repo, { "commit", "-q", "-m", "R0001: trace" })
				fixture.git(repo, { "push", "-q", "origin", "R0001/1/c0010" })
				local trChkPass = compareBoth(repo, goBin, { "trace", "R0001", "--check" })
				t.expect(trChkPass.code).toBe(0)
				t.expect(string.find(trChkPass.stdout, "ok: R0001", 1, true) ~= nil).toBe(true)
				local trNotRaft = compareBoth(repo, goBin, { "trace", "c0010" })
				t.expect(trNotRaft.code).toBe(1)
			end
		)
	end
)
