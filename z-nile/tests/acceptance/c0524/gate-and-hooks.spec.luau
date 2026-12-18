--!strict
-- c0524 AC6: Gate, lib shims, spec runner, hostile helper, homespec, cachepaths, loops/scanners/speccache,
-- z-nile/bin/{git,gh} wrappers, tooling guards, and pre-bash hook invoke Go zn with zero z-nile/lib/*.pl or
-- Lune engine calls while keeping sigguard, pickman_signal_jail, and standalone inline perl in fence.sh and hooks.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-wrap`

local function read(rel: string): string
	local p = `{TOP}/{rel}`
	t.assert(fs.isFile(p), `missing file: {rel}`)
	return fs.readFile(p)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- Strip shell/Luau comment lines before checking live invocations.
local function activeText(rel: string): string
	local isLuau = string.sub(rel, -5) == ".luau"
	local out: { string } = {}
	for line in string.gmatch(read(rel), "[^\n]+") do
		local isComment = if isLuau
			then string.match(line, "^%s*%-%-") ~= nil
			else string.match(line, "^%s*#") ~= nil
		if not isComment then
			table.insert(out, line)
		end
	end
	return table.concat(out, "\n")
end

return t.spec("c0524 AC6 gate, runner, libs, bin wrappers, and hooks wired to Go zn", function(it)
	it(
		"gate, lib shims, spec runner, hostile helper, homespec, cachepaths, loops/scanners, bin wrappers, tooling guards, and pre-bash hook call Go zn with zero lib/*.pl or Lune engine calls while keeping sigguard, pickman_signal_jail, and inline perl in fence/hooks",
		function()
			local rewired = {
				"z-nile/check.sh",
				"z-nile/lib/ac.sh",
				"z-nile/lib/fence.sh",
				"z-nile/bin/git",
				"z-nile/bin/gh",
				"z-nile/tests/run.luau",
				"z-nile/tests/lib/hostile.luau",
				"z-nile/tests/lib/homespec.luau",
				"z-nile/tests/tooling/repo-fence.spec.luau",
				"z-nile/tests/tooling/own-acceptance-callers.spec.luau",
				"z-nile/tests/tooling/gate-engine-guards.spec.luau",
				"scripts/hooks/pre-bash.sh",
			}
			local forbidden = {
				"bounded.pl",
				"gatequeue.pl",
				"gatequeue.sh",
				"measure.pl",
				"replace-file.pl",
				"lune run z-nile/roots",
				"lune run z-nile/affected",
				"lune run z-nile/watch-check",
				"lune run z-nile/reach-check",
				"lune run z-nile/guard-bash",
				"lune run z-nile/local-limit",
				"lune run z-nile/watch-trace",
				"z-nile/roots.luau",
				"z-nile/engine/wrap",
			}
			local bad: { string } = {}
			for _, rel in rewired do
				local code = activeText(rel)
				for _, pat in forbidden do
					if has(code, pat) then
						table.insert(bad, `{rel}: {pat}`)
					end
				end
			end
			t.expect(bad).toEqual({})

			-- Positive checks for Go zn wiring and d0603 sigguard / pickman_signal_jail preservation
			local checkSh = activeText("z-nile/check.sh")
			t.expect(has(checkSh, "zn reach-check")).toBe(true)
			t.expect(has(checkSh, "zn replace-file")).toBe(true)
			t.expect(has(checkSh, "zn watch-check")).toBe(true)
			t.expect(has(checkSh, "zn roots")).toBe(true)
			t.expect(has(checkSh, "zn affected")).toBe(true)
			t.expect(has(checkSh, "gobuild.sh")).toBe(true)
			t.expect(has(checkSh, "go run ./cmd/sigguard .")).toBe(true)
			t.expect(has(checkSh, "pickman_signal_jail -- go test")).toBe(true)
			t.expect(has(checkSh, "--touches z-nile/go")).toBe(true)
			t.expect(has(checkSh, "--touches z-nile/engine")).toBe(false)

			t.expect(has(activeText("z-nile/lib/ac.sh"), "roots --projects")).toBe(true)
			local fenceSh = activeText("z-nile/lib/fence.sh")
			t.expect(has(fenceSh, "roots --projects")).toBe(true)
			t.expect(has(fenceSh, "pickman_signal_jail()")).toBe(true)
			-- c0611 override: pre-bash.sh runs the Go zn's `hook pre-bash`, which gives guard-bash's verdicts
			t.expect(has(activeText("scripts/hooks/pre-bash.sh"), "hook pre-bash")).toBe(true)
			t.expect(has(activeText("z-nile/tests/run.luau"), "ZN_PREBUILT_ZN")).toBe(true)
			t.expect(has(activeText("z-nile/tests/lib/homespec.luau"), "roots")).toBe(true)

			-- z-nile/bin/{git,gh} delegate to Go ./zn wrap -- git|gh with zero lune
			local binGit = activeText("z-nile/bin/git")
			local binGh = activeText("z-nile/bin/gh")
			t.expect(has(binGit, "lune")).toBe(false)
			t.expect(has(binGh, "lune")).toBe(false)
			t.expect(has(binGit, "wrap -- git")).toBe(true)
			t.expect(has(binGh, "wrap -- gh")).toBe(true)

			-- cachepaths.luau scans root zn and non-test Go files, supports Go filepath.Join(".cache", "<dir>"),
			-- and anchors EXTERNAL_DIRS.zn at assets/extract.go
			local cpText = activeText("z-nile/tests/lib/cachepaths.luau")
			t.expect(has(cpText, "internal/payload/safe.go")).toBe(false)
			t.expect(has(cpText, "z-nile/go/internal/assets/extract.go")).toBe(true)
			t.expect(has(cpText, "%.go$")).toBe(true)
			t.expect(has(cpText, "GO_CACHE_DIR_PAT")).toBe(true)

			-- loops.luau and scanners.luau drop all deleted z-nile/engine/ and z-nile/lib/ Luau entries (Q3C)
			local loopsText = activeText("z-nile/tests/lib/loops.luau")
			t.expect(has(loopsText, "z-nile/engine/")).toBe(false)
			t.expect(has(loopsText, "z-nile/lib/graph.luau")).toBe(false)
			local scannersText = activeText("z-nile/tests/lib/scanners.luau")
			t.expect(has(scannersText, "@" .. "znile/engine/")).toBe(false)
			t.expect(has(scannersText, "@" .. "znile/lib/")).toBe(false)

			-- repo-fence.spec.luau reads projects.toml via zn roots (not z-nile/engine/projects.luau);
			-- own-acceptance-callers.spec.luau scans z-nile/go
			local rfText = activeText("z-nile/tests/tooling/repo-fence.spec.luau")
			t.expect(has(rfText, "z-nile/engine/projects.luau")).toBe(false)
			t.expect(has(rfText, "roots")).toBe(true)
			local oaText = activeText("z-nile/tests/tooling/own-acceptance-callers.spec.luau")
			t.expect(has(oaText, "z-nile/go")).toBe(true)

			-- User Ruling Q4A: standalone inline perl in fence.sh and post-edit/session-end hooks stays intact
			t.expect(has(fenceSh, "perl")).toBe(true)
			-- c0611 override: post-edit.sh and session-end.sh run the Go zn's hooks with no perl (c0611's capture)
			local postEdit = activeText("scripts/hooks/post-edit.sh")
			local sessionEnd = activeText("scripts/hooks/session-end.sh")
			t.expect(has(postEdit, "perl")).toBe(false)
			t.expect(has(sessionEnd, "perl")).toBe(false)
			t.expect(has(postEdit, "hook post-edit")).toBe(true)
			t.expect(has(sessionEnd, "hook session-end")).toBe(true)
		end
	)

	it(
		"z-nile/bin/gh and z-nile/bin/git enforce dispatch wrapper rules via Go ./zn wrap without lune",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local fakeGh = `{BASE}/fake-gh`
			fs.writeFile(
				fakeGh,
				'#!/bin/sh\nif [ "$1" = alias ] && [ "$2" = list ]; then exit 0; fi\necho "REAL_GH:$*"\n'
			)
			t.expect(process.exec("chmod", { "+x", fakeGh }).ok).toBe(true)

			local rMerge = process.exec("bash", { `{TOP}/z-nile/bin/gh`, "pr", "merge", "1" }, {
				cwd = BASE,
				env = { ZN_REAL_GH = fakeGh },
			})
			t.expect(rMerge.code).toBe(1)
			t.expect(has(rMerge.stderr, "not a dispatched agent's")).toBe(true)

			local rView = process.exec("bash", { `{TOP}/z-nile/bin/gh`, "pr", "view", "1" }, {
				cwd = BASE,
				env = { ZN_REAL_GH = fakeGh },
			})
			t.assert(rView.ok, `z-nile/bin/gh pr view failed ({rView.code}): {rView.stderr}`)
			t.expect(trim(rView.stdout)).toBe("REAL_GH:pr view 1")

			local realGit = trim(process.exec("which", { "git" }).stdout)
			local rPlumb = process.exec("bash", { `{TOP}/z-nile/bin/git`, "send-pack", "origin" }, {
				cwd = BASE,
				env = { ZN_REAL_GIT = realGit },
			})
			t.expect(rPlumb.code).toBe(1)
			t.expect(has(rPlumb.stderr, "send-pack is refused")).toBe(true)
		end
	)

	it(
		"z-nile/check.sh --full --project z-nile --plan lists sigguard, signal-jailed go test, and both Go builds",
		function()
			local r = process.exec("bash", { "z-nile/check.sh", "--full", "--project", "z-nile", "--plan" }, {
				cwd = TOP,
				env = { ZN_MEASURED = "1" },
			})
			t.assert(r.ok, `z-nile/check.sh --plan failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			t.expect(has(r.stdout, "go signal-guard:")).toBe(true)
			t.expect(has(r.stdout, "go test: pickman_signal_jail")).toBe(true)
			t.expect(has(r.stdout, "go build: znlive\n")).toBe(true)
			t.expect(has(r.stdout, "go build: zn\n")).toBe(true)
			t.expect(has(r.stdout, "engine locals:")).toBe(false)
		end
	)

	it(
		"the runner's suspension switch, the gate's settings, proof-cache and static-cache stages, and the bound-probe lists run without z-nile/lib or standalone Luau scripts",
		function()
			-- W2 (G10): the spec runner keeps the c0581 switch, read by the moved pure reader in z-nile/tests/lib.
			local suspendText = activeText("z-nile/tests/lib/suspend.luau")
			t.expect(has(suspendText, "req" .. 'uire("./testsettings")')).toBe(true)
			t.expect(has(suspendText, "lib/settings")).toBe(false)
			t.expect(fs.isFile(`{TOP}/z-nile/tests/lib/testsettings.luau`)).toBe(true)
			t.expect(has(activeText("z-nile/tests/lib/testsettings.luau"), "@znile/")).toBe(false)

			-- G8: the gate and ac.sh run the Go forms of the c0609, c0613 and c0614 scripts
			local retiredRuns = {
				"lune run z-nile/settings",
				"lune run z-nile/proof-cache",
				"lune run z-nile/static-cache",
				"z-nile/proof-cache.luau",
				"z-nile/static-cache.luau",
				"z-nile/settings.luau",
			}
			local bad: { string } = {}
			for _, rel in { "z-nile/check.sh", "z-nile/lib/ac.sh" } do
				local code = activeText(rel)
				for _, pat in retiredRuns do
					if has(code, pat) then
						table.insert(bad, `{rel}: {pat}`)
					end
				end
			end
			t.expect(bad).toEqual({})
			local checkSh = activeText("z-nile/check.sh")
			t.expect(has(checkSh, "zn settings --gate go_test_cache")).toBe(true)
			t.expect(has(checkSh, "zn proof-cache")).toBe(true)
			t.expect(has(checkSh, "zn static-cache")).toBe(true)
			t.expect(has(activeText("z-nile/lib/ac.sh"), 'zn" proof-cache')).toBe(true)

			-- the Go forms answer from the real checkout, read-only
			local s = process.exec(`{TOP}/zn`, { "settings", "--gate", "luau_specs" }, { cwd = TOP })
			t.assert(s.ok, `./zn settings --gate luau_specs failed ({s.code}):\n{s.stderr}`)
			local v = string.gsub(s.stdout, "%s+$", "")
			t.expect(v == "on" or v == "suspended").toBe(true)
			local bogus = process.exec(`{TOP}/zn`, { "settings", "--gate", "bogus" }, { cwd = TOP })
			t.expect(bogus.code).toBe(2)
			t.expect(has(bogus.stderr, "unknown [gate] switch: bogus")).toBe(true)
			local pc = process.exec(`{TOP}/zn`, { "proof-cache", "no-such-sub" }, { cwd = TOP })
			t.expect(pc.code).toBe(2)
			local sc = process.exec(`{TOP}/zn`, { "static-cache", "no-such-sub" }, { cwd = TOP })
			t.expect(sc.code).toBe(2)

			-- the fence's exemptions and the bound-probe list name no deleted engine or lib file
			for _, rel in
				{ "z-nile/tests/lib/fencerules.luau", "z-nile/tests/meta/bound-every-probe.spec.luau" }
			do
				local code = activeText(rel)
				t.expect(`{rel} names z-nile/engine/: {tostring(has(code, "z-nile/engine/"))}`)
					.toBe(`{rel} names z-nile/engine/: false`)
				t.expect(`{rel} names z-nile/lib/bounded.pl: {tostring(has(code, "z-nile/lib/bounded.pl"))}`)
					.toBe(`{rel} names z-nile/lib/bounded.pl: false`)
			end
		end
	)
end)
