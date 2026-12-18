--!strict
-- f0486 AC3: `zn upgrade` asks GitHub's compare API before downloading anything, replaces the running
-- binary atomically in one step only when `behind` and SHA-256 matches, and deletes mismatched downloads
-- leaving the installed `zn` unchanged.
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

local function buildPair(base: string, home: string): (string, string, string, string)
	local origin = `{base}/origin.git`
	t.expect(process.exec("git", { "init", "--bare", "-b", "main", origin }).ok).toBe(true)
	local repo = `{base}/pickman`
	t.expect(process.exec("git", { "clone", "-q", origin, repo }).ok).toBe(true)
	fixture.git(repo, { "checkout", "-B", "main" })
	fixture.git(repo, { "config", "user.name", "f0486-fixture" })
	fixture.git(repo, { "config", "user.email", "f0486-fixture@example.invalid" })
	zn.copyTooling(repo)
	engine.empty(repo)
	local cOld = zn.commit(repo, "old z-nile")
	local bOld = zn.build("upgrade-old", {}, repo, home)
	if not bOld.ok then
		error(`old build failed: {bOld.stderr}`, 2)
	end

	-- c0524: a z-nile/ edit that survives the cutover (z-nile/roots.luau is gone)
	fs.writeFile(`{repo}/z-nile/README.md`, fs.readFile(`{repo}/z-nile/README.md`) .. "\nnew release\n")
	local cNew = zn.commit(repo, "new z-nile")
	local bNew = zn.build("upgrade-new", {}, repo, home)
	if not bNew.ok then
		error(`new build failed: {bNew.stderr}`, 2)
	end
	return cOld, bOld.bin, cNew, bNew.bin
end

local function startServer(
	cNew: string,
	newBytes: string,
	sumsText: string,
	calls: { string }
): (number, { stop: (any) -> () })
	local port = 0
	for _ = 1, 30 do
		local candidate = math.random(30000, 60000)
		local ok, handle = pcall(net.serve, candidate, function(req: any): any
			table.insert(calls, `{req.method} {req.path}`)
			local baseUrl = `http://127.0.0.1:{candidate}`
			if req.path == "/repos/philipbergen/z-nile/releases/latest" then
				return {
					status = 200,
					body = serde.encode("json" :: "json", {
						tag_name = `zn-{string.sub(cNew, 1, 12)}`,
						target_commitish = cNew,
						assets = {
							{
								name = "SHA256SUMS",
								browser_download_url = `{baseUrl}/assets/SHA256SUMS`,
							},
							{
								name = "zn-darwin-arm64",
								browser_download_url = `{baseUrl}/assets/zn-darwin-arm64`,
							},
						},
					}),
				}
			end
			if string.find(req.path, "^/repos/philipbergen/z%-nile/compare/") then
				return {
					status = 200,
					body = serde.encode("json" :: "json", { status = "behind" }),
				}
			end
			if req.path == "/assets/SHA256SUMS" then
				return { status = 200, body = sumsText }
			end
			if req.path == "/assets/zn-darwin-arm64" then
				return { status = 200, body = newBytes }
			end
			return { status = 404, body = "not found" }
		end)
		if ok then
			port = candidate
			task.wait(0.05)
			return port, handle
		end
	end
	error("could not bind loopback HTTP server", 2)
end

return t.spec("f0486 AC3 zn upgrade verifies compare API and SHA-256 before atomic replace", function(it)
	it(
		"zn upgrade compares before downloading, upgrades atomically on behind with valid SHA-256, and deletes download on mismatch",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-upgrade/main")
			local home = `{base}/home`
			fs.writeDir(home)

			local cOld, oldBin, cNew, newBin = buildPair(base, home)
			local oldBytes = fs.readFile(oldBin)
			local newBytes = fs.readFile(newBin)
			local newSha = serde.hash("sha256", newBytes)

			local binDir = `{home}/.local/bin`
			fs.writeDir(binDir)
			local installed = `{binDir}/zn`
			fs.writeFile(installed, oldBytes)
			t.expect(process.exec("chmod", { "0755", installed }).ok).toBe(true)

			-- 1. Bad SHA-256: fails, deletes temp download, leaves installed binary unchanged
			local badCalls: { string } = {}
			local badSums = `# commit {cNew}\n{string.rep("0", 64)}  zn-darwin-arm64\n`
			local badPort, badServer = startServer(cNew, newBytes, badSums, badCalls)
			local tmpBad = `{base}/tmp-bad`
			fs.writeDir(tmpBad)
			local badRes = zn.run(installed, base, home, { "upgrade" }, {
				ZN_GITHUB_API = `http://127.0.0.1:{badPort}`,
				TMPDIR = tmpBad,
			})
			badServer:stop()
			t.expect(badRes.code ~= 0).toBe(true)
			t.expect(fs.readFile(installed) == oldBytes).toBe(true)
			t.expect(#fs.readDir(tmpBad)).toBe(0)
			t.expect(#fs.readDir(binDir)).toBe(1)

			-- 2. Valid SHA-256 and behind: compare runs BEFORE asset downloads, binary replaced atomically
			local okCalls: { string } = {}
			local goodSums = `# commit {cNew}\n{newSha}  zn-darwin-arm64\n`
			local okPort, okServer = startServer(cNew, newBytes, goodSums, okCalls)
			local tmpOk = `{base}/tmp-ok`
			fs.writeDir(tmpOk)
			local okRes = zn.run(installed, base, home, { "upgrade" }, {
				ZN_GITHUB_API = `http://127.0.0.1:{okPort}`,
				TMPDIR = tmpOk,
			})
			okServer:stop()
			if okRes.code ~= 0 then
				error(`zn upgrade failed ({okRes.code}):\n{okRes.stdout}\n{okRes.stderr}`, 2)
			end

			t.expect(#okCalls >= 4).toBe(true)
			t.expect(okCalls[1]).toBe("GET /repos/philipbergen/z-nile/releases/latest")
			t.expect(okCalls[2]).toBe(`GET /repos/philipbergen/z-nile/compare/{cNew}...{cOld}`)
			t.expect(fs.readFile(installed) == newBytes).toBe(true)
			local mode =
				process.exec("perl", { "-e", 'printf "%04o", (stat($ARGV[0]))[2] & 07777', installed })
			t.expect(mode.stdout).toBe("0755")
			t.expect(#fs.readDir(tmpOk)).toBe(0)
			t.expect(#fs.readDir(binDir)).toBe(1)

			local verAfter = zn.run(installed, base, home, { "version" })
			t.expect(verAfter.code).toBe(0)
			t.expect(has(verAfter.stdout, cNew)).toBe(true)
		end
	)
end)
