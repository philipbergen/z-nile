--!strict
-- d0634 AC5: `z-nile/engine/dispatcher.luau` and Go `internal/cmd/dispatch` resolve `ZN_REAL_GIT`
-- and step `PATH` to prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin
-- while keeping `z-nile/bin` first and preserving any earlier `git` on PATH.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0634-dispatch-gitpath.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local CLT_DIR = "/Library/Developer/CommandLineTools/usr/bin"
local XCODE_DIR = "/Applications/Xcode.app/Contents/Developer/usr/bin"

local function expectedDevGit(): (string?, string?)
	if process.os ~= "macos" then
		return nil, nil
	end
	if fs.isFile(`{CLT_DIR}/git`) then
		return CLT_DIR, `{CLT_DIR}/git`
	end
	if fs.isFile(`{XCODE_DIR}/git`) then
		return XCODE_DIR, `{XCODE_DIR}/git`
	end
	return nil, nil
end

local function makeExec(path: string, body: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir then
		fs.writeDir(dir)
	end
	fs.writeFile(path, body)
	process.exec("chmod", { "+x", path })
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
	"title: dispatch git path fixture",
	"slug: dispatch-git-path-fixture",
	"raft:",
	"depends_on: []",
	"emergent: false",
	"design: draft",
	"created: 2026-12-15",
	"status: new-a-b-c",
	"---",
	"",
	"# c0010",
	"",
	"## Problem",
	"Verify dispatcher ZN_REAL_GIT.",
	"",
	"## Non-goals",
	"none",
	"",
	"## Solution",
	"Prefer real Mach-O git.",
	"",
}, "\n")

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = process.env.TMPDIR or tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local DISPATCH_GO_TEST = [==[
package dispatch

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestD0634DispatchStepRealGitPrefersDarwinMachOGit(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin-only")
	}
	want := ""
	for _, cand := range []string{
		"/Library/Developer/CommandLineTools/usr/bin/git",
		"/Applications/Xcode.app/Contents/Developer/usr/bin/git",
	} {
		if st, err := os.Stat(cand); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			want = cand
			break
		}
	}
	if want == "" {
		t.Skip("no developer-dir git on host")
	}

	d := &dispatcher{
		root: t.TempDir(),
		env:  guardutil.Env{Environ: []string{"PATH=/usr/bin:/bin"}},
	}
	if got := d.realTool("", "git"); got != want {
		t.Fatalf("realTool(git) with PATH=/usr/bin:/bin = %q, want %q", got, want)
	}
	rp := d.realPath()
	wantDir := filepath.Dir(want)
	devIdx := strings.Index(rp, wantDir)
	usrIdx := strings.Index(rp, "/usr/bin")
	if devIdx < 0 || usrIdx < 0 || devIdx > usrIdx {
		t.Fatalf("realPath() = %q, want %s ahead of /usr/bin", rp, wantDir)
	}

	// Earlier custom git on PATH must still win.
	customDir := t.TempDir()
	customGit := filepath.Join(customDir, "git")
	if err := os.WriteFile(customGit, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dCustom := &dispatcher{
		root: t.TempDir(),
		env:  guardutil.Env{Environ: []string{"PATH=" + customDir + ":/usr/bin:/bin"}},
	}
	if got := dCustom.realTool("", "git"); got != customGit {
		if realCustom, err := filepath.EvalSymlinks(customGit); err != nil || got != realCustom {
			t.Fatalf("realTool(git) with earlier custom git = %q, want %q", got, customGit)
		}
	}
}
]==]

-- Build a clean PATH that has lune + fakes + /usr/bin:/bin (omitting developer-dir git) to test dispatcher's own rewrite.
local function pathWithoutDevGit(prefixDirs: { string }): string
	local out: { string } = {}
	for _, d in prefixDirs do
		if d ~= "" then
			table.insert(out, d)
		end
	end
	local lune = trim(process.exec("sh", { "-c", "command -v lune" }).stdout)
	local luneDir = string.match(lune, "^(.*)/[^/]+$")
	if luneDir and luneDir ~= "" then
		table.insert(out, luneDir)
	end
	for seg in string.gmatch(process.env.PATH or "", "[^:]+") do
		if string.find(seg, "open-guard", 1, true) ~= nil then
			table.insert(out, seg)
		end
	end
	table.insert(out, "/usr/bin")
	table.insert(out, "/bin")
	return table.concat(out, ":")
end

return t.spec("d0634 AC5: dispatcher prefers real Mach-O git ahead of /usr/bin/git on Darwin", function(it)
	it(
		"AC5: Luau dispatcher sets ZN_REAL_GIT to real Mach-O git and places developer-dir ahead of /usr/bin while preserving earlier custom git",
		function()
			local devDir, devGit = expectedDevGit()
			if not devDir or not devGit then
				t.assert(true, "skip: host has no Darwin developer-dir git")
				return
			end

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0634-dispatch-gitpath/luau`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)

			local f = trackerfix.new("d0634-dispatch-gitpath/fx", {
				[".models.toml"] = MODELS,
				[".trackers/z-nile/issues/c0010/c0010.md"] = ISSUE_DOC,
			}, { noLessons = true })

			local fakeDir = `{base}/fakes`
			local logFile = `{base}/step-env.log`
			local tokenFile = `{base}/agent-token`
			fs.writeFile(tokenFile, "fake-agent-token\n")
			makeExec(`{fakeDir}/claude`, table.concat({
				"#!/bin/sh",
				`printf 'ZN_REAL_GIT=%s\nPATH=%s\n' "$ZN_REAL_GIT" "$PATH" > '{logFile}'`,
				[[echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":2},"content":[{"type":"text","text":"ok"}]}}']],
				[[echo '{"type":"result","subtype":"success","is_error":false,"modelUsage":{"m":{"inputTokens":10,"cacheCreationInputTokens":0,"cacheReadInputTokens":0,"outputTokens":2}}}']],
			}, "\n") .. "\n")

			-- 1. Invoke engine directly via lune (so zn's own PATH rewrite does not mask dispatcher.luau's own rule).
			local r1 = process.exec(
				"lune",
				{ "run", `{f.main}/z-nile/engine/main`, "--", "dispatch", "z-design", "c0010" },
				{
					cwd = f.main,
					env = {
						PATH = pathWithoutDevGit({ fakeDir }),
						ZN_AGENT_TOKEN_FILE = tokenFile,
						ZN_TOP = f.main,
						ZN_CWD = "",
					},
				}
			)
			t.expect(fs.isFile(logFile)).toBe(true)
			local logged = fs.readFile(logFile)
			local gotRealGit = string.match(logged, "ZN_REAL_GIT=([^\n]*)") or ""
			local gotPath = string.match(logged, "PATH=([^\n]*)") or ""
			t.expect(gotRealGit).toBe(devGit)
			-- z-nile/bin must stay first on PATH, and devDir must precede /usr/bin.
			local binPos = string.find(gotPath, `{f.main}/z-nile/bin:`, 1, true)
			t.expect(binPos).toBe(1)
			local devPos = string.find(gotPath, `:{devDir}:`, 1, true)
			local usrPos = string.find(gotPath, ":/usr/bin:", 1, true)
			t.expect(devPos ~= nil and usrPos ~= nil and devPos < usrPos).toBe(true)
			-- Ensure dispatch command ran cleanly without crashing before launching the fake CLI.
			t.expect(r1.code == 0 or r1.code == 1).toBe(true)

			-- 2. When an earlier custom git exists ahead of /usr/bin, ZN_REAL_GIT resolves to that custom git.
			local customBin = `{base}/custom-git-bin`
			local customGit = `{customBin}/git`
			makeExec(customGit, `#!/bin/sh\nexec '{devGit}' "$@"\n`)
			fs.removeFile(logFile)
			process.exec(
				"lune",
				{ "run", `{f.main}/z-nile/engine/main`, "--", "dispatch", "z-design", "c0010" },
				{
					cwd = f.main,
					env = {
						PATH = pathWithoutDevGit({ fakeDir, customBin }),
						ZN_AGENT_TOKEN_FILE = tokenFile,
						ZN_TOP = f.main,
						ZN_CWD = "",
					},
				}
			)
			t.expect(fs.isFile(logFile)).toBe(true)
			local logged2 = fs.readFile(logFile)
			local gotRealGit2 = string.match(logged2, "ZN_REAL_GIT=([^\n]*)") or ""
			local physCustom = fixture.physical(customBin) :: string
			t.expect(gotRealGit2).toBe(`{physCustom}/git`)
		end
	)

	it("AC5: Go internal/cmd/dispatch resolves real Mach-O git ahead of /usr/bin/git on Darwin", function()
		local home = fixture.physical(".") :: string
		local base = `{home}/.cache/d0634-dispatch-gitpath/go-run`
		if fs.isDir(base) then
			fs.removeDir(base)
		end
		fs.writeDir(base)
		local godir = `{base}/go`
		local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
		t.expect(cp.ok).toBe(true)
		fs.writeFile(`{godir}/internal/cmd/dispatch/d0634_acceptance_test.go`, DISPATCH_GO_TEST)
		local res = runGoTest(
			godir,
			goEnv(base),
			{ "-v", "-count=1", "-run", "^TestD0634", "./internal/cmd/dispatch" }
		)
		if not res.ok then
			error(`Go internal/cmd/dispatch acceptance failed:\n{res.stdout}\n{res.stderr}`, 2)
		end
		t.expect(
			string.find(res.stdout, "--- PASS: TestD0634DispatchStepRealGitPrefersDarwinMachOGit ", 1, true)
					~= nil
				or string.find(
						res.stdout,
						"--- SKIP: TestD0634DispatchStepRealGitPrefersDarwinMachOGit ",
						1,
						true
					)
					~= nil
		).toBe(true)
	end)
end)
