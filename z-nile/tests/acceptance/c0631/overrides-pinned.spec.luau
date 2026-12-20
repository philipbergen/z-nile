--!strict
-- c0631 AC1: Whole-file @tests/lib/pin checks over all 14 narrowed promoted acceptance specs
-- (f0481, f0483, f0578, f0579, f0580, f0588, c0596), killing pin.joined and pin.without mutants,
-- verifying zero undeclared promoted-spec edits, zero edits to z-nile/app/, and digest-only
-- updates to the four done check.sh files (f0578, f0579, f0580, f0588).
-- Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local SELF = debug.info(1, "s")
local IS_SEQUESTERED = string.find(SELF, ".trackers/", 1, true) ~= nil

local ACC = "z-nile/tests/" .. "acceptance"

type PinEntry = {
	id: string,
	file: string,
	baseDigest: string,
	newDigest: string,
	comment: string,
	kept: string,
	absent: string,
	present: { string },
}

local PINNED: { PinEntry } = {
	{
		id = "f0481",
		file = "live-page-notify.spec.luau",
		baseDigest = "cdfd3873a6bc5aadcefe5e4546c3c068207f8c747053bad0f70a7b6a59209c95",
		newDigest = "6a2354408f1834e78c308ce54ede346eb4245a13df4ba0850e7aae38ce4dee5f",
		comment = "--!strict",
		kept = 'check("zero waiting clears title count", s.doc.title === "z-nile app", s.doc.title);',
		absent = 's.box.location.hash === "#/approvals/c0003"',
		present = {
			's.box.location.hash.includes("c0003")',
			'check("title shows deduped count (2)"',
			'check("no duplicate notification on second stream message"',
			'check("zero waiting clears title count"',
		},
	},
	{
		id = "f0483",
		file = "setup-ui.node.js",
		baseDigest = "f459b218d330d09cd33d0c8a390c13664d2175c5a2f69d1dd6b077793e9c77f3",
		newDigest = "6bf129d2548cbebcabf2ae1943c36f8acea7d667df7a14ab9d35b869b33ed286",
		comment = "// Check static source: no localStorage, sessionStorage, or document.cookie usage in live.js",
		kept = 'check("token is never exposed on globalThis", !Object.values(box).some(v => typeof v === "string" && v.includes("deadbeef01234567")));',
		absent = 'box.NAV[0][0] === "themes"',
		present = {
			"live.js never uses localStorage/sessionStorage/cookie",
			"token stripped from location.hash via replaceState",
			"token is never exposed on globalThis",
			"Setup view sends X-Zn-Token on GET /api/setup",
			"Setup view escapes hostile strings",
		},
	},
	{
		id = "f0578",
		file = "surfaces.test.mjs",
		baseDigest = "2e412d11a7a615eea180df022a875c9a2ae41d6bb1f189fb444bcb0c0531082b",
		newDigest = "3a6554bd210f02951d5dd4744b492af426660580a7bf1705373a4b0107303235",
		comment = "// the kit's shared constants can be frozen and nothing changes: no block writes them",
		kept = 'assert.equal(new Set(ids).size, ids.length, "surface ids are unique: " + ids.join(", "));',
		absent = 'for (const [id] of WANT) assert.ok(ids.includes(id), "the registry lists f0578\'s surface " + id);',
		present = {
			"assert.match(page, /\\nconst SURFACES = \\[/",
			'one <script data-mock=\\"<id>\\"> per registered surface that is not live, none for a live one',
			"two worlds share no object: the data is each block's own",
			"the page runs without this block",
		},
	},
	{
		id = "f0578",
		file = "live-table.test.mjs",
		baseDigest = "fbb60b431d21712abef75a1d1ecb1c183a0bd9ba9ce4e8788957d99af1df818f",
		newDigest = "34a4e34c335638fc8b3b7bc3d6a11d860364e185922fee2141b42f9e14201602",
		comment = "/** A live surface's own mark is gone; a mark that remains is a part's, inside that part's slot. */",
		kept = 'assert.equal(new Set(base).size, base.length, "the table holds each id once");',
		absent = 'const NAV8 = ["themes", "approvals", "workers", "stats", "tickets", "board", "setup", "coverage"];',
		present = {
			"the table holds each id once",
			"is registered live and is a surface of the registry",
			"per-view flags no longer decide liveness",
			"nothing is fetched from file://",
		},
	},
	{
		id = "f0578",
		file = "gate-checks.test.mjs",
		baseDigest = "b756ae6a7f95e8cad1755560b63c7c80f04178135194c85b166a0477073667d8",
		newDigest = "63fcfa3d829a8751bf9ee6ad58bfc86d1bd6f4de3f3efe506884521bcc4ad8e6",
		comment = "/** A block's script, by the tag the design gives it. */",
		kept = 'assert.match(page, /\\.mock-mark\\{[^}]*var\\(--mock\\)/, "the mark is drawn in --mock");',
		absent = "const STATS_OWNER = /",
		present = {
			"is not purple (hue ",
			"has contrast ",
			"the mark is drawn in --mock",
			"the check passes on the app against the real tracker:",
		},
	},
	{
		id = "f0579",
		file = "views.test.mjs",
		baseDigest = "e2d88264b011f817177f1bada4481f06183da4dfb8666c271f9f0b9f740eef2d",
		newDigest = "125c744b90d3ae44761b62a6d5dd5bd8ab9f5d03b03603df73a0f8a5dc5d7f4f",
		comment = "/** The marks of a surface on screen (not in the dialog, not a toast). */",
		kept = 'assert.equal(new Set(hids).size, hids.length, "SURFACES ids are unique");',
		absent = "for (const row of breg) assert.deepEqual(hreg.find(s => s.id === row.id), row",
		present = {
			"every non-live surface has one data-mock block and every live surface has none",
			"registry ids stay unique",
		},
	},
	{
		id = "f0579",
		file = "flow.test.mjs",
		baseDigest = "72628c3501446106ea46a2253e78cad9dc484ed4b47232c092d6162f2a69b6f3",
		newDigest = "01c12cc3334366dfda121051e049a15421974032086bbc439030144cfb60ceca",
		comment = "/** The layer order a raft's members must have: each after every member it depends on, ties by id. */",
		kept = 'assert.deepEqual(labels.slice(0, 3), ["Landed", "In flight", "Workable now"], "the first columns are Landed, In flight and Workable now");',
		absent = "const allMock = (...ids) => ids.every(id => !LIVE.includes(id));",
		present = {
			"const allMock = (...ids) => ids.every(id => REG_IDS.has(id) && !LIVE.includes(id));",
		},
	},
	{
		id = "f0579",
		file = "colours.test.mjs",
		baseDigest = "1a2dbaa8189f96742272d505ab30bdb2e4af0628bce844386a45daf279341921",
		newDigest = "2045bf0e2ac65b5a0917abecab6b8a15ee9e4377b4e4950fc9f62d3c53e8972a",
		comment = "/** The CSS rules of the page's first <style>: [selectors, declarations]. */",
		kept = 'assert.ok(!purple(t[n]), n + " " + t[n] + " is not purple in " + theme);',
		absent = '["the flow block touches the DOM", p => p.replace("  function render()',
		present = {
			"is not purple in ",
			"(needs 4.5)",
			"(needs 3)",
			"--tm-queue is purple in the dark block",
		},
	},
	{
		id = "f0580",
		file = "surfaces.test.mjs",
		baseDigest = "f2707a1da9139e8d8307af4e48d0725fc19df0cf6b182cb4e8d70ec92b0cc3c5",
		newDigest = "fa55299a581e65aafb3aede60307058eb4c8789fba3714643974a901a1abf100",
		comment = "/** What can change when a control acts: the view, the top bar, the dialog, the popover, the terminal, a toast, the route. */",
		kept = 'assert.deepEqual(blocks.slice().sort(), ids.filter(id => !live.includes(id)).sort(), "one <script data-mock> block per non-live surface");',
		absent = 'for (const v of NAV_IDS) assert.ok(nav.includes(v), "the rail keeps " + v);',
		present = {
			"one <script data-mock> block per non-live surface",
			"registry ids stay unique",
		},
	},
	{
		id = "f0580",
		file = "approvals.test.mjs",
		baseDigest = "cb08a458a4a48732975332ba5c8153bf3569ca94a0400b595aa8935f714bf747",
		newDigest = "5b6606192d4f86fa23d4dc59b07fdb44280249826d93fccb57a90d5cc5ccdc8f",
		comment = "/** Whether every block a case uses is still a mock: a part its owner turned live is held by that owner's own tests. */",
		kept = 'assert.equal(pk().getAttribute("data-pk"), "prompt");',
		absent = "const has = (p, id) => !LIVE.includes(id);",
		present = {
			"const has = (p, id) => REG_IDS.has(id) && !LIVE.includes(id);",
		},
	},
	{
		id = "f0580",
		file = "views.test.mjs",
		baseDigest = "68f3eff9ffcdc25fe3bbb576eb51452616521e4ac4cb0b01490e08247b295147",
		newDigest = "b86292a158720eb0769b6c11fd274867733bd2be99162b7af0d2277513cba66c",
		comment = "/** A FileReader for the harness: reads a stand-in file's `text`, or gives a data URL for a picture. */",
		kept = 'assert.equal(fr.getAttribute("sandbox"), "", "the mockup is in a sandbox that allows nothing");',
		absent = "const has = (p, id) => !LIVE.includes(id);",
		present = {
			"const has = (p, id) => REG_IDS.has(id) && !LIVE.includes(id);",
			'assert.equal(fr.getAttribute("sandbox"), "", "the mockup is in a sandbox that allows nothing");',
		},
	},
	{
		id = "f0580",
		file = "colours.test.mjs",
		baseDigest = "c8aa8b940f21fc7c3c3d47fdc21020d95a76475be7e77bf1941b8d4f40b0e196",
		newDigest = "679ab0909b41e78204ff10f599df243f0e151cd644aec73f3d611ebaa4592ab6",
		comment = "/** What the parts sit on when a rule gives no background of its own. */",
		kept = 'assert.ok(ratio(T[th][ink], T[th][g]) >= 4.5, ink + " on " + g + " is at least 4.5:1 in " + th);',
		absent = 'assert.ok(mocks.length >= 1, "a new part is still a mock");',
		present = {
			"is not purple in ",
			"is at least 4.5:1 in ",
			"is at least 3:1 in ",
		},
	},
	{
		id = "f0588",
		file = "list.test.mjs",
		baseDigest = "c7e7dcaf4b8572af23b28ca0c8c1ba164530fd9148c77ce8b202b674f60f41ec",
		newDigest = "4caa0072d84cfcb60f87b35f4aa03fe78391dc33df4f07a23d1102a83b266b29",
		comment = '/** The list as the page shows it: each section with its children in order (a row\'s id, or "BREAK"), its rows by id. */',
		kept = 'assert.ok(ratio(tokens[theme]["--line-ui"], tokens[theme][bg]) >= 3, "--line-ui on " + bg + " in " + theme + " >= 3");',
		absent = 'assert.equal(tokens.light["--text"], "#2c2723", "the test reads the page\'s tokens");',
		present = {
			"if (!HAS_APPROVALS_ROUTE) return;",
			"is not purple",
			">= 4.5",
			">= 3",
		},
	},
	{
		id = "c0596",
		file = "mutants.mjs",
		baseDigest = "c5e5faa468c5967fb230537dfa8b059cfd31648830d0b7a0b0c6c9049390e1e0",
		newDigest = "0a8753eed4a2a5b625140c9b7502350de15a383d3c39573c70e01e9277d23a17",
		comment = "/** A copy of the home: the app edited, the tooling folder with the tool edited, everything else linked to the real one. */",
		kept = 'if (n !== 1) throw new Error("the mutant\'s target is found " + n + " times, not once: " + a);',
		absent = "AC1 a registry without f0578's board row",
		present = {
			"AC1 a registry with a duplicate surface id",
			"per registered surface that is not live",
			"owner [a-z0-9.-]+: the check fails",
		},
	},
}

type DoneCheckDigest = {
	id: string,
	entries: { { varName: string, file: string } },
}

local DONE_DIGESTS: { DoneCheckDigest } = {
	{
		id = "f0578",
		entries = {
			{ varName = "S", file = "surfaces.test.mjs" },
			{ varName = "L", file = "live-table.test.mjs" },
			{ varName = "G", file = "gate-checks.test.mjs" },
		},
	},
	{
		id = "f0579",
		entries = {
			{ varName = "V", file = "views.test.mjs" },
			{ varName = "F", file = "flow.test.mjs" },
			{ varName = "C", file = "colours.test.mjs" },
		},
	},
	{
		id = "f0580",
		entries = {
			{ varName = "S", file = "surfaces.test.mjs" },
			{ varName = "P", file = "approvals.test.mjs" },
			{ varName = "V", file = "views.test.mjs" },
			{ varName = "C", file = "colours.test.mjs" },
		},
	},
	{
		id = "f0588",
		entries = {
			{ varName = "L", file = "list.test.mjs" },
		},
	},
}

local function maskedSha256(paths: { string }): string
	local parts: { string } = {}
	for _, p in paths do
		table.insert(parts, fs.readFile(p))
	end
	local combined = table.concat(parts, "")
	local masked = string.gsub(combined, "[fdcR]%d%d%d%d", "ID")
	return serde.hash("sha256", masked)
end

local function stripDigestLines(text: string): string
	local out: { string } = {}
	for line in string.gmatch(text .. "\n", "(.-)\n") do
		table.insert(out, (string.gsub(line, "^([A-Z])=[0-9a-f]+$", "%1=DIGEST")))
	end
	return table.concat(out, "\n")
end

return t.spec("c0631 overridden promoted specs pinned whole", function(it)
	it(
		"all 14 narrowed promoted specs preserve kept invariants under whole-file @tests/lib/pin checks with zero undeclared edits and untouched z-nile/app",
		function()
			-- 1. Permanent structural invariants (hold both sequestered and after promotion)
			for _, entry in PINNED do
				local rel = `{ACC}/{renamed.id(entry.id)}/{entry.file}`
				local text = fs.readFile(`{TOP}/{rel}`)
				t.assert(
					not has(text, entry.absent),
					`{rel}: retired legacy assertion still present: {entry.absent}`
				)
				for _, needle in entry.present do
					t.assert(has(text, needle), `{rel}: kept assertion missing: {needle}`)
				end
			end

			-- Done check.sh digests always match the promoted files they pin
			for _, dc in DONE_DIGESTS do
				local idNow = renamed.id(dc.id)
				local chkPath = `{TOP}/.trackers/z-nile/issues/done/{idNow}/check.sh`
				local chkText = fs.readFile(chkPath)
				local dir = `{TOP}/{ACC}/{idNow}`
				for _, e in dc.entries do
					local got = maskedSha256({
						`{dir}/{e.file}`,
						`{dir}/page-harness.mjs`,
						`{dir}/facts.mjs`,
					})
					local want = string.match(chkText, `\n{e.varName}=([0-9a-f]+)\n`)
					t.expect(want).toBe(got)
				end
			end

			-- 2. Sequestered-only whole-file pins, base-blob guard, mutant kills, and scope guards
			if IS_SEQUESTERED then
				local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
				t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
				local baseSha = trim(mb.stdout)

				local allowed: { [string]: boolean } = {}
				for _, entry in PINNED do
					local rel = `{ACC}/{renamed.id(entry.id)}/{entry.file}`
					allowed[rel] = true

					local showBase = process.exec("git", { "show", `{baseSha}:{rel}` }, { cwd = TOP })
					t.assert(showBase.ok, `git show {baseSha}:{rel} failed: {showBase.stderr}`)
					t.assert(
						pin.digest(showBase.stdout) == entry.baseDigest,
						`{rel}: merge-base blob moved since prep (expected {entry.baseDigest}, got {pin.digest(
							showBase.stdout
						)})`
					)

					local actualText = fs.readFile(`{TOP}/{rel}`)
					t.expect(pin.digest(actualText)).toBe(entry.newDigest)

					local joined = pin.joined(actualText, entry.comment)
					t.expect(pin.digest(joined) == entry.newDigest).toBe(false)

					local dropped = pin.without(actualText, entry.kept)
					t.expect(pin.digest(dropped) == entry.newDigest).toBe(false)
				end

				-- Zero undeclared edits under z-nile/tests/acceptance/
				local diffAcc = process.exec(
					"git",
					{ "diff", "--no-renames", "--name-only", baseSha, "--", ACC },
					{ cwd = TOP }
				)
				t.assert(diffAcc.ok, `git diff {ACC} failed: {diffAcc.stderr}`)
				local untrackedAcc = process.exec(
					"git",
					{ "ls-files", "--others", "--exclude-standard", "--", ACC },
					{ cwd = TOP }
				)
				t.assert(untrackedAcc.ok, `git ls-files {ACC} failed: {untrackedAcc.stderr}`)

				local ownPrefix = `{ACC}/{renamed.id("c0631")}/`
				local undeclared: { string } = {}
				for _, out in { diffAcc.stdout, untrackedAcc.stdout } do
					for rel in string.gmatch(out, "[^\n]+") do
						if
							string.sub(rel, -10) == "/watch.txt"
							or string.sub(rel, 1, #ownPrefix) == ownPrefix
						then
							continue
						end
						if not allowed[rel] then
							table.insert(undeclared, rel)
						end
					end
				end
				t.expect(undeclared).toEqual({})

				-- Non-goal guard: z-nile/app/ is completely untouched by c0631
				local diffApp = process.exec(
					"git",
					{ "diff", "--name-only", baseSha, "--", "z-nile/app" },
					{ cwd = TOP }
				)
				t.assert(diffApp.ok, `git diff z-nile/app failed: {diffApp.stderr}`)
				t.expect(trim(diffApp.stdout)).toBe("")

				-- Done check.sh files changed ONLY their digest variable lines
				for _, dc in DONE_DIGESTS do
					local idNow = renamed.id(dc.id)
					local relChk = `.trackers/z-nile/issues/done/{idNow}/check.sh`
					local showChk = process.exec("git", { "show", `{baseSha}:{relChk}` }, { cwd = TOP })
					t.assert(showChk.ok, `git show {baseSha}:{relChk} failed: {showChk.stderr}`)
					local actualChk = fs.readFile(`{TOP}/{relChk}`)
					t.expect(stripDigestLines(actualChk)).toBe(stripDigestLines(showChk.stdout))
				end
			end
		end
	)
end)
