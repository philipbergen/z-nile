--!strict
-- f0714 AC2: new issue --approval (published & PICKMAN_PUBLISH=0), idea preservation/recapture guard, audit validation
-- (incl. forbidding approval: on rafts), check-design (issue & raft, omitted-risk-to-auto downgrade refusal,
-- design-review Approval: raise refusal), status prepared, and stagegate.Prep/Raft.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{TOP}/z-nile/.cache/f0714-ac2`
local ROOT = ".trackers/z-nile"
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'

local IDEA_TEST = [==[package idea

import (
	"strings"
	"testing"
)

func TestF0714IdeaPreservesAndPromptsApproval(t *testing.T) {
	in := "---\nid: f0010\napproval: pre-code\nidea: unchallenged\n---\n\n# T\n\n## Problem\nold\n\n## Solution\nold\n"
	got := Apply(in, Draft{Problem: []string{"P one."}, Solution: []string{"S one."}}, nil)
	if !strings.Contains(got, "approval: pre-code") {
		t.Fatalf("idea.Apply dropped approval: frontmatter:\n%s", got)
	}
	prompt := ChallengePrompt("---\nid: f0010\nidea: unchallenged\n---\n\n# T\n")
	if !strings.Contains(prompt, "approval:") {
		t.Fatalf("idea.ChallengePrompt must mention approval: escalation:\n%s", prompt)
	}
}
]==]

local STAGEGATE_TEST = [==[package stagegate

import (
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/stateutil"
)

func TestF0714StagegatePrepAndRaftRatchet(t *testing.T) {
	repo := t.TempDir()
	sgGit(t, repo, "init", "-q", "-b", "main")
	sgWrite(t, repo, "z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	sgWrite(t, repo, "z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	baseDoc := "---\nid: f0010\ntype: feature\ntitle: One\nslug: one\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\nrisk: risky\napproval: pre-code\nsize: 20\ncreated: 2026-12-19\nidea: challenged\nstatus: new-a-b-c\n---\n\n# f0010: One\n\n## Problem\n- P.\n\n## Solution\n- S.\n\n## Design\n- D.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- check.sh :: AC1 -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n### Checked\n- AC1: ok\n\n## Open to the human\nnone\n"
	chk := "#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/f0010.md", baseDoc)
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/check.sh", chk)
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/idea-review-001.md", "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n")
	sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: R\nslug: r\nissues: [f0010]\ndesign: draft\ncreated: 2026-12-19\nstatus: new-a-b-c\n---\n\n# R0010\n\n## Theme\nT.\n\n## Whole-raft design\nW.\n\n## Order & dependencies\nf0010\n")
	sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/check.sh", chk)
	base := sgCommit(t, repo, "base")
	sgGit(t, repo, "update-ref", "refs/remotes/origin/main", base)

	// Prep downgrade without Approval decision must be refused.
	downDoc := strings.Replace(baseDoc, "approval: pre-code", "approval: auto", 1)
	downDoc = strings.Replace(downDoc, "design: draft", "design: ready", 1)
	downDoc = strings.Replace(downDoc, "status: new-a-b-c", "status: prepared-a-b-c", 1)
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/f0010.md", downDoc)
	mergedDown := sgCommit(t, repo, "prep downgrade")
	why, err := (Gate{Ctx: context.Background(), Dir: repo, ID: "f0010", Main: base, Merged: mergedDown}).Prep()
	if err != nil || !strings.Contains(why, "approval downgraded from pre-code to auto") {
		t.Fatalf("Gate.Prep downgrade = (%q, %v), want downgrade refusal", why, err)
	}

	// Prep with design-review Approval: both raise must be refused.
	sgGit(t, repo, "reset", "-q", "--hard", base)
	raiseDoc := strings.Replace(baseDoc, "design: draft", "design: ready", 1)
	raiseDoc = strings.Replace(raiseDoc, "status: new-a-b-c", "status: prepared-a-b-c", 1)
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/f0010.md", raiseDoc)
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/design-review-001.md", "# Design review 001\n\nApproval: both\n\nVerdict: approve\n")
	mergedRaise := sgCommit(t, repo, "prep raise")
	why, err = (Gate{Ctx: context.Background(), Dir: repo, ID: "f0010", Main: base, Merged: mergedRaise}).Prep()
	if err != nil || !strings.Contains(why, "both") {
		t.Fatalf("Gate.Prep design-review raise = (%q, %v), want both refusal", why, err)
	}

	// Raft coherence design-review Approval: f0010 both raise must be refused.
	// Prepare a valid base where f0010 is already design: ready / prepared-a-b-c and mergedRaft changes only raft: + grouped:.
	sgGit(t, repo, "reset", "-q", "--hard", base)
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/f0010.md", raiseDoc)
	raftBase := sgCommit(t, repo, "raft base with prepared f0010")
	sgGit(t, repo, "update-ref", "refs/remotes/origin/main", raftBase)
	gh := stateutil.RecordHash("f0010", map[string]string{
		"f0010.md":            raiseDoc,
		"check.sh":            chk,
		"idea-review-001.md":  "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n",
	})
	sgWrite(t, repo, ".trackers/z-nile/issues/f0010/f0010.md", strings.Replace(raiseDoc, "raft:", "raft: R0010", 1))
	sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: feature\ntitle: R\nslug: r\nissues: [f0010]\ngrouped: [f0010@"+gh+"]\ndesign: ready\ncreated: 2026-12-19\nstatus: prepared-a-b-c\n---\n\n# R0010\n\n## Theme\nT.\n\n## Whole-raft design\nW.\n\n## Order & dependencies\nf0010\n")
	sgWrite(t, repo, ".trackers/z-nile/rafts/R0010/design-review-001.md", "# Design review 001\n\nGrouped: [f0010@"+gh+"]\n\nApproval: f0010 both\n\nVerdict: approve\n")
	mergedRaft := sgCommit(t, repo, "raft raise")
	why, err = (Gate{Ctx: context.Background(), Dir: repo, ID: "R0010", Main: raftBase, Merged: mergedRaft}).Raft()
	if err != nil || !strings.Contains(why, "both") {
		t.Fatalf("Gate.Raft coherence raise = (%q, %v), want both refusal", why, err)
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

local function issueDoc(id: string, risk: string, approval: string, extra: string?): string
	local appLine = if approval ~= "" then `approval: {approval}\n` else ""
	return table.concat({
		"---",
		`id: {id}`,
		"type: feature",
		`title: {id} title`,
		`slug: {id}-slug`,
		"raft: ",
		"depends_on: []",
		"emergent: false",
		"design: ready",
		`risk: {risk}`,
		`{appLine}size: 20`,
		"created: 2026-12-19",
		"idea: challenged",
		"status: new-a-b-c",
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
		"",
		"## Steelman",
		"Simpler: direct check is simpler.",
		extra or "",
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

return t.spec("f0714 AC2: capture, idea, audit, check-design, status, and stagegate guards", function(it)
	it(
		"new issue --approval, idea recapture, audit, check-design, status prepared, and stagegate enforce valid modes, forbid approval on rafts, block downgrades, and refuse design-review Approval raises",
		function()
			-- Go unit checks for idea.Apply / ChallengePrompt and stagegate.Prep / Raft.
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/cmd/idea/f0714_idea_test.go`, IDEA_TEST)
			fs.writeFile(`{BASE}/go/internal/cmd/stagegate/f0714_stagegate_test.go`, STAGEGATE_TEST)
			local gr = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0714",
				"-v",
				"./internal/cmd/idea",
				"./internal/cmd/stagegate",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(gr.ok, `go test failed ({gr.code}):\n{gr.stdout}\n{gr.stderr}`)
			for _, name in
				{ "TestF0714IdeaPreservesAndPromptsApproval", "TestF0714StagegatePrepAndRaftRatchet" }
			do
				t.assert(
					string.find(gr.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{gr.stdout}`
				)
			end

			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["z-nile/settings.toml"] = '[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n',
				[`{ROOT}/issues/f0010/f0010.md`] = issueDoc("f0010", "normal", "pre-code"),
				[`{ROOT}/issues/f0010/check.sh`] = CHECK,
				[`{ROOT}/issues/f0010/idea-review-001.md`] = "# Idea review 001\n\n## Findings\nnone\n\n## Verdict\napprove\n",
				[`{ROOT}/issues/f0011/f0011.md`] = issueDoc("f0011", "normal", "bogus"),
				[`{ROOT}/issues/f0011/check.sh`] = CHECK,
				[`{ROOT}/issues/f0012/f0012.md`] = issueDoc("f0012", "risky", ""),
				[`{ROOT}/issues/f0012/check.sh`] = CHECK,
				[`{ROOT}/issues/f0012/design-review-001.md`] = "# Design review 001\n\nApproval: both\n\nVerdict: approve\n",
				[`{ROOT}/rafts/R0010/R0010.md`] = "---\nid: R0010\ntype: feature\ntitle: R\nslug: r\nissues: [f0010]\napproval: pre-code\ndesign: draft\ncreated: 2026-12-19\nstatus: new-a-b-c\n---\n\n# R0010\n",
				[`{ROOT}/rafts/R0010/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0010/design-review-001.md`] = "# Design review 001\n\nApproval: f0010 both\n\nVerdict: approve\n",
			}
			local fx = trackerfix.new("f0714-ac2-guards", seed)

			-- Invalid --approval refused.
			local badNew = trackerfix.tr(
				fx,
				fx.main,
				{ "new", "issue", "f", "bad-mode", "--project", "z-nile", "--approval", "manual" }
			)
			t.expect(badNew.ok).toBe(false)
			t.expect(has(say(badNew), "auto, post-code, pre-code or both")).toBe(true)

			-- Valid --approval written to frontmatter (published).
			local okNew = trackerfix.tr(
				fx,
				fx.main,
				{ "new", "issue", "f", "good-mode", "--project", "z-nile", "--approval", "post-code" }
			)
			t.assert(okNew.ok, `new issue --approval post-code failed: {say(okNew)}`)
			local created = (string.gsub(okNew.stdout, "%s+$", ""))
			t.expect(has(fs.readFile(`{fx.main}/{created}`), "approval: post-code")).toBe(true)

			-- Valid --approval written locally with PICKMAN_PUBLISH=0.
			local wtLocal = trackerfix.tr(fx, fx.main, { "worktree", "local-new" })
			t.assert(wtLocal.ok, `worktree local-new failed: {say(wtLocal)}`)
			local wtLocalDir = (string.gsub(wtLocal.stdout, "%s+$", ""))
			local okLocal = trackerfix.tr(
				fx,
				wtLocalDir,
				{ "new", "issue", "f", "local-mode", "--project", "z-nile", "--approval", "both" },
				{ PICKMAN_PUBLISH = "0" }
			)
			t.assert(okLocal.ok, `PICKMAN_PUBLISH=0 new issue --approval failed: {say(okLocal)}`)
			local localPath = (string.gsub(okLocal.stdout, "%s+$", ""))
			t.expect(has(fs.readFile(`{wtLocalDir}/{localPath}`), "approval: both")).toBe(true)

			-- Audit catches invalid issue approval and raft approval:.
			local aud = trackerfix.tr(fx, fx.main, { "audit" })
			t.expect(aud.ok).toBe(false)
			local audOut = say(aud)
			t.expect(has(audOut, "f0011.md")).toBe(true)
			t.expect(has(audOut, "R0010.md: a raft's approval is its members' strictest")).toBe(true)

			-- check-design refuses downgrade from origin/main without owner Approval decision line.
			local wtRes = trackerfix.tr(fx, fx.main, { "worktree", "prep-f0010" })
			t.assert(wtRes.ok, `worktree prep-f0010 failed: {say(wtRes)}`)
			local wt = (string.gsub(wtRes.stdout, "%s+$", ""))
			local claimRes = trackerfix.tr(fx, wt, { "status", "f0010", "preparing" })
			t.assert(claimRes.ok, `status f0010 preparing failed: {say(claimRes)}`)
			fs.writeFile(`{wt}/{ROOT}/issues/f0010/f0010.md`, issueDoc("f0010", "normal", "auto"))
			local cdBad = trackerfix.tr(fx, wt, { "check-design", "f0010" })
			t.expect(cdBad.ok).toBe(false)
			t.expect(has(say(cdBad), "approval downgraded from pre-code to auto")).toBe(true)

			-- status prepared refuses the same downgrade (now claimed preparing, isolating downgrade rule).
			local stBad = trackerfix.tr(fx, wt, { "status", "f0010", "prepared" })
			t.expect(stBad.ok).toBe(false)
			t.expect(has(say(stBad), "approval downgraded from pre-code to auto")).toBe(true)

			-- Omitted-risk: risky -> approval: auto downgrade refused (resolved OriginApproval floor).
			fs.writeFile(`{wt}/{ROOT}/issues/f0012/f0012.md`, issueDoc("f0012", "risky", "auto"))
			local cdOmitted = trackerfix.tr(fx, wt, { "check-design", "f0012" })
			t.expect(cdOmitted.ok).toBe(false)
			t.expect(has(say(cdOmitted), "approval downgraded from pre-code to auto")).toBe(true)

			-- design-review Approval: both raise blocks check-design on issue and raft until frontmatter is raised.
			fs.writeFile(`{wt}/{ROOT}/issues/f0012/f0012.md`, issueDoc("f0012", "risky", "pre-code"))
			local cdRaise = trackerfix.tr(fx, wt, { "check-design", "f0012" })
			t.expect(cdRaise.ok).toBe(false)
			t.expect(has(say(cdRaise), "both")).toBe(true)

			-- idea recapture refuses invalid approval: before calling any CLI.
			local ideaBad = trackerfix.tr(fx, fx.main, { "idea", "f0011", "--text", "recapture" })
			t.expect(ideaBad.ok).toBe(false)
			t.expect(has(say(ideaBad), "auto, post-code, pre-code or both")).toBe(true)

			-- Restore f0010 to approval: pre-code so check-design R0010 isolates the raft review raise.
			fs.writeFile(`{wt}/{ROOT}/issues/f0010/f0010.md`, issueDoc("f0010", "normal", "pre-code"))
			local cdRaftRaise = trackerfix.tr(fx, wt, { "check-design", "R0010" })
			t.expect(cdRaftRaise.ok).toBe(false)
			t.expect(has(say(cdRaftRaise), "both")).toBe(true)

			-- With owner Approval decision line, check-design accepts the explicit downgrade.
			fs.writeFile(
				`{wt}/{ROOT}/issues/f0010/f0010.md`,
				issueDoc(
					"f0010",
					"normal",
					"auto",
					"\nApproval decision (user, 2026-12-19): owner approved\n"
				)
			)
			local cdOk = trackerfix.tr(fx, wt, { "check-design", "f0010" })
			t.assert(cdOk.ok, `check-design with Approval decision failed: {say(cdOk)}`)
		end
	)
end)
