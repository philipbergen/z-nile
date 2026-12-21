--!strict
-- f0714 AC6: done enforces all four approval modes, legacy omitted-approval boundary (F1), final-review Approval:
-- raise fold-in without deadlock (F5), explicit Lands: approved trigger on auto (F2), origin/main floor,
-- multi-issue collapse, malformed Approval: refusal, both requiring newest stage=post-code provenance row,
-- and prints concise approval-digest on 0-approval landing.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{TOP}/z-nile/.cache/f0714-ac6`

local DONE_TEST = [==[package done

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/finish"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/trackerfmt"
)

func seedApprovalFor(t *testing.T, r *deliverytest.Repo, issueDir, issueID string, postCodeRow bool) {
	t.Helper()
	docRaw, err := os.ReadFile(filepath.Join(r.Main, issueDir, issueID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	chkRaw, err := os.ReadFile(filepath.Join(r.Main, issueDir, "check.sh"))
	if err != nil {
		t.Fatal(err)
	}
	parts, err := query.BuildContract(string(docRaw), string(chkRaw), map[string]string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	hash := query.HashContract(parts)
	cell, err := query.EncodePartHashes(query.PartHashes(parts))
	if err != nil {
		t.Fatal(err)
	}
	r.Write(issueDir+"/approval.md", trackerfmt.ApprovalHeader+"2026-12-19T20:00:00Z\tPat\t"+hash+"\t"+cell+"\n")
	prov := "# Provenance: " + issueID + "\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-19 20:00 | approved | human:Pat | design=" + hash[:12] + " |\n"
	if postCodeRow {
		prov += "| 2026-12-19 21:00 | approved | human:Pat | " + trackerfmt.PostCodeApprovedDetail(hash) + " |\n"
	}
	r.Write(issueDir+"/provenance.md", prov)
}

func f0714Landable(t *testing.T, settings, docPatch string, opts deliverytest.Options, reviewBody string, seedApproval bool, postCodeRow bool) *deliverytest.Repo {
	t.Helper()
	r := deliverytest.New(t, opts)
	if settings != "" {
		r.Write("z-nile/settings.toml", settings)
	}
	if docPatch != "" {
		docPath := filepath.Join(r.Main, deliverytest.IssueDir, "c0001.md")
		raw, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		updated := strings.Replace(string(raw), "risk: normal\n", docPatch, 1)
		r.Write(deliverytest.IssueDir+"/c0001.md", updated)
	}
	if seedApproval {
		seedApprovalFor(t, r, deliverytest.IssueDir, "c0001", postCodeRow)
	}
	if settings != "" || docPatch != "" || seedApproval {
		r.Commit("f0714 setup")
		r.Git(r.Main, "push", "-q", "origin", "main")
	}
	r.StartLayer()
	var out, errBuf bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: r.Main, Environ: r.Env, Stdout: &out, Stderr: &errBuf}, []string{deliverytest.Issue}); code != 0 {
		t.Fatalf("finish: code=%d\n%s\n%s", code, out.String(), errBuf.String())
	}
	r.Write(deliverytest.RaftDir+"/final-review-001.md", reviewBody)
	r.Trace(r.Git(r.Main, "rev-parse", "HEAD"))
	r.Commit("R0001: final review and trace")
	r.Git(r.Main, "push", "-q", "origin", deliverytest.Layer)
	return r
}

func TestF0714DoneApprovalModesAndBoundary(t *testing.T) {
	off := "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n"
	review := "# Final review 001\n\nVerdict: approve\n"

	// 1. Clean auto raft with 0 approvals lands and prints concise approval-digest.
	rAuto := f0714Landable(t, off, "risk: easy\napproval: auto\n", deliverytest.Options{}, review, false, false)
	if code, out, errOut := doneOn(t, rAuto, nil, deliverytest.Raft); code != 0 || !strings.Contains(out, "approval-digest: R0001 landed with 0 approvals") {
		t.Fatalf("auto 0-approval expected digest, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 2. Explicit Lands: approved on auto still triggers pre-land wait.
	rLands := f0714Landable(t, off, "risk: easy\napproval: auto\n", deliverytest.Options{Lands: true}, review, false, false)
	if code, out, errOut := doneOn(t, rLands, nil, deliverytest.Raft); code == 0 {
		t.Fatalf("auto with Lands: approved must wait, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 3. Final-review Approval: post-code raise folds into effective mode: pauses when unapproved, LANDS once approved (no deadlock!).
	rRaise := f0714Landable(t, off, "risk: easy\napproval: auto\n", deliverytest.Options{}, "# Final review 001\n\nApproval: post-code\n\nVerdict: approve\n", false, false)
	if code, out, errOut := doneOn(t, rRaise, nil, deliverytest.Raft); code == 0 || !strings.Contains(errOut+out, "post-code") {
		t.Fatalf("Approval: post-code raise must wait until approved, got code=%d out=%q err=%q", code, out, errOut)
	}
	seedApprovalFor(t, rRaise, deliverytest.IssueDir, "c0001", false)
	rRaise.Commit("c0001: post-code approval after raise")
	rRaise.Git(rRaise.Main, "push", "-q", "origin", deliverytest.Layer)
	if code, out, errOut := doneOn(t, rRaise, nil, deliverytest.Raft); code != 0 {
		t.Fatalf("Approval: post-code raise must land once approved (no deadlock), got code=%d out=%q err=%q", code, out, errOut)
	}

	// 4. Malformed final-review Approval: line refuses done.
	rBadRaise := f0714Landable(t, off, "risk: easy\napproval: auto\n", deliverytest.Options{}, "# Final review 001\n\nApproval: bogus\n\nVerdict: approve\n", false, false)
	if code, out, errOut := doneOn(t, rBadRaise, nil, deliverytest.Raft); code == 0 {
		t.Fatalf("malformed Approval: line must refuse done, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 5. Legacy boundary (F1): omitted approval: + pre_code_approval=on + !Lands lands without approval.md.
	rLegacy := f0714Landable(t, "", "", deliverytest.Options{}, review, false, false)
	if code, out, errOut := doneOn(t, rLegacy, nil, deliverytest.Raft); code != 0 {
		t.Fatalf("legacy omitted approval with pre_code_approval=on and !Lands must land, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 6. Explicit pre-code + pre_code_approval=on + !Lands refuses when unapproved, lands 0-touch when approved.
	rPreUn := f0714Landable(t, "", "risk: normal\napproval: pre-code\n", deliverytest.Options{}, review, false, false)
	if code, out, errOut := doneOn(t, rPreUn, nil, deliverytest.Raft); code == 0 {
		t.Fatalf("explicit pre-code unapproved must refuse even with !Lands, got code=%d out=%q err=%q", code, out, errOut)
	}
	rPreOk := f0714Landable(t, "", "risk: normal\napproval: pre-code\n", deliverytest.Options{}, review, true, false)
	if code, out, errOut := doneOn(t, rPreOk, nil, deliverytest.Raft); code != 0 {
		t.Fatalf("explicit pre-code approved must land 0-touch, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 7. Layer-branch downgrade from pre-code on origin/main to auto on branch is blocked by origin/main floor.
	rFloor := f0714Landable(t, off, "risk: normal\napproval: pre-code\n", deliverytest.Options{}, review, false, false)
	rawFloor, _ := os.ReadFile(filepath.Join(rFloor.Main, deliverytest.IssueDir, "c0001.md"))
	rFloor.Write(deliverytest.IssueDir+"/c0001.md", strings.Replace(string(rawFloor), "approval: pre-code", "approval: auto", 1))
	rFloor.Commit("c0001: attempt downgrade on branch")
	rFloor.Git(rFloor.Main, "push", "-q", "origin", deliverytest.Layer)
	if code, out, errOut := doneOn(t, rFloor, nil, deliverytest.Raft); code == 0 {
		t.Fatalf("layer downgrade from pre-code to auto must be blocked by origin/main floor, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 8. post-code with 0 guesses refuses unapproved, lands once approved.
	rPostUn := f0714Landable(t, off, "risk: normal\napproval: post-code\n", deliverytest.Options{}, review, false, false)
	if code, out, errOut := doneOn(t, rPostUn, nil, deliverytest.Raft); code == 0 {
		t.Fatalf("post-code 0-guess unapproved must refuse, got code=%d out=%q err=%q", code, out, errOut)
	}
	rPostOk := f0714Landable(t, off, "risk: normal\napproval: post-code\n", deliverytest.Options{}, review, true, false)
	if code, out, errOut := doneOn(t, rPostOk, nil, deliverytest.Raft); code != 0 {
		t.Fatalf("post-code approved must land, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 9. both refuses with pre-code row only, lands once newest stage=post-code row exists.
	rBothNoPost := f0714Landable(t, off, "risk: normal\napproval: both\n", deliverytest.Options{}, review, true, false)
	if code, out, errOut := doneOn(t, rBothNoPost, nil, deliverytest.Raft); code == 0 || !strings.Contains(errOut+out, "post-code") {
		t.Fatalf("both without stage=post-code row must refuse, got code=%d out=%q err=%q", code, out, errOut)
	}
	rBothOk := f0714Landable(t, off, "risk: normal\napproval: both\n", deliverytest.Options{}, review, true, true)
	if code, out, errOut := doneOn(t, rBothOk, nil, deliverytest.Raft); code != 0 {
		t.Fatalf("both with stage=post-code row must land, got code=%d out=%q err=%q", code, out, errOut)
	}

	// 10. Multi-issue raft collapse in done: [auto, post-code] collapses to post-code and refuses unapproved.
	rCol := deliverytest.New(t, deliverytest.Options{})
	rCol.Write("z-nile/settings.toml", off)
	rCol.Write(deliverytest.RaftDir+"/R0001.md", "---\nid: R0001\nslug: sample-raft\ntitle: sample raft\nstatus: "+rCol.Claim+"\nissues: [c0001, c0002]\n---\n# R0001\n\n## Order & dependencies\n1. c0001\n2. c0002\n")
	rawC1, _ := os.ReadFile(filepath.Join(rCol.Main, deliverytest.IssueDir, "c0001.md"))
	rCol.Write(deliverytest.IssueDir+"/c0001.md", strings.Replace(string(rawC1), "risk: normal\n", "risk: easy\napproval: auto\n", 1))
	c2Dir := ".trackers/pickman/issues/active/c0002"
	rCol.Write(c2Dir+"/c0002.md", "---\nid: c0002\nslug: sample-two\ntype: chore\nrisk: normal\napproval: post-code\ndesign: ready\nstatus: "+rCol.Claim+"\nraft: R0001\ntitle: sample two\n---\n# c0002\n\n## Problem\n- Two.\n\n## Solution\n- Do two.\n\n## Acceptance criteria\n\n### Checked\n- AC1: c0002 ok\n")
	rCol.WriteExec(c2Dir+"/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	rCol.Commit("seed two-member raft [auto, post-code]")
	rCol.Git(rCol.Main, "push", "-q", "origin", "main")
	rCol.StartLayer()
	var fOut, fErr bytes.Buffer
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: rCol.Main, Environ: rCol.Env, Stdout: &fOut, Stderr: &fErr}, []string{"c0001"}); code != 0 {
		t.Fatalf("finish c0001: %d %s %s", code, fOut.String(), fErr.String())
	}
	rCol.Git(rCol.Main, "switch", "-q", "-c", "R0001/2/c0002")
	rCol.Git(rCol.Main, "commit", "-q", "--allow-empty", "-m", "tracker: start R0001 c0002")
	rCol.Write("work2.txt", "two\n")
	rCol.Commit("wip c0002")
	fOut.Reset()
	fErr.Reset()
	if code := finish.Run(context.Background(), guardutil.Env{RepoRoot: rCol.Main, Environ: rCol.Env, Stdout: &fOut, Stderr: &fErr}, []string{"c0002"}); code != 0 {
		t.Fatalf("finish c0002: %d %s %s", code, fOut.String(), fErr.String())
	}
	rCol.Write(deliverytest.RaftDir+"/final-review-001.md", review)
	rCol.Trace(rCol.Git(rCol.Main, "rev-parse", "HEAD"))
	rCol.Commit("R0001: final review and trace")
	rCol.Git(rCol.Main, "push", "-q", "origin", "R0001/1/c0001", "R0001/2/c0002")
	if code, out, errOut := doneOn(t, rCol, nil, deliverytest.Raft); code == 0 {
		t.Fatalf("collapsed [auto, post-code] raft without approval must refuse in done, got code=%d out=%q err=%q", code, out, errOut)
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

return t.spec("f0714 AC6: done approval enforcement, raises, and digest", function(it)
	it(
		"done enforces all four modes, legacy omitted-approval boundary, Approval review raise fold-in, explicit Lands trigger on auto, origin/main floor, both checkpoint, and prints zero-approval digest",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/cmd/done/f0714_done_test.go`, DONE_TEST)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0714",
				"-v",
				"./internal/cmd/done",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			t.assert(
				string.find(r.stdout, "--- PASS: TestF0714DoneApprovalModesAndBoundary ", 1, true) ~= nil,
				`TestF0714DoneApprovalModesAndBoundary did not pass:\n{r.stdout}`
			)
		end
	)
end)
