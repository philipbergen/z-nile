--!strict
-- c0553 AC2: z-nile/go/internal/cmd/livefacts and internal/cmd/approve pass package unit tests
-- and unseamed black-box Go acceptance checks covering livefacts (Sections/CodeMap against
-- inside-code-cases.json, WaitingFromJSON v2 with {} empty-list JSON compat + approvalsAt/
-- approvalsScope + missing-themes refusal, PriorOf), approveplace, WaitingOf + DepGraphBands,
-- approverun, ApprovedPublishProblem, end-to-end single-ticket backlog publish preserving
-- existing origin/main provenance.md + scratch cleanup, and --apply ordering code before
-- design change rulings on a waiting ticket.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local APPROVE_ACCEPTANCE_GO = [==[
package approve_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	cmdapprove "znile/internal/cmd/approve"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
)

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\nstdout: %s\nstderr: %s", args, dir, err, string(out), stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func TestC0553ApprovePureModulesAndFixtures(t *testing.T) {
	// 1. approveplace.Choose: active issue only lives in its raft worktree; backlog prefers here > prep.
	activeMain := &cmdapprove.Copy{Ready: true, Active: true, Raft: "R0010", State: "none", Hash: "h1", HasHash: true}
	if _, errMsg := cmdapprove.Choose("c0001", activeMain, nil, false); errMsg == "" {
		t.Fatal("Choose must refuse active issue when its raft worktree is missing")
	}
	ch, errMsg := cmdapprove.Choose("c0001", activeMain, []cmdapprove.Seen{
		{Name: ".worktree/R0010", Path: "/wt/R0010", Raft: true, Copy: *activeMain},
	}, false)
	if errMsg != "" || ch == nil || ch.Path != "/wt/R0010" || !ch.Record {
		t.Fatalf("Choose active raft got ch=%+v err=%q", ch, errMsg)
	}
	waitingCopy := cmdapprove.Copy{Ready: true, State: "none", Hash: "h2", HasHash: true}
	ch, errMsg = cmdapprove.Choose("c0002", nil, []cmdapprove.Seen{
		{Name: ".worktree/prep-x", Path: "/wt/prep-x", Prep: true, Copy: waitingCopy},
		{Name: ".worktree/here", Path: "/wt/here", Here: true, Copy: waitingCopy},
	}, false)
	if errMsg != "" || ch == nil || ch.Path != "/wt/here" || !ch.Record {
		t.Fatalf("Choose priority expected here over prep, got ch=%+v err=%q", ch, errMsg)
	}

	// 2. WaitingOf and DepGraphBands.
	if v := cmdapprove.WaitingOf(cmdapprove.Fact{Stage: "designed", Approval: "none", Lands: true}); v.State != "waits" {
		t.Fatalf("WaitingOf designed none+lands = %+v, want waits", v)
	}
	if v := cmdapprove.WaitingOf(cmdapprove.Fact{Stage: "designed", Approval: "holds", ReworkOpen: true, Lands: true}); v.State != "working" {
		t.Fatalf("WaitingOf reworkOpen = %+v, want working", v)
	}
	if v := cmdapprove.WaitingOf(cmdapprove.Fact{Stage: "designed", Approval: "none", PreCode: true}); v.State != "waits" {
		t.Fatalf("WaitingOf designed none+preCode = %+v, want waits", v)
	}
	bands, cycles := cmdapprove.DepGraphBands([]cmdapprove.DepUnit{
		{ID: "A", WaitsOn: nil},
		{ID: "B", WaitsOn: []string{"A"}},
		{ID: "C", WaitsOn: []string{"B"}},
	})
	if len(cycles) != 0 || bands["A"] != 0 || bands["B"] != 1 || bands["C"] != 2 {
		t.Fatalf("DepGraphBands = %v cycles=%v", bands, cycles)
	}

	// 3. approverun TSV round-trip + RulingRefusal.
	queue := []cmdapprove.QueueRow{
		{ID: "c0010", Place: "origin/main", Hash: "abc123", State: "waits", Parts: "-", Why: "design waits"},
	}
	parsedQ, err := cmdapprove.ParseQueue(cmdapprove.RenderQueue(queue))
	if err != nil || len(parsedQ) != 1 || parsedQ[0].ID != "c0010" || parsedQ[0].Hash != "abc123" {
		t.Fatalf("Queue round-trip failed: rows=%+v err=%v", parsedQ, err)
	}
	if msg := cmdapprove.RulingRefusal(queue, nil, cmdapprove.Ruling{
		Ticket: "c9999", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-",
	}); msg == "" {
		t.Fatal("RulingRefusal must refuse ticket not in queue")
	}
	if msg := cmdapprove.RulingRefusal(queue, nil, cmdapprove.Ruling{
		Ticket: "c0010", Guess: "-", Action: "change", Stage: "design", Note: "-", Lesson: "-", Ask: "-", Into: "-",
	}); msg == "" {
		t.Fatal("RulingRefusal must refuse change ruling with empty note")
	}
	if msg := cmdapprove.RulingRefusal(queue, nil, cmdapprove.Ruling{
		Ticket: "c0010", Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-",
	}); msg != "" {
		t.Fatalf("RulingRefusal rejected valid approve ruling: %q", msg)
	}

	// 4. livefacts.Sections and livefacts.CodeMap exact parity against z-nile/tests/fixtures/inside-code-cases.json.
	fixturePath := os.Getenv("C0553_INSIDE_CODE_FIXTURE")
	if fixturePath == "" {
		t.Fatal("missing C0553_INSIDE_CODE_FIXTURE")
	}
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read inside-code-cases.json: %v", err)
	}
	var table struct {
		Template string `json:"template"`
		Cases    []struct {
			Name     string `json:"name"`
			Text     string `json:"text"`
			Comments int    `json:"comments"`
			Fenced   []struct {
				Heading string `json:"heading"`
				Lines   int    `json:"lines"`
			} `json:"fenced"`
			Keep []string `json:"keep"`
			Code []string `json:"code"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &table); err != nil || len(table.Cases) == 0 {
		t.Fatalf("unmarshal inside-code-cases.json: cases=%d err=%v", len(table.Cases), err)
	}
	templates := livefacts.TemplateComments([]string{"## Design\n" + table.Template + "\n"})
	for _, tc := range table.Cases {
		s := livefacts.Sections(tc.Text, templates)
		if s.Comments != tc.Comments {
			t.Errorf("%s: comments=%d want %d", tc.Name, s.Comments, tc.Comments)
		}
		if len(s.Fenced) != len(tc.Fenced) {
			t.Errorf("%s: fenced=%+v want %+v", tc.Name, s.Fenced, tc.Fenced)
		} else {
			for i, want := range tc.Fenced {
				if s.Fenced[i].Heading != want.Heading || s.Fenced[i].Lines != want.Lines {
					t.Errorf("%s: fenced[%d]=%+v want %+v", tc.Name, i, s.Fenced[i], want)
				}
			}
		}
		keeps := tc.Keep
		if keeps == nil {
			keeps = tc.Code
		}
		var joined strings.Builder
		for _, part := range s.Design {
			joined.WriteString(part.Text)
			joined.WriteByte('\n')
		}
		for _, want := range keeps {
			if !strings.Contains(joined.String(), want) {
				t.Errorf("%s: lost expected snippet %q in design %q", tc.Name, want, joined.String())
			}
		}
	}
	inFence, inIndented := livefacts.CodeMap([]string{"```", "inside", "```", "", "    indented"})
	if len(inFence) != 5 || !inFence[1] || !inIndented[4] {
		t.Fatalf("CodeMap sanity failed: fence=%v indent=%v", inFence, inIndented)
	}

	// 5. Luau {} empty-list JSON tolerance in livefacts.WaitingFromJSON (with At/Scope/Units) and PriorOf.
	wEmpty, err := livefacts.WaitingFromJSON([]byte(`{"version":2,"at":123,"scope":"R0002","themes":{}}`))
	if err != nil || wEmpty.At != 123 || wEmpty.Scope != "R0002" || len(wEmpty.Units) != 0 {
		t.Fatalf("WaitingFromJSON empty themes={}: got %+v err=%v", wEmpty, err)
	}
	wScoped, err := livefacts.WaitingFromJSON([]byte(`{"version":2,"at":123,"scope":"R0002","themes":[{"id":"z-nile:alpha","rafts":[{"id":"R0002","themes":{},"tickets":{}}]}]}`))
	if err != nil || wScoped.At != 123 || wScoped.Scope != "R0002" || !wScoped.Units["R0002"] {
		t.Fatalf("WaitingFromJSON scoped themes with {}: got %+v err=%v", wScoped, err)
	}
	if _, err := livefacts.WaitingFromJSON([]byte(`{"version":2,"at":123,"scope":""}`)); err == nil {
		t.Fatal("WaitingFromJSON must return error when themes is absent")
	}
	tmpDir := t.TempDir()
	luauUnits := filepath.Join(tmpDir, "units.json")
	if err := os.WriteFile(luauUnits, []byte(`{"version":1,"sig":"s1","pre":"p1","units":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if sig, pre, ok := livefacts.PriorOf(luauUnits); !ok || sig != "s1" || pre != "p1" {
		t.Fatalf("PriorOf must accept Luau {} empty units: sig=%q pre=%q ok=%v", sig, pre, ok)
	}

	// 6. ApprovedPublishProblem paired validation (F2 / provenance.luau:313-358).
	hash64 := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	oldProv := "# Provenance: c0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:alice | - |\n"
	goodNewProv := oldProv + "| 2026-12-07 10:00 | approved | human:alice | design=0123456789ab |\n"
	goodNewApp := "# approval\nwhen\twho\thash\tparts\n2026-12-07T10:00:00Z\talice\t" + hash64 + "\tdesign=" + hash64 + "\n"
	if err := cmdapprove.ApprovedPublishProblem(oldProv, true, goodNewProv, "c0010", "", false, goodNewApp); err != nil {
		t.Fatalf("ApprovedPublishProblem rejected valid first approval: %v", err)
	}
	// Replacing unparseable origin/main approval.md with 1 valid row is allowed (c0302).
	if err := cmdapprove.ApprovedPublishProblem(oldProv, true, goodNewProv, "c0010", "corrupt approval\n", true, goodNewApp); err != nil {
		t.Fatalf("ApprovedPublishProblem rejected replacement of unparseable approval.md: %v", err)
	}
	badActorProv := oldProv + "| 2026-12-07 10:00 | approved | human:bob | design=0123456789ab |\n"
	if err := cmdapprove.ApprovedPublishProblem(oldProv, true, badActorProv, "c0010", "", false, goodNewApp); err == nil {
		t.Fatal("ApprovedPublishProblem accepted mismatched actor")
	}
	badHashProv := oldProv + "| 2026-12-07 10:00 | approved | human:alice | design=ffffffffffff |\n"
	if err := cmdapprove.ApprovedPublishProblem(oldProv, true, badHashProv, "c0010", "", false, goodNewApp); err == nil {
		t.Fatal("ApprovedPublishProblem accepted mismatched design hash")
	}
	if err := cmdapprove.ApprovedPublishProblem(oldProv, true, goodNewProv, "c0010", "", false, ""); err == nil {
		t.Fatal("ApprovedPublishProblem accepted missing/empty sibling approval.md")
	}
	if err := cmdapprove.ApprovedPublishProblem(oldProv, true, goodNewProv, "R0010", "", false, goodNewApp); err == nil {
		t.Fatal("ApprovedPublishProblem accepted raft ID")
	}

	// 7. RefuseAgentFor + LiveDir.
	if msg := cmdapprove.RefuseAgentFor("approve", []string{"ZN_DISPATCH=1"}, func() bool { return true }); !strings.Contains(msg, "ZN_DISPATCH") {
		t.Fatalf("RefuseAgentFor ZN_DISPATCH=%q", msg)
	}
	if msg := cmdapprove.RefuseAgentFor("approve", []string{"ZN_APPROVE_SESSION=run1"}, func() bool { return true }); !strings.Contains(msg, "ZN_APPROVE_SESSION") {
		t.Fatalf("RefuseAgentFor ZN_APPROVE_SESSION=%q", msg)
	}
	if msg := cmdapprove.RefuseAgentFor("approve", []string{"CLAUDECODE=1"}, func() bool { return true }); msg == "" {
		t.Fatal("RefuseAgentFor must refuse CLAUDECODE")
	}
	if msg := cmdapprove.RefuseAgentFor("approve", nil, func() bool { return false }); msg == "" {
		t.Fatal("RefuseAgentFor must refuse non-TTY stdin")
	}
	if got := livefacts.LiveDir(tmpDir, []string{"ZN_LIVE=off"}); got != "" {
		t.Fatalf("LiveDir with ZN_LIVE=off = %q", got)
	}
}

func TestC0553ApproveEndToEndPublishAndApplyOrder(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	if phys, err := filepath.EvalSymlinks(base); err == nil {
		base = phys
	}
	bare := filepath.Join(base, "origin.git")
	mainDir := filepath.Join(base, "main")
	gitCmd(t, base, "init", "-q", "--bare", "-b", "main", bare)
	gitCmd(t, base, "init", "-q", "-b", "main", mainDir)
	gitCmd(t, mainDir, "config", "user.name", "alice")
	gitCmd(t, mainDir, "config", "user.email", "alice@example.invalid")
	gitCmd(t, mainDir, "remote", "add", "origin", bare)

	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mainDir, "z-nile", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainDir, "z-nile", "lib", "fence.sh"), []byte("pickman_guarded() { echo unguarded; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(mainDir, "z-nile", "projects.toml"),
		[]byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	seedIssue := func(id, slug string) string {
		dir := filepath.Join(mainDir, ".trackers/z-nile/issues", id)
		if err := os.MkdirAll(filepath.Join(dir, "acceptance"), 0o755); err != nil {
			t.Fatal(err)
		}
		doc := "---\nid: " + id + "\ntype: chore\ntitle: Ready " + id + "\nslug: " + slug + "\nraft: \ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: prepared\n---\n\n# " + id + "\n\n## Problem\nTest.\n\n## Solution\nTest.\n\n## Design\nTest.\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\n- acceptance/ok.spec.luau :: ok -> AC1\n\n## Open to the human\nnone\n"
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "check.sh"), []byte("#!/usr/bin/env bash\ncheck \"AC1: ok\" true\nfinish\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "acceptance/ok.spec.luau"), []byte("--!strict\nreturn {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		prov := "# Provenance: " + id + "\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-01 00:00 | confirmed | human:alice | - |\n"
		if err := os.WriteFile(filepath.Join(dir, "provenance.md"), []byte(prov), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	issueDir := seedIssue("c0002", "ready-item")
	_ = seedIssue("c0003", "apply-order-item")

	gitCmd(t, mainDir, "add", "-A")
	gitCmd(t, mainDir, "commit", "-qm", "seed")
	gitCmd(t, mainDir, "push", "-q", "-u", "origin", "main")

	// 1. approve --walk c0002 --queue writes approvals.json, themes.json, and units.json cleanly.
	liveDir := filepath.Join(base, "live")
	var out, errOut bytes.Buffer
	baseEnv := []string{"PATH=" + os.Getenv("PATH"), "ZN_LIVE_DIR=" + liveDir}
	env := guardutil.Env{
		RepoRoot:   mainDir,
		Environ:    baseEnv,
		Stdout:     &out,
		Stderr:     &errOut,
		StdinIsTTY: func() bool { return true },
	}
	if code := cmdapprove.Run(ctx, env, []string{"--walk", "c0002", "--queue"}); code != 0 {
		t.Fatalf("approve --walk c0002 --queue failed (%d): %s%s", code, out.String(), errOut.String())
	}
	for _, f := range []string{"approvals.json", "themes.json", "units.json"} {
		if _, err := os.Stat(filepath.Join(liveDir, f)); err != nil {
			t.Fatalf("approve --queue did not write %s: %v", f, err)
		}
	}

	// 2. End-to-end single-ticket backlog approval from main checkout uses scratch worktree,
	//    publishes via stateutil.PublishCommit preserving prior provenance.md row, and removes scratch.
	out.Reset()
	errOut.Reset()
	if code := cmdapprove.RunWithOptions(ctx, env, []string{"c0002"}, cmdapprove.Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
	}); code != 0 {
		t.Fatalf("backlog approve c0002 failed (%d): %s%s", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(filepath.Join(mainDir, ".worktree", ".approve-c0002")); !os.IsNotExist(err) {
		t.Fatalf("scratch worktree .worktree/.approve-c0002 was not removed after publish")
	}
	gitCmd(t, mainDir, "pull", "--quiet", "--ff-only")
	provText, err := os.ReadFile(filepath.Join(issueDir, "provenance.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(provText), "| confirmed | human:alice |") || !strings.Contains(string(provText), "| approved | human:alice |") {
		t.Fatalf("published provenance.md did not preserve prior row + append approved row:\n%s", string(provText))
	}

	// 3. --apply on waiting ticket c0003 (queued via real --walk c0003 --queue) orders code before design change rulings.
	out.Reset()
	errOut.Reset()
	if code := cmdapprove.Run(ctx, env, []string{"--walk", "c0003", "--queue"}); code != 0 {
		t.Fatalf("approve --walk c0003 --queue failed (%d): %s%s", code, out.String(), errOut.String())
	}
	m := regexp.MustCompile(`approval run ([0-9A-Za-z_-]+):`).FindStringSubmatch(out.String())
	if len(m) < 2 {
		t.Fatalf("could not parse runID from queue stdout:\n%s", out.String())
	}
	runID := m[1]
	if msg := cmdapprove.AddRuling(mainDir, runID, cmdapprove.Ruling{
		Ticket: "c0003", Guess: "G1", Action: "change", Stage: "design", Note: "fix design", Lesson: "-", Ask: "-", Into: "-",
	}); msg != "" {
		t.Fatalf("AddRuling design failed: %s", msg)
	}
	if msg := cmdapprove.AddRuling(mainDir, runID, cmdapprove.Ruling{
		Ticket: "c0003", Guess: "G2", Action: "change", Stage: "code", Note: "fix code", Lesson: "-", Ask: "-", Into: "-",
	}); msg != "" {
		t.Fatalf("AddRuling code failed: %s", msg)
	}
	var seenStages []string
	out.Reset()
	errOut.Reset()
	_ = cmdapprove.RunWithOptions(ctx, env, []string{"--apply", runID}, cmdapprove.Options{
		StdinIsTTY:   func() bool { return true },
		ReadTerminal: func() string { return "y" },
		RunRework: func(_ context.Context, _ guardutil.Env, args []string) int {
			for i, a := range args {
				if a == "--stage" && i+1 < len(args) {
					seenStages = append(seenStages, args[i+1])
				}
			}
			return 0
		},
	})
	if len(seenStages) < 2 || seenStages[0] != "code" || seenStages[1] != "design" {
		t.Fatalf("--apply did not order code change ruling before design change ruling: %v (stdout=%s stderr=%s)",
			seenStages, out.String(), errOut.String())
	}
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0553 AC2 Go approve and livefacts", function(it)
	it(
		"z-nile/go/internal/cmd/approve passes unit tests and black-box placement, waiting, approverun, approvalfacts v2, themefacts, single-ticket, and walkthrough checks",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			t.assert(fs.isDir(`{goDir}/internal/cmd/livefacts`), "missing z-nile/go/internal/cmd/livefacts")
			t.assert(fs.isDir(`{goDir}/internal/cmd/approve`), "missing z-nile/go/internal/cmd/approve")

			local base = freshDir(".cache/c0553-approve")
			local env = goEnv(base)

			-- Run package unit tests directly.
			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "./internal/cmd/livefacts", "./internal/cmd/approve" },
				{ cwd = goDir, env = env }
			)
			t.assert(unitRes.ok, `go test livefacts/approve failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			-- Run black-box Go acceptance tests on a scratch copy of z-nile/go.
			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)

			fs.writeFile(
				`{scratchGo}/internal/cmd/approve/c0553_approve_acceptance_test.go`,
				APPROVE_ACCEPTANCE_GO
			)
			env.C0553_INSIDE_CODE_FIXTURE = `{top}/z-nile/tests/fixtures/inside-code-cases.json`
			t.assert(fs.isFile(env.C0553_INSIDE_CODE_FIXTURE), "missing inside-code-cases.json fixture")

			local accRes = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"^TestC0553ApprovePureModulesAndFixtures$|^TestC0553ApproveEndToEndPublishAndApplyOrder$",
				"./internal/cmd/approve",
			}, { cwd = scratchGo, env = env })
			t.assert(
				accRes.ok
					and string.find(
						accRes.stdout,
						"--- PASS: TestC0553ApprovePureModulesAndFixtures",
						1,
						true
					) ~= nil
					and string.find(
							accRes.stdout,
							"--- PASS: TestC0553ApproveEndToEndPublishAndApplyOrder",
							1,
							true
						)
						~= nil,
				`Approve acceptance tests failed:\n{accRes.stdout}\n{accRes.stderr}`
			)
		end
	)
end)
