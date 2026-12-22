--!strict
-- c0198 AC3 whole-file pin: every one of the 30 promoted acceptance specs narrowed onto arcade's Hiscores and Boards
-- (including c0649/narrowed.spec.luau and the 5 other chained digest pins) is pinned whole by the SHA-256 of its exact
-- text (CRLF -> LF, item ids masked to "ID", no whitespace collapsed), taken from c0198/experiments/prototype.patch
-- on top of c0649. While sequestered it also verifies every pinned file starts from the reviewed post-c0649 base blob.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local PINS: { { path: string, base: string, sha: string } } = {
	{
		path = "tests/acceptance/c0128/golden.spec.luau",
		base = "8f56ea1dc9cfea95b4553b598df9f389d98636d0922a1f1ec8f5b83e633fcda4",
		sha = "d3dd1994ce38b855a5538b954952ff17fc08e74d19bef6f4678db6474669fb89",
	},
	{
		path = "tests/acceptance/c0129/onagain.spec.luau",
		base = "948f4b27081e8fb8f14e14dfa6d34abd8251bda8c302272bf6316c0877c79d70",
		sha = "f9ad79e703b84ce8168f6e747bb53dd1b567b6f0c9993c9d12c92a840c167d27",
	},
	{
		path = "tests/acceptance/c0129/submits.spec.luau",
		base = "979b4c9a4555fef2e4e74e0034ae36611d40d10ce370f15d8b5d6b66dd5cf0ab",
		sha = "e0c40bc7d6d0b9789cb53a93df4e267ddadfa44f394cf8010182717dc12f56fa",
	},
	{
		path = "tests/acceptance/c0164/walls.spec.luau",
		base = "eb8ef831cf684abf42038c49c2bb2900a3e94f7a7f45079f770665047c88e27c",
		sha = "e8493e4df6cb9e5d77ba440c291e3e14e3d43eec4fcff43653ff1c6ff11e52ae",
	},
	{
		path = "tests/acceptance/c0200/narrowed.spec.luau",
		base = "6ff442679379bc9cbb23dd0bbd8371db3480593f5304e620c3c4f3f5a6b53a3a",
		sha = "9e69179d5f8c0806c821ae93c5c079490d0b3fb000b7d7838eb8c36cb4f0007c",
	},
	{
		path = "tests/acceptance/c0380/narrowed.spec.luau",
		base = "fb9cebb502a535bf85b7c675ea1cbdaa6abe433149841a6e105bb6bfd3db1399",
		sha = "d64717538f52d6a2212c4b29cbc16dba86b3c0dfc32b0347b00e836d54ca33cb",
	},
	{
		path = "tests/acceptance/c0649/narrowed.spec.luau",
		base = "55c473c96d46c60f2e85b417cb4ec6adec6882b72554aaf900cc7e3528e93c32",
		sha = "a2b95c2ffd2436ee2295b829e3f23ada5167ae256d7f77b6a3b4f827128488f9",
	},
	{
		path = "tests/acceptance/c0650/pinned.spec.luau",
		base = "09ab09f04edf73ee6144e27cede88376c195f817b606c7ab5fef1463467da9e9",
		sha = "d7153e60cf1ee2fca18953eb39e41f70b121cb128bce23885157cb7238fabae0",
	},
	{
		path = "tests/acceptance/d0124/adapters.spec.luau",
		base = "9c4b3dd3e074b85dc00de949f0b4b7bb94a1a5cfd6b20e8887da1109f9a72e6c",
		sha = "259060afd11e48603f000ac2d2d3475df42b009cbad6ba79fd29e14a8658633b",
	},
	{
		path = "tests/acceptance/d0124/drivetop.spec.luau",
		base = "b7513c7e21fd583e980af7c26850553e6aab8a11003e4dbe37f4fd380712136a",
		sha = "959d1f81c47dc68cbb02355c74f400f327b3bf37aa598cad30888d525e2fcf7a",
	},
	{
		path = "tests/acceptance/d0124/top.spec.luau",
		base = "a8fb7654ff610ea572c32d74a5e5fd9e9d10069fce0796e6cfc1338ef9cf1d7d",
		sha = "b332376fc8e6fa29322aa85f6043edcb5f962ab9438a75dd9ca987fe4251ef43",
	},
	{
		path = "tests/acceptance/f0024/adapter.spec.luau",
		base = "26d0c1519009d71821b4397bd7721a200f4f67ec9e0284997324c0754a7dba13",
		sha = "21ec4b3dbc977e980dadfedfe240396f51fc113a1fc453b9e15c2934afab2043",
	},
	{
		path = "tests/acceptance/f0024/drive.spec.luau",
		base = "0c4b98b9974f88ee836570c6584ee608f061b98892c130bd1fab7159c68ee723",
		sha = "dba4977a67ffa850ace5e68355d35dc906fbe5af2cda1abdaa3fb9e7c9ddab71",
	},
	{
		path = "tests/acceptance/f0024/period.spec.luau",
		base = "6701363c746696981e6167a0358b795c249552fa7b32a341b80281e060062888",
		sha = "b2b983e90de1baf368bb0422d8ec8240333d6878f2a53ee3a32e9494b7ed0ee7",
	},
	{
		path = "tests/acceptance/f0024/replace.spec.luau",
		base = "820437109a70f86c6632aaaa357a996683fb382688783f647114aebcbc0d3fec",
		sha = "2b2215aa8f6adcdb69a45c85901649935dc9e971b48b7a9d9964f916666cce77",
	},
	{
		path = "tests/acceptance/f0024/rows.spec.luau",
		base = "98a71f45f811a4343b492e16dbdf37e2e7524007cf58f3b327161b7f21fa9290",
		sha = "4b09ea24624350a0025c03e3f9d7db97551b62ac08efff34e624fbde14dcbbe6",
	},
	{
		path = "tests/acceptance/f0024/store.spec.luau",
		base = "3816e73834cce08f1642691ff597056d2d23625bf16d19e4aed7d7f24943aac1",
		sha = "a7d4254363ebd259a5768109b7809a5869f37de194ef8aef41f994f0d578eb8a",
	},
	{
		path = "tests/acceptance/f0025/leave.spec.luau",
		base = "6bef156660f405eb678afcc28c452d78ec3c1d2d371c4691648ec390adb68eae",
		sha = "acf8568c623458197988438dcaa981af5f4d54a412b86128abe6ee7f4e749d51",
	},
	{
		path = "tests/acceptance/f0025/run.spec.luau",
		base = "429b5a5215036b17142085b8f9c44ae68da16d92928c63b4be294055b017f4ea",
		sha = "cc4d7e59fbecd04da1eb2ddef5eb9235121f408b926e6e100012622acec0de66",
	},
	{
		path = "tests/acceptance/f0025/sessions.spec.luau",
		base = "13ab01b41284d90b443bb2437ad32d65f42c81a3dd4d9f2dc92102b6ab1c5da2",
		sha = "c8c87f866224c28fe0b9d104ec17050f1585eecf3108eaf6b657a2e525d76828",
	},
	{
		path = "tests/acceptance/f0026/adapters.spec.luau",
		base = "e647aa7429b05278dd53f29e84d45ae477f5a7e53888fcf0eda8457ead68c41f",
		sha = "32c7be72b0a92bee54916abad9f79ca348a623c37451e796a87f002b91eb52e3",
	},
	{
		path = "tests/acceptance/f0026/endtoend.spec.luau",
		base = "8a93fc25d3db10e7caae1133e9a2e10371aaa33e9f1d4a67060b95b61515e980",
		sha = "2170eb65b7504088829f63f37257bd0ec3c485f4e3e110526874f2b1f1db1332",
	},
	{
		path = "tests/acceptance/f0026/read.spec.luau",
		base = "4975962d423a5984515d57d820b2c0f0ea623d8f1315b1f342d7b20cd8f32199",
		sha = "100e07c1b3246275a78d53616bd25935c5b08dc9ffea8b6c2fb601a22e60a5a7",
	},
	{
		path = "tests/acceptance/f0126/views.spec.luau",
		base = "4ec2ff8a6caa457f95fb7eb0e06e2a78df462fe153c35ec3b8e0657e9e722f82",
		sha = "32cf1af18976471f8d668f0997432b0290092eafa3fa455f8b52a42e96bd9588",
	},
	{
		path = "tests/acceptance/f0145/lives.spec.luau",
		base = "a163257672bd45b858fc8cffb9c71ad4a5a8e76d3d3b0d0c51b296acfd4b39eb",
		sha = "c74f76fcefed12664bd104489c90877e6ed02fefcdd2eb89ad9bbfb993d8f2b8",
	},
	{
		path = "tests/acceptance/f0145/runs.spec.luau",
		base = "0d93737f04ab7060a827237cfc9021da9eb2c728d95e9e1a8fbb38d4fd84100e",
		sha = "6716c0d5852cbdff3ee81773792cc686b912e8e3e3284ab8216dcba414d2517d",
	},
	{
		path = "tests/acceptance/f0145/top.spec.luau",
		base = "4de3afeb25d91c72640f0eda428b37a42611b6962b9a9b6ee99a4f6836bbdf8d",
		sha = "7ac496efae5c16cfbbdba2882afd23968ce8be82893b93747f4e02373bbe46f2",
	},
	{
		path = "tests/acceptance/f0186/boards.spec.luau",
		base = "2b4c6b0d0e972f29b3c3f51b79b1c51058b0dad1d11187a5f985f3b7768d3234",
		sha = "ef5c6c73d4a5155532cc8501a3d07c0adf0aa8988c6d76f8c37c71f6a2452335",
	},
	{
		path = "tests/acceptance/f0186/rows.spec.luau",
		base = "b8e07c93cfa5c76f6490755c7e4f69a224c00d13ef0f9031b4e1f3305878c031",
		sha = "e84e679cc8c0040eec9e4fd7056e0629a52b7da8cc69c77ae84a81ecaf1a42f5",
	},
	{
		path = "tests/acceptance/f0186/submit.spec.luau",
		base = "eb3c3f65137bb9a953f4154f0e931bd20dc650c87558e19ea893f8c475f63f06",
		sha = "630b82cff9fdc472a18e6778ec600ec7e8f394f92583080060e129ffaa53c452",
	},
}

local SELF = debug.info(1, "s")
local SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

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

return t.spec("c0198 all 30 narrowed promoted specs pinned whole", function(it)
	for _, pin in PINS do
		it(`{pin.path} matches the reviewed whole-file digest`, function()
			t.expect(fs.isFile(pin.path)).toBe(true)
			t.expect(digest(fs.readFile(pin.path))).toBe(pin.sha)
		end)
	end

	it("exact keeps line breaks so joining a line onto a comment changes the digest", function()
		t.expect(exact("a\r\nb") == exact("a\nb")).toBe(true)
		t.expect(exact("-- x\nassert()") == exact("-- x assert()")).toBe(false)
	end)

	if SEQUESTERED then
		it("every pinned file starts from the post-c0649 base text prep narrowed", function()
			local mb = string.gsub(git({ "merge-base", "origin/main", "HEAD" }), "%s+$", "")
			for _, pin in PINS do
				local before = git({ "show", `{mb}:./{pin.path}` })
				t.expect(`{pin.path}: {digest(before)}`).toBe(`{pin.path}: {pin.base}`)
			end
		end)
	end
end)
