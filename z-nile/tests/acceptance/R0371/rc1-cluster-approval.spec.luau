--!strict
-- R0371 RC1: joint f0714 + f0715 contract.
-- When two prepared, unapproved, raftless issues are coupled (shared cohort:) and one sets
-- `approval: pre-code` while the other sets `approval: post-code`, `work next` must bypass
-- per-member `isApprovalBlock` and emit `rafting` for the cluster. Once grouped into one raft,
-- `ready <R-id>` must refuse with collapsed raft-level approval (strictest mode `pre-code`).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local ROOT = ".trackers/pickman"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local REVIEW = "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n"

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function say(r: { stdout: string, stderr: string }): string
	return r.stdout .. r.stderr
end

local function issueDoc(id: string, approval: string, raft: string, cohort: string): string
	return `---\nid: {id}\ntype: feature\ntitle: {id}\nslug: {id}\nraft: {raft}\ndepends_on: []\ncohort: {cohort}\nrisk: normal\napproval: {approval}\nidea: challenged\nemergent: false\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Problem\n- {id} needs work.\n\n## Solution\n- Implement {id}.\n\n## Design\n\n### Touched modules\n- \`pickman/src/Maze/{id}.luau\`\n\n### Affected specs\n\n## Unknowns & experiments\n\n## Regression guard\nOverrides: none\n\n## Test plan\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: ok\n`
end

local function raftDoc(id: string, members: { string }): string
	local joined = table.concat(members, ", ")
	return `---\nid: {id}\ntype: feature\ntitle: {id}\nslug: {id}\nsingle: false\nissues: [{joined}]\ndesign: ready\ncreated: 2026-12-19\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Theme\n- Coupled pair.\n\n## Order & dependencies\n1. {members[1]}\n2. {members[2]}\n`
end

local function dropApprovals(fx: trackerfix.Fixture, ids: { string })
	for _, id in ids do
		local p = `{fx.main}/{ROOT}/issues/{id}/approval.md`
		if fs.isFile(p) then
			fs.removeFile(p)
		end
	end
	fixture.git(fx.main, { "add", "-A" })
	fixture.git(fx.main, { "commit", "-qm", "drop seeded approvals" })
	fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })
end

return t.spec("R0371 RC1: coupled cluster bypasses per-member approval block", function(it)
	it("work next emits rafting for unapproved coupled pair and ready enforces collapsed pre-code", function()
		local fx = trackerfix.new("r0371-rc1-cluster-approval", {
			[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
			["pickman/architecture.md"] = "# Architecture\n",
			["z-nile/settings.toml"] = '[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n',
			[`{ROOT}/issues/f0010/f0010.md`] = issueDoc("f0010", "pre-code", "", "velocity-pair"),
			[`{ROOT}/issues/f0010/check.sh`] = CHECK,
			[`{ROOT}/issues/f0010/idea-review-001.md`] = REVIEW,
			[`{ROOT}/issues/f0011/f0011.md`] = issueDoc("f0011", "post-code", "", "velocity-pair"),
			[`{ROOT}/issues/f0011/check.sh`] = CHECK,
			[`{ROOT}/issues/f0011/idea-review-001.md`] = REVIEW,
			[`{ROOT}/issues/f0020/f0020.md`] = issueDoc("f0020", "pre-code", "R0020", "velocity-rafted"),
			[`{ROOT}/issues/f0020/check.sh`] = CHECK,
			[`{ROOT}/issues/f0020/idea-review-001.md`] = REVIEW,
			[`{ROOT}/issues/f0021/f0021.md`] = issueDoc("f0021", "post-code", "R0020", "velocity-rafted"),
			[`{ROOT}/issues/f0021/check.sh`] = CHECK,
			[`{ROOT}/issues/f0021/idea-review-001.md`] = REVIEW,
			[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", { "f0020", "f0021" }),
			[`{ROOT}/rafts/R0020/check.sh`] = CHECK,
		})
		dropApprovals(fx, { "f0010", "f0011", "f0020", "f0021" })

		-- Unrafted coupled pair [pre-code, post-code] with 0 approvals: work next must emit rafting
		-- (bypassing per-member isApprovalBlock) rather than stalling on f0010's approval.
		local wn = trackerfix.tr(fx, fx.main, { "work", "next" }, { ZN_LIVE = "off" })
		t.assert(wn.ok, `work next failed: {say(wn)}`)
		t.expect(has(wn.stdout, "rafting")).toBe(true)
		t.expect(has(wn.stdout, "new raft feature coupled-f0010 f0010 f0011")).toBe(true)
		t.expect(has(wn.stdout, "has no approval")).toBe(false)

		-- Once rafted into R0020, ready must refuse with collapsed raft-level pre-code approval.
		local r = trackerfix.tr(fx, fx.main, { "ready", "R0020" })
		t.expect(r.ok).toBe(false)
		t.expect(has(say(r), "approval")).toBe(true)
	end)
end)
