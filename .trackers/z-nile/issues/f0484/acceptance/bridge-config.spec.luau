--!strict
-- f0484 AC2: behavioral tests for `.trackers/<project>/bridges.toml` validation via `./zn audit`,
-- rejection of non-source inputs on `./zn import`, and bounded diff truncation via `./zn bridge sync`.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local ROOT = ".trackers/pickman"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

return t.spec("f0484 bridge config audit, import input rejection, and bounded diff", function(it)
	it("validates bridges.toml via zn audit and refuses unknown, duplicate, or token-bearing keys", function()
		local f = trackerfix.new("f0484-bridge-config", {
			[".trackers/next"] = "issue 100 quiet-copper-falcon\nraft 10 quiet-copper-falcon\n",
		})
		local cfgPath = `{f.main}/{ROOT}/bridges.toml`

		-- 1. Valid multi-provider config passes audit with zero errors
		fs.writeFile(
			cfgPath,
			table.concat({
				"[linear]",
				"enabled = true",
				'label = "zn"',
				'folder = "ENG"',
				"",
				"[notion]",
				"enabled = true",
				'label = "sync"',
				"",
				"[docs]",
				"enabled = false",
				'folder = "fld_123"',
				"",
				"[obsidian]",
				"enabled = true",
				"",
			}, "\n")
		)
		local rOk = trackerfix.tr(f, f.main, { "audit" })
		t.expect(rOk.code).toBe(0)

		-- 2. Valid all-disabled config passes audit
		fs.writeFile(cfgPath, "[linear]\nenabled = false\n")
		local rOff = trackerfix.tr(f, f.main, { "audit" })
		t.expect(rOff.code).toBe(0)

		-- 3. Invalid configs each fail audit naming bridges.toml
		local badConfigs = {
			{ name = "token", text = '[linear]\nenabled = true\ntoken = "lin_secret"\n' },
			{ name = "api_key", text = '[notion]\nenabled = true\napi_key = "secret"\n' },
			{ name = "unknown key", text = '[linear]\nenabled = true\nextra = "x"\n' },
			{ name = "duplicate key", text = '[linear]\nenabled = true\nlabel = "a"\nlabel = "b"\n' },
			{ name = "unknown table", text = "[slack]\nenabled = true\n" },
			{ name = "non-boolean enabled", text = '[linear]\nenabled = "yes"\n' },
			{ name = "obsidian label", text = '[obsidian]\nenabled = true\nlabel = "zn"\n' },
		}
		for _, bad in badConfigs do
			fs.writeFile(cfgPath, bad.text)
			local rBad = trackerfix.tr(f, f.main, { "audit" })
			local out = rBad.stderr .. rBad.stdout
			t.expect(rBad.code ~= 0).toBe(true)
			t.expect(string.find(out, "bridges.toml", 1, true) ~= nil).toBe(true)
		end

		fs.removeFile(cfgPath)
	end)

	it(
		"rejects plain prose, tracker IDs, empty input, and multi-line input on zn import and bounds large diffs on zn bridge sync",
		function()
			local f = trackerfix.new("f0484-bridge-bounds")
			local wt = trackerfix.trOk(f, f.main, { "worktree", "bounds-wt" })
			local originBefore = fixture.git(f.origin, { "rev-parse", "main" })

			-- 1. Non-source inputs fail zn import without creating a ticket or pushing to origin/main
			for _, badInput in { "", "   ", "Just a plain idea sentence.", "c0485", "ENG-123\nsecond line" } do
				local r = trackerfix.tr(f, wt, { "import", badInput, "--project", "pickman" })
				t.expect(r.code ~= 0).toBe(true)
			end
			t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(originBefore)

			-- 2. Large changed source produces a bounded, explicitly truncated diff on zn bridge sync
			local notePath = `{f.base}/large-note.md`
			local oldLines = { "# Large Note", "" }
			local newLines = { "# Large Note", "" }
			for i = 1, 320 do
				table.insert(oldLines, `original-line-{i} ` .. string.rep("a", 40))
				table.insert(newLines, `changed-line-{i} ` .. string.rep("b", 40))
			end
			fs.writeFile(notePath, table.concat(oldLines, "\n") .. "\n")

			fs.writeFile(`{f.main}/{ROOT}/bridges.toml`, "[obsidian]\nenabled = true\n")
			fs.writeDir(`{f.main}/{ROOT}/issues/f0010`)
			fs.writeFile(
				`{f.main}/{ROOT}/issues/f0010/f0010.md`,
				table.concat({
					"---",
					"id: f0010",
					"type: feature",
					"title: Large Note",
					"slug: large-note",
					"raft: ",
					"depends_on: []",
					"emergent: false",
					"design: draft",
					"created: 2026-12-04",
					`origin: {notePath}`,
					"status: new-quiet-copper-falcon",
					"---",
					"",
					"# f0010",
					"",
					"## Problem",
					"Body.",
					"",
				}, "\n")
			)
			fs.writeFile(`{f.main}/{ROOT}/issues/f0010/check.sh`, CHECK)
			fs.writeFile(
				`{f.main}/{ROOT}/issues/f0010/origin-snapshot.md`,
				table.concat(oldLines, "\n") .. "\n"
			)
			fixture.git(f.main, { "add", "-A" })
			fixture.git(f.main, { "commit", "-q", "-m", "seed large note ticket" })
			fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })

			fs.writeFile(notePath, table.concat(newLines, "\n") .. "\n")
			local rSync = trackerfix.tr(f, f.main, { "bridge", "sync" })
			t.expect(rSync.code).toBe(0)

			local driftPath = `{f.main}/` .. "." .. "cache/bridge/bridge-drift.json"
			t.expect(fs.isFile(driftPath)).toBe(true)
			local drift = serde.decode("json", fs.readFile(driftPath))
			t.expect(drift.f0010 ~= nil).toBe(true)
			local diffText = tostring(drift.f0010.diff or "")
			t.expect(string.find(diffText, "truncated", 1, true) ~= nil).toBe(true)
			t.expect(#diffText <= 17000).toBe(true)
		end
	)
end)
