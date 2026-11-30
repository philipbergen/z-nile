--!strict
-- f0486 AC5: `zn upgrade` prints a clear message, changes nothing and exits non-zero when the
-- repository has no release, or when the installed `zn` is owned by root or another user (printing `sudo zn upgrade`).
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local net = require("@lune/net")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local zn = require("./znlib")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0486 AC5 zn upgrade refuses missing release and foreign-owned binary", function(it)
	it(
		"zn upgrade exits non-zero when repository has no release or binary is owned by root/another user",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-upgrade-refusals/run")
			local home = `{base}/home`
			fs.writeDir(home)

			local origin = `{base}/origin.git`
			t.expect(process.exec("git", { "init", "--bare", "-b", "main", origin }).ok).toBe(true)
			local repo = `{base}/pickman`
			t.expect(process.exec("git", { "clone", "-q", origin, repo }).ok).toBe(true)
			fixture.git(repo, { "checkout", "-B", "main" })
			fixture.git(repo, { "config", "user.name", "f0486-fixture" })
			fixture.git(repo, { "config", "user.email", "f0486-fixture@example.invalid" })
			zn.copyTooling(repo)
			engine.empty(repo)
			zn.commit(repo, "seed")
			local built = zn.build("refusals", zn.hostLuneArgs(), repo, home)
			if not built.ok then
				error(`build failed: {built.stderr}`, 2)
			end
			local binBytes = fs.readFile(built.bin)

			-- 1. No release (HTTP 404 on /releases/latest)
			local port = 0
			local srv: { stop: (any) -> () }? = nil
			for _ = 1, 30 do
				local candidate = math.random(30000, 60000)
				local ok, handle = pcall(net.serve, candidate, function(_req: any): any
					return { status = 404, body = '{"message":"Not Found"}' }
				end)
				if ok then
					port = candidate
					srv = handle
					task.wait(0.05)
					break
				end
			end
			if not srv then
				error("could not bind loopback HTTP server", 2)
			end
			local noRel = zn.run(built.bin, base, home, { "upgrade" }, {
				ZN_GITHUB_API = `http://127.0.0.1:{port}`,
			});
			(srv :: any):stop()
			t.expect(noRel.code ~= 0).toBe(true)
			t.expect(has(string.lower(noRel.stderr), "no release")).toBe(true)
			t.expect(fs.readFile(built.bin) == binBytes).toBe(true)

			-- 2. Root/foreign owner check (UID check seam tested in Go unit tests because chown to root requires root)
			zn.runGoTest(
				base,
				"./internal/release",
				"^(TestUpgradeRefusesForeignOwnerAndPrintsSudoCommand)$",
				{ "TestUpgradeRefusesForeignOwnerAndPrintsSudoCommand" }
			)
		end
	)
end)
