--!strict
-- f0480 AC5: each OS user's run of a shared `zn` unpacks its payload into that user's own
-- `~/.cache/zn/<content id>/` with folders of mode 0700, so no user runs files another user can write.
-- c0524: zn carries no payload, only static assets, and the one command that writes them out is a standalone `zn app`:
-- the app page, into `~/.cache/zn/<asset id>/`. `zn version` and `zn run` write no cache at all.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local zn = require("./znlib")

-- The one folder under <home>/.cache/zn: the asset id a standalone zn app wrote its page under.
local function assetID(home: string): string
	local root = `{home}/.cache/zn`
	local entries = if fs.isDir(root) then fs.readDir(root) else {}
	if #entries ~= 1 then
		error(`expected one asset folder under {root}, got: {table.concat(entries, ", ")}`, 2)
	end
	return entries[1]
end

local function daemonsOf(stateDir: string): { number }
	local pattern = "live.*serve.*--dir " .. (string.gsub(stateDir, "[^%w/_%-]", "\\%0"))
	local r = process.exec("pgrep", { "-f", pattern })
	local out: { number } = {}
	for line in string.gmatch(r.stdout, "%d+") do
		table.insert(out, tonumber(line) :: number)
	end
	return out
end

-- `zn app` in `home` (it writes the app page out), then the daemon it started is shut down and nothing is left running.
local function runApp(bin: string, home: string, state: string)
	fs.writeDir(state)
	local env = { ZN_LIVE_SOCKDIR = process.env.TMPDIR or "/tmp" }
	local ok, err = pcall(function()
		local app = zn.run(bin, "/", home, { "app", "--dir", state }, env)
		t.assert(app.code == 0, `zn app failed ({app.code}): {app.stdout}{app.stderr}`)
	end)
	pcall(zn.run, bin, "/", home, { "live", "shutdown", "--dir", state }, env)
	for _ = 1, 100 do
		if #daemonsOf(state) == 0 then
			break
		end
		task.wait(0.05)
	end
	for _, pid in daemonsOf(state) do
		process.exec("kill", { "-9", tostring(pid) })
	end
	if not ok then
		error(err, 0)
	end
end

local function dirModes(root: string): { string }
	local r = process.exec("perl", {
		"-MFile::Find",
		"-e",
		'my @bad; find(sub { return unless -d $_; my $m = (lstat($_))[2] & 07777; push @bad, sprintf("%s=%04o", $File::Find::name, $m) if $m != 0700; }, $ARGV[0]); print join("\n", @bad);',
		root,
	})
	if not r.ok then
		error(`perl stat failed on {root}: {r.stderr}`, 2)
	end
	if r.stdout == "" then
		return {}
	end
	return string.split(r.stdout, "\n")
end

return t.spec("f0480 AC5 shared zn unpacks per-user private 0700 cache", function(it)
	it("unpacks separately into each HOME's ~/.cache/zn/<id> with all folders mode 0700", function()
		zn.needGo()
		local base = zn.fresh("f0480-shared")
		local homeA = `{base}/user-a`
		local homeB = `{base}/user-b`
		fs.writeDir(homeA)
		fs.writeDir(homeB)

		local built = zn.build("shared", {}, nil, homeA)
		if not built.ok then
			error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
		end

		local v = zn.run(built.bin, base, homeA, { "version" })
		t.expect(v.code).toBe(0)
		t.expect(fs.isDir(`{homeA}/.cache/zn`)).toBe(false)

		local resA = zn.run(built.bin, base, homeA, { "run", "--time", "5", "--", "true" })
		t.expect(resA.code).toBe(0)
		local resB = zn.run(built.bin, base, homeB, { "run", "--time", "5", "--", "true" })
		t.expect(resB.code).toBe(0)

		-- Also run bare zn in both HOMEs, then the one command that writes the cache: zn app.
		t.expect(zn.run(built.bin, base, homeA, {}).code).toBe(0)
		t.expect(zn.run(built.bin, base, homeB, {}).code).toBe(0)
		runApp(built.bin, homeA, `{base}/state-a`)
		runApp(built.bin, homeB, `{base}/state-b`)
		local id = assetID(homeA)
		t.expect(assetID(homeB)).toBe(id)

		local cacheA = `{homeA}/.cache/zn/{id}`
		local cacheB = `{homeB}/.cache/zn/{id}`
		t.expect(fs.isDir(cacheA)).toBe(true)
		t.expect(fs.isDir(cacheB)).toBe(true)
		for _, cache in { cacheA, cacheB } do
			t.expect(fs.isFile(`{cache}/z-nile/app/index.html`)).toBe(true)
			t.expect(fs.isFile(`{cache}/z-nile/app/live.js`)).toBe(true)
		end

		-- Empty-table check: every folder under ~/.cache/zn/<id> and ~/.cache/zn itself is mode 0700.
		t.expect(#dirModes(`{homeA}/.cache/zn`)).toBe(0)
		t.expect(#dirModes(`{homeB}/.cache/zn`)).toBe(0)
	end)

	it(
		"Go safety tests enforce 0700 folders and refuse foreign-owned or group/world-writable caches",
		function()
			zn.needGo()
			local base = zn.fresh("f0480-shared-go")
			zn.runGoTest(
				base,
				"./internal/assets",
				"^(TestEveryFolderAndFileIsCreatedPrivate|TestForeignOwnedCacheRefused|TestGroupOrWorldWritableCacheRefused)$",
				{
					"TestEveryFolderAndFileIsCreatedPrivate",
					"TestForeignOwnedCacheRefused",
					"TestGroupOrWorldWritableCacheRefused",
				}
			)
		end
	)
end)
