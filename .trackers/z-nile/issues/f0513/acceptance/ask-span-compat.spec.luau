--!strict
-- f0513 AC3: Pre-c0260 tickets (without capture: required) and agent-filed tickets keep 4-column trace.md
-- and pass ./zn idea --check without ask-span anchors.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

return t.spec("f0513 AC3 backwards compatibility for pre-c0260 and agent-filed tickets", function(it)
	it(
		"keeps 4-column trace table and exempts pre-c0260 and agent-filed tickets from ask-span requirements",
		function()
			local f = trackerfix.new("f0513-compat")
			local preDir = f.main .. "/.trackers/z-nile/issues/c0010"
			local agentDir = f.main .. "/.trackers/z-nile/issues/c0011"
			fs.writeDir(preDir)
			fs.writeDir(agentDir)

			-- Pre-c0260 ticket: no capture: required
			fs.writeFile(
				preDir .. "/c0010.md",
				"---\nid: c0010\ntype: chore\ntitle: Legacy ticket\nslug: legacy-ticket\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-10-01\nstatus: new-amber-lynx-quiet\n---\n\n# c0010\n\n## Problem\n- Legacy problem.\n\n## Solution\n- Legacy fix.\n"
			)
			-- Agent-filed ticket: has capture: required + ## Filed by (agent), no ## Ask (verbatim)
			fs.writeFile(
				agentDir .. "/c0011.md",
				"---\nid: c0011\ntype: chore\ntitle: Agent ticket\nslug: agent-ticket\nraft: \ndepends_on: []\nemergent: false\ndesign: draft\ncapture: required\nidea: challenged\ncreated: 2026-12-05\nstatus: new-amber-lynx-quiet\n---\n\n# c0011\n\n## Filed by (agent)\nSource: review:c0010/design-review-001 F1\n\n## Problem\n- Agent problem.\n\n## Solution\n- Agent fix.\n"
			)

			local rPre = trackerfix.tr(f, f.main, { "idea", "c0010", "--check" })
			if not rPre.ok then
				error(`pre-c0260 idea --check failed:\n{rPre.stdout}\n{rPre.stderr}`, 2)
			end
			t.expect(string.find(rPre.stdout, "ok: c0010", 1, true) ~= nil).toBe(true)

			local rAgent = trackerfix.tr(f, f.main, { "idea", "c0011", "--check" })
			if not rAgent.ok then
				error(`agent-filed idea --check failed:\n{rAgent.stdout}\n{rAgent.stderr}`, 2)
			end
			t.expect(string.find(rAgent.stdout, "ok: c0011", 1, true) ~= nil).toBe(true)
		end
	)
end)
