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
		sha = "96a6e82419924ffe89b0251564bf82e3b86f01b99eb6e16a6f2ca001fec9e2a7",
	},
	{
		path = "tests/acceptance/c0129/submits.spec.luau",
		base = "c5676a1ad7a18b35d70307d7c626870d826ab3d49e54c2d98e6bf15634988a02",
		sha = "e0c40bc7d6d0b9789cb53a93df4e267ddadfa44f394cf8010182717dc12f56fa",
	},
	{
		path = "tests/acceptance/c0164/walls.spec.luau",
		base = "3b91fe8bd1edbbedea242614d8329803befb3481b596511879109d967c3ac1be",
		sha = "7f4d9e01854d6d99afb49900c25b855bd8443c4cfbb0ba12960a7b47a92ef0a7",
	},
	{
		path = "tests/acceptance/c0200/adapters.spec.luau",
		base = "261da7d494c7b0dd2a4218d0be7a2f1d7b6c7d8365f129e2a036972078cf3da1",
		sha = "659e7a56972028d897b85f98556847296fa009c7cfa4bd195128de6b83de57ba",
	},
	{
		path = "tests/acceptance/c0200/narrowed.spec.luau",
		base = "595ad14567cdca8da3ac19f529d7d55c88bfbc98b8c9f036f12c73df134af90c",
		sha = "ad9e7ca1ba8739111cf806a14dc435ace915c6c93f59d33dd2ee765976d429bf",
	},
	{
		path = "tests/acceptance/c0200/place.spec.luau",
		base = "ac3713cd510bddb13db941f4738c5f409ada4041a31af0f68f908fce38391ea6",
		sha = "698c1f304bc7be6c56e85d5c1f7001bf75fd2875388b5ac753097cbeb4c3b323",
	},
	{
		path = "tests/acceptance/c0202/arrival.spec.luau",
		base = "eeed4bbcca103ac832cd15563d9648b33b2fa1df101d004b69462ddc891216e1",
		sha = "d9a012de497d2d526e729f45e73e3119f516040567c724851219a2eb48962058",
	},
	{
		path = "tests/acceptance/c0202/clients.spec.luau",
		base = "d3da8dc18f48bb90bd2f46f84e86fe48f7e31c662fd72a2d70220585f92593b6",
		sha = "f4c8504d0d4947da2af82d1f15dbc30ec5c48f42c28d6a7b0fb3e6cbda322ba2",
	},
	{
		path = "tests/acceptance/c0202/offer.spec.luau",
		base = "a14934efc980f96ba192a86ff14751299bd4e110ed097982db55d2a23eaf1232",
		sha = "6730b03fdf0ae935d2419688348797dbb82d064d1c25974dd4a3d0393d279d7b",
	},
	{
		path = "tests/acceptance/c0202/place.spec.luau",
		base = "dd57a15d49adbda47aafbfc8c89e07ea414b0e7bc2c1566cd56ae119aae51355",
		sha = "67b591368e68d93aa9e615c2a9c43fcdd673c153b8adad4b55e27c539e30521c",
	},
	{
		path = "tests/acceptance/c0202/records.spec.luau",
		base = "2672bf63b95a3a25d9df608a7d9b3f2cd9f12d9c91329415e5a7b3ac7c7ad592",
		sha = "3ce0b31350fc0f6822987d33b506a53c7f59baa77973021ae551101cdd9011eb",
	},
	{
		path = "tests/acceptance/c0202/status.spec.luau",
		base = "12eef9a5fd276f21b96d455a51adc018715e1f58b378a2ebb6f22e7bd903b628",
		sha = "ad29754aeb07ae04785102f1ef1c54b9207fff520cf07afc33e45003fb91d59a",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		base = "30e02fa90e095a6a21a3755b0deb891524d33928868316fe5c14116d219e00e1",
		sha = "31060e2ae52768de20529941aa2bca08a1194e4f6dfed4ca49f3cefe7ae503a5",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		base = "c179533050f5a50ed1e288b752c390ab8967d44d87f0fc04a2969bd2f3defc39",
		sha = "86efac8145134242cb4b09658595967ecdb02b5820f778ae103ac7a9541d069f",
	},
	{
		path = "tests/acceptance/f0024/adapter.spec.luau",
		base = "1c1a5c0edfaaa26e8b2214d4f194a12cc6c0e963563fb22cadc379f04902bff3",
		sha = "21ec4b3dbc977e980dadfedfe240396f51fc113a1fc453b9e15c2934afab2043",
	},
	{
		path = "tests/acceptance/f0025/sessions.spec.luau",
		base = "4641a9731fdaf71aa0ab7e69b06afaa665fcd160a95a2a13ff03bfdc199b98d4",
		sha = "c8c87f866224c28fe0b9d104ec17050f1585eecf3108eaf6b657a2e525d76828",
	},
	{
		path = "tests/acceptance/f0026/adapters.spec.luau",
		base = "e5bb6eee3888408d70e2ae19d38075cc2b41961652a37647e275b39c892d969e",
		sha = "03a40df42a06146e0b06019179a13b9b41d23073a9e38580ff9c4003c54c3f60",
	},
	{
		path = "tests/acceptance/f0065/client.spec.luau",
		base = "13b288d22d1637d3ef08992fd61046bd82a84de210c69e378ef6ade7589bc071",
		sha = "a1ac072c57b3c2f657bc5d15f99fbe193f12c7c0b9eca044f503503555c1d081",
	},
	{
		path = "tests/acceptance/f0065/place.spec.luau",
		base = "fce0de6e5f2f750618d851ca694390d1b2e8cf46e0c416eb5d54ae3b578edb04",
		sha = "7a8da1ed5453082a1f5c0d0cd208667351b45fe2e4fcbb5351e0c7e4a1120172",
	},
	{
		path = "tests/acceptance/f0065/returns.spec.luau",
		base = "64614c90c4b09c834631af68bf351fded732ba7a9ae46ae90c5226dcf13d6dc9",
		sha = "e56072f2eae26428ebbc748ab063e6c73f3b2b88e3d9c0cc7b17c3f05f4a122e",
	},
	{
		path = "tests/acceptance/f0065/run.spec.luau",
		base = "73d96ebf372e13ba03b69d267594840bdd5bc0d1525aff2e7f937596d098a0cc",
		sha = "656bab65ac1fd906d1befd0240987398c5324bbe5a37eea5a0d5850d2568c495",
	},
	{
		path = "tests/acceptance/f0065/sessions.spec.luau",
		base = "c67958d2987573fa9ac7e18486c8480255160ed0af4eb4ec85339502d9e9cd86",
		sha = "d699c5ffc8b67336ebc02bfa2e09f438a7c336e4bc862bfba5001463e40bf638",
	},
	{
		path = "tests/acceptance/f0126/views.spec.luau",
		base = "1d86569120dd8c67e398c256736534ba9e87ef9ca8bbae81680ebdfaab094dcd",
		sha = "6973a00a62470c27aca45f96d3f824a94c3552f34d0fd61939923a4a7dbe95b3",
	},
	{
		path = "tests/acceptance/f0145/clients.spec.luau",
		base = "09eac2914c4f420f4cdbeca19fede1a644a9540192f2263bf1c751c8f09306a9",
		sha = "d152d1925b07e45b719fa735097f7c90db5340930c4e082d7836781d74de667e",
	},
	{
		path = "tests/acceptance/f0145/place.spec.luau",
		base = "97e7ab1d01e36769c8b8fec8ea5de70b43ab401a37610589001011daf68bc5eb",
		sha = "8ccdd8aa50c414421a5183d82a21c0aa1d96234b37821c4a1ebbb950f387c41f",
	},
	{
		path = "tests/acceptance/f0145/runs.spec.luau",
		base = "93601ee03c440a20aac05ea7b5f68f62f65fcacd966786bc2872674798c8f496",
		sha = "6716c0d5852cbdff3ee81773792cc686b912e8e3e3284ab8216dcba414d2517d",
	},
	{
		path = "tests/acceptance/f0148/adapters.spec.luau",
		base = "201aeb90e5f016f6022a9531b9097b01594b8fa8040b6eb64c83cdd47d656759",
		sha = "be7940cf521781bfea5b7d344a0dba7bf519faec3339d306ece06000a7ce93c9",
	},
	{
		path = "tests/lib/fakeengine.luau",
		base = "723daf1c896105338964e852cfde3f978a8bbbe08e6bfaa30cc5e04615857b4a",
		sha = "77ef36cdbcfb02d3e95c296577a06f12fa723933bd6f44ce2c76c3284653b952",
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
