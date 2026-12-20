--!strict
-- f0714 AC5: approve handles both's post-code checkpoint (ApprovedPublishProblem backlog restriction +
-- provenance stage=post-code + 4-col approval.md + approve --check), raft checkpoint summary in
-- approve <R-id> --queue, RulingRefusalWithUnits cross-level conflict checks, applyRaftApprove batch commit +
-- stale-hash refusal + f0512 auto-land.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{TOP}/z-nile/.cache/f0714-ac5`
local ROOT = ".trackers/z-nile"
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK =
	'#!/usr/bin/env bash\nsource "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'

local TERMINAL: { [string]: string } = {
	ZN_DISPATCH = "",
	ZN_APPROVE_SESSION = "",
	ZN_APPROVE_RUN = "",
	ZN_HEADLESS = "",
	ZN_PUBLISH_BROKER = "",
	ZN_PUBLISH_TOKEN = "",
	CLAUDECODE = "",
	AI_AGENT = "",
	CURSOR_AGENT = "",
	GROK_SESSION_ID = "",
	CLAUDE_CODE_SESSION_ID = "",
	KIMI_SESSION_ID = "",
	KIMI_CODE_SESSION_ID = "",
	ANTIGRAVITY_AGENT = "",
	ANTIGRAVITY_CONVERSATION_ID = "",
}

local APPROVE_UNIT_TEST = [==[package approve

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/trackerfmt"
)

func TestF0714ApprovedPublishAndRulingRefusalWithUnits(t *testing.T) {
	hash := strings.Repeat("a", 64)
	parts := "design=" + strings.Repeat("1", 64)
	approval := trackerfmt.ApprovalHeader + "2026-12-19T20:00:00Z\tPat\t" + hash + "\t" + parts + "\n"
	provPost := "# Provenance: f0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-19 20:00 | approved | human:Pat | " + trackerfmt.PostCodeApprovedDetail(hash) + " |\n"
	// Backlog publish MUST reject stage=post-code provenance detail!
	if err := ApprovedPublishProblem("", false, provPost, "f0010", "", false, approval); err == nil {
		t.Fatalf("expected ApprovedPublishProblem to reject stage=post-code on backlog publish")
	}

	// Cross-level conflict refusal via RulingRefusalWithUnits.
	queue := []QueueRow{
		{ID: "f0010", Place: "origin/main", Hash: hash, State: "waits", Parts: parts, Why: "no approval"},
		{ID: "f0011", Place: "origin/main", Hash: hash, State: "waits", Parts: parts, Why: "no approval"},
	}
	units := map[string]string{"f0010": "R0010", "f0011": "R0010"}
	if msg := RulingRefusalWithUnits(queue, nil, Ruling{Ticket: "R0010", Guess: "-", Action: "change", Stage: "design", Note: "bad"}, units); msg == "" {
		t.Fatalf("expected raft change ruling refusal")
	}
	if msg := RulingRefusalWithUnits(queue, nil, Ruling{Ticket: "R0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}, units); msg != "" {
		t.Fatalf("expected valid raft approve ruling, got %q", msg)
	}
	existing := []Ruling{{Ticket: "R0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}}
	if msg := RulingRefusalWithUnits(queue, existing, Ruling{Ticket: "f0010", Guess: "-", Action: "change", Stage: "design", Note: "bad", Lesson: "-", Ask: "-", Into: "-"}, units); msg == "" {
		t.Fatalf("expected member ruling conflict refusal against existing raft approve ruling")
	}
	// Empty waiting member set rejected for raft approve.
	clearQueue := []QueueRow{{ID: "f0010", Place: "origin/main", Hash: hash, State: "clear", Parts: parts, Why: "nothing"}}
	if msg := RulingRefusalWithUnits(clearQueue, nil, Ruling{Ticket: "R0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}, units); msg == "" {
		t.Fatalf("expected raft approve refusal when zero members wait")
	}
}

func TestF0714BothCheckpointCheckAndLandFact(t *testing.T) {
	r := deliverytest.New(t, deliverytest.Options{})
	r.Write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	docPath := filepath.Join(r.Main, deliverytest.IssueDir, "c0001.md")
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	r.Write(deliverytest.IssueDir+"/c0001.md", strings.Replace(string(raw), "risk: normal\n", "risk: normal\napproval: both\n", 1))
	docRaw, _ := os.ReadFile(docPath)
	chkRaw, _ := os.ReadFile(filepath.Join(r.Main, deliverytest.IssueDir, "check.sh"))
	parts, err := query.BuildContract(string(docRaw), string(chkRaw), map[string]string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	hash := query.HashContract(parts)
	cell, err := query.EncodePartHashes(query.PartHashes(parts))
	if err != nil {
		t.Fatal(err)
	}
	r.Write(deliverytest.IssueDir+"/approval.md", trackerfmt.ApprovalHeader+"2026-12-19T20:00:00Z\tPat\t"+hash+"\t"+cell+"\n")
	provPre := "# Provenance: c0001\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-19 20:00 | approved | human:Pat | design=" + hash[:12] + " |\n"
	r.Write(deliverytest.IssueDir+"/provenance.md", provPre)
	r.Commit("seed both pre-code approval")
	r.Git(r.Main, "push", "-q", "origin", "main")
	r.StartLayer()

	// CollectLandFact must report AllApproved=false without stage=post-code provenance row.
	if fact := CollectLandFact(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, r.Main, deliverytest.Raft, false); fact.AllApproved {
		t.Fatalf("both without stage=post-code row must not satisfy CollectLandFact.AllApproved")
	}

	// approve --check on built both layer MUST fail with "awaiting post-code approval (both)".
	var out, errBuf bytes.Buffer
	code := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"c0001", "--check"}, Options{StdinIsTTY: func() bool { return true }})
	if code == 0 || !strings.Contains(out.String()+errBuf.String(), "awaiting post-code approval (both)") {
		t.Fatalf("approve --check both without post row = (%d, %q, %q), want awaiting post-code approval (both)", code, out.String(), errBuf.String())
	}

	// Run approve itself on the built both layer (NOT hand-writing provPost) and verify it appends 4-col approval.md + stage=post-code provenance.md.
	// Strip ZN_DISPATCH and PICKMAN_FENCE_SPECS from r.Env (not just os.Environ), ensure git identity & fence.sh exist, and push/fetch the layer branch.
	humanEnv := make([]string, 0, len(r.Env))
	for _, kv := range r.Env {
		if strings.HasPrefix(kv, "ZN_DISPATCH=") || strings.HasPrefix(kv, "PICKMAN_FENCE_SPECS=") || strings.HasPrefix(kv, "ZN_APPROVE_SESSION=") || strings.HasPrefix(kv, "CLAUDECODE=") || strings.HasPrefix(kv, "ANTIGRAVITY_AGENT=") {
			continue
		}
		humanEnv = append(humanEnv, kv)
	}
	r.Git(r.Main, "config", "user.name", "Pat")
	r.Git(r.Main, "config", "user.email", "pat@example.invalid")
	r.Write("z-nile/lib/fence.sh", "pickman_guarded() { echo unguarded; }\n")
	r.Commit("add fence.sh stub")
	r.Git(r.Main, "push", "-q", "origin", "HEAD:"+deliverytest.Layer)
	r.Git(r.Main, "fetch", "-q", "origin", deliverytest.Layer)
	out.Reset()
	errBuf.Reset()
	code = RunWithOptions(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: humanEnv, Stdout: &out, Stderr: &errBuf}, []string{"c0001"}, Options{StdinIsTTY: func() bool { return true }, ReadTerminal: func() string { return "y" }})
	if code != 0 {
		t.Fatalf("approve c0001 on built both layer failed (%d): %s %s", code, out.String(), errBuf.String())
	}
	r.Git(r.Main, "fetch", "-q", "origin", deliverytest.Layer)
	r.Git(r.Main, "merge", "--ff-only", "origin/"+deliverytest.Layer)
	provRaw, err := os.ReadFile(filepath.Join(r.Main, deliverytest.IssueDir, "provenance.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !trackerfmt.HasPostCodeApproval(string(provRaw), hash) {
		t.Fatalf("approve on built both layer did not record newest stage=post-code provenance row:\n%s", provRaw)
	}
	out.Reset()
	errBuf.Reset()
	code = RunWithOptions(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{"c0001", "--check"}, Options{StdinIsTTY: func() bool { return true }})
	if code != 0 {
		t.Fatalf("approve --check both with post row failed (%d): %s %s", code, out.String(), errBuf.String())
	}
	if fact := CollectLandFact(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env}, r.Main, deliverytest.Raft, false); !fact.AllApproved {
		t.Fatalf("both with stage=post-code row must satisfy CollectLandFact.AllApproved, got %+v", fact)
	}
	// Verify approval.md stayed strictly 4-column TSV.
	appRaw, _ := os.ReadFile(filepath.Join(r.Main, deliverytest.IssueDir, "approval.md"))
	if _, perr := trackerfmt.ParseApproval(string(appRaw)); perr != nil {
		t.Fatalf("approval.md violated 4-column TSV schema: %v", perr)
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

local function issueDoc(id: string, approval: string, raft: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: feature",
		`title: {id} title`,
		`slug: {id}-slug`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		"design: ready",
		"risk: normal",
		`approval: {approval}`,
		"size: 20",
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

local function raftDoc(rid: string, ids: { string }): string
	return table.concat({
		"---",
		`id: {rid}`,
		"type: feature",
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

return t.spec("f0714 AC5: approve raft collapse and both post-code checkpoint", function(it)
	it(
		"approve handles both post-code checkpoint, ApprovedPublishProblem, raft checkpoint summary, conflict refusal, batch apply, and f0512 auto-land",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/cmd/approve/f0714_ac5_test.go`, APPROVE_UNIT_TEST)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0714",
				"-v",
				"./internal/cmd/approve",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{
					"TestF0714ApprovedPublishAndRulingRefusalWithUnits",
					"TestF0714BothCheckpointCheckAndLandFact",
				}
			do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{r.stdout}`
				)
			end

			local seed: { [string]: string } = {
				[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
				["z-nile/settings.toml"] = '[tracker]\nmode = "in-repo"\n\n[gate]\npre_code_approval = "off"\n',
				[`{ROOT}/issues/f0010/f0010.md`] = issueDoc("f0010", "pre-code", "R0010"),
				[`{ROOT}/issues/f0010/check.sh`] = CHECK,
				[`{ROOT}/issues/f0011/f0011.md`] = issueDoc("f0011", "post-code", "R0010"),
				[`{ROOT}/issues/f0011/check.sh`] = CHECK,
				[`{ROOT}/rafts/R0010/R0010.md`] = raftDoc("R0010", { "f0010", "f0011" }),
				[`{ROOT}/rafts/R0010/check.sh`] = CHECK,
			}
			local fx = trackerfix.new("f0714-ac5-approve", seed)
			for _, id in { "f0010", "f0011" } do
				local p = `{fx.main}/{ROOT}/issues/{id}/approval.md`
				if fs.isFile(p) then
					fs.removeFile(p)
				end
			end
			fixture.git(fx.main, { "add", "-A" })
			fixture.git(fx.main, { "commit", "-qm", "drop seeded approvals" })
			fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })

			-- Queue R0010: prints collapsed raft checkpoint summary AND retains member rows f0010, f0011.
			local q = trackerfix.tr(fx, fx.main, { "approve", "R0010", "--queue" })
			t.assert(q.ok, `approve R0010 --queue failed: {say(q)}`)
			local qOut = say(q)
			t.expect(has(qOut, "raft checkpoint R0010: mode=pre-code, stage=pre-code")).toBe(true)
			t.expect(has(qOut, "f0010")).toBe(true)
			t.expect(has(qOut, "f0011")).toBe(true)

			local runID = string.match(qOut, "approval run ([^:%s]+)")
			t.assert(runID ~= nil and runID ~= "", `could not parse run id from:\n{qOut}`)

			-- Raft-level approve ruling accepted for R0010.
			local env = table.clone(TERMINAL)
			env.HOME = process.env.HOME or ""
			env.PATH = process.env.PATH or ""
			local rul = trackerfix.tr(
				fx,
				fx.main,
				{ "approve", "--ruling", runID :: string, "R0010", "approve" },
				env
			)
			t.assert(rul.ok, `approve --ruling R0010 approve failed: {say(rul)}`)
			t.expect(has(say(rul), "ruling written for R0010")).toBe(true)

			-- Conflicting member ruling rejected once R0010 approve is recorded.
			local conflict = trackerfix.tr(fx, fx.main, {
				"approve",
				"--ruling",
				runID :: string,
				"f0010",
				"change",
				"--stage",
				"design",
				"--note",
				"conflict",
			}, env)
			t.expect(conflict.ok).toBe(false)

			-- Apply raft-level approval in one confirmation and one batch commit via script PTY (keep stdin open with yes y).
			local applyRes = fixture.exec(fx.main, "sh", {
				"-c",
				`(printf "y\n"; sleep 2) | script -q /dev/null sh -c './zn approve --apply {runID :: string}; echo "zn-exit=$?"'`,
			}, { env = env })
			t.assert(applyRes.ok, `approve --apply {runID} failed: {say(applyRes)}`)
			t.expect(has(say(applyRes), "zn-exit=0")).toBe(true)
			local appliedTxt = fs.readFile(`{fx.main}/.cache/approve/{runID}/applied.tsv`)
			t.expect(has(appliedTxt, "R0010")).toBe(true)
			t.expect(has(appliedTxt, "recorded")).toBe(true)
			local f10App = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/f0010/approval.md` })
			local f11App = fixture.git(fx.main, { "show", `origin/main:{ROOT}/issues/f0011/approval.md` })
			t.expect(has(f10App, "# approval")).toBe(true)
			t.expect(has(f11App, "# approval")).toBe(true)

			-- Stale-hash refusal: mutate f0010 after queueing a second run, then verify raft --apply refuses.
			local q2 = trackerfix.tr(fx, fx.main, { "approve", "R0010", "--queue" })
			local runID2 = string.match(say(q2), "approval run ([^:%s]+)")
			if runID2 and runID2 ~= "" then
				trackerfix.tr(fx, fx.main, { "approve", "--ruling", runID2, "R0010", "approve" }, env)
				local mutated = string.gsub(
					fs.readFile(`{fx.main}/{ROOT}/issues/f0010/f0010.md`),
					"Problem%.",
					"Changed problem."
				)
				fs.writeFile(`{fx.main}/{ROOT}/issues/f0010/f0010.md`, mutated)
				fixture.git(fx.main, { "add", "-A" })
				fixture.git(fx.main, { "commit", "-qm", "mutate f0010 after queue" })
				fixture.git(fx.main, { "push", "-q", "origin", "HEAD:main" })
				local staleApply = fixture.exec(fx.main, "sh", {
					"-c",
					`(printf "y\n"; sleep 2) | script -q /dev/null sh -c './zn approve --apply {runID2}; echo "zn-exit=$?"'`,
				}, { env = env })
				t.expect(has(say(staleApply), "zn-exit=0")).toBe(false)
			end
		end
	)
end)
