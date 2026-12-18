--!strict
-- c0302 AC4 (Non-goal 1): the tooling keeps its refusal. c0302 fixes seven fixtures, not `layergit.mainTip`: in a
-- repository with no origin/main, no main and only a stack layer branch, mainTip still fails with 'no main branch'
-- (so `./zn start` still refuses there), and with a main it answers main's commit. A fixture under this home's
-- .cache: a `git init` repository (never a clone of the checkout) and a probe beside it, run with the fixture as its
-- folder. c0524 override: the Luau engine is deleted, so the probe is the rule's Go form: a driver calling
-- `guardutil.MainTip`, built from z-nile/go with an -overlay (nothing is written into the module).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local base = ""
local repo = ""

local PROBE_GO = [==[
package main

import (
	"context"
	"fmt"
	"os"

	"znile/internal/cmd/guardutil"
)

func main() {
	tip, err := guardutil.MainTip(context.Background(), ".", os.Environ())
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	fmt.Println("TIP " + tip)
}
]==]

-- builds the probe from z-nile/go with the source overlaid at cmd/c0302probe (the module is only read)
local function buildProbe(home: string)
	-- raw: the checkout that holds this home is only read, for its z-nile/go module
	local top = (
		string.gsub(
			process.exec("git", { "rev-parse", "--show-toplevel" }, { cwd = home }).stdout,
			"%s+$",
			""
		)
	)
	local godir = `{top}/z-nile/go`
	fs.writeFile(`{base}/probe.go`, PROBE_GO)
	fs.writeFile(
		`{base}/overlay.json`,
		serde.encode("json", { Replace = { [`{godir}/cmd/c0302probe/main.go`] = `{base}/probe.go` } })
	)
	fs.writeDir(`{base}/gotmp`)
	if not fs.isDir(`{home}/.cache/go-build`) then
		fs.writeDir(`{home}/.cache/go-build`)
	end
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	env.GOCACHE = `{home}/.cache/go-build`
	env.GOTMPDIR = `{base}/gotmp`
	env.GOFLAGS = "-buildvcs=false"
	env.GOTELEMETRY = "off"
	env.CGO_ENABLED = "0"
	local r = process.exec(
		"go",
		{ "build", "-overlay", `{base}/overlay.json`, "-o", `{base}/probe`, "./cmd/c0302probe" },
		{ cwd = godir, env = env }
	)
	if not r.ok then
		error(`go build of the c0302 probe failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
end

-- mainTip in the fixture: what it printed, what it said on stderr, and whether it succeeded
local function tip(): (string, string, boolean)
	local r = fixture.exec(repo, `{base}/probe`, {})
	return (string.gsub(r.stdout, "%s+$", "")), r.stderr, r.ok
end

return t.spec("c0302 mainTip still refuses a lone layer branch", function(it)
	it("sets up a repository whose only branch is a layer branch", function()
		local home = fixture.physical(".") :: string
		base = `{home}/.cache/c0302-maintip`
		repo = `{base}/repo`
		if fs.isDir(base) then
			fs.removeDir(base)
		end
		fs.writeDir(base)
		process.exec("git", { "init", "-q", "-b", "R0010/1/f0010", repo }) -- raw: init to a named path
		fixture.git(repo, { "config", "user.name", "c0302-maintip" })
		fixture.git(repo, { "config", "user.email", "c0302-maintip@example.invalid" })
		fs.writeFile(`{repo}/seed.txt`, "seed\n")
		fixture.git(repo, { "add", "-A" })
		fixture.git(repo, { "commit", "-q", "-m", "seed" })
		buildProbe(home)
		t.expect(fs.isFile(`{base}/probe`)).toBe(true)
		t.expect(fixture.git(repo, { "branch", "--show-current" })).toBe("R0010/1/f0010")
		t.expect(fixture.git(repo, { "for-each-ref", "--format=%(refname:short)", "refs/heads" }))
			.toBe("R0010/1/f0010")
	end)

	it("AC4: with only a layer branch, mainTip fails with 'no main branch'", function()
		local out, err, ok = tip()
		t.expect(ok).toBe(false)
		t.expect(out).toBe("")
		t.expect(string.find(err, "no main branch", 1, true) ~= nil).toBe(true)
	end)

	it("AC4: with a second layer branch below it, mainTip still fails", function()
		fixture.git(repo, { "branch", "R0010/2/f0020" })
		local out, err, ok = tip()
		t.expect(ok).toBe(false)
		t.expect(out).toBe("")
		t.expect(string.find(err, "no main branch", 1, true) ~= nil).toBe(true)
	end)

	it("AC4: with a main, mainTip answers main's commit", function()
		local seed = fixture.git(repo, { "rev-parse", "HEAD" })
		fixture.git(repo, { "branch", "main" })
		fs.writeFile(`{repo}/more.txt`, "more\n")
		fixture.git(repo, { "add", "-A" })
		fixture.git(repo, { "commit", "-q", "-m", "layer work" })
		t.expect(fixture.git(repo, { "rev-parse", "HEAD" }) == seed).toBe(false)
		local out, _, ok = tip()
		t.expect(ok).toBe(true)
		t.expect(out).toBe("TIP " .. seed)
	end)
end)
