--!strict
-- f0714 AC4: ready (omitting Lands: approved for auto when explicit or preCodeOff) and work next / work.ForRaft
-- enforce auto, post-code (speculative build + 0-guess pre-land pause), pre-code (pre-code pause + 0-touch land),
-- both, multi-issue raft collapse ([post-code, pre-code] -> pre-code), and origin/main floor against branch downgrades.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{TOP}/z-nile/.cache/f0714-ac4`
local ROOT = ".trackers/z-nile"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'

local WORK_TEST = [==[package work

import (
	"testing"

	"znile/internal/trackerfmt"
)

func TestF0714WorkApprovalModesAndFloor(t *testing.T) {
	// EffectiveApprovalFloor prevents layer-branch downgrade below origin/main.
	if got := trackerfmt.EffectiveApprovalFloor("pre-code", "auto"); got != "pre-code" {
		t.Fatalf("floor(pre-code, auto) = %q, want pre-code", got)
	}
	// Multi-issue collapse: [post-code, pre-code] -> pre-code (NOT both).
	if got := trackerfmt.StrictestApproval([]string{"post-code", "pre-code"}); got != "pre-code" {
		t.Fatalf("collapse([post-code, pre-code]) = %q, want pre-code", got)
	}
	// Built post-code with 0 guesses pauses pre-land in ForRaft.
	postBuilt := RaftFact{
		ID: "R0011", Where: "active", Status: "active", DesignReady: true, DepsMet: true,
		Issues: []string{"f0011"}, Stacked: true, Trace: true, TraceOK: true, FinalReview: "approved",
		Layers:     []LayerFact{{Position: 1, Issue: "f0011", Name: "R0011/1/f0011", Commits: 1, Finished: true}},
		Unapproved: []string{"f0011 (awaiting post-code approval (0 guesses))"},
	}
	if d := ForRaft(postBuilt, nil); d.Action != "wait" {
		t.Fatalf("built post-code 0-guess expected wait, got %+v", d)
	}
	// Approved pre-code runs 0-touch to done when Unapproved is empty.
	preOk := postBuilt
	preOk.ID, preOk.Unapproved = "R0012", nil
	if d := ForRaft(preOk, nil); d.Action != "done" {
		t.Fatalf("approved pre-code expected done, got %+v", d)
	}
	// both dual-pause: PreCodeUnapproved blocks before coding; Unapproved blocks pre-land.
	bothPre := RaftFact{
		ID: "R0013", Where: "active", Status: "active", DesignReady: true, DepsMet: true,
		Issues:            []string{"f0013"},
		PreCodeUnapproved: map[string]string{"f0013": "no approval (0 guesses)"},
	}
	if d := ForRaft(bothPre, nil); d.Action != "wait" {
		t.Fatalf("both unapproved before coding expected wait, got %+v", d)
	}
	bothPost := postBuilt
	bothPost.ID = "R0013"
	bothPost.Unapproved = []string{"f0013 (awaiting post-code approval (both))"}
	if d := ForRaft(bothPost, nil); d.Action != "wait" {
		t.Fatalf("both without stage=post-code expected wait, got %+v", d)
	}
	// Malformed final-review Approval: line stops ForRaft with Action == "none" (matching LevelProblem at work.go:473).
	badApp := postBuilt
	badApp.Unapproved = nil
	badApp.ApprovalProblem = "invalid Approval line"
	if d := ForRaft(badApp, nil); d.Action != "none" {
		t.Fatalf("malformed ApprovalProblem must stop ForRaft with none, got %+v", d)
	}
}
]==]

local function goEnv(): { [string]: string }
	local cache = `{BASE}/go-cache`
	fs.writeDir(cache)
	return {
		HOME = `{BASE}/home`,
		GOCACHE = `{cache}/go-build`,
		GOPATH = `{cache}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		XDG_CONFIG_HOME = `{BASE}/home/.config`,
	}
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

local function say(r: fixture.Result): string
	return (string.gsub(r.stderr .. r.stdout, "\r", ""))
end

local function issueDoc(id: string, typ: string, risk: string, approval: string, raft: string): string
	local appLine = if approval ~= "" then `approval: {approval}\n` else ""
	local note = if risk == "easy"
		then "\n### Short note\n- Problem: missing\n- Change: add it\n- Files: `z-nile/a.txt`\n- Test: `check.sh`\n- Risk: none\n"
		else ""
	return table.concat({
		"---",
		`id: {id}`,
		`type: {typ}`,
		`title: {id} title`,
		`slug: {id}-slug`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		"design: ready",
		`risk: {risk}`,
		`{appLine}size: 20`,
		"created: 2026-12-19",
		"idea: challenged",
		`status: {PREPARED}`,
		"---",
		"",
		`# {id}: {id} title`,
		"",
		"## Problem",
		"Problem.",
		"",
		"## Solution",
		"Solution.",
		"",
		"## Design",
		"Design.",
		note,
		"",
		"## Regression guard",
		"Overrides: none",
		"",
		"## Test plan",
		"- check.sh :: AC1 -> AC1",
		"Mutants: mutants.md",
		"",
		"## Acceptance criteria",
		"### Checked",
		"- AC1: ok",
		"",
		"## Open to the human",
		"none",
		"",
	}, "\n")
end

local function raftDoc(rid: string, typ: string, ids: { string }): string
	return table.concat({
		"---",
		`id: {rid}`,
		`type: {typ}`,
		`title: {rid} title`,
		`slug: {rid}-slug`,
		`issues: [{table.concat(ids, ", ")}]`,
		"design: ready",
		"created: 2026-12-19",
		`status: {PREPARED}`,
		"---",
		"",
		`# {rid}: {rid} title`,
		"",
		"## Order & dependencies",
		table.concat(ids, "\n"),
		"",
	}, "\n")
end

return t.spec("f0714 AC4: ready and work next approval mode enforcement", function(it)
	it(
		"ready and work next enforce auto omitting Lands approved, post-code speculative build and 0-guess pre-land pause, pre-code pause and 0-touch land, both, raft collapse, and origin/main floor",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/cmd/work/f0714_work_test.go`, WORK_TEST)
			local gr = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0714WorkApprovalModesAndFloor$",
				"-v",
				"./internal/cmd/work",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(gr.ok, `go test failed ({gr.code}):\n{gr.stdout}\n{gr.stderr}`)

			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["z-nile/settings.toml"] = '[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n',
				[`{ROOT}/issues/f0010/f0010.md`] = issueDoc("f0010", "feature", "normal", "auto", ""),
				[`{ROOT}/issues/f0010/check.sh`] = CHECK,
				[`{ROOT}/issues/f0011/f0011.md`] = issueDoc("f0011", "feature", "normal", "post-code", ""),
				[`{ROOT}/issues/f0011/check.sh`] = CHECK,
				[`{ROOT}/issues/f0012/f0012.md`] = issueDoc("f0012", "feature", "normal", "pre-code", ""),
				[`{ROOT}/issues/f0012/check.sh`] = CHECK,
				[`{ROOT}/issues/f0013/f0013.md`] = issueDoc("f0013", "feature", "normal", "both", ""),
				[`{ROOT}/issues/f0013/check.sh`] = CHECK,
				[`{ROOT}/issues/f0020/f0020.md`] = issueDoc(
					"f0020",
					"feature",
					"normal",
					"post-code",
					"R0020"
				),
				[`{ROOT}/issues/f0020/check.sh`] = CHECK,
				[`{ROOT}/issues/f0021/f0021.md`] = issueDoc(
					"f0021",
					"feature",
					"normal",
					"pre-code",
					"R0020"
				),
				[`{ROOT}/issues/f0021/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0020/R0020.md`] = raftDoc("R0020", "feature", { "f0020", "f0021" }),
				[`{ROOT}/rafts/R0020/check.sh`] = CHECK,
			}
			local fx = trackerfix.new("f0714-ac4-ready-work", seed)
			for _, id in { "f0010", "f0011", "f0012", "f0013", "f0020", "f0021" } do
				local p = `{fx.main}/{ROOT}/issues/{id}/approval.md`
				if fs.isFile(p) then
					fs.removeFile(p)
				end
			end
			fixture.git(fx.main, { "add", "-A" })
			fixture.git(fx.main, { "commit", "-qm", "drop seeded approvals" })
			fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })

			-- Explicit pre-code, both, and collapsed [post-code, pre-code] must ALL refuse ready even with pre_code_approval="off".
			local rPre = trackerfix.tr(fx, fx.main, { "ready", "f0012" })
			t.expect(rPre.ok).toBe(false)
			t.expect(has(say(rPre), "approval")).toBe(true)

			local rBoth = trackerfix.tr(fx, fx.main, { "ready", "f0013" })
			t.expect(rBoth.ok).toBe(false)
			t.expect(has(say(rBoth), "approval")).toBe(true)

			local rRaft = trackerfix.tr(fx, fx.main, { "ready", "R0020" })
			t.expect(rRaft.ok).toBe(false)
			t.expect(has(say(rRaft), "approval")).toBe(true)

			-- Explicit auto readies immediately with 0 approvals AND omits "Lands: approved" trailer!
			local rAuto = trackerfix.tr(fx, fx.main, { "ready", "f0010" })
			t.assert(rAuto.ok, `ready auto f0010 failed: {say(rAuto)}`)
			local autoMsg = fixture.git(fx.main, { "log", "-1", "--format=%B", "origin/main" })
			t.expect(has(autoMsg, "Lands: approved")).toBe(false)

			-- work next on auto proceeds straight to implement (never waits before coding).
			local wAuto = trackerfix.tr(fx, fx.main, { "work", "next", "f0010", "--one" })
			t.assert(wAuto.ok, `work next auto f0010 failed: {say(wAuto)}`)
			t.expect(has(say(wAuto), "implement")).toBe(true)

			-- Explicit post-code readies immediately with 0 approvals and work next proceeds to speculative implement!
			local rPost = trackerfix.tr(fx, fx.main, { "ready", "f0011" })
			t.assert(rPost.ok, `ready post-code f0011 failed: {say(rPost)}`)
			local wPost = trackerfix.tr(fx, fx.main, { "work", "next", "f0011", "--one" })
			t.assert(wPost.ok, `work next post-code f0011 failed: {say(wPost)}`)
			t.expect(has(say(wPost), "implement")).toBe(true)
		end
	)
end)
