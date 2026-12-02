--!strict
-- f0486 AC2: First install from downloaded zn-darwin-arm64 and SHA256SUMS passes `shasum -a 256 -c`
-- and runs `./zn-darwin-arm64 install` on a Mac with no checkout, writing 0755 `~/.local/bin/zn`
-- with working `zn version`.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function toolDirs(): string
	local dirs = {}
	for _, cmd in { "go", "shasum" } do
		local w = process.exec("sh", { "-c", `command -v {cmd}` })
		if w.ok then
			local dir = string.match(trim(w.stdout), "^(.*)/[^/]+$")
			if dir then
				table.insert(dirs, dir)
			end
		end
	end
	return table.concat(dirs, ":")
end

return t.spec("f0486 AC2 first install from release assets works without a checkout", function(it)
	it(
		"downloaded zn-darwin-arm64 and SHA256SUMS pass shasum -a 256 -c and zn install writes 0755 ~/.local/bin/zn",
		function()
			zn.needGo()
			local base = zn.fresh("f0486-first-install/run")
			local buildHome = `{base}/build-home`
			fs.writeDir(buildHome)

			local origin = `{base}/origin.git`
			t.expect(process.exec("git", { "init", "--bare", "-b", "main", origin }).ok).toBe(true)
			local repo = `{base}/pickman`
			t.expect(process.exec("git", { "clone", "-q", origin, repo }).ok).toBe(true)
			fixture.git(repo, { "checkout", "-B", "main" })
			fixture.git(repo, { "config", "user.name", "f0486-fixture" })
			fixture.git(repo, { "config", "user.email", "f0486-fixture@example.invalid" })
			zn.copyTooling(repo)
			engine.empty(repo)
			local c1 = zn.commit(repo, "seed release commit")
			fixture.git(repo, { "push", "-qu", "origin", "main" })

			local built = zn.build("first-install", zn.hostLuneArgs(), repo, buildHome)
			if not built.ok then
				error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
			end

			local stage = `{base}/release-out`
			fs.writeDir(stage)
			local env = zn.goEnv(buildHome)
			env.PATH = `{toolDirs()}:{zn.path()}`
			local dry =
				zn.run(built.bin, repo, buildHome, { "release", "--dry-run", "--out-dir", stage }, env)
			if dry.code ~= 0 then
				error(`zn release --dry-run failed ({dry.code}):\n{dry.stdout}\n{dry.stderr}`, 2)
			end

			-- Delete checkout completely to prove target machine needs no checkout
			fs.removeDir(repo)
			fs.removeDir(origin)

			local dl = `{base}/downloads`
			fs.writeDir(dl)
			t.expect(process.exec("cp", { "-p", `{stage}/zn-darwin-arm64`, `{dl}/zn-darwin-arm64` }).ok)
				.toBe(true)
			t.expect(process.exec("cp", { "-p", `{stage}/SHA256SUMS`, `{dl}/SHA256SUMS` }).ok).toBe(true)

			local chk = process.exec("shasum", { "-a", "256", "-c", "SHA256SUMS" }, { cwd = dl })
			t.expect(chk.ok).toBe(true)
			t.expect(
				has(fs.readFile(`{dl}/SHA256SUMS`), serde.hash("sha256", fs.readFile(`{dl}/zn-darwin-arm64`)))
			)
				.toBe(true)

			local targetHome = `{base}/target-home`
			fs.writeDir(targetHome)
			local inst = zn.run(`{dl}/zn-darwin-arm64`, dl, targetHome, { "install" }, {
				PATH = `{targetHome}/.local/bin:/usr/local/bin:/usr/bin:/bin`,
			})
			t.expect(inst.code).toBe(0)

			local installed = `{targetHome}/.local/bin/zn`
			t.expect(fs.isFile(installed)).toBe(true)
			local mode =
				process.exec("perl", { "-e", 'printf "%04o", (stat($ARGV[0]))[2] & 07777', installed })
			t.expect(mode.stdout).toBe("0755")

			local ver = zn.run(installed, targetHome, targetHome, { "version" })
			t.expect(ver.code).toBe(0)
			t.expect(has(ver.stdout, c1)).toBe(true)
			t.expect(fs.isDir(`{targetHome}/.cache/zn`)).toBe(false)
		end
	)
end)
