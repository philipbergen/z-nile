--!strict
-- c0524 AC2: Root ./zn is a minimal Go-only launcher shim with zero Lune, Perl, or command routing,
-- fails closed on invalid ZN_GO_BIN or ZN_PREBUILT_ZN, execs valid ZN_GO_BIN, and auto-builds/reuses .cache/bin/zn.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-shim`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function lineCount(text: string): number
	local n = 0
	for _ in string.gmatch(text, "[^\n]+") do
		n += 1
	end
	return n
end

return t.spec("c0524 AC2 minimal Go-only root ./zn launcher shim", function(it)
	it("root ./zn is a minimal Go-only launcher shim with zero Lune, Perl, or command routing", function()
		local znPath = `{TOP}/zn`
		t.assert(fs.isFile(znPath), "missing root zn")
		t.expect(process.exec("test", { "-x", znPath }).ok).toBe(true)

		local text = fs.readFile(znPath)
		t.assert(lineCount(text) <= 35, `root ./zn has {lineCount(text)} non-empty lines; expected <= 35`)

		local forbidden = {
			"lune",
			"perl",
			"bounded.pl",
			"engine/main",
			"zn_work_ui",
			"zn_post_refresh",
			"ZN_APPROVE_SESSION",
			"rework_args",
			"zn_gh_release",
			"znlive",
		}
		local found: { string } = {}
		for _, word in forbidden do
			if has(text, word) then
				table.insert(found, word)
			end
		end
		t.expect(found).toEqual({})
		t.expect(has(text, "ZN_GO_BIN")).toBe(true)
		t.expect(has(text, "ZN_LAUNCHER_TOP")).toBe(true)
		t.expect(has(text, "-type d")).toBe(true)
		t.expect(has(text, "gobuild.sh")).toBe(true)

		local usage = process.exec("bash", { znPath }, { cwd = TOP, env = { ZN_GO_BIN = "" } })
		t.expect(usage.ok).toBe(true)
		t.expect(has(usage.stdout, "usage: ./zn <command>")).toBe(true)

		local help = process.exec("bash", { znPath, "--help" }, { cwd = TOP, env = { ZN_GO_BIN = "" } })
		t.expect(help.ok).toBe(true)
		t.expect(has(help.stdout, "usage: ./zn <command>")).toBe(true)

		local ver = process.exec("bash", { znPath, "version" }, { cwd = TOP, env = { ZN_GO_BIN = "" } })
		t.expect(ver.ok).toBe(true)
		t.expect(has(ver.stdout, "native")).toBe(true)
		t.expect(has(ver.stdout, "lune")).toBe(false)
	end)

	it(
		"./zn fails closed on bad ZN_GO_BIN or ZN_PREBUILT_ZN, execs valid ZN_GO_BIN, anchors ZN_LAUNCHER_TOP across worktrees/out-of-repo, and rebuilds on .go deletion",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)

			local missing = `{BASE}/no-such-bin`
			local dirPath = `{BASE}/a-dir`
			fs.writeDir(dirPath)
			local nonExec = `{BASE}/not-exec`
			fs.writeFile(nonExec, "#!/bin/sh\nexit 0\n")

			local rMissing = process.exec("bash", { `{TOP}/zn`, "version" }, {
				cwd = BASE,
				env = { ZN_GO_BIN = missing },
			})
			t.expect(rMissing.code).toBe(2)
			t.expect(has(rMissing.stderr, "ZN_GO_BIN")).toBe(true)

			local rDir = process.exec("bash", { `{TOP}/zn`, "version" }, {
				cwd = BASE,
				env = { ZN_GO_BIN = dirPath },
			})
			t.expect(rDir.code).toBe(2)
			t.expect(has(rDir.stderr, "ZN_GO_BIN")).toBe(true)

			local rNonExec = process.exec("bash", { `{TOP}/zn`, "version" }, {
				cwd = BASE,
				env = { ZN_GO_BIN = nonExec },
			})
			t.expect(rNonExec.code).toBe(2)
			t.expect(has(rNonExec.stderr, "ZN_GO_BIN")).toBe(true)

			local fakeGo = `{BASE}/fake-zn`
			fs.writeFile(fakeGo, '#!/bin/sh\necho "FAKE_GO:$*"\n')
			t.expect(process.exec("chmod", { "+x", fakeGo }).ok).toBe(true)

			local rExec = process.exec("bash", { `{TOP}/zn`, "alpha", "--flag", "beta" }, {
				cwd = BASE,
				env = { ZN_GO_BIN = fakeGo },
			})
			t.expect(rExec.code).toBe(0)
			t.expect(trim(rExec.stdout)).toBe("FAKE_GO:alpha --flag beta")

			-- Fixture checkout with root ./zn + z-nile/lib/{gobuild,goenv}.sh + z-nile/go + seeded tracker issue c0001
			local fx = `{BASE}/fx`
			fs.writeDir(`{fx}/z-nile/lib`)
			fs.writeDir(`{fx}/.trackers/z-nile/issues/c0001`)
			fs.writeFile(`{fx}/zn`, fs.readFile(`{TOP}/zn`))
			t.expect(process.exec("chmod", { "+x", `{fx}/zn` }).ok).toBe(true)
			for _, lib in { "gobuild.sh", "goenv.sh" } do
				fs.writeFile(`{fx}/z-nile/lib/{lib}`, fs.readFile(`{TOP}/z-nile/lib/{lib}`))
			end
			fs.writeFile(
				`{fx}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(
				`{fx}/.trackers/z-nile/issues/c0001/c0001.md`,
				"---\nid: c0001\ntype: chore\ntitle: Seed\nslug: seed\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-07\nstatus: new-alpha-bravo-charlie\n---\n\n# c0001: Seed\n"
			)
			local cpGo = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{fx}/z-nile/go` })
			t.assert(cpGo.ok, `cp z-nile/go failed: {cpGo.stderr}`)
			t.expect(process.exec("git", { "init", "-q", "-b", "main", fx }).ok).toBe(true)
			fixture.git(fx, { "config", "user.name", "c0524" })
			fixture.git(fx, { "config", "user.email", "c0524@example.invalid" })
			fixture.git(fx, { "add", "-A" })
			fixture.git(fx, { "commit", "-qm", "seed" })

			-- Invalid ZN_PREBUILT_ZN fails closed with exit 2
			local rBadPre = fixture.exec(fx, "bash", { `{fx}/zn`, "version" }, {
				env = { ZN_GO_BIN = "", ZN_PREBUILT_ZN = missing },
			})
			t.expect(rBadPre.code).toBe(2)
			t.expect(has(rBadPre.stderr, "ZN_PREBUILT_ZN")).toBe(true)

			-- Empty ZN_GO_BIN and ZN_PREBUILT_ZN triggers auto-build into <fx>/.cache/bin/zn
			local fakeHome = `{BASE}/home`
			fs.writeDir(fakeHome)
			local rAuto = fixture.exec(fx, "bash", { `{fx}/zn`, "version" }, {
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.assert(
				rAuto.ok,
				`auto-build ./zn version failed ({rAuto.code}):\n{rAuto.stdout}\n{rAuto.stderr}`
			)
			t.expect(fs.isFile(`{fx}/.cache/bin/zn`)).toBe(true)
			t.expect(fs.isFile(`{fx}/.cache/bin/zn.id`)).toBe(true)
			t.expect(has(rAuto.stdout, "native")).toBe(true)

			-- Out-of-repo AND cross-repo invocations of <fx>/zn anchor to <fx> via ZN_LAUNCHER_TOP (F4/R2 F2)
			local outside = `{BASE}/outside`
			fs.writeDir(outside)
			local rOut = process.exec("bash", { `{fx}/zn`, "find", "c0001" }, {
				cwd = outside,
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.assert(rOut.ok, `out-of-repo <fx>/zn find c0001 failed ({rOut.code}): {rOut.stderr}`)
			t.expect(has(rOut.stdout, "c0001")).toBe(true)

			local otherRepo = `{BASE}/other-repo`
			fs.writeDir(`{otherRepo}/z-nile`)
			fs.writeDir(`{otherRepo}/.trackers/z-nile/issues`)
			fs.writeFile(
				`{otherRepo}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			t.expect(process.exec("git", { "init", "-q", "-b", "main", otherRepo }).ok).toBe(true)
			fixture.git(otherRepo, { "config", "user.name", "c0524" })
			fixture.git(otherRepo, { "config", "user.email", "c0524@example.invalid" })
			fixture.git(otherRepo, { "add", "-A" })
			fixture.git(otherRepo, { "commit", "-qm", "other" })
			local rOther = fixture.exec(otherRepo, "bash", { `{fx}/zn`, "find", "c0001" }, {
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.assert(rOther.ok, `cross-repo <fx>/zn find c0001 failed ({rOther.code}): {rOther.stderr}`)
			t.expect(has(rOther.stdout, "c0001")).toBe(true)

			-- Wrapper/utility commands (`run`) preserve caller subdirectory cwd (never chdir(top)), and removed `gate-queue` exits 1 (c0545)
			local subCwd = `{BASE}/sub-cwd`
			fs.writeDir(subCwd)
			local rRun = process.exec("bash", { `{fx}/zn`, "run", "--time", "30", "--", "pwd", "-P" }, {
				cwd = subCwd,
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.assert(rRun.ok, `run pwd failed ({rRun.code}): {rRun.stderr}`)
			t.expect(trim(rRun.stdout)).toBe(fixture.physical(subCwd) :: string)

			local rRemovedGq = fixture.exec(fx, "bash", { `{fx}/zn`, "gate-queue" }, {
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.expect(rRemovedGq.code).toBe(1)

			-- Checkout ./zn live (empty op) exits 2 with usage, and ./zn live status from outside / otherRepo targets <fx>/.cache/live (R3 F1)
			local rLiveEmpty = process.exec("bash", { `{fx}/zn`, "live" }, {
				cwd = outside,
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.expect(rLiveEmpty.code).toBe(2)
			t.expect(has(rLiveEmpty.stderr, "usage: ./zn live <op>")).toBe(true)

			local probeLive = `{BASE}/fake-znlive`
			fs.writeFile(
				probeLive,
				'#!/bin/sh\nprintf "ROOT=%s\\nDIR=%s\\nARGS=%s\\n" "$ZN_LIVE_ROOT" "$ZN_LIVE_DIR" "$*"\n'
			)
			t.expect(process.exec("chmod", { "+x", probeLive }).ok).toBe(true)
			local fxPhys = fixture.physical(fx) :: string
			for _, dir in { outside, otherRepo } do
				local rLive = process.exec("bash", { `{fx}/zn`, "live", "status" }, {
					cwd = dir,
					env = {
						HOME = fakeHome,
						ZN_GO_BIN = "",
						ZN_PREBUILT_ZN = "",
						ZN_LIVE = "",
						ZN_LIVE_DIR = "",
						ZN_LIVE_ROOT = "",
						ZN_LIVE_BIN = probeLive,
						GOPATH = `{BASE}/gopath`,
						GOTOOLCHAIN = "local",
						GOTELEMETRY = "off",
					},
				})
				t.assert(rLive.ok, `<fx>/zn live status from {dir} failed ({rLive.code}): {rLive.stderr}`)
				t.expect(has(rLive.stdout, `ROOT={fxPhys}\n`)).toBe(true)
				t.expect(has(rLive.stdout, `DIR={fxPhys}/.cache/live\n`)).toBe(true)
			end

			-- Deleting a non-test .go file under <fx>/z-nile/go updates directory mtime and triggers rebuild
			local dummyGo = `{fx}/z-nile/go/cmd/zn/c0524_probe_del.go`
			fs.writeFile(dummyGo, "package main\nvar c0524ProbeDel = 1\n")
			local rWithDummy = fixture.exec(fx, "bash", { `{fx}/zn`, "version" }, {
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.assert(rWithDummy.ok, `rebuild after add failed: {rWithDummy.stderr}`)
			local idBefore = trim(fs.readFile(`{fx}/.cache/bin/zn.id`))
			-- Backdate zn.id by 5s so directory mtime change on unlink is strictly newer
			t.expect(process.exec("touch", { "-t", "202001010000", `{fx}/.cache/bin/zn.id` }).ok).toBe(true)
			fs.removeFile(dummyGo)
			local rAfterDel = fixture.exec(fx, "bash", { `{fx}/zn`, "version" }, {
				env = {
					HOME = fakeHome,
					ZN_GO_BIN = "",
					ZN_PREBUILT_ZN = "",
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
				},
			})
			t.assert(rAfterDel.ok, `rebuild after delete failed: {rAfterDel.stderr}`)
			local idAfter = trim(fs.readFile(`{fx}/.cache/bin/zn.id`))
			t.expect(idAfter ~= idBefore).toBe(true)
		end
	)
end)
