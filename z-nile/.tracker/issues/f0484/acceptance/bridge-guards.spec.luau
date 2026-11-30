--!strict
-- f0484 AC7: publish.allowed & immutable origin-snapshot.md guard, audit.run bridges.toml validation,
-- compact.apply preservation of origin-snapshot.md, boundcmd refusal of `import --owner-idea`, and scanner registration.
local audit = require("@znile/engine/audit")
local boundcmd = require("@znile/engine/boundcmd")
local compact = require("@znile/engine/compact")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local publish = require("@znile/engine/publish")
local scanners = require("@tests/lib/scanners")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

return t.spec("f0484 publish, audit, compact, boundcmd, and scanner guards", function(it)
	it(
		"enforces origin-snapshot immutability, bridges.toml audit, compact preservation, boundcmd refusal, and scanner registration",
		function()
			-- 1. publish.allowed accepts origin-snapshot.md on issues only under registered roots
			t.expect(
				publish.allowed("pickman/.tracker/issues/f0010/origin-snapshot.md", { "pickman/.tracker" })
			)
				.toBe(true)
			t.expect(
				publish.allowed("pickman/.tracker/rafts/R0010/origin-snapshot.md", { "pickman/.tracker" })
			)
				.toBe(false)
			t.expect(
				publish.allowed("other/.tracker/issues/f0010/origin-snapshot.md", { "pickman/.tracker" })
			)
				.toBe(false)

			-- 2. publish.commit creates origin-snapshot.md once and refuses overwriting an existing one
			local f = trackerfix.new("f0484-bridge-guards", {
				["pickman/.tracker/issues/f0100/f0100.md"] = "---\nid: f0100\ntype: feature\ntitle: Imported\nslug: imported\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-11-29\norigin: ENG-100\nstatus: new-a-b-c\n---\n\n# f0100\n",
				["pickman/.tracker/issues/f0100/check.sh"] = '#!/usr/bin/env bash\ncheck "AC1: ok" true\nfinish\n',
				["pickman/.tracker/issues/f0100/origin-snapshot.md"] = "# Imported\n\nMentions f0100 verbatim.\n",
			})
			local createRes = publish.commit(f.main, function()
				return {
					{
						path = "pickman/.tracker/issues/f0101/f0101.md",
						content = "---\nid: f0101\ntype: feature\ntitle: New\nslug: new-one\nstatus: new-a-b-c\n---\n",
					},
					{
						path = "pickman/.tracker/issues/f0101/origin-snapshot.md",
						content = "# New\n\nSnapshot body.\n",
					},
				}
			end, "tracker: new f0101")
			t.expect(createRes.ok).toBe(true)

			local tipBefore = fixture.git(f.origin, { "rev-parse", "main" })
			local overwriteRes = publish.commit(f.main, function()
				return {
					{
						path = "pickman/.tracker/issues/f0101/origin-snapshot.md",
						content = "# New\n\nTampered snapshot.\n",
					},
				}
			end, "tracker: overwrite snapshot")
			t.expect(overwriteRes.ok).toBe(false)
			t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(tipBefore)

			-- 3. audit.run validates bridges.toml (accepts valid, flags secret/unknown keys)
			fs.writeFile(`{f.main}/pickman/.tracker/bridges.toml`, '[linear]\nenabled = true\nlabel = "zn"\n')
			local okProblems = audit.run(f.main)
			local hasBridgeErr = false
			for _, p in okProblems do
				if string.find(p.path, "bridges.toml", 1, true) then
					hasBridgeErr = true
				end
			end
			t.expect(hasBridgeErr).toBe(false)

			fs.writeFile(
				`{f.main}/pickman/.tracker/bridges.toml`,
				'[linear]\nenabled = true\ntoken = "secret"\n'
			)
			local badProblems = audit.run(f.main)
			local foundSecretErr = false
			for _, p in badProblems do
				if p.level == "error" and string.find(p.path, "bridges.toml", 1, true) then
					foundSecretErr = true
				end
			end
			t.expect(foundSecretErr).toBe(true)
			fs.removeFile(`{f.main}/pickman/.tracker/bridges.toml`)

			-- 4. compact.apply moves f0100 -> f0001 while keeping origin-snapshot.md text intact
			local wt = trackerfix.trOk(f, f.main, { "worktree", "compact-snap" })
			local found = audit.scan(wt)
			compact.apply({ f0100 = "f0001" }, found, wt)
			local snapAfter = fs.readFile(`{wt}/pickman/.tracker/issues/f0001/origin-snapshot.md`)
			t.expect(snapAfter).toBe("# Imported\n\nMentions f0100 verbatim.\n")

			-- 5. boundcmd refuses `import --owner-idea` while allowing normal `import` and `bridge sync`
			t.expect(boundcmd.check("./zn import ENG-123 --owner-idea").ok).toBe(false)
			t.expect(boundcmd.check("zn import ENG-123 --owner-idea").ok).toBe(false)
			t.expect(boundcmd.check("./zn import ENG-123 --project pickman").ok).toBe(true)
			t.expect(boundcmd.check("./zn bridge sync").ok).toBe(true)

			-- 6. scanners.CASES registers f0484's text-scanning functions (zz-arch Rule 9)
			local seen: { [string]: boolean } = {}
			for _, c in scanners.CASES do
				seen[c.name] = true
			end
			t.expect(seen["bridges.parse"]).toBe(true)
			t.expect(seen["bridgemd.detect"]).toBe(true)
			t.expect(seen["bridgemd.normalizeMarkdown"]).toBe(true)
			t.expect(seen["bridgeledger.parse"]).toBe(true)
		end
	)
end)
