--!strict
-- f0486 AC4: `zn upgrade` downloads nothing and leaves `zn` unchanged when compare returns
-- identical, ahead, diverged, unknown commit (404), API error (500), or when unknown flags (like --force) are passed.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local net = require("@lune/net")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local zn = require("./znlib")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function serveCompareCase(
	relCommit: string,
	compareCode: number,
	compareBody: string,
	assetHits: { string }
): (number, { stop: (any) -> () })
	for _ = 1, 30 do
		local port = math.random(30000, 60000)
		local ok, handle = pcall(net.serve, port, function(req: any): any
			local baseUrl = `http://127.0.0.1:{port}`
			if req.path == "/repos/philipbergen/z-nile/releases/latest" then
				return {
					status = 200,
					body = serde.encode("json" :: "json", {
						tag_name = `zn-{string.sub(relCommit, 1, 12)}`,
						target_commitish = relCommit,
						assets = {
							{ name = "SHA256SUMS", browser_download_url = `{baseUrl}/assets/SHA256SUMS` },
							{
								name = "zn-darwin-arm64",
								browser_download_url = `{baseUrl}/assets/zn-darwin-arm64`,
							},
						},
					}),
				}
			end
			if string.find(req.path, "^/repos/philipbergen/z%-nile/compare/") then
				return { status = compareCode, body = compareBody }
			end
			table.insert(assetHits, req.path)
			return { status = 500, body = "must not download" }
		end)
		if ok then
			task.wait(0.05)
			return port, handle
		end
	end
	error("could not bind loopback HTTP server", 2)
end

return t.spec("f0486 AC4 zn upgrade refuses non-behind compare outcomes and force flags", function(it)
	it(
		"zn upgrade skips downloads and leaves binary unchanged on identical, ahead, diverged, unknown commit, API error, and bad flags",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-upgrade-guards/run")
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
			local built = zn.build("guards", zn.hostLuneArgs(), repo, home)
			if not built.ok then
				error(`build failed: {built.stderr}`, 2)
			end
			local binBytes = fs.readFile(built.bin)
			local relCommit = string.rep("a", 40)

			-- Non-error non-upgrade outcomes: exit 0, print answer, 0 asset downloads
			for _, status in { "identical", "ahead", "diverged" } do
				local hits: { string } = {}
				local port, srv = serveCompareCase(
					relCommit,
					200,
					serde.encode("json" :: "json", { status = status }),
					hits
				)
				local r = zn.run(built.bin, base, home, { "upgrade" }, {
					ZN_GITHUB_API = `http://127.0.0.1:{port}`,
				})
				srv:stop()
				t.expect(r.code).toBe(0)
				t.expect(has(r.stdout .. r.stderr, status)).toBe(true)
				t.expect(#hits).toBe(0)
				t.expect(fs.readFile(built.bin) == binBytes).toBe(true)
			end

			-- Unknown commit (404) and API error (500): exit non-zero, 0 asset downloads, binary unchanged
			for _, code in { 404, 500 } do
				local hits: { string } = {}
				local port, srv = serveCompareCase(relCommit, code, '{"message":"err"}', hits)
				local r = zn.run(built.bin, base, home, { "upgrade" }, {
					ZN_GITHUB_API = `http://127.0.0.1:{port}`,
				})
				srv:stop()
				t.expect(r.code ~= 0).toBe(true)
				t.expect(#hits).toBe(0)
				t.expect(fs.readFile(built.bin) == binBytes).toBe(true)
			end

			-- No --force flag allowed
			local forced = zn.run(built.bin, base, home, { "upgrade", "--force" })
			t.expect(forced.code ~= 0).toBe(true)
			t.expect(fs.readFile(built.bin) == binBytes).toBe(true)
		end
	)
end)
