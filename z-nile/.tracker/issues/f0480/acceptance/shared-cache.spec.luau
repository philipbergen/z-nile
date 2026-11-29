--!strict
-- f0480 AC5: each OS user's run of a shared `zn` unpacks its payload into that user's own
-- `~/.cache/zn/<content id>/` with folders of mode 0700, so no user runs files another user can write.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function payloadID(versionOut: string): string
	local id = string.match(versionOut, "payload%s+([0-9a-f]+)")
	if not id then
		error(`expected 'payload <hex>' in zn version output, got: {versionOut}`, 2)
	end
	return id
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

		local built = zn.build("shared", zn.hostLuneArgs(), nil, homeA)
		if not built.ok then
			error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
		end

		local v = zn.run(built.bin, base, homeA, { "version" })
		t.expect(v.code).toBe(0)
		local id = payloadID(v.stdout)

		local resA = zn.run(built.bin, base, homeA, { "run", "--time", "5", "--", "true" })
		t.expect(resA.code).toBe(0)
		local resB = zn.run(built.bin, base, homeB, { "run", "--time", "5", "--", "true" })
		t.expect(resB.code).toBe(0)

		-- Also trigger full engine extraction in both HOMEs.
		t.expect(zn.run(built.bin, base, homeA, { "help" }).code).toBe(0)
		t.expect(zn.run(built.bin, base, homeB, { "help" }).code).toBe(0)

		local cacheA = `{homeA}/.cache/zn/{id}`
		local cacheB = `{homeB}/.cache/zn/{id}`
		t.expect(fs.isDir(cacheA)).toBe(true)
		t.expect(fs.isDir(cacheB)).toBe(true)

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
				"./internal/payload",
				"^(TestEveryFolderAndFileIsCreatedPrivate|TestAFolderOrRuntimeFileOwnedByAnotherUserIsRefusedNamingIt|TestAFolderOrRuntimeFileWritableByGroupOrOthersIsRefusedNamingIt)$"
			)
		end
	)
end)
