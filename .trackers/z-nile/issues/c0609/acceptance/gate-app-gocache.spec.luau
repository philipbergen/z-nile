--!strict
-- c0609 AC3: narrowed app_page (node) stage in --affected/--static, shared GOCACHE across worktrees
-- (with spec-jail and symlink fail-closed fallback), and go_test_cache = "on" strictly from origin/main
-- while keeping -count=1 and pickman_signal_jail active in --full and watch-net.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0609-gate-gocache`

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function makeGateRepo(name: string): (string, string)
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	local origin = `{dir}/origin.git`
	local repo = `{dir}/repo`
	fs.writeDir(dir)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", origin }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "c0609-gate" })
	fixture.git(repo, { "config", "user.email", "c0609-gate@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })
	for _, rel in
		{
			"z-nile/check.sh",
			"z-nile/affected.luau",
			"z-nile/roots.luau",
			"z-nile/settings.luau",
			"z-nile/lib/par.sh",
			"z-nile/lib/fence.sh",
			"z-nile/lib/goenv.sh",
			"z-nile/lib/gobuild.sh",
			"z-nile/lib/changed.luau",
			"z-nile/lib/context.luau",
			"z-nile/lib/graph.luau",
			"z-nile/lib/select.luau",
			"z-nile/lib/watch.luau",
			"z-nile/lib/sh.luau",
			"z-nile/lib/settings.luau",
			"z-nile/engine/projects.luau",
			"z-nile/engine/stack.luau",
			"z-nile/engine/status.luau",
			"z-nile/engine/store.luau",
		}
	do
		if fs.isFile(`{TOP}/{rel}`) then
			writeFile(`{repo}/{rel}`, fs.readFile(`{TOP}/{rel}`))
		end
	end
	writeFile(`{repo}/z-nile/projects.toml`, '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n')
	writeFile(`{repo}/z-nile/app/index.html`, "<html></html>\n")
	for _, nodeFile in
		{
			"z-nile/tests/tooling/app-surfaces.node.js",
			"z-nile/tests/tooling/app-live.node.js",
			"z-nile/tests/tooling/app-links.node.js",
			"z-nile/tests/tooling/app-md.node.js",
			"z-nile/tests/acceptance/f0483/setup-ui.node.js",
			"z-nile/tests/tooling/app-page-harness.js",
		}
	do
		writeFile(`{repo}/{nodeFile}`, "// stub\n")
	end
	writeFile(`{repo}/z-nile/other.luau`, "--!strict\nreturn 1\n")
	writeFile(`{repo}/.trackers/z-nile/issues/.gitkeep`, "")
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed" })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	return repo, origin
end

return t.spec("c0609 AC3: narrowed app_page stage, shared GOCACHE, and go_test_cache", function(it)
	it(
		"affected and static plans include app page (node) only when z-nile/app or its node test files changed, while full always includes it",
		function()
			local repo = makeGateRepo("app-narrow")
			writeFile(`{repo}/z-nile/other.luau`, "--!strict\nreturn 2\n")
			local aff = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected", "--plan" })
			t.assert(aff.ok, `affected --plan failed: {aff.stdout}{aff.stderr}`)
			t.expect(has(aff.stdout, "app page (node)")).toBe(false)

			local stat = fixture.exec(repo, "bash", { "z-nile/check.sh", "--static", "--plan" })
			t.assert(stat.ok, `static --plan failed: {stat.stdout}{stat.stderr}`)
			t.expect(has(stat.stdout, "app page (node)")).toBe(false)

			local full = fixture.exec(repo, "bash", { "z-nile/check.sh", "--full", "--plan" })
			t.assert(full.ok, `full --plan failed: {full.stdout}{full.stderr}`)
			t.expect(has(full.stdout, "app page (node)")).toBe(true)

			writeFile(`{repo}/z-nile/app/index.html`, "<html><body>hi</body></html>\n")
			local appAff = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected", "--plan" })
			t.assert(appAff.ok, `app affected --plan failed: {appAff.stdout}{appAff.stderr}`)
			t.expect(has(appAff.stdout, "app page (node)")).toBe(true)

			local appStat = fixture.exec(repo, "bash", { "z-nile/check.sh", "--static", "--plan" })
			t.assert(appStat.ok, `app static --plan failed: {appStat.stdout}{appStat.stderr}`)
			t.expect(has(appStat.stdout, "app page (node)")).toBe(true)

			fixture.git(repo, { "checkout", "--", "z-nile/app/index.html" })
			writeFile(`{repo}/z-nile/tests/acceptance/f0483/setup-ui.node.js`, "// changed\n")
			local nodeAff = fixture.exec(repo, "bash", { "z-nile/check.sh", "--affected", "--plan" })
			t.assert(nodeAff.ok, `node affected --plan failed: {nodeAff.stdout}{nodeAff.stderr}`)
			t.expect(has(nodeAff.stdout, "app page (node)")).toBe(true)
		end
	)

	it(
		"go_shared_cache shares a warm GOCACHE across worktrees outside jailed specs, refuses symlinks, and falls back inside PICKMAN_TEST_JAIL",
		function()
			local dir = `{BASE}/gocache-probe`
			if fs.isDir(dir) then
				fs.removeDir(dir)
			end
			fs.writeDir(`{dir}/fakehome`)
			fs.writeDir(`{dir}/fallback`)
			fs.writeDir(`{dir}/explicit`)
			local goenv = `{TOP}/z-nile/lib/goenv.sh`

			local s1 = `{dir}/probe1.sh`
			writeFile(
				s1,
				`#!/usr/bin/env bash\nunset GOCACHE PICKMAN_TEST_JAIL XDG_CACHE_HOME ZN_GOCACHE\nexport HOME="{dir}/fakehome"\nsource "{goenv}"\ngo_shared_cache "{dir}/fallback"\n`
			)
			local r1 = process.exec("bash", { s1 })
			t.assert(r1.ok, `go_shared_cache outside jail failed: {r1.stderr}`)
			t.expect(trim(r1.stdout)).toBe(`{dir}/fakehome/.cache/zn/go-build`)

			local s2 = `{dir}/probe2.sh`
			writeFile(
				s2,
				`#!/usr/bin/env bash\nunset PICKMAN_TEST_JAIL\nexport HOME="{dir}/fakehome" GOCACHE="{dir}/explicit"\nsource "{goenv}"\ngo_shared_cache "{dir}/fallback"\n`
			)
			local r2 = process.exec("bash", { s2 })
			t.assert(r2.ok, `go_shared_cache explicit failed: {r2.stderr}`)
			t.expect(trim(r2.stdout)).toBe(`{dir}/explicit`)

			local s3 = `{dir}/probe3.sh`
			writeFile(
				s3,
				`#!/usr/bin/env bash\nunset GOCACHE\nexport HOME="{dir}/fakehome" PICKMAN_TEST_JAIL="jailed"\nsource "{goenv}"\ngo_shared_cache "{dir}/fallback"\n`
			)
			local r3 = process.exec("bash", { s3 })
			t.assert(r3.ok, `go_shared_cache jailed failed: {r3.stderr}`)
			t.expect(trim(r3.stdout)).toBe(`{dir}/fallback`)

			fs.writeDir(`{dir}/symhome/.cache/zn`)
			fs.writeDir(`{dir}/target`)
			local ln = process.exec("ln", { "-s", `{dir}/target`, `{dir}/symhome/.cache/zn/go-build` })
			t.assert(ln.ok, `ln failed: {ln.stderr}`)
			local s4 = `{dir}/probe4.sh`
			writeFile(
				s4,
				`#!/usr/bin/env bash\nunset GOCACHE PICKMAN_TEST_JAIL XDG_CACHE_HOME ZN_GOCACHE\nexport HOME="{dir}/symhome"\nsource "{goenv}"\ngo_shared_cache "{dir}/fallback"\n`
			)
			local r4 = process.exec("bash", { s4 })
			t.assert(r4.ok, `go_shared_cache symlink fallback failed: {r4.stderr}`)
			t.expect(trim(r4.stdout)).toBe(`{dir}/fallback`)

			t.expect(has(fs.readFile(`{TOP}/z-nile/check.sh`), "go_shared_cache")).toBe(true)
			t.expect(has(fs.readFile(`{TOP}/z-nile/lib/gobuild.sh`), "go_shared_cache")).toBe(true)
		end
	)

	it(
		"affected go test drops -count=1 only when origin/main sets go_test_cache = on, while full, watch-net, and ZN_GO_TEST_CACHE=off keep -count=1 and signal-jail",
		function()
			local checkText = fs.readFile(`{TOP}/z-nile/check.sh`)
			t.assert(has(checkText, "go_test_cache"), "z-nile/check.sh does not read go_test_cache")
			t.assert(has(checkText, "ZN_GO_TEST_CACHE"), "z-nile/check.sh does not honor ZN_GO_TEST_CACHE")
			t.assert(has(checkText, "pickman_signal_jail"), "z-nile/check.sh lost pickman_signal_jail")
			t.assert(has(checkText, "./cmd/sigguard"), "z-nile/check.sh lost sigguard")

			local repo = makeGateRepo("go-cache-flag")
			local helper = string.match(checkText, "\ngo_test_flags%(%) {\n(.-)\n}\n")
			t.assert(helper ~= nil, "z-nile/check.sh must define go_test_flags() helper")

			local function flagsFor(mode: string, envExtra: string): string
				local scriptPath = `{BASE}/go-cache-flag/run-flags.sh`
				writeFile(
					scriptPath,
					`#!/usr/bin/env bash\n{envExtra}\nmode={mode}\ngo_test_flags() \{\n{helper :: string}\n\}\ngo_test_flags\n`
				)
				local r = fixture.exec(repo, "bash", { scriptPath })
				t.assert(r.ok, `go_test_flags({mode}) failed: {r.stderr}`)
				return trim(r.stdout)
			end

			writeFile(
				`{repo}/z-nile/settings.toml`,
				'[tracker]\nmode = "in-repo"\n\n[gate]\ngo_test_cache = "on"\n'
			)
			t.expect(has(flagsFor("affected", "unset ZN_GO_TEST_CACHE"), "-count=1")).toBe(true)

			fixture.git(repo, { "add", "z-nile/settings.toml" })
			fixture.git(repo, { "commit", "-q", "-m", "enable go_test_cache" })
			fixture.git(repo, { "push", "-q", "origin", "main" })

			t.expect(has(flagsFor("affected", "unset ZN_GO_TEST_CACHE"), "-count=1")).toBe(false)
			t.expect(has(flagsFor("full", "unset ZN_GO_TEST_CACHE"), "-count=1")).toBe(true)
			t.expect(has(flagsFor("affected", "export ZN_GO_TEST_CACHE=off"), "-count=1")).toBe(true)

			t.expect(has(fs.readFile(`{TOP}/z-nile/engine/watchcmd.luau`), "ZN_GO_TEST_CACHE")).toBe(true)
			t.expect(has(fs.readFile(`{TOP}/z-nile/go/internal/cmd/watchcmd/net.go`), "ZN_GO_TEST_CACHE"))
				.toBe(true)
		end
	)
end)
