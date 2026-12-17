--!strict
-- watchmap.Capture on a layer that touches several z-nile/engine/cmd/*.luau files (c0441 design F2, final review 001
-- F2): over the bound (more than half of the command modules, as a split or a sweep touches) a tooling spec's watch
-- file gains only the command modules the spec already watches or references, not every touched one; at or below it
-- (an ordinary two-command layer) the watch gains every touched source, zz-test's Capture union.
-- c0524: the capture is Go's (z-nile/go/internal/watchmap, which `./zn finish` and `./zn salvage` run). This spec
-- builds a .cache fixture checkout with its own command modules and a probe spec, and calls watchmap.Capture on it
-- from a probe test compiled in a .cache copy of the packages it needs; the real tree is only read.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0441-capture-multi`

-- the fixture's command modules: two of them (done, land) is at or below half
local CMDS = { "check", "commit", "done", "land", "ready", "start", "stop" }
local SPEC = '--!strict\nlocal DONE = "z-nile/engine/cmd/done.luau"\nreturn DONE\n'
local REGISTRY = 'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'

-- the probe: one Capture over the fixture (C0441_ROOT) of the layer's paths (C0441_PATHS, one per line)
local PROBE = table.concat({
	"package watchmap",
	"",
	"import (",
	'\t"context"',
	'\t"io"',
	'\t"os"',
	'\t"strings"',
	'\t"testing"',
	")",
	"",
	"func TestC0441CaptureProbe(t *testing.T) {",
	"\tpaths := []string{}",
	'\tfor _, p := range strings.Split(os.Getenv("C0441_PATHS"), "\\n") {',
	'\t\tif p != "" {',
	"\t\t\tpaths = append(paths, p)",
	"\t\t}",
	"\t}",
	'\terr := Capture(context.Background(), os.Getenv("C0441_ROOT"), os.Environ(), "c9999", "z-nile/no-such-item/acceptance", paths, io.Discard)',
	"\tif err != nil {",
	"\t\tt.Fatal(err)",
	"\t}",
	"}",
	"",
}, "\n")

local function write(path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, text)
end

local function goEnv(): { [string]: string }
	fs.writeDir(`{BASE}/home`)
	return {
		HOME = `{BASE}/home`,
		GOCACHE = `{HERE}/.cache/go-build`,
		GOPATH = `{BASE}/gopath`,
		GOFLAGS = "",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		CGO_ENABLED = "0",
	}
end

-- the module's go.mod and every package watchmap needs, copied under BASE, with the probe test added
local function goCopy(env: { [string]: string }): string
	local src = `{TOP}/z-nile/go`
	local list = process.exec(
		"go",
		{ "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./internal/watchmap" },
		{ cwd = src, env = env }
	)
	t.assert(list.ok, `go list failed: {list.stderr}`)
	local dest = `{BASE}/go`
	fs.writeDir(dest)
	fs.writeFile(`{dest}/go.mod`, fs.readFile(`{src}/go.mod`))
	for line in string.gmatch(list.stdout, "[^\n]+") do
		local rel = string.match(line, "^znile/(.+)$")
		if rel then
			fs.writeDir(`{dest}/{rel}`)
			local cp = process.exec("cp", { "-R", `{src}/{rel}/.`, `{dest}/{rel}/` })
			t.assert(cp.ok, `cp {rel}: {cp.stderr}`)
		end
	end
	fs.writeFile(`{dest}/internal/watchmap/c0441_probe_test.go`, PROBE)
	return dest
end

local function capture(godir: string, env: { [string]: string }, repo: string, paths: { string })
	local runEnv = table.clone(env)
	runEnv.C0441_ROOT = repo
	runEnv.C0441_PATHS = table.concat(paths, "\n")
	local r = process.exec(
		"go",
		{ "test", "-count=1", "-run", "^TestC0441CaptureProbe$", "./internal/watchmap" },
		{ cwd = godir, env = runEnv }
	)
	t.assert(r.ok, `the capture probe failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
end

local function lines(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

return t.spec(
	"watchcmd.capture filters unrelated command modules only in a layer over the bound",
	function(it)
		it(
			"a two-command layer adds both touched modules; a layer over the bound adds only the referenced one",
			function()
				if fs.isDir(BASE) then
					fs.removeDir(BASE)
				end
				local repo = `{BASE}/repo`
				write(`{repo}/z-nile/projects.toml`, REGISTRY)
				write(`{repo}/z-nile/lib/sh.luau`, "--!strict\nreturn {}\n")
				for _, name in CMDS do
					write(`{repo}/z-nile/engine/cmd/{name}.luau`, "--!strict\nreturn {}\n")
				end
				write(`{repo}/z-nile/tests/tooling/probe.spec.luau`, SPEC)
				write(`{repo}/z-nile/tests/tooling/probe.watch.txt`, "z-nile/lib/sh.luau\n")
				t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init")

				t.expect(fs.isFile(`{repo}/z-nile/engine/cmd/done.luau`)).toBe(true)
				t.expect(fs.isFile(`{repo}/z-nile/engine/cmd/land.luau`)).toBe(true)
				local cmds = 0
				for _, name in fs.readDir(`{repo}/z-nile/engine/cmd`) do
					if string.match(name, "%.luau$") then
						cmds += 1
					end
				end
				-- two of the fixture's command modules is at or below half of them: no filter
				t.expect(cmds >= 4).toBe(true)

				local env = goEnv()
				local godir = goCopy(env)
				local probe = "z-nile/tests/tooling/probe.spec.luau"
				capture(
					godir,
					env,
					repo,
					{ "z-nile/engine/cmd/done.luau", "z-nile/engine/cmd/land.luau", probe }
				)
				t.expect(lines(fs.readFile(`{repo}/z-nile/tests/tooling/probe.watch.txt`))).toEqual({
					"z-nile/engine/cmd/done.luau",
					"z-nile/engine/cmd/land.luau",
					"z-nile/lib/sh.luau",
				})

				fs.writeFile(`{repo}/z-nile/tests/tooling/probe.watch.txt`, "z-nile/lib/sh.luau\n")
				local all: { string } = {}
				for _, name in CMDS do
					table.insert(all, `z-nile/engine/cmd/{name}.luau`)
				end
				table.insert(all, probe)
				capture(godir, env, repo, all)
				t.expect(lines(fs.readFile(`{repo}/z-nile/tests/tooling/probe.watch.txt`))).toEqual({
					"z-nile/engine/cmd/done.luau",
					"z-nile/lib/sh.luau",
				})
				fs.removeDir(BASE)
			end
		)
	end
)
