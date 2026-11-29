--!strict
-- f0480 AC3: every zn built by znbuild.sh records the commit of pickman whose z-nile/ it was built from,
-- and zn version prints that commit without extracting the payload.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0480 AC3 zn version prints pickman z-nile commit", function(it)
	it(
		"records latest z-nile/ commit, ignores non-z-nile commits, and extracts nothing on version",
		function()
			zn.needGo()
			local base = zn.fresh("f0480-version")
			local src = `{base}/src`
			local home = `{base}/home`
			fs.writeDir(src)
			fs.writeDir(home)
			zn.copyTooling(src)
			fs.writeFile(`{src}/README.md`, "initial\n")
			process.exec("git", { "init", "-q", "-b", "main", src })
			local c1 = zn.commit(src, "initial z-nile", "f0480-version")

			-- Build at C1
			local b1 = zn.build("version-c1", zn.hostLuneArgs(), src, home)
			if not b1.ok then
				error(`build c1 failed: {b1.stderr}`, 2)
			end
			local cache = `{base}/cache-v1`
			local v1 = zn.run(b1.bin, base, home, { "version" }, { ZN_CACHE = cache })
			t.expect(v1.code).toBe(0)
			t.expect(has(v1.stdout, `z-nile {c1}`)).toBe(true)
			t.expect(fs.isDir(`{cache}/zn`)).toBe(false)

			-- Commit C2 outside z-nile/
			fs.writeFile(`{src}/README.md`, "outside edit\n")
			local c2 = zn.commit(src, "outside edit", "f0480-version")
			t.expect(c2 == c1).toBe(false)

			local b2 = zn.build("version-c2", zn.hostLuneArgs(), src, home)
			if not b2.ok then
				error(`build c2 failed: {b2.stderr}`, 2)
			end
			local v2 = zn.run(b2.bin, base, home, { "version" }, { ZN_CACHE = cache })
			t.expect(v2.code).toBe(0)
			t.expect(has(v2.stdout, `z-nile {c1}`)).toBe(true)
			t.expect(has(v2.stdout, c2)).toBe(false)

			-- Commit C3 inside z-nile/
			fs.writeFile(`{src}/z-nile/engine/probe.luau`, "--!strict\nreturn {}\n")
			local c3 = zn.commit(src, "z-nile edit", "f0480-version")
			local b3 = zn.build("version-c3", zn.hostLuneArgs(), src, home)
			if not b3.ok then
				error(`build c3 failed: {b3.stderr}`, 2)
			end
			local v3 = zn.run(b3.bin, base, home, { "version" }, { ZN_CACHE = cache })
			t.expect(v3.code).toBe(0)
			t.expect(has(v3.stdout, `z-nile {c3}`)).toBe(true)
		end
	)
end)
