--!strict
-- f0461 AC6: `./zn status <id> prepared` and `./zn status <R-id> prepared` refuse while the check has a problem. The moves
-- run in a worktree of a trackerfix fixture under .cache (a move in the main checkout is refused whatever the check says).
local d = require("./doc-lib")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local ROOT = ".trackers/z-nile"
local CLAIM = "preparing-quiet-copper-falcon"
local PREPARED = "prepared-quiet-copper-falcon"
local HEAD =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'

-- An issue in `status`, whose Checked ACs are `checked` and whose check.sh has lines for `labels`; its Overrides is none.
local function issue(
	id: string,
	status: string,
	raft: string,
	checked: { string },
	labels: { string }
): { [string]: string }
	local text = d.text({ overrides = "Overrides: none", checked = checked })
	text = string.gsub(text, "c9999", id) :: string
	text = string.gsub(text, "status: [^\n]*", `status: {status}`, 1) :: string
	text = string.gsub(text, "raft: \n", `raft: {raft}\n`, 1) :: string
	local sh = string.gsub(d.checkSh(labels), "c9999", id) :: string
	return {
		[`{ROOT}/issues/{id}/{id}.md`] = text,
		[`{ROOT}/issues/{id}/check.sh`] = HEAD .. string.sub(sh, #"#!/usr/bin/env bash\n" + 1),
	}
end

local function raft(id: string, members: string, status: string): { [string]: string }
	return {
		[`{ROOT}/rafts/{id}/{id}.md`] = `---\nid: {id}\ntype: feature\ntitle: R\nslug: r\nsingle: false\nissues: [{members}]\ndesign: ready\ncreated: 2026-11-10\nstatus: {status}\n---\n\n# {id}\n\n## Theme\nTwo tickets on one surface.\n\n## Order & dependencies\nBy id.\n\n## Risks & rollback\nNone.\n`,
		[`{ROOT}/rafts/{id}/design-review-001.md`] = `# Review 001\n\nGrouped: [{members}]\n\nVerdict: approve\n`,
	}
end

local function merge(...: { [string]: string }): { [string]: string }
	local out: { [string]: string } = {}
	for _, m in { ... } do
		for k, v in m do
			out[k] = v
		end
	end
	return out
end

local function worktree(f: trackerfix.Fixture, name: string): string
	return (string.gsub(trackerfix.trOk(f, f.main, { "worktree", name }), "%s+$", ""))
end

local function originTip(f: trackerfix.Fixture): string
	return fixture.git(f.origin, { "rev-parse", "main" })
end

local function statusLine(path: string): string
	return string.match(fs.readFile(path), "\nstatus: (%S+)\n") or ""
end

return t.spec("f0461 status prepared", function(it)
	it("an issue with a problem is refused, names the lines, and changes nothing", function()
		local f = trackerfix.new(
			"f0461-status-issue",
			merge(
				issue("c0001", CLAIM, "", { "- AC1: one", "- AC2: two" }, { "AC1" }),
				issue("c0002", CLAIM, "", { "- AC1: one" }, { "AC1" })
			)
		)
		local wt = worktree(f, "prep-f0461-issue")
		local before = originTip(f)
		local refused = trackerfix.tr(f, wt, { "status", "c0001", "prepared" })
		t.expect(refused.ok).toBe(false)
		local said = refused.stdout .. refused.stderr
		for _, needle in { "c0001:", "(a)", "AC2", "check-design" } do
			t.expect(string.find(said, needle, 1, true) ~= nil).toBe(true)
		end
		t.expect(string.sub(statusLine(`{wt}/{ROOT}/issues/c0001/c0001.md`), 1, 9)).toBe("preparing")
		t.expect(originTip(f)).toBe(before)
		-- the positive control: a clean ticket in the same worktree is stamped prepared
		trackerfix.trOk(f, wt, { "status", "c0002", "prepared" })
		t.expect(string.sub(statusLine(`{wt}/{ROOT}/issues/c0002/c0002.md`), 1, 8)).toBe("prepared")
	end)

	it("a raft move checks each preparing member and names the failing one", function()
		local f = trackerfix.new(
			"f0461-status-raft",
			merge(
				issue("c0001", CLAIM, "R0001", { "- AC1: one", "- AC2: two" }, { "AC1" }),
				issue("c0002", CLAIM, "R0001", { "- AC1: one" }, { "AC1" }),
				raft("R0001", "c0001, c0002", CLAIM)
			)
		)
		local wt = worktree(f, "prep-f0461-raft")
		local refused = trackerfix.tr(f, wt, { "status", "R0001", "prepared" })
		t.expect(refused.ok).toBe(false)
		local said = refused.stdout .. refused.stderr
		t.expect(string.find(said, "c0001:", 1, true) ~= nil).toBe(true)
		t.expect(string.find(said, "AC2", 1, true) ~= nil).toBe(true)
		t.expect(string.sub(statusLine(`{wt}/{ROOT}/rafts/R0001/R0001.md`), 1, 9)).toBe("preparing")
		t.expect(string.sub(statusLine(`{wt}/{ROOT}/issues/c0002/c0002.md`), 1, 9)).toBe("preparing")
	end)

	it("a member already prepared is not checked again, so the raft move succeeds", function()
		local f = trackerfix.new(
			"f0461-status-prepared-member",
			merge(
				issue("c0001", PREPARED, "R0001", { "- AC1: one", "- AC2: two" }, { "AC1" }),
				issue("c0002", CLAIM, "R0001", { "- AC1: one" }, { "AC1" }),
				raft("R0001", "c0001, c0002", CLAIM)
			)
		)
		local wt = worktree(f, "prep-f0461-prepared")
		trackerfix.trOk(f, wt, { "status", "R0001", "prepared" })
		t.expect(string.sub(statusLine(`{wt}/{ROOT}/rafts/R0001/R0001.md`), 1, 8)).toBe("prepared")
	end)
end)
