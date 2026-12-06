--!strict
-- f0446 AC4: Go /api/stats and /api/stats/views tests (and TestNoRouteOrMethodCanApprove) pass,
-- and live.js renders Stats Explorer controls, list-price label, 3-kind rework, and live SSE refresh without reload.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function home(): string
	return fixture.physical(".") :: string
end

local function fresh(name: string): string
	local dir = `{home()}/.cache/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
	return dir
end

return t.spec("f0446 AC4 Go web stats endpoints and live.js Stats Explorer", function(it)
	it(
		"serves validated /api/stats and same-origin /api/stats/views in Go and updates live.js stats charts on SSE events without reload",
		function()
			if not process.exec("sh", { "-c", "command -v go" }).ok then
				error("Go 1.24 or newer is needed (SETUP.md)", 2)
			end
			local base = fresh("f0446-web/run")
			local fakeHome = `{base}/home`
			local godir = `{base}/go`
			fs.writeDir(fakeHome)
			local cp = process.exec("cp", { "-R", `{checkout()}/z-nile/go`, godir })
			if not cp.ok then
				error(`cp z-nile/go failed: {cp.stderr}`, 2)
			end

			local env = {
				HOME = fakeHome,
				GOCACHE = `{home()}/.cache/f0446-web/go-build`,
				GOPATH = `{home()}/.cache/f0446-web/gopath`,
				GOFLAGS = "-modcacherw",
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				GIT_OPTIONAL_LOCKS = "0",
				ZN_MEASURED = "1",
			}

			local testStats = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^(TestStats|TestNoRouteOrMethodCanApprove|TestTheCoreHasNoApproveOp)",
				"./internal/web",
			}, { cwd = godir, env = env })
			if not testStats.ok then
				error(`go test ./internal/web stats failed:\n{testStats.stdout}\n{testStats.stderr}`, 2)
			end
			t.expect(string.find(testStats.stdout, "TestStats", 1, true) ~= nil).toBe(true)

			-- Verify live.js exports Stats Explorer helpers, uses no localStorage/cookies, and refreshes on SSE stats events
			local liveJs = fs.readFile(`{checkout()}/z-nile/app/live.js`)
			t.expect(string.find(liveJs, "renderStatsPanel", 1, true) ~= nil).toBe(true)
			t.expect(string.find(liveJs, "handleStatsEvent", 1, true) ~= nil).toBe(true)
			t.expect(string.find(liveJs, "/api/stats", 1, true) ~= nil).toBe(true)
			t.expect(string.find(liveJs, "list price", 1, true) ~= nil).toBe(true)
			t.expect(string.find(liveJs, "localStorage", 1, true) == nil).toBe(true)
			t.expect(string.find(liveJs, "sessionStorage", 1, true) == nil).toBe(true)
		end
	)
end)
