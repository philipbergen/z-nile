--!strict
-- Unit specs for f0512: stageproof pure module and trace.luau post-trace staged.md allowance.
local serde = require("@lune/serde")
local stageproof = require("@znile/engine/stageproof")
local t = require("@tests/lib/t")
local trace = require("@znile/engine/trace")
local trail = require("@znile/engine/trail")

local MAIN_A = string.rep("a", 40)
local MAIN_B = string.rep("b", 40)
local TREE_A = string.rep("1", 64)
local TREE_B = string.rep("2", 64)
local WHEN = "2026-12-06T17:15:00Z"

return t.spec("f0512 stageproof and trace staged.md", function(it)
	it("stageproof.parse and render round-trip and reject malformed proofs", function()
		local proof: stageproof.Proof = {
			raft = "R0010",
			main = MAIN_A,
			tree = TREE_A,
			gate = "affected",
			when = WHEN,
		}
		local rendered = stageproof.render(proof)
		t.expect(rendered).toBe(`raft: R0010\nmain: {MAIN_A}\ntree: {TREE_A}\ngate: affected\nwhen: {WHEN}\n`)
		local parsed, err = stageproof.parse(rendered)
		t.expect(err).toBe(nil)
		t.expect(parsed).toEqual(proof)

		-- Promoted gate mode also parses
		local promoted: stageproof.Proof = {
			raft = "R0252",
			main = MAIN_B,
			tree = TREE_B,
			gate = "promoted",
			when = WHEN,
		}
		local p2, e2 = stageproof.parse(stageproof.render(promoted))
		t.expect(e2).toBe(nil)
		t.expect(p2).toEqual(promoted)

		-- Malformed / hostile inputs fail closed
		local badInputs = {
			"",
			"raft: R0010\n", -- missing keys
			`raft: R0010\nraft: R0010\nmain: {MAIN_A}\ntree: {TREE_A}\ngate: affected\nwhen: {WHEN}\n`, -- duplicate key
			`raft: R0010\nmain: {MAIN_A}\ntree: {TREE_A}\ngate: affected\nwhen: {WHEN}\nextra: yes\n`, -- unknown key
			`raft: c0010\nmain: {MAIN_A}\ntree: {TREE_A}\ngate: affected\nwhen: {WHEN}\n`, -- bad raft id
			`raft: R0010\nmain: {string.upper(MAIN_A)}\ntree: {TREE_A}\ngate: affected\nwhen: {WHEN}\n`, -- uppercase main
			`raft: R0010\nmain: abc\ntree: {TREE_A}\ngate: affected\nwhen: {WHEN}\n`, -- short main
			`raft: R0010\nmain: {MAIN_A}\ntree: {string.rep("z", 64)}\ngate: affected\nwhen: {WHEN}\n`, -- non-hex tree
			`raft: R0010\nmain: {MAIN_A}\ntree: {TREE_A}\ngate: fast\nwhen: {WHEN}\n`, -- bad gate
			`raft: R0010\nmain: {MAIN_A}\ntree: {TREE_A}\ngate: affected\nwhen: 2026-12-06\n`, -- bad when
			`not-a-kv-line\n`,
		}
		for _, text in badInputs do
			local p, reason = stageproof.parse(text)
			t.expect(p).toBe(nil)
			t.expect(reason ~= nil and reason ~= "").toBe(true)
		end
	end)

	it(
		"nonApprovalTreeHash ignores only staged.md and member approval.md and changes on any other file",
		function()
			local raftDir = ".trackers/z-nile/rafts/active/R0010"
			local memberDirs = {
				".trackers/z-nile/issues/active/c0010",
				".trackers/z-nile/issues/active/c0011",
			}
			local function rec(blob: string, path: string): string
				return `100644 blob {blob}\t{path}`
			end
			local b1 = string.rep("1", 40)
			local b2 = string.rep("2", 40)
			local b3 = string.rep("3", 40)
			local b4 = string.rep("4", 40)
			local b5 = string.rep("5", 40)

			local baseRecords = {
				rec(b1, "src/app.luau"),
				rec(b2, `{raftDir}/trace.md`),
				rec(b3, `{memberDirs[1]}/guesses.md`),
				rec(b4, `{memberDirs[2]}/check.sh`),
			}
			local baseZero = table.concat(baseRecords, "\0") .. "\0"
			local hBase, eBase = stageproof.nonApprovalTreeHash(baseZero, raftDir, memberDirs)
			t.expect(eBase).toBe(nil)
			t.expect(hBase ~= nil and #hBase == 64).toBe(true)

			-- Adding staged.md and member approval.md / provenance.md produces the exact same hash (even in reversed order)
			local withIgnored = table.concat({
				rec(b5, `{raftDir}/staged.md`),
				rec(b4, `{memberDirs[2]}/check.sh`),
				rec(b5, `{memberDirs[1]}/approval.md`),
				rec(b5, `{memberDirs[1]}/provenance.md`),
				rec(b3, `{memberDirs[1]}/guesses.md`),
				rec(b5, `{memberDirs[2]}/approval.md`),
				rec(b2, `{raftDir}/trace.md`),
				rec(b1, "src/app.luau"),
			}, "\0") .. "\0"
			local hIgnored, eIgnored = stageproof.nonApprovalTreeHash(withIgnored, raftDir, memberDirs)
			t.expect(eIgnored).toBe(nil)
			t.expect(hIgnored).toBe(hBase)

			-- Newline-delimited input gives the same canonical hash
			local baseLines = table.concat(baseRecords, "\n") .. "\n"
			local hLines, eLines = stageproof.nonApprovalTreeHash(baseLines, raftDir, memberDirs)
			t.expect(eLines).toBe(nil)
			t.expect(hLines).toBe(hBase)

			-- Matches direct sha256 of sorted non-excluded records
			local sorted = table.clone(baseRecords)
			table.sort(sorted)
			t.expect(hBase).toBe(serde.hash("sha256", table.concat(sorted, "\n")))

			-- Changing ANY other file (code, guesses.md, rework.md, trace.md, foreign approval.md, acceptance spec) changes hash
			local variants = {
				{
					rec(b5, "src/app.luau"),
					rec(b2, `{raftDir}/trace.md`),
					rec(b3, `{memberDirs[1]}/guesses.md`),
					rec(b4, `{memberDirs[2]}/check.sh`),
				},
				{
					rec(b1, "src/app.luau"),
					rec(b5, `{raftDir}/trace.md`),
					rec(b3, `{memberDirs[1]}/guesses.md`),
					rec(b4, `{memberDirs[2]}/check.sh`),
				},
				{
					rec(b1, "src/app.luau"),
					rec(b2, `{raftDir}/trace.md`),
					rec(b5, `{memberDirs[1]}/guesses.md`),
					rec(b4, `{memberDirs[2]}/check.sh`),
				},
				{
					rec(b1, "src/app.luau"),
					rec(b2, `{raftDir}/trace.md`),
					rec(b3, `{memberDirs[1]}/guesses.md`),
					rec(b4, `{memberDirs[2]}/check.sh`),
					rec(b5, `{memberDirs[1]}/rework.md`),
				},
				{
					rec(b1, "src/app.luau"),
					rec(b2, `{raftDir}/trace.md`),
					rec(b3, `{memberDirs[1]}/guesses.md`),
					rec(b4, `{memberDirs[2]}/check.sh`),
					rec(b5, ".trackers/z-nile/issues/active/c9999/approval.md"),
				},
				{
					rec(b1, "src/app.luau"),
					rec(b2, `{raftDir}/trace.md`),
					rec(b3, `{memberDirs[1]}/guesses.md`),
					rec(b4, `{memberDirs[2]}/check.sh`),
					rec(b5, `{memberDirs[1]}/acceptance/a.spec.luau`),
				},
			}
			for _, recs in variants do
				local hVar, eVar =
					stageproof.nonApprovalTreeHash(table.concat(recs, "\0") .. "\0", raftDir, memberDirs)
				t.expect(eVar).toBe(nil)
				t.expect(hVar == hBase).toBe(false)
			end

			-- Empty or malformed input fails closed
			local hEmpty, eEmpty = stageproof.nonApprovalTreeHash("", raftDir, memberDirs)
			t.expect(hEmpty).toBe(nil)
			t.expect(eEmpty ~= nil).toBe(true)
			local hBad, eBad = stageproof.nonApprovalTreeHash("malformed record\0", raftDir, memberDirs)
			t.expect(hBad).toBe(nil)
			t.expect(eBad ~= nil).toBe(true)

			-- F3: candidateDocPaths + memberDirsFromDocs discover branch-only emergent members from active issues only and ignore non-members
			local treeWithEmergent = table.concat({
				rec(b1, ".trackers/z-nile/issues/active/c0010/c0010.md"),
				rec(b2, ".trackers/z-nile/issues/active/c0010/approval.md"),
				rec(b3, ".trackers/z-nile/issues/active/c0099/c0099.md"),
				rec(b4, ".trackers/z-nile/issues/active/c0099/approval.md"),
				rec(b5, ".trackers/z-nile/issues/active/c0888/c0888.md"),
				rec(b5, ".trackers/z-nile/issues/active/c0888/approval.md"),
				rec(b1, ".trackers/z-nile/issues/active/c0777/c0777.md"),
				rec(b2, ".trackers/z-nile/issues/c0077/c0077.md"), -- backlog layout: must never be a candidate
			}, "\0") .. "\0"
			local candidates = stageproof.candidateDocPaths(treeWithEmergent, ".trackers/z-nile")
			t.expect(candidates).toEqual({
				".trackers/z-nile/issues/active/c0010/c0010.md",
				".trackers/z-nile/issues/active/c0099/c0099.md",
				".trackers/z-nile/issues/active/c0777/c0777.md",
				".trackers/z-nile/issues/active/c0888/c0888.md",
			})
			local docs: { [string]: string } = {
				[".trackers/z-nile/issues/active/c0010/c0010.md"] = "---\nid: c0010\nraft: R0010\n---\n",
				[".trackers/z-nile/issues/active/c0099/c0099.md"] = "---\nid: c0099\nraft: R0010\nemergent: true\n---\n",
				[".trackers/z-nile/issues/active/c0888/c0888.md"] = "---\nid: c0888\nraft: R0020\n---\n",
				[".trackers/z-nile/issues/c0077/c0077.md"] = "---\nid: c0077\nraft: R0010\n---\n",
			}
			local foundDirs = stageproof.memberDirsFromDocs(docs, ".trackers/z-nile", "R0010")
			t.expect(foundDirs).toEqual({
				".trackers/z-nile/issues/active/c0010",
				".trackers/z-nile/issues/active/c0099",
			})
			local hWithEmergentApp = stageproof.nonApprovalTreeHash(treeWithEmergent, raftDir, foundDirs)
			local treeWithoutEmergentApp = table.concat({
				rec(b1, ".trackers/z-nile/issues/active/c0010/c0010.md"),
				rec(b3, ".trackers/z-nile/issues/active/c0099/c0099.md"),
				rec(b5, ".trackers/z-nile/issues/active/c0888/c0888.md"),
				rec(b5, ".trackers/z-nile/issues/active/c0888/approval.md"),
				rec(b1, ".trackers/z-nile/issues/active/c0777/c0777.md"),
				rec(b2, ".trackers/z-nile/issues/c0077/c0077.md"),
			}, "\0") .. "\0"
			local hWithoutEmergentApp =
				stageproof.nonApprovalTreeHash(treeWithoutEmergentApp, raftDir, foundDirs)
			t.expect(hWithEmergentApp).toBe(hWithoutEmergentApp)
			-- Foreign non-member approval.md IS included (changing it changes the hash)
			local treeForeignChanged = table.concat({
				rec(b1, ".trackers/z-nile/issues/active/c0010/c0010.md"),
				rec(b3, ".trackers/z-nile/issues/active/c0099/c0099.md"),
				rec(b5, ".trackers/z-nile/issues/active/c0888/c0888.md"),
				rec(b1, ".trackers/z-nile/issues/active/c0888/approval.md"),
				rec(b1, ".trackers/z-nile/issues/active/c0777/c0777.md"),
				rec(b2, ".trackers/z-nile/issues/c0077/c0077.md"),
			}, "\0") .. "\0"
			t.expect(
				hWithEmergentApp == stageproof.nonApprovalTreeHash(treeForeignChanged, raftDir, foundDirs)
			)
				.toBe(false)
		end
	)

	it("stageproof.matches enforces raft, tree, main and gate mode", function()
		local affected: stageproof.Proof = {
			raft = "R0010",
			main = MAIN_A,
			tree = TREE_A,
			gate = "affected",
			when = WHEN,
		}
		local promoted: stageproof.Proof = {
			raft = "R0010",
			main = MAIN_A,
			tree = TREE_A,
			gate = "promoted",
			when = WHEN,
		}
		t.expect(stageproof.matches(affected, "R0010", TREE_A, MAIN_A, "affected")).toBe(true)
		t.expect(stageproof.matches(affected, "R0010", TREE_A, MAIN_A, "promoted")).toBe(true)
		t.expect(stageproof.matches(promoted, "R0010", TREE_A, MAIN_A, "promoted")).toBe(true)
		-- Promoted proof never satisfies affected run
		t.expect(stageproof.matches(promoted, "R0010", TREE_A, MAIN_A, "affected")).toBe(false)
		-- Mismatched raft, tree, main, or nil values fail closed
		t.expect(stageproof.matches(affected, "R0020", TREE_A, MAIN_A, "affected")).toBe(false)
		t.expect(stageproof.matches(affected, "R0010", TREE_B, MAIN_A, "affected")).toBe(false)
		t.expect(stageproof.matches(affected, "R0010", TREE_A, MAIN_B, "affected")).toBe(false)
		t.expect(stageproof.matches(nil, "R0010", TREE_A, MAIN_A, "affected")).toBe(false)
		t.expect(stageproof.matches(affected, "R0010", nil, MAIN_A, "affected")).toBe(false)
		t.expect(stageproof.matches(affected, "R0010", TREE_A, nil, "affected")).toBe(false)
	end)

	it("trace allows staged.md after trace.md while still rejecting notes.md", function()
		local raftDir = ".trackers/z-nile/rafts/active/R0010"
		local backlogDir = ".trackers/z-nile/rafts/R0010"
		t.expect(trace.isTrackerFileOf(`{raftDir}/staged.md`, "R0010", raftDir, {})).toBe(true)
		t.expect(trace.isTrackerFileOf(`{raftDir}/notes.md`, "R0010", raftDir, {})).toBe(false)
		t.expect(trace.isAllowedAfterTrace(`{raftDir}/staged.md`, "R0010", raftDir)).toBe(true)
		t.expect(trace.isAllowedAfterTrace(`{backlogDir}/staged.md`, "R0010", backlogDir)).toBe(true)
		t.expect(trace.isAllowedAfterTrace(`{raftDir}/notes.md`, "R0010", raftDir)).toBe(false)
		t.expect(trail.isDoc("staged.md")).toBe(false)

		-- trace.staleReason stays nil when staged.md is committed after trace.md, and flags notes.md
		local finishSha = string.rep("a", 40)
		local traceSha = string.rep("b", 40)
		local stageSha = string.rep("c", 40)
		local badSha = string.rep("d", 40)
		local baseSha = string.rep("0", 40)
		local issues: { trace.IssueDoc } = {
			{
				id = "c0010",
				title = "Demo",
				docPath = ".trackers/z-nile/issues/active/c0010/c0010.md",
				docText = "",
				capturedText = "",
				dirPath = ".trackers/z-nile/issues/active/c0010",
				checkPath = ".trackers/z-nile/issues/active/c0010/check.sh",
				home = "z-nile",
			},
		}
		local okLayers: { trace.LayerHistory } = {
			{
				name = "R0010/1/c0010",
				issue = "c0010",
				title = "Demo",
				base = baseSha,
				tip = stageSha,
				stackedOnBelow = true,
				commits = {
					{ sha = finishSha, parent = baseSha, subject = "c0010: Demo", files = { "src/a.luau" } },
					{
						sha = traceSha,
						parent = finishSha,
						subject = "R0010: trace",
						files = { `{raftDir}/trace.md` },
					},
					{
						sha = stageSha,
						parent = traceSha,
						subject = "R0010: stage",
						files = { `{raftDir}/staged.md` },
					},
				},
			},
		}
		local reasonOk = trace.staleReason("R0010", raftDir, issues, okLayers, finishSha)
		t.expect(reasonOk).toBe(nil)

		local badLayers: { trace.LayerHistory } = {
			{
				name = "R0010/1/c0010",
				issue = "c0010",
				title = "Demo",
				base = baseSha,
				tip = badSha,
				stackedOnBelow = true,
				commits = {
					{ sha = finishSha, parent = baseSha, subject = "c0010: Demo", files = { "src/a.luau" } },
					{
						sha = traceSha,
						parent = finishSha,
						subject = "R0010: trace",
						files = { `{raftDir}/trace.md` },
					},
					{
						sha = badSha,
						parent = traceSha,
						subject = "R0010: notes",
						files = { `{raftDir}/notes.md` },
					},
				},
			},
		}
		local reasonBad = trace.staleReason("R0010", raftDir, issues, badLayers, finishSha)
		t.expect(reasonBad ~= nil).toBe(true)
	end)
end)
