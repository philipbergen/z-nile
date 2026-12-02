--!strict
-- f0480 AC2: `zn install` run as root writes /usr/local/bin/zn owned by root with mode 0755;
-- run as any other user it writes ~/.local/bin/zn owned by that user with mode 0755 and warns
-- when ~/.local/bin does not come before /usr/local/bin on PATH.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0480 AC2 zn install places zn and checks PATH order", function(it)
	it("non-root zn install writes ~/.local/bin/zn with mode 0755 and checks PATH order", function()
		zn.needGo()
		local base = zn.fresh("f0480-install")
		local home = `{base}/home`
		fs.writeDir(home)
		local built = zn.build("install", zn.hostLuneArgs(), nil, home)
		if not built.ok then
			error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
		end

		local userBin = `{home}/.local/bin`
		local installed = `{userBin}/zn`

		-- 1. ~/.local/bin comes before /usr/local/bin: no warning
		local okOrder = zn.run(built.bin, base, home, { "install" }, {
			PATH = `{userBin}:/usr/local/bin:/usr/bin:/bin`,
		})
		t.expect(okOrder.code).toBe(0)
		t.expect(fs.isFile(installed)).toBe(true)
		t.expect(has(okOrder.stderr, "/usr/local/bin")).toBe(false)
		local mode = process.exec("perl", { "-e", 'printf "%04o", (stat($ARGV[0]))[2] & 07777', installed })
		t.expect(mode.stdout).toBe("0755")

		local vOrig = zn.run(built.bin, base, home, { "version" })
		local vInst = zn.run(installed, base, home, { "version" })
		t.expect(vInst.code).toBe(0)
		t.expect(vInst.stdout).toBe(vOrig.stdout)

		-- 2. /usr/local/bin comes before ~/.local/bin: warns on stderr, still exits 0
		local sysFirst = zn.run(built.bin, base, home, { "install" }, {
			PATH = `/usr/local/bin:{userBin}:/usr/bin:/bin`,
		})
		t.expect(sysFirst.code).toBe(0)
		t.expect(has(sysFirst.stderr, ".local/bin")).toBe(true)
		t.expect(has(sysFirst.stderr, "/usr/local/bin")).toBe(true)

		-- 3. ~/.local/bin missing from PATH: warns on stderr, still exits 0
		local missing = zn.run(built.bin, base, home, { "install" }, {
			PATH = "/usr/local/bin:/usr/bin:/bin",
		})
		t.expect(missing.code).toBe(0)
		t.expect(has(missing.stderr, ".local/bin")).toBe(true)
		t.expect(has(missing.stderr, "/usr/local/bin")).toBe(true)
	end)

	it("Go unit tests pin root install to /usr/local/bin/zn owned by root with mode 0755", function()
		zn.needGo()
		local base = zn.fresh("f0480-install-go")
		zn.runGoTest(
			base,
			"./cmd/zn",
			"^(TestInstallRootWritesSystemBin|TestInstallUserWritesLocalBinAndPathWarning|TestPathWarning)$",
			{
				"TestInstallRootWritesSystemBin",
				"TestInstallUserWritesLocalBinAndPathWarning",
				"TestPathWarning",
			}
		)
	end)
end)
