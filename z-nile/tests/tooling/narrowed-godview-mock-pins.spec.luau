--!strict
-- c0857: Narrow godview mock pins in promoted f0630 and f0563 acceptance specs
-- so f0438 (idea.attach, plan.sidepane-openers) and f0564 (plan.outbox-rulings,
-- plan.sidepane-triage) are not blocked by stale mock-only assertions, while
-- preserving f0630's ID-masked SHA-256 digest pin.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function read(path: string): string
	return fs.readFile(path)
end

local function repoRoot(): string
	local r = process.exec("git", { "rev-parse", "--show-toplevel" })
	t.assert(r.ok, `git rev-parse --show-toplevel failed: {r.stderr}`)
	return (string.gsub(r.stdout, "%s+$", ""))
end

return t.spec("c0857 narrowed godview mock pins", function(it)
	it(
		"f0630 godview.test.mjs allows live content for plan.outbox-rulings, plan.sidepane-openers, plan.sidepane-triage, and idea.attach",
		function()
			local root = repoRoot()
			local src = read(`{root}/z-nile/tests/acceptance/f0630/godview.test.mjs`)

			t.assert(
				string.find(
					src,
					'slotId === "plan.outbox-approve" || slotId === "plan.outbox-staged" || slotId === "plan.outbox-rulings"',
					1,
					true
				) ~= nil,
				"plan.outbox-rulings should be in the mock-or-live branch in AC6"
			)

			t.assert(
				string.find(
					src,
					'slotId === "plan.sidepane-talk" || slotId === "plan.sidepane-explainer" || slotId === "plan.sidepane-run" || slotId === "plan.sidepane-openers" || slotId === "plan.sidepane-triage"',
					1,
					true
				) ~= nil,
				"plan.sidepane-openers and plan.sidepane-triage should be in the mock-or-live branch in AC8"
			)

			t.assert(
				string.find(src, 'data-mock-of="idea.attach"', 1, true) ~= nil
					and string.find(src, "data-not-live", 1, true) ~= nil
					and string.find(
							src,
							'assert.ok(h.elOf("#modal").innerHTML.includes(\'data-mock-of="idea.attach"\') && h.elOf("#modal").innerHTML.includes(\'data-owner="f0438"\'), "+ Idea modal includes attachment block Mock · f0438");',
							1,
							true
						)
						== nil,
				"idea.attach assertion in AC9 should allow mock or live content without data-not-live"
			)
		end
	)

	it('f0563 godview-ideas.test.mjs no longer pins <script data-mock="idea.attach">', function()
		local root = repoRoot()
		local src = read(`{root}/z-nile/tests/acceptance/f0563/godview-ideas.test.mjs`)

		t.assert(
			string.find(src, 'assert.ok(/<script[^>]+data-mock="idea\\.attach"/.test(page)', 1, true) == nil,
			'f0563/godview-ideas.test.mjs must not assert <script data-mock="idea.attach">'
		)
	end)

	it(
		"f0630 check.sh G= digest matches the ID-masked sha256 of godview.test.mjs, page-harness.mjs, and facts.mjs",
		function()
			local root = repoRoot()
			local checkSh = read(`{root}/.trackers/z-nile/issues/done/f0630/check.sh`)
			local want = string.match(checkSh, "\nG=([0-9a-f]+)\n")
			t.assert(want ~= nil, "could not find G=<sha256> in f0630/check.sh")

			local A = `{root}/z-nile/tests/acceptance/f0630`
			local r = process.exec("bash", {
				"-c",
				`cat "{A}/godview.test.mjs" "{A}/page-harness.mjs" "{A}/facts.mjs" | sed -E "s|[fdcR][0-9]\{4\}|ID|g" | shasum -a 256 | cut -d" " -f1`,
			})
			t.assert(r.ok, `digest command failed: {r.stderr}`)
			local got = (string.gsub(r.stdout, "%s+$", ""))
			t.assert(got == want, `G= digest mismatch: check.sh has {want}, computed {got}`)
		end
	)
end)
