--!strict
-- c0611 AC3: host.LocalGitPlaces / LocalGitPlacesWithEnv and host.Locate resolve local .git dirs,
-- subdirectories, linked worktree gitdir/commondir pointers, and in-repo z-nile repos in Go with
-- zero git subprocess spawns while preserving all f0428 security refusals.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0611-locate`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("c0611 AC3 fast-path local host.Locate and LocalGitPlaces", function(it)
	it(
		"host.LocalGitPlaces and host.Locate resolve local repos, worktrees, and in-repo trackers with zero git spawns while keeping f0428 refusals",
		function()
			local gpFile = `{TOP}/z-nile/go/internal/host/gitplaces.go`
			t.assert(fs.isFile(gpFile), "missing z-nile/go/internal/host/gitplaces.go")
			local gpSrc = fs.readFile(gpFile)
			t.expect(has(gpSrc, "func LocalGitPlaces(")).toBe(true)
			t.expect(has(gpSrc, "func LocalGitPlacesWithEnv(")).toBe(true)

			local frontSrc = fs.readFile(`{TOP}/z-nile/go/internal/host/front.go`)
			t.expect(has(frontSrc, "LocalGitPlaces(")).toBe(true)

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)
			local godir = `{BASE}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
			local home = `{BASE}/home`
			fs.writeDir(home)
			local env = {
				HOME = home,
				GOCACHE = `{BASE}/go-build`,
				GOPATH = `{BASE}/gopath`,
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				ZN_MEASURED = "1",
			}

			local rFast = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^(TestLocalGitPlaces|TestLocateNoGitSpawn)",
				"./internal/host",
			}, { cwd = godir, env = env })
			t.assert(rFast.ok, `fast host tests failed ({rFast.code}):\n{rFast.stdout}\n{rFast.stderr}`)
			t.expect(has(rFast.stdout, "--- PASS: TestLocalGitPlaces")).toBe(true)
			t.expect(has(rFast.stdout, "--- PASS: TestLocateNoGitSpawn")).toBe(true)

			local rRefusals = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^(TestLocateFindsNoTrackerWhereThereIsNone|TestLocateResolvesTheOneTrackerFromEveryFolder|TestLocateRefusesWhenGitCannotSay|TestLocatesGitIsNeverInsideTheRepository|TestEveryErrorOfTheFrontDoorIsARefusal)$",
				"./internal/host",
			}, { cwd = godir, env = env })
			t.assert(
				rRefusals.ok,
				`f0428 host refusal tests failed ({rRefusals.code}):\n{rRefusals.stdout}\n{rRefusals.stderr}`
			)
		end
	)
end)
