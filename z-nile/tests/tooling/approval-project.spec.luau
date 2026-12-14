--!strict
-- f0588 (final review F1): the app joins the approval facts, the theme facts and the units index on a theme's `project`, so
-- the approval facts name a project as the other two do (the registry's name, never the tracker root), and a file written
-- with the root is rewritten at the next board refresh although no waiting ticket changed.
local fixlib = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local DOC =
	"---\nid: c0001\ntype: chore\ntitle: Waiting\nslug: waiting\nraft: \ndepends_on: []\ntributary: alpha\nemergent: false\ndesign: ready\ncreated: 2026-11-29\nstatus: prepared-quiet-copper-falcon\n---\n\n# c0001\n\n## Problem\nIt waits.\n\n## Solution\nApprove it.\n\n## Design\nDesign.\n\n## Acceptance criteria\n- AC1: holds\n\n## Test plan\nSpecs cover it.\n"
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: holds" true\nfinish\n'

local function projectsOf(path: string): { string }
	local out: { string } = {}
	for _, theme in (serde.decode("json" :: "json", fs.readFile(path)) :: any).themes do
		table.insert(out, `{theme.project}/{theme.id}`)
	end
	table.sort(out)
	return out
end

return t.spec("f0588 the approval facts name a project as the theme facts do", function(it)
	it("writes the registry name, and rewrites a file that holds the tracker root", function()
		local f = trackerfix.new("f0588-approval-project", {
			[".trackers/z-nile/tributaries.toml"] = '[[tributary]]\nname = "alpha"\npurpose = "Alpha."\n',
		})
		fixlib.git(f.other, { "pull", "-q", "--ff-only", "origin", "main" })
		for rel, body in
			{
				[".trackers/z-nile/issues/c0001/c0001.md"] = DOC,
				[".trackers/z-nile/issues/c0001/check.sh"] = CHECK,
			}
		do
			local full = `{f.other}/{rel}`
			fs.writeDir(string.match(full, "^(.*)/[^/]+$") :: string)
			fs.writeFile(full, body :: string)
		end
		fixlib.git(f.other, { "add", "-A" })
		fixlib.git(f.other, { "commit", "-q", "-m", "add a waiting ticket" })
		fixlib.git(f.other, { "push", "-q", "origin", "HEAD:main" })
		fixlib.exec(f.main, "git", { "pull", "-q", "--ff-only", "origin", "main" }, {})
		local live = `{f.base}/livestate`
		local env = { ZN_LIVE = "off", ZN_LIVE_DIR = live }
		local board = { "board", "-O", "--out", `{f.base}/board.html` }

		t.expect(fixlib.exec(f.main, "./zn", board, { env = env }).ok).toBe(true)
		local approvals = `{live}/approvals.json`
		t.expect(table.concat(projectsOf(approvals), " ")).toBe("z-nile/alpha")
		local themed = projectsOf(`{live}/themes.json`)
		t.expect(table.find(themed, "z-nile/alpha") ~= nil).toBe(true)

		-- the file as the engine wrote it before: the tracker root, the same tickets and hashes
		local old =
			string.gsub(fs.readFile(approvals), '"project": ?"z%-nile"', '"project":".trackers/z-nile"')
		fs.writeFile(approvals, old)
		t.expect(table.concat(projectsOf(approvals), " ")).toBe(".trackers/z-nile/alpha")
		t.expect(fixlib.exec(f.main, "./zn", board, { env = env }).ok).toBe(true)
		t.expect(table.concat(projectsOf(approvals), " ")).toBe("z-nile/alpha")

		fs.removeDir(f.base)
	end)
end)
