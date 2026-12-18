--!strict
-- d0651 AC1: nested ./zn dispatch with z-nile/bin (or symlinked wrappers) first on PATH
-- resolves ZN_REAL_GIT and ZN_REAL_GH to the non-wrapper binaries on PATH without dropping
-- shared PATH dirs or falling back off-PATH when none exist.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0651-nested-dispatch.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local function makeExec(path: string, body: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(path, body)
	t.expect(process.exec("chmod", { "+x", path }).ok).toBe(true)
end

local function makeMinSysBin(dir: string)
	fs.writeDir(dir)
	local tools = {
		"awk",
		"basename",
		"bash",
		"cat",
		"chmod",
		"cp",
		"date",
		"dirname",
		"env",
		"find",
		"grep",
		"head",
		"kill",
		"ln",
		"ls",
		"mkdir",
		"mktemp",
		"mv",
		"perl",
		"printf",
		"ps",
		"pwd",
		"readlink",
		"rm",
		"sed",
		"sh",
		"sleep",
		"sort",
		"tail",
		"test",
		"touch",
		"tr",
		"uname",
		"wc",
		"xargs",
		"xattr",
	}
	for _, name in tools do
		local found = trim(process.exec("sh", { "-c", `command -v {name} 2>/dev/null || true` }).stdout)
		if found ~= "" and fs.isFile(found) then
			process.exec("ln", { "-sf", found, `{dir}/{name}` })
		end
	end
end

local MODELS = [[
[dispatch]
stall_seconds = 60
tool_seconds = 120

[roles.design]
model = "claude-opus-5-5"
cli = "claude"
runtime = "claude-cli"
rank = 3
max_tokens = 5000
effort = "high"
fallbacks = []
]]

local ISSUE_DOC = table.concat({
	"---",
	"id: c0010",
	"type: chore",
	"title: wrapper loop fixture",
	"slug: wrapper-loop-fixture",
	"raft:",
	"depends_on: []",
	"emergent: false",
	"design: draft",
	"created: 2026-12-17",
	"status: new-a-b-c",
	"---",
	"",
	"# c0010",
	"",
	"## Problem",
	"Verify nested dispatch wrapper exclusion.",
	"",
	"## Non-goals",
	"none",
	"",
	"## Solution",
	"Skip z-nile/bin when resolving real git and gh.",
	"",
}, "\n")

local function fakeClaudeBody(logFile: string): string
	return table.concat({
		"#!/bin/sh",
		`printf 'ZN_REAL_GIT=%s\nZN_REAL_GH=%s\nPATH=%s\n' "$ZN_REAL_GIT" "$ZN_REAL_GH" "$PATH" > '{logFile}'`,
		[[echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":2},"content":[{"type":"text","text":"ok"}]}}']],
		[[echo '{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m":{"inputTokens":10,"cacheCreationInputTokens":0,"cacheReadInputTokens":0,"outputTokens":2}}}']],
	}, "\n") .. "\n"
end

return t.spec("d0651 AC1: nested dispatch skips z-nile wrappers on PATH", function(it)
	it(
		"nested ./zn dispatch with bin/ wrappers first on PATH resolves ZN_REAL_GIT and ZN_REAL_GH to non-wrapper binaries",
		function()
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0651-nested-dispatch`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local f = trackerfix.new("d0651-nested-dispatch/fx", {
				[".models.toml"] = MODELS,
				[".trackers/z-nile/issues/c0010/c0010.md"] = ISSUE_DOC,
			}, { noLessons = true })

			local fakeBin = `{base}/fake-bin`
			local fakeGhBin = `{base}/fake-gh-bin`
			local fakeGh = `{fakeGhBin}/gh`
			makeExec(fakeGh, '#!/bin/sh\necho "fake-gh $*"\n')

			local realGit = trim(process.exec("sh", { "-c", "command -v git" }).stdout)
			local customGitBin = `{base}/real-git-bin`
			local customGit = `{customGitBin}/git`
			makeExec(customGit, `#!/bin/sh\nexec '{realGit}' "$@"\n`)

			local logFile = `{base}/step-env.log`
			local tokenFile = `{base}/agent-token`
			fs.writeFile(tokenFile, "fake-agent-token\n")
			makeExec(`{fakeBin}/claude`, fakeClaudeBody(logFile))

			local physCustomGit = `{fixture.physical(customGitBin) :: string}/git`
			local physFakeGh = `{fixture.physical(fakeGhBin) :: string}/gh`
			local znBinDir = `{f.main}/z-nile/bin`

			-- 1. Nested dispatch: parent step passed z-nile/bin first on PATH plus ZN_REAL_GIT / ZN_REAL_GH.
			local r1 = fixture.exec(f.main, `{f.main}/zn`, { "dispatch", "z-design", "c0010" }, {
				env = {
					PATH = `{znBinDir}:{fakeBin}:{fakeGhBin}:{customGitBin}:/usr/bin:/bin`,
					ZN_REAL_GIT = physCustomGit,
					ZN_REAL_GH = physFakeGh,
					ZN_AGENT_TOKEN_FILE = tokenFile,
					ZN_TOP = f.main,
					ZN_CWD = "",
				},
			})
			t.assert(
				fs.isFile(logFile),
				`nested dispatch did not invoke fake claude CLI (code={r1.code}):\n{r1.stdout}\n{r1.stderr}`
			)
			local logged = fs.readFile(logFile)
			local gotGit = string.match(logged, "ZN_REAL_GIT=([^\n]*)") or ""
			local gotGh = string.match(logged, "ZN_REAL_GH=([^\n]*)") or ""
			local gotPath = string.match(logged, "PATH=([^\n]*)") or ""
			t.expect(gotGit).toBe(physCustomGit)
			t.expect(gotGh).toBe(physFakeGh)
			t.expect(has(gotGit, "z-nile/bin")).toBe(false)
			t.expect(has(gotGh, "z-nile/bin")).toBe(false)
			local _, secondBin = string.find(gotPath, `{znBinDir}:`, 2, true)
			t.expect(secondBin == nil).toBe(true)

			-- 2. Symlinked wrapper dir is stripped, while a shared PATH dir holding BOTH claude and
			-- symlinked wrappers stays on PATH (so claude is found) and ResolveRealBinInDir skips the
			-- symlinked git/gh wrappers in favor of later real binaries.
			local symBinDir = `{base}/sym-bin`
			t.expect(process.exec("ln", { "-s", znBinDir, symBinDir }).ok).toBe(true)
			local mixedBin = `{base}/mixed-bin`
			fs.writeDir(mixedBin)
			makeExec(`{mixedBin}/claude`, fakeClaudeBody(logFile))
			t.expect(process.exec("ln", { "-s", `{znBinDir}/git`, `{mixedBin}/git` }).ok).toBe(true)
			t.expect(process.exec("ln", { "-s", `{znBinDir}/gh`, `{mixedBin}/gh` }).ok).toBe(true)
			fs.removeFile(logFile)
			local r2 = fixture.exec(f.main, `{f.main}/zn`, { "dispatch", "z-design", "c0010" }, {
				env = {
					PATH = `{symBinDir}:{mixedBin}:{fakeGhBin}:{customGitBin}:/usr/bin:/bin`,
					ZN_REAL_GIT = physCustomGit,
					ZN_REAL_GH = physFakeGh,
					ZN_AGENT_TOKEN_FILE = tokenFile,
					ZN_TOP = f.main,
					ZN_CWD = "",
				},
			})
			t.assert(
				fs.isFile(logFile),
				`shared mixed-bin dispatch did not invoke claude from mixed-bin (code={r2.code}):\n{r2.stdout}\n{r2.stderr}`
			)
			local logged2 = fs.readFile(logFile)
			local gotGit2 = string.match(logged2, "ZN_REAL_GIT=([^\n]*)") or ""
			local gotGh2 = string.match(logged2, "ZN_REAL_GH=([^\n]*)") or ""
			t.expect(gotGit2).toBe(physCustomGit)
			t.expect(gotGh2).toBe(physFakeGh)

			-- 3. When no non-wrapper git or gh exists on PATH (minimal POSIX bin without /usr/bin,
			-- git, or gh), ZN_REAL_GIT and ZN_REAL_GH are set to "" rather than falling back off-PATH.
			local minSysBin = `{base}/min-sys-bin`
			makeMinSysBin(minSysBin)
			fs.removeFile(logFile)
			local r3 = fixture.exec(f.main, `{f.main}/zn`, { "dispatch", "z-design", "c0010" }, {
				env = {
					PATH = `{znBinDir}:{fakeBin}:{minSysBin}`,
					ZN_REAL_GIT = physCustomGit,
					ZN_REAL_GH = physFakeGh,
					ZN_AGENT_TOKEN_FILE = tokenFile,
					ZN_TOP = f.main,
					ZN_CWD = "",
				},
			})
			t.assert(
				fs.isFile(logFile),
				`empty-fallback dispatch did not invoke fake claude CLI (code={r3.code}):\n{r3.stdout}\n{r3.stderr}`
			)
			local logged3 = fs.readFile(logFile)
			local gotGit3 = string.match(logged3, "ZN_REAL_GIT=([^\n]*)") or ""
			local gotGh3 = string.match(logged3, "ZN_REAL_GH=([^\n]*)") or ""
			t.expect(gotGit3).toBe("")
			t.expect(gotGh3).toBe("")
		end
	)
end)
