--!strict
-- c0613 AC3: ./zn done with real raft template check.sh reuses gate-affected, item-check, and
-- promote-check receipts with zero luau-lsp and zero tests/run invocations (including emergent-member
-- rafts) when origin/main has no blast-radius change and fast static done/ and promoted validation
-- passes; validateDoneFast and zn done reject and roll back on every fast-validation fault; and zn done
-- falls back to uncached check.sh --affected on blast-radius main advance, cross-project static mismatch,
-- corrupt/symlinked receipt, missing promote-check receipt, or ZN_PROOF_CACHE=off.
-- c0524: the Luau proof cache (`lune run z-nile/proof-cache`) is gone; receipts are seeded and validate-done is run
-- through `./zn proof-cache`, the Go command the gate, ac.sh and zn done use.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local VAL_BASE = `{HERE}/.cache/c0613-done-validate`
local REAL_HOME = process.env.HOME or ""
local REAL_LUNE = trim(process.exec("sh", { "-c", "command -v lune" }).stdout)
local GO_PROOF_CACHE = "z-nile/go/internal/cmd/proofcache/cmd.go"
local PREPARED = "prepared-quiet-copper-falcon"
local REQ = "req" .. "uire"
-- c0524 override: the alias is spelled in two parts so the fixture text holds no literal of a retired engine alias
-- (./zn reach-check rule 7)
local AT = "@"
local CAPTURED =
	"## Problem\nDone re-runs gate.\n\n## Solution\nReuse valid proof receipt.\n\n## Acceptance criteria\n- AC1: ok\n"

local REGISTRY = table.concat({
	'retired = ["tracker"]',
	"",
	"[[project]]",
	'name = "pickman"',
	'root = ".trackers/pickman"',
	"",
	"[[project]]",
	'name = "arcade"',
	'root = ".trackers/arcade"',
	"",
	"[[project]]",
	'name = "z-nile"',
	'root = ".trackers/z-nile"',
	"",
}, "\n")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function countLines(path: string, needle: string): number
	if not fs.isFile(path) then
		return 0
	end
	local n = 0
	for line in string.gmatch(fs.readFile(path), "[^\n]+") do
		if has(line, needle) then
			n += 1
		end
	end
	return n
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function trEnvOk(f: trackerfix.Fixture, cwd: string, args: { string }, env: { [string]: string })
	local r = trackerfix.tr(f, cwd, args, env)
	t.assert(r.ok, `tr {table.concat(args, " ")} failed: {r.stdout}{r.stderr}`)
end

local function issueDoc(id: string, raft: string, emergent: boolean?, designState: string?): string
	local em = if emergent then "true" else "false"
	local ds = designState or "ready"
	return `---\nid: {id}\ntype: chore\ntitle: title {id}\nslug: slug-{id}\nraft: {raft}\ndepends_on: []\nemergent: {em}\ndesign: {ds}\ncreated: 2026-12-15\nstatus: {PREPARED}\n---\n\n# {id}\n\n{CAPTURED}`
end

local function raftDoc(id: string, issueId: string): string
	return `---\nid: {id}\ntype: chore\ntitle: raft {id}\nslug: raft-{id}\nsingle: true\nissues: [{issueId}]\ndesign: ready\ncreated: 2026-12-15\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{issueId}\n`
end

local function provDoc(id: string, raftId: string): string
	return table.concat({
		`# Provenance: {id}`,
		"",
		"| when | event | actor | detail |",
		"|---|---|---|---|",
		`| 2026-12-15 19:00 | delivered | human:test | raft={raftId} |`,
		"",
	}, "\n")
end

local function renderRaftTemplate(id: string, project: string): string
	local tpl = fs.readFile(`{TOP}/z-nile/templates/raft/check.sh`)
	local out = string.gsub(tpl, "{{ID}}", id)
	out = string.gsub(out, "{{PROJECT}}", project)
	return out
end

local function seedGateReceipt(wt: string, projectsCsv: string, env: { [string]: string }): string
	local chk = fixture.exec(
		wt,
		`{wt}/zn`,
		{ "proof-cache", "check-gate", "--projects", projectsCsv },
		{ env = env }
	)
	t.assert(chk.ok, `check-gate failed: {chk.stdout}{chk.stderr}`)
	local _, key, head, blast = string.match(trim(chk.stdout), "^(%S+)%s+(%x+)%s+(%x+)%s+(%x+)$")
	t.assert(key ~= nil and head ~= nil and blast ~= nil, `bad check-gate line: {chk.stdout}`)
	local rec = fixture.exec(wt, `{wt}/zn`, {
		"proof-cache",
		"record-gate",
		"--key",
		key :: string,
		"--head",
		head :: string,
		"--blast-sha",
		blast :: string,
	}, { env = env })
	t.assert(rec.ok, `record-gate failed: {rec.stdout}{rec.stderr}`)
	return key :: string
end

local CHECK_OK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local STUB_GATE = table.concat({
	"#!/usr/bin/env bash",
	'echo "DONE_GATE_RAN $*" >> "$DONE_GATE_LOG"',
	"exit 0",
	"",
}, "\n")

local function validSpec(caseName: string): string
	return `--!strict\nlocal t = {REQ}("@tests/lib/t")\nreturn t.spec("valid", function(it)\n\tit("{caseName}", function()\n\t\tt.expect(1).toBe(1)\n\tend)\nend)\n`
end

local function makeToolWrappers(baseDir: string): (string, string, string)
	local bin = `{baseDir}/tool-bin`
	local fakeHome = `{baseDir}/fake-home`
	local toolLog = `{baseDir}/tool.log`
	fs.writeDir(bin)
	fs.writeDir(fakeHome)
	-- Link Rokit's non-bin entries (tool-storage, rokit.toml, etc.) into fakeHome/.rokit so Rokit's
	-- lune trampoline resolves while HOME stays fakeHome and real ~/.rokit/bin never shadows bin/ stubs.
	local realRokit = `{REAL_HOME}/.rokit`
	if fs.isDir(realRokit) then
		fs.writeDir(`{fakeHome}/.rokit`)
		for _, entry in fs.readDir(realRokit) do
			if entry ~= "bin" then
				process.exec("ln", { "-s", `{realRokit}/{entry}`, `{fakeHome}/.rokit/{entry}` })
			end
		end
	end
	writeFile(
		`{bin}/luau-lsp`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "--version" ]; then echo "1.70.1"; exit 0; fi\n'
			.. 'printf "luau-lsp|%s\\n" "$*" >> "$TOOL_LOG"\n'
			.. "exit 0\n"
	)
	writeFile(
		`{bin}/lune`,
		"#!/bin/sh\n"
			.. 'if [ "$1" = "run" ] && { [ "$2" = "tests/run" ] || [ "$2" = "z-nile/tests/run" ]; }; then\n'
			.. '  printf "tests-run|%s\\n" "$*" >> "$TOOL_LOG"\n'
			.. '  if [ -n "${PICKMAN_RESULTS:-}" ]; then\n'
			.. "    shift 2\n"
			.. '    [ "${1:-}" = "--" ] && shift\n'
			.. '    printf \'{"files":[\' > "$PICKMAN_RESULTS"\n'
			.. "    first=1\n"
			.. '    for f in "$@"; do\n'
			.. '      [ "$first" = 0 ] && printf \',\' >> "$PICKMAN_RESULTS"\n'
			.. "      first=0\n"
			.. '      printf \'{"file":"%s","loaded":true,"cases":[{"name":"ok","ok":true}]}\' "$f" >> "$PICKMAN_RESULTS"\n'
			.. "    done\n"
			.. "    printf ']}\\n' >> \"$PICKMAN_RESULTS\"\n"
			.. "  fi\n"
			.. "  exit 0\n"
			.. "fi\n"
			.. `exec "{REAL_LUNE}" "$@"\n`
	)
	process.exec("chmod", { "+x", `{bin}/luau-lsp` })
	process.exec("chmod", { "+x", `{bin}/lune` })
	return bin, fakeHome, toolLog
end

type RaftSpec = {
	raft: string,
	issue: string,
	spec: string?,
	noSpec: boolean?,
	useTemplate: boolean?,
	dispatchedReady: boolean?,
}

local function makeFixture(name: string, rafts: { RaftSpec })
	local seed: { [string]: string } = {
		[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
		["rokit.toml"] = "[tools]\n",
		["z-nile/projects.toml"] = REGISTRY,
		[".trackers/arcade/issues/.gitkeep"] = "",
		["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
		["arcade/architecture.md"] = "# arcade\n",
		["arcade/src/shared/lib.luau"] = "--!strict\nreturn 1\n",
		["z-nile/check.sh"] = STUB_GATE,
		["pickman/src/seed.luau"] = "--!strict\nreturn 0\n",
		["pickman/tests/lib/t.luau"] = "--!strict\nreturn {}\n",
		["pickman/tests/run.luau"] = "return true\n",
		["pickman/tests/meta/architecture.spec.luau"] = validSpec("arch"),
		["pickman/tests/meta/architecture.watch.txt"] = "pickman/src/seed.luau\n",
		["z-nile/tests/acceptance/c0049/spec-isolation.spec.luau"] = validSpec("iso"),
		["z-nile/tests/acceptance/c0049/watch.txt"] = "z-nile/check.sh\n",
		["z-nile/tests/tooling/repo-fence.spec.luau"] = fs.readFile(
			`{TOP}/z-nile/tests/tooling/repo-fence.spec.luau`
		),
		["z-nile/tests/tooling/repo-fence.watch.txt"] = "z-nile/check.sh\n",
		[".luaurc"] = fs.readFile(`{TOP}/.luaurc`),
		["pickman/.luaurc"] = fs.readFile(`{TOP}/pickman/.luaurc`),
		["z-nile/.luaurc"] = fs.readFile(`{TOP}/z-nile/.luaurc`),
	}
	for _, r in rafts do
		seed[`.trackers/pickman/rafts/{r.raft}/{r.raft}.md`] = raftDoc(r.raft, r.issue)
		seed[`.trackers/pickman/rafts/{r.raft}/check.sh`] = if r.useTemplate
			then renderRaftTemplate(r.raft, "pickman")
			else CHECK_OK
		seed[`.trackers/pickman/issues/{r.issue}/{r.issue}.md`] = issueDoc(r.issue, r.raft)
		seed[`.trackers/pickman/issues/{r.issue}/check.sh`] = CHECK_OK
		if not r.noSpec then
			seed[`.trackers/pickman/issues/{r.issue}/acceptance/ok.spec.luau`] = r.spec or validSpec("ok")
		end
	end
	local f = trackerfix.new(name, seed)
	fs.writeDir(`{f.main}/z-nile/tests`)
	local cpLib = process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{f.main}/z-nile/tests/lib` })
	t.assert(cpLib.ok, `cp z-nile/tests/lib failed: {cpLib.stderr}`)
	-- c0524: zn done's fast static check runs the done tree's own `lune run z-nile/tests/validate-done` (the Luau
	-- that replaced z-nile/lib/proofcache.luau's validateDoneFast), so the fixture's tree carries it beside tests/lib
	local cpVal = process.exec(
		"cp",
		{ `{TOP}/z-nile/tests/validate-done.luau`, `{f.main}/z-nile/tests/validate-done.luau` }
	)
	t.assert(cpVal.ok, `cp z-nile/tests/validate-done.luau failed: {cpVal.stderr}`)
	fixture.git(f.main, { "add", "-A" })
	fixture.git(f.main, { "commit", "-q", "-m", "add z-nile/tests/lib" })
	fixture.git(f.main, { "push", "-q", "origin", "main" })
	fixture.git(f.other, { "pull", "-q", "origin", "main" })
	writeFile(f.main .. "/." .. "cache/globalTypes.d.luau", "-- stub defs v1\n")
	for _, r in rafts do
		if r.dispatchedReady then
			trEnvOk(f, f.main, { "ready", r.raft }, { ZN_DISPATCH = "1" })
		else
			trackerfix.trOk(f, f.main, { "ready", r.raft })
		end
	end
	return f
end

local function buildRaft(
	f: trackerfix.Fixture,
	raft: string,
	issue: string,
	files: { [string]: string },
	buildEnv: { [string]: string },
	emergentId: string?
): string
	local wt = trackerfix.trOk(f, f.main, { "worktree", raft })
	trackerfix.trOk(f, wt, { "start", raft })
	for rel, body in files do
		writeFile(`{wt}/{rel}`, body)
	end
	if emergentId then
		writeFile(
			`{wt}/.trackers/pickman/issues/active/{emergentId}/{emergentId}.md`,
			issueDoc(emergentId, raft, true, "draft")
		)
		writeFile(`{wt}/.trackers/pickman/issues/active/{emergentId}/check.sh`, CHECK_OK)
	end
	writeFile(
		`{wt}/.trackers/pickman/rafts/active/{raft}/final-review-001.md`,
		"# Final Review 001\n\nVerdict: approve\n"
	)
	fixture.git(wt, { "add", "-A" })
	fixture.git(wt, { "commit", "-q", "-m", `{issue} work` })
	trEnvOk(f, wt, { "finish", issue }, buildEnv)
	if emergentId then
		trackerfix.trOk(f, wt, { "start", raft })
		writeFile(`{wt}/pickman/src/emergent-{emergentId}.luau`, "--!strict\nreturn 99\n")
		fixture.git(wt, { "add", "-A" })
		fixture.git(wt, { "commit", "-q", "-m", `{emergentId} emergent work` })
		trEnvOk(f, wt, { "finish", emergentId }, buildEnv)
	end
	seal.trace(wt, raft)
	return wt
end

return t.spec("c0613 AC3: zn done proof receipt reuse and fast static validation", function(it)
	it(
		"zn done with real raft template check.sh reuses gate-affected, item-check, and promote-check receipts with zero luau-lsp and zero tests/run invocations (including emergent-member rafts) when origin/main has no blast-radius change and fast static done/ and promoted validation passes",
		function()
			t.assert(fs.isFile(`{TOP}/{GO_PROOF_CACHE}`), `missing {GO_PROOF_CACHE}`)
			local f = makeFixture("c0613-done-hit", {
				{ raft = "R0010", issue = "c0010", useTemplate = true },
				{ raft = "R0011", issue = "c0011", useTemplate = true, dispatchedReady = true },
			})
			local bin, fakeHome, toolLog = makeToolWrappers(f.base)
			local proofDir = `{f.base}/proofs`
			local gateLog = `{f.base}/gate.log`
			fs.writeDir(proofDir)
			local env = {
				HOME = fakeHome,
				PATH = `{bin}:{process.env.PATH or ""}`,
				ZN_PROOF_CACHE_DIR = proofDir,
				DONE_GATE_LOG = gateLog,
				TOOL_LOG = toolLog,
				PICKMAN_DONE_GATE = "1",
			}
			local buildEnv = table.clone(env)
			buildEnv.ZN_PROOF_CACHE = "off"

			-- 1. Real raft template check.sh (gate + member check.sh + promote-check): warm receipts then allowed post-trace commit
			local wt = buildRaft(
				f,
				"R0010",
				"c0010",
				{ ["pickman/src/one.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			seedGateReceipt(wt, "pickman", env)
			local warmPrep = trackerfix.tr(f, wt, { "check", "R0010" }, env)
			t.assert(warmPrep.ok, `warm check R0010 failed: {warmPrep.stdout}{warmPrep.stderr}`)

			-- Allowed post-trace tracker-only commit pushed to origin + tracker-only advance on origin/main
			writeFile(
				`{wt}/.trackers/pickman/rafts/active/R0010/final-review-002.md`,
				"# Final Review 002\n\nVerdict: approve\n"
			)
			fixture.git(wt, { "add", "-A" })
			fixture.git(wt, { "commit", "-q", "-m", "R0010: final-review-002" })
			fixture.git(wt, { "push", "-q", "origin", "R0010/1/c0010" })
			trackerfix.elsewhere(
				f,
				{ [".trackers/watch-passed"] = "tracker-advance\n" },
				"elsewhere: tracker-only"
			)

			fs.writeFile(gateLog, "")
			fs.writeFile(toolLog, "")
			local res = trackerfix.tr(f, wt, { "done", "R0010" }, env)
			t.assert(res.ok, `done R0010 failed: {res.stdout}{res.stderr}`)
			t.expect(has(res.stdout, "landed R0010")).toBe(true)
			t.expect(has(res.stdout, "proof receipt matched")).toBe(true)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(0)
			t.expect(countLines(toolLog, "luau-lsp|")).toBe(0)
			t.expect(countLines(toolLog, "tests-run|")).toBe(0)

			-- 2. Raft with an emergent member (emergent: true, design: draft, not in R0011.md issues:, finished on Layer 2)
			local wtEm = buildRaft(
				f,
				"R0011",
				"c0011",
				{ ["pickman/src/two.luau"] = "--!strict\nreturn 2\n" },
				buildEnv,
				"c0012"
			)
			seedGateReceipt(wtEm, "pickman", env)
			local warmEm = trackerfix.tr(f, wtEm, { "check", "R0011" }, env)
			t.assert(warmEm.ok, `warm check R0011 failed: {warmEm.stdout}{warmEm.stderr}`)
			fs.writeFile(gateLog, "")
			fs.writeFile(toolLog, "")
			local resEm = trackerfix.tr(f, wtEm, { "done", "R0011" }, env)
			t.assert(resEm.ok, `done R0011 (emergent) failed: {resEm.stdout}{resEm.stderr}`)
			t.expect(has(resEm.stdout, "landed R0011")).toBe(true)
			t.expect(has(resEm.stdout, "proof receipt matched")).toBe(true)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(0)
			t.expect(countLines(toolLog, "luau-lsp|")).toBe(0)
			t.expect(countLines(toolLog, "tests-run|")).toBe(0)
		end
	)

	it(
		"validateDoneFast and zn done reject and roll back on every fast-validation fault (invalid frontmatter, stale check.sh active path, bad provenance.md, missing --!strict, relative/disallowed/unresolved/dynamic require, repo-fence banned token or bad email, .cache collision, missing results.txt entry, broken watch.txt), and fall back to uncached check.sh --affected on blast-radius main advance, cross-project static mismatch, corrupt/symlinked receipt, missing promote-check receipt, or ZN_PROOF_CACHE=off",
		function()
			t.assert(fs.isFile(`{TOP}/{GO_PROOF_CACHE}`), `missing {GO_PROOF_CACHE}`)

			-- Part A: Direct deterministic validate-done CLI checks for EVERY validateDoneFast refusal branch
			if fs.isDir(VAL_BASE) then
				fs.removeDir(VAL_BASE)
			end
			fs.writeDir(VAL_BASE)
			local function makeValidDoneTree(sub: string): (string, { [string]: any })
				local root = `{VAL_BASE}/{sub}`
				writeFile(`{root}/z-nile/projects.toml`, REGISTRY)
				writeFile(`{root}/.luaurc`, fs.readFile(`{TOP}/.luaurc`))
				writeFile(`{root}/z-nile/.luaurc`, fs.readFile(`{TOP}/z-nile/.luaurc`))
				writeFile(`{root}/z-nile/tests/lib/t.luau`, "--!strict\nreturn {}\n")
				writeFile(
					`{root}/z-nile/tests/tooling/repo-fence.spec.luau`,
					fs.readFile(`{TOP}/z-nile/tests/tooling/repo-fence.spec.luau`)
				)
				writeFile(
					`{root}/z-nile/tests/lib/cachepaths.luau`,
					fs.readFile(`{TOP}/z-nile/tests/lib/cachepaths.luau`)
				)
				writeFile(
					`{root}/z-nile/tests/tooling/existing.spec.luau`,
					'--!strict\nlocal d = ".' .. 'cache/existing-fixture"\nreturn d\n'
				)
				writeFile(`{root}/z-nile/lib/target.luau`, "--!strict\nreturn 1\n")
				writeFile(`{root}/.trackers/z-nile/rafts/done/R0090/R0090.md`, raftDoc("R0090", "c0090"))
				writeFile(`{root}/.trackers/z-nile/rafts/done/R0090/check.sh`, CHECK_OK)
				writeFile(`{root}/.trackers/z-nile/issues/done/c0090/c0090.md`, issueDoc("c0090", "R0090"))
				writeFile(`{root}/.trackers/z-nile/issues/done/c0090/check.sh`, CHECK_OK)
				writeFile(
					`{root}/.trackers/z-nile/issues/done/c0090/provenance.md`,
					provDoc("c0090", "R0090")
				)
				writeFile(
					`{root}/.trackers/z-nile/issues/done/c0090/results.txt`,
					".trackers/z-nile/issues/active/c0090/acceptance/ok.spec.luau\n\tok\n"
				)
				writeFile(`{root}/z-nile/tests/acceptance/c0090/ok.spec.luau`, validSpec("ok"))
				writeFile(`{root}/z-nile/tests/acceptance/c0090/watch.txt`, "z-nile/lib/target.luau\n")
				return root,
					{
						root = root,
						project = "z-nile",
						home = "z-nile",
						checkResults = true,
						raft = {
							id = "R0090",
							doneDir = ".trackers/z-nile/rafts/done/R0090",
							activeDir = ".trackers/z-nile/rafts/active/R0090",
						},
						members = {
							{
								id = "c0090",
								doneDir = ".trackers/z-nile/issues/done/c0090",
								activeDir = ".trackers/z-nile/issues/active/c0090",
								promotedDir = "z-nile/tests/acceptance/c0090",
							},
						},
					}
			end

			local function runValidate(tag: string, payload: { [string]: any }): process.ExecResult
				local jpath = `{VAL_BASE}/{tag}.json`
				fs.writeFile(jpath, serde.encode("json" :: "json", payload))
				return process.exec(
					`{TOP}/zn`,
					{ "proof-cache", "validate-done", "--json", jpath },
					{ cwd = TOP }
				)
			end

			-- A0: clean baseline passes
			local _, okPayload = makeValidDoneTree("ok-base")
			local rOk = runValidate("ok-base", okPayload)
			t.assert(rOk.ok, `valid done fixture failed: {rOk.stdout}{rOk.stderr}`)

			-- A1: missing --!strict
			local r1Root, r1Pay = makeValidDoneTree("no-strict")
			writeFile(`{r1Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`, "return true\n")
			local r1 = runValidate("no-strict", r1Pay)
			t.expect(r1.ok).toBe(false)
			t.expect(has(r1.stdout .. r1.stderr, "--!strict")).toBe(true)

			-- A2: relative require
			local r2Root, r2Pay = makeValidDoneTree("rel-req")
			writeFile(
				`{r2Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				`--!strict\nlocal x = {REQ}("./helper")\nreturn x\n`
			)
			local r2 = runValidate("rel-req", r2Pay)
			t.expect(r2.ok).toBe(false)
			t.expect(has(r2.stdout .. r2.stderr, "relative")).toBe(true)

			-- A3: disallowed z-nile require
			local r3Root, r3Pay = makeValidDoneTree("bad-znile-req")
			writeFile(
				`{r3Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				`--!strict\nlocal s = {REQ}("{AT}znile/engine/store")\nreturn s\n`
			)
			local r3 = runValidate("bad-znile-req", r3Pay)
			t.expect(r3.ok).toBe(false)
			t.expect(has(r3.stdout .. r3.stderr, "@tests/lib")).toBe(true)

			-- A4: dynamic require
			local r4Root, r4Pay = makeValidDoneTree("dyn-req")
			writeFile(
				`{r4Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				`--!strict\nlocal name = "@tests/lib/t"\nlocal x = {REQ}(name)\nreturn x\n`
			)
			local r4 = runValidate("dyn-req", r4Pay)
			t.expect(r4.ok).toBe(false)
			t.expect(has(r4.stdout .. r4.stderr, "dynamic")).toBe(true)

			-- A5: unresolved alias target
			local r5Root, r5Pay = makeValidDoneTree("unres-alias")
			writeFile(
				`{r5Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				`--!strict\nlocal x = {REQ}("@tests/lib/nonexistent_helper_999")\nreturn x\n`
			)
			local r5 = runValidate("unres-alias", r5Pay)
			t.expect(r5.ok).toBe(false)
			t.expect(has(r5.stdout .. r5.stderr, "unresolved")).toBe(true)

			-- A6: repo-fence banned token in promoted spec (built by concatenation so this file stays clean)
			local bannedTok = "GIT_" .. "DIR"
			local r6Root, r6Pay = makeValidDoneTree("banned-tok")
			writeFile(
				`{r6Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				`--!strict\nlocal bad = "{bannedTok}"\nreturn bad\n`
			)
			local r6 = runValidate("banned-tok", r6Pay)
			t.expect(r6.ok).toBe(false)
			t.expect(has(r6.stdout .. r6.stderr, bannedTok)).toBe(true)

			-- A7: non-@example.invalid commit identity (built by concatenation so this file stays clean)
			local badEmailLine = "user.em" .. "ail=dev" .. "@" .. "example.org"
			local r7Root, r7Pay = makeValidDoneTree("bad-email")
			writeFile(
				`{r7Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				`--!strict\nlocal s = "{badEmailLine}"\nreturn s\n`
			)
			local r7 = runValidate("bad-email", r7Pay)
			t.expect(r7.ok).toBe(false)
			t.expect(has(r7.stdout .. r7.stderr, "example.invalid")).toBe(true)

			-- A8: spec-isolation .cache/<dir> collision
			local r8Root, r8Pay = makeValidDoneTree("cache-collision")
			writeFile(
				`{r8Root}/z-nile/tests/acceptance/c0090/ok.spec.luau`,
				'--!strict\nlocal d = ".' .. 'cache/existing-fixture"\nreturn d\n'
			)
			local r8 = runValidate("cache-collision", r8Pay)
			t.expect(r8.ok).toBe(false)
			t.expect(has(r8.stdout .. r8.stderr, "existing-fixture")).toBe(true)

			-- A9: missing results.txt coverage
			local r9Root, r9Pay = makeValidDoneTree("missing-results")
			writeFile(`{r9Root}/.trackers/z-nile/issues/done/c0090/results.txt`, "")
			local r9 = runValidate("missing-results", r9Pay)
			t.expect(r9.ok).toBe(false)
			t.expect(has(r9.stdout .. r9.stderr, "results.txt")).toBe(true)

			-- A10: broken watch.txt (missing target path)
			local r10Root, r10Pay = makeValidDoneTree("bad-watch")
			writeFile(
				`{r10Root}/z-nile/tests/acceptance/c0090/watch.txt`,
				".trackers/z-nile/issues/active/c0090/missing.luau\n"
			)
			local r10 = runValidate("bad-watch", r10Pay)
			t.expect(r10.ok).toBe(false)
			t.expect(has(r10.stdout .. r10.stderr, "watch.txt")).toBe(true)

			-- A11: stale /active/ path in moved done/ check.sh
			local r11Root, r11Pay = makeValidDoneTree("stale-active")
			writeFile(
				`{r11Root}/.trackers/z-nile/issues/done/c0090/check.sh`,
				CHECK_OK .. "# .trackers/z-nile/issues/active/c0090/acceptance/ok.spec.luau\n"
			)
			local r11 = runValidate("stale-active", r11Pay)
			t.expect(r11.ok).toBe(false)
			t.expect(has(r11.stdout .. r11.stderr, "active/")).toBe(true)

			-- A12: invalid done/ frontmatter (non-emergent member with design: draft)
			local r12Root, r12Pay = makeValidDoneTree("bad-frontmatter")
			writeFile(
				`{r12Root}/.trackers/z-nile/issues/done/c0090/c0090.md`,
				issueDoc("c0090", "R0090", false, "draft")
			)
			local r12 = runValidate("bad-frontmatter", r12Pay)
			t.expect(r12.ok).toBe(false)
			t.expect(has(r12.stdout .. r12.stderr, "c0090.md")).toBe(true)

			-- A13: invalid provenance.md
			local r13Root, r13Pay = makeValidDoneTree("bad-prov")
			writeFile(`{r13Root}/.trackers/z-nile/issues/done/c0090/provenance.md`, "# broken\n")
			local r13 = runValidate("bad-prov", r13Pay)
			t.expect(r13.ok).toBe(false)
			t.expect(has(r13.stdout .. r13.stderr, "provenance.md")).toBe(true)

			-- A14: emergent member with design: draft and absent from R0090.md issues: passes
			local r14Root, r14Pay = makeValidDoneTree("emergent-ok")
			writeFile(
				`{r14Root}/.trackers/z-nile/issues/done/c0091/c0091.md`,
				issueDoc("c0091", "R0090", true, "draft")
			)
			writeFile(`{r14Root}/.trackers/z-nile/issues/done/c0091/check.sh`, CHECK_OK)
			writeFile(`{r14Root}/.trackers/z-nile/issues/done/c0091/provenance.md`, provDoc("c0091", "R0090"))
			table.insert(r14Pay.members, {
				id = "c0091",
				doneDir = ".trackers/z-nile/issues/done/c0091",
				activeDir = ".trackers/z-nile/issues/active/c0091",
				promotedDir = "",
			})
			local r14 = runValidate("emergent-ok", r14Pay)
			t.assert(r14.ok, `emergent member validation failed: {r14.stdout}{r14.stderr}`)

			-- Part B: End-to-end zn done rollback and fallback checks
			local badSpec = `--!strict\nlocal bad = {REQ}("./relative")\nreturn bad\n`
			local bannedSpec = `--!strict\nlocal bad = "{bannedTok}"\nreturn bad\n`
			local f = makeFixture("c0613-done-guards", {
				{ raft = "R0020", issue = "c0020", spec = badSpec },
				{ raft = "R0021", issue = "c0021" },
				{ raft = "R0022", issue = "c0022" },
				{ raft = "R0023", issue = "c0023" },
				{ raft = "R0024", issue = "c0024", spec = bannedSpec },
				{ raft = "R0025", issue = "c0025" },
				{ raft = "R0026", issue = "c0026" },
				{ raft = "R0027", issue = "c0027" },
				{ raft = "R0028", issue = "c0028", noSpec = true },
			})
			local bin, fakeHome, toolLog = makeToolWrappers(f.base)
			local proofDir = `{f.base}/proofs`
			local gateLog = `{f.base}/gate.log`
			fs.writeDir(proofDir)
			local env = {
				HOME = fakeHome,
				PATH = `{bin}:{process.env.PATH or ""}`,
				ZN_PROOF_CACHE_DIR = proofDir,
				DONE_GATE_LOG = gateLog,
				TOOL_LOG = toolLog,
				PICKMAN_DONE_GATE = "1",
			}
			local buildEnv = table.clone(env)
			buildEnv.ZN_PROOF_CACHE = "off"

			-- B1. Bad promoted spec (relative require) -> rollback without running gate
			local wtBad = buildRaft(
				f,
				"R0020",
				"c0020",
				{ ["pickman/src/bad.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			seedGateReceipt(wtBad, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtBad, { "promote-check", "R0020" }, env).ok,
				"seed promote-check R0020"
			)
			fs.writeFile(gateLog, "")
			local resBad = trackerfix.tr(f, wtBad, { "done", "R0020" }, env)
			t.expect(resBad.ok).toBe(false)
			t.expect(has(resBad.stderr, "rolled back")).toBe(true)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(0)

			-- B2. Promoted spec containing banned repo-fence token -> rollback without running gate
			local wtBan = buildRaft(
				f,
				"R0024",
				"c0024",
				{ ["pickman/src/ban.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			seedGateReceipt(wtBan, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtBan, { "promote-check", "R0024" }, env).ok,
				"seed promote-check R0024"
			)
			fs.writeFile(gateLog, "")
			local resBan = trackerfix.tr(f, wtBan, { "done", "R0024" }, env)
			t.expect(resBan.ok).toBe(false)
			t.expect(has(resBan.stderr, "rolled back")).toBe(true)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(0)

			-- B3. Missing promote-check receipt -> falls back to uncached check.sh --affected
			local wtNoProm = buildRaft(
				f,
				"R0025",
				"c0025",
				{ ["pickman/src/noprom.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			seedGateReceipt(wtNoProm, "pickman", env)
			fs.writeFile(gateLog, "")
			local resNoProm = trackerfix.tr(f, wtNoProm, { "done", "R0025" }, env)
			t.assert(resNoProm.ok, `done R0025 failed: {resNoProm.stdout}{resNoProm.stderr}`)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(1)

			-- B4. --project pickman receipt alone does NOT satisfy zn done when raftDiff also touched registered arcade/
			local wtCross = buildRaft(f, "R0026", "c0026", {
				["pickman/src/cross.luau"] = "--!strict\nreturn 1\n",
				["arcade/src/shared/lib.luau"] = "--!strict\nreturn 2\n",
			}, buildEnv)
			seedGateReceipt(wtCross, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtCross, { "promote-check", "R0026" }, env).ok,
				"seed promote-check R0026"
			)
			fs.writeFile(gateLog, "")
			local resCross = trackerfix.tr(f, wtCross, { "done", "R0026" }, env)
			t.assert(resCross.ok, `done R0026 failed: {resCross.stdout}{resCross.stderr}`)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(1)

			-- B5. Blast-radius origin/main advance -> falls back to check.sh --affected
			local wtAdv = buildRaft(
				f,
				"R0021",
				"c0021",
				{ ["pickman/src/adv.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			seedGateReceipt(wtAdv, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtAdv, { "promote-check", "R0021" }, env).ok,
				"seed promote-check R0021"
			)
			trackerfix.elsewhere(
				f,
				{ ["pickman/src/main-blast.luau"] = "--!strict\nreturn 9\n" },
				"elsewhere: pickman blast"
			)
			fs.writeFile(gateLog, "")
			local resAdv = trackerfix.tr(f, wtAdv, { "done", "R0021" }, env)
			t.assert(resAdv.ok, `done R0021 failed: {resAdv.stdout}{resAdv.stderr}`)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(1)

			-- B6. Corrupt receipt -> fails closed and runs check.sh --affected
			local wtCorrupt = buildRaft(
				f,
				"R0022",
				"c0022",
				{ ["pickman/src/cor.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			local corKey = seedGateReceipt(wtCorrupt, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtCorrupt, { "promote-check", "R0022" }, env).ok,
				"seed promote-check R0022"
			)
			fs.writeFile(`{proofDir}/{corKey}.json`, "{not-valid-json")
			fs.writeFile(gateLog, "")
			local resCor = trackerfix.tr(f, wtCorrupt, { "done", "R0022" }, env)
			t.assert(resCor.ok, `done R0022 failed: {resCor.stdout}{resCor.stderr}`)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(1)

			-- B7. Symlinked receipt -> fails closed and runs check.sh --affected
			local wtSym = buildRaft(
				f,
				"R0027",
				"c0027",
				{ ["pickman/src/sym.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			local symKey = seedGateReceipt(wtSym, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtSym, { "promote-check", "R0027" }, env).ok,
				"seed promote-check R0027"
			)
			local decoy = `{proofDir}/sym-decoy.txt`
			local origJson = fs.readFile(`{proofDir}/{symKey}.json`)
			fs.writeFile(decoy, origJson)
			fs.removeFile(`{proofDir}/{symKey}.json`)
			t.assert(process.exec("ln", { "-s", decoy, `{proofDir}/{symKey}.json` }).ok, "ln -s receipt")
			fs.writeFile(gateLog, "")
			local resSym = trackerfix.tr(f, wtSym, { "done", "R0027" }, env)
			t.assert(resSym.ok, `done R0027 failed: {resSym.stdout}{resSym.stderr}`)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(1)

			-- B8. Watch entry pointing to active/ path preserved inside finish commit disappears on move -> rollback
			local wtWatch = buildRaft(f, "R0028", "c0028", {
				[".trackers/pickman/issues/active/c0028/notes.md"] = "active note\n",
				[".trackers/pickman/issues/active/c0028/acceptance/watch.txt"] = ".trackers/pickman/issues/active/c0028/notes.md\n",
			}, buildEnv)
			seedGateReceipt(wtWatch, "pickman", env)
			fs.writeFile(gateLog, "")
			local resWatch = trackerfix.tr(f, wtWatch, { "done", "R0028" }, env)
			t.expect(resWatch.ok).toBe(false)
			t.expect(has(resWatch.stderr, "watch.txt")).toBe(true)
			t.expect(has(resWatch.stderr, "rolled back")).toBe(true)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(0)

			-- B9. ZN_PROOF_CACHE=off -> bypasses valid receipt and runs check.sh --affected
			local wtOff = buildRaft(
				f,
				"R0023",
				"c0023",
				{ ["pickman/src/off.luau"] = "--!strict\nreturn 1\n" },
				buildEnv
			)
			seedGateReceipt(wtOff, "pickman", env)
			t.assert(
				trackerfix.tr(f, wtOff, { "promote-check", "R0023" }, env).ok,
				"seed promote-check R0023"
			)
			local offEnv = table.clone(env)
			offEnv.ZN_PROOF_CACHE = "off"
			fs.writeFile(gateLog, "")
			local resOff = trackerfix.tr(f, wtOff, { "done", "R0023" }, offEnv)
			t.assert(resOff.ok, `done R0023 failed: {resOff.stdout}{resOff.stderr}`)
			t.expect(countLines(gateLog, "DONE_GATE_RAN")).toBe(1)

			if fs.isDir(VAL_BASE) then
				fs.removeDir(VAL_BASE)
			end
		end
	)
end)
