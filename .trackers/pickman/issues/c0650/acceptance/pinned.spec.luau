--!strict
-- c0650 AC1: the 31 files that assumed Pickman's one layout are narrowed to look its parts up through
-- @tests/lib/layout (before and after f0568 puts Pickman in the shared place), and each is pinned whole: the SHA-256
-- of its exact text, item ids masked to "ID" and CRLF made LF, nothing else tolerated, because a newline ends a line
-- comment (zz-test, Pin narrowed promoted specs whole; c0200's and c0380's model). `sha` is the narrowed file, from
-- c0650's experiments/prototype.patch; the chained pins of these files (c0128's golden, c0164's walls, c0200's and
-- c0380's narrowed specs) are among them, holding the narrowed digests. While this spec is sequestered it also checks
-- that every file still starts from the text prep narrowed (`base`, the file at origin/main when prep ran: a moved base
-- means the narrowing must be redone, not that the pin is wrong) and that the branch touches no product code and no
-- other spec. Any later change to one of these files must update its digest here.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, base: string, sha: string } } = {
	{
		path = "tests/acceptance/c0128/golden.spec.luau",
		base = "3cb2662911a280aecf7dbb2ed4938f33d90c97d2ae7adfb99f9972a453eeac39",
		sha = "8f56ea1dc9cfea95b4553b598df9f389d98636d0922a1f1ec8f5b83e633fcda4",
	},
	{
		path = "tests/acceptance/c0129/submits.spec.luau",
		base = "c5676a1ad7a18b35d70307d7c626870d826ab3d49e54c2d98e6bf15634988a02",
		sha = "979b4c9a4555fef2e4e74e0034ae36611d40d10ce370f15d8b5d6b66dd5cf0ab",
	},
	{
		path = "tests/acceptance/c0164/walls.spec.luau",
		base = "3b91fe8bd1edbbedea242614d8329803befb3481b596511879109d967c3ac1be",
		sha = "eb8ef831cf684abf42038c49c2bb2900a3e94f7a7f45079f770665047c88e27c",
	},
	{
		path = "tests/acceptance/c0200/adapters.spec.luau",
		base = "261da7d494c7b0dd2a4218d0be7a2f1d7b6c7d8365f129e2a036972078cf3da1",
		sha = "b37cfaec81f45529a229803d4543592b79ed03aff7e8d4343947b1df8a06e304",
	},
	{
		path = "tests/acceptance/c0200/narrowed.spec.luau",
		base = "595ad14567cdca8da3ac19f529d7d55c88bfbc98b8c9f036f12c73df134af90c",
		sha = "6ff442679379bc9cbb23dd0bbd8371db3480593f5304e620c3c4f3f5a6b53a3a",
	},
	{
		path = "tests/acceptance/c0200/place.spec.luau",
		base = "ac3713cd510bddb13db941f4738c5f409ada4041a31af0f68f908fce38391ea6",
		sha = "444868a9d568c67208a6a646f50330932a560df4e32cc77a38ad93b4521fada8",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		base = "eeed4bbcca103ac832cd15563d9648b33b2fa1df101d004b69462ddc891216e1",
		sha = "c97feee97b019b43d2a598837436a4f766e4b6dae4de7ea456fe63e010b25838",
	},
	{
		path = "tests/acceptance/c0202/clients.spec.luau",
		base = "d3da8dc18f48bb90bd2f46f84e86fe48f7e31c662fd72a2d70220585f92593b6",
		sha = "8669be90fb32d92d1e45f5ddcae8be6ed4a52c14653183a3e4457b471f824a9d",
	},
	{
		path = "tests/acceptance/c0202/lobby.spec.luau",
		base = "0cbe9d7fa029d98b64c3d7e121277ed2ce87489e6723d889c7b534f2a5afffab",
		sha = "42baf544c5c7dad92eed52aaecf36b9e93b199167bac51694cab9a59ee7b3399",
	},
	{
		path = "tests/acceptance/c0202/offer.spec.luau",
		base = "a14934efc980f96ba192a86ff14751299bd4e110ed097982db55d2a23eaf1232",
		sha = "6730b03fdf0ae935d2419688348797dbb82d064d1c25974dd4a3d0393d279d7b",
	},
	{
		path = "tests/acceptance/c0202/place.spec.luau",
		base = "dd57a15d49adbda47aafbfc8c89e07ea414b0e7bc2c1566cd56ae119aae51355",
		sha = "093906333b24edd017a76ee97fba68f8c67ddc00e7aedfd4f1b8c9e9e44710bc",
	},
	{
		path = "tests/acceptance/c0202/records.spec.luau",
		base = "2672bf63b95a3a25d9df608a7d9b3f2cd9f12d9c91329415e5a7b3ac7c7ad592",
		sha = "de53af1cfb23a1528e1a3fd031dd133abacb639d830bab8df8393cfb79096fbf",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		base = "12eef9a5fd276f21b96d455a51adc018715e1f58b378a2ebb6f22e7bd903b628",
		sha = "8119799e1b35c6285985ce07001b9133985f72bbab4f409a73f86c4b29088a9d",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		base = "30e02fa90e095a6a21a3755b0deb891524d33928868316fe5c14116d219e00e1",
		sha = "fb9cebb502a535bf85b7c675ea1cbdaa6abe433149841a6e105bb6bfd3db1399",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		base = "c179533050f5a50ed1e288b752c390ab8967d44d87f0fc04a2969bd2f3defc39",
		sha = "9c4b3dd3e074b85dc00de949f0b4b7bb94a1a5cfd6b20e8887da1109f9a72e6c",
	},
	{
		path = "tests/acceptance/f0024/adapter.spec.luau",
		base = "1c1a5c0edfaaa26e8b2214d4f194a12cc6c0e963563fb22cadc379f04902bff3",
		sha = "26d0c1519009d71821b4397bd7721a200f4f67ec9e0284997324c0754a7dba13",
	},
	{
		path = "tests/acceptance/f0025/sessions.spec.luau",
		base = "4641a9731fdaf71aa0ab7e69b06afaa665fcd160a95a2a13ff03bfdc199b98d4",
		sha = "13ab01b41284d90b443bb2437ad32d65f42c81a3dd4d9f2dc92102b6ab1c5da2",
	},
	{
		path = "tests/acceptance/f0026/adapters.spec.luau",
		base = "e5bb6eee3888408d70e2ae19d38075cc2b41961652a37647e275b39c892d969e",
		sha = "e647aa7429b05278dd53f29e84d45ae477f5a7e53888fcf0eda8457ead68c41f",
	},
	{
		path = "tests/acceptance/f0061/lobby-place.spec.luau",
		base = "e3aac1fab41a7422e1467359cae60ae6755b664705f3f0f993a05f88f1b42cb5",
		sha = "ea5b764b8ceb61b92fac7e272d8a349d941e90283e68d4c742d169a85d630d84",
	},
	{
		path = "tests/acceptance/f0065/client.spec.luau",
		base = "13b288d22d1637d3ef08992fd61046bd82a84de210c69e378ef6ade7589bc071",
		sha = "bcff65fa570f19873a91de0876f386a3a260d5be34d6d50034eff31e58aa8cef",
	},
	{
		path = "tests/acceptance/f0065/place.spec.luau",
		base = "fce0de6e5f2f750618d851ca694390d1b2e8cf46e0c416eb5d54ae3b578edb04",
		sha = "aacafd3470738415702424a37eb4f945b89924e4db61db7abf0bdc9a2120433b",
	},
	{
		path = "tests/acceptance/f0065/returns.spec.luau",
		base = "64614c90c4b09c834631af68bf351fded732ba7a9ae46ae90c5226dcf13d6dc9",
		sha = "c530640c0df0dc0dca1afdbafb1831637d94357bf1b51b438bbcb6d4b92eb496",
	},
	{
		path = "tests/acceptance/f0065/run.spec.luau",
		base = "73d96ebf372e13ba03b69d267594840bdd5bc0d1525aff2e7f937596d098a0cc",
		sha = "001f726b9205a60b5b0c83ea78929c69162317c09688dd77c72f826f72373781",
	},
	{
		path = "tests/acceptance/f0065/sessions.spec.luau",
		base = "c67958d2987573fa9ac7e18486c8480255160ed0af4eb4ec85339502d9e9cd86",
		sha = "3aea5ae32dc1f12d4bd633b093a527210dfd3a672a54a8c88bad7b9f7a91f061",
	},
	{
		path = "tests/acceptance/f0126/views.spec.luau",
		base = "1d86569120dd8c67e398c256736534ba9e87ef9ca8bbae81680ebdfaab094dcd",
		sha = "4ec2ff8a6caa457f95fb7eb0e06e2a78df462fe153c35ec3b8e0657e9e722f82",
	},
	{
		path = "tests/acceptance/f0145/clients.spec.luau",
		base = "09eac2914c4f420f4cdbeca19fede1a644a9540192f2263bf1c751c8f09306a9",
		sha = "d152d1925b07e45b719fa735097f7c90db5340930c4e082d7836781d74de667e",
	},
	{
		path = "tests/acceptance/f0145/place.spec.luau",
		base = "97e7ab1d01e36769c8b8fec8ea5de70b43ab401a37610589001011daf68bc5eb",
		sha = "39b8b747a48d859585a2eb00f624eaa4583ddd459dbc4a04fa4eb8d02a73a877",
	},
	{
		path = "tests/acceptance/f0145/runs.spec.luau",
		base = "93601ee03c440a20aac05ea7b5f68f62f65fcacd966786bc2872674798c8f496",
		sha = "0d93737f04ab7060a827237cfc9021da9eb2c728d95e9e1a8fbb38d4fd84100e",
	},
	{
		path = "tests/acceptance/f0148/adapters.spec.luau",
		base = "201aeb90e5f016f6022a9531b9097b01594b8fa8040b6eb64c83cdd47d656759",
		sha = "666f4468b739128dcfc825d00b0b159b69a25cd5e24e766250b1c2734225bfb7",
	},
	{
		path = "tests/lib/fakeengine.luau",
		base = "723daf1c896105338964e852cfde3f978a8bbbe08e6bfaa30cc5e04615857b4a",
		sha = "6633e1d6f8d9987d018028fb13cb38d8be5688658d7d39e1946d66a19ace48e4",
	},
	{
		path = "tests/place/main-walls.spec.luau",
		base = "62c230cca653e82bd9aa4891fafefe643b686d7b332c9de6ca8d01ee5175e1cb",
		sha = "229f7a0a301e9e3e32012c7adf35c47136e765947679958b82231f9451d988f0",
	},
}

-- the files the narrowing may change besides those pinned: the new layout helper, and the test-selection watch files
-- the commit hooks keep (zz-rules); c0650's own promoted folder once `./zn done` moves it
local ALSO = { "tests/lib/layout.luau" }

local SELF = debug.info(1, "s")
local SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

-- the text with item ids masked and CRLF made LF; nothing else changes. Every read of a pinned file goes through it.
local function exact(text: string): string
	text = string.gsub(text, "\r\n", "\n")
	text = string.gsub(text, "%f[%w_][fdcR]%d+%f[^%w_]", "ID")
	return text
end

local function digest(text: string): string
	return serde.hash("sha256", exact(text))
end

local function git(args: { string }): string
	local r = process.exec("git", args)
	assert(r.ok, `git {table.concat(args, " ")}: {r.stderr}`)
	return r.stdout
end

local function lines(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function base(): string
	return (string.gsub(git({ "merge-base", "origin/main", "HEAD" }), "%s+$", ""))
end

return t.spec("c0650 the narrowed files, pinned whole", function(it)
	for _, pin in PINS do
		it(`{pin.path} is exactly the narrowed file`, function()
			t.expect(fs.isFile(pin.path)).toBe(true)
			t.expect(digest(fs.readFile(pin.path))).toBe(pin.sha)
		end)
	end

	it(
		"a line joined onto the comment above it, or a deleted assertion, changes a pinned file's digest",
		function()
			local path = "tests/place/main-walls.spec.luau"
			local src = fs.readFile(path)
			local comment =
				'-- the code with comments and string literals removed (each literal becomes "" and keeps its line breaks)'
			local at = string.find(src, comment .. "\n", 1, true)
			t.expect(at ~= nil).toBe(true)
			local cut = (at :: number) + #comment
			t.expect(digest(string.sub(src, 1, cut - 1) .. " " .. string.sub(src, cut + 1)) == digest(src))
				.toBe(false)
			local assertion = "t.expect(broken(main())).toBe(nil)"
			local from = string.find(src, assertion, 1, true)
			t.expect(from ~= nil).toBe(true)
			local without = string.sub(src, 1, (from :: number) - 1)
				.. string.sub(src, (from :: number) + #assertion)
			t.expect(digest(without) == digest(src)).toBe(false)
			t.expect(exact("a\r\nb") == exact("a\nb")).toBe(true)
			t.expect(exact("-- x\nassert()") == exact("-- x assert()")).toBe(false)
		end
	)

	if SEQUESTERED then
		it("every pinned file starts from the text prep narrowed", function()
			local mb = base()
			for _, pin in PINS do
				local before = git({ "show", `{mb}:./{pin.path}` })
				t.expect(`{pin.path}: {digest(before)}`).toBe(`{pin.path}: {pin.base}`)
			end
		end)

		it(
			"the branch changes no product code and no file under tests but the pinned ones and the helper",
			function()
				local mb = base()
				local changed =
					lines(git({ "diff", "--no-renames", "--name-only", "--relative", mb, "--", "." }))
				for _, path in lines(git({ "ls-files", "--others", "--exclude-standard", "--", "." })) do
					table.insert(changed, path)
				end
				local allowed: { [string]: boolean } = {}
				for _, pin in PINS do
					allowed[pin.path] = true
				end
				for _, path in ALSO do
					allowed[path] = true
				end
				local stray: { string } = {}
				for _, path in changed do
					local watch = string.sub(path, -9) == "watch.txt"
					local skill = path == "skills/pickman-test/SKILL.md"
					if not (allowed[path] or skill or (watch and string.sub(path, 1, 6) == "tests/")) then
						table.insert(stray, path)
					end
				end
				table.sort(stray)
				t.expect(table.concat(stray, ", ")).toBe("")
			end
		)
	end
end)
