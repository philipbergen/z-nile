--!strict
-- f0714 AC3: EvalApprovalWaiting (fail-closed on unknown mode), newest-row HasPostCodeApproval in trackerfmt,
-- approve.WaitingOf (legacy and mode-aware), and trackerindex reading provenance.md + finalizeGraphAndAudit
-- collapsed UnitMode + WorktreeApprovals ProvenanceText/Built parity + encodeApprovalsView JSON.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{TOP}/z-nile/.cache/f0714-ac3`

local WAITING_TEST = [==[package trackerfmt

import (
	"testing"
)

func TestF0714EvalApprovalWaitingAndNewestPostRow(t *testing.T) {
	rw := 2
	cases := []struct {
		name string
		in   ApprovalWaitInput
		want string
		sub  string
	}{
		{"draft always working", ApprovalWaitInput{Stage: "draft", Mode: "both", Approval: "none"}, "working", "not ready"},
		{"rework open working", ApprovalWaitInput{Stage: "built", Mode: "auto", ReworkOpen: true}, "working", "rework is open"},
		{"bad approval waits", ApprovalWaitInput{Stage: "built", Mode: "auto", Approval: "bad"}, "waits", "does not parse"},
		{"rework since waits", ApprovalWaitInput{Stage: "built", Mode: "auto", Approval: "holds", ReworkSince: &rw}, "waits", "W2"},
		{"drift waits", ApprovalWaitInput{Stage: "built", Mode: "pre-code", Approval: "stale", Changed: []string{"design"}}, "waits", "changed: design"},
		{"auto clear 0 triggers", ApprovalWaitInput{Stage: "built", Mode: "auto", Approval: "none"}, "clear", "nothing"},
		{"auto waits on guess", ApprovalWaitInput{Stage: "built", Mode: "auto", Approval: "none", Guesses: 1}, "waits", "1 guesses"},
		{"auto waits on Lands", ApprovalWaitInput{Stage: "built", Mode: "auto", Approval: "none", Lands: true}, "waits", "0 guesses"},
		{"post-code clear before build", ApprovalWaitInput{Stage: "designed", Mode: "post-code", Approval: "none"}, "clear", "nothing"},
		{"post-code waits built 0 guesses", ApprovalWaitInput{Stage: "built", Mode: "post-code", Approval: "none"}, "waits", "awaiting post-code approval"},
		{"post-code clear built approved", ApprovalWaitInput{Stage: "built", Mode: "post-code", Approval: "holds"}, "clear", "nothing"},
		{"pre-code waits designed", ApprovalWaitInput{Stage: "designed", Mode: "pre-code", Approval: "none"}, "waits", "no approval"},
		{"pre-code clear built holds", ApprovalWaitInput{Stage: "built", Mode: "pre-code", Approval: "holds"}, "clear", "nothing"},
		{"both waits designed", ApprovalWaitInput{Stage: "designed", Mode: "both", Approval: "none"}, "waits", "no approval"},
		{"both clear designed approved", ApprovalWaitInput{Stage: "designed", Mode: "both", Approval: "holds"}, "clear", "nothing"},
		{"both waits built without post row", ApprovalWaitInput{Stage: "built", Mode: "both", Approval: "holds", PostCodeApproved: false}, "waits", "awaiting post-code approval (both)"},
		{"both clear built with post row", ApprovalWaitInput{Stage: "built", Mode: "both", Approval: "holds", PostCodeApproved: true}, "clear", "nothing"},
		{"unknown mode fails closed", ApprovalWaitInput{Stage: "built", Mode: "bogus", Approval: "holds"}, "waits", "unknown approval mode"},
		{"empty mode fails closed", ApprovalWaitInput{Stage: "built", Mode: "", Approval: "holds"}, "waits", "unknown approval mode"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := EvalApprovalWaiting(c.in)
			if got.State != c.want {
				t.Fatalf("got %+v, want state %q", got, c.want)
			}
			if c.sub != "" && !contains(got.Why, c.sub) {
				t.Fatalf("got why %q, want substring %q", got.Why, c.sub)
			}
		})
	}

	// Newest approved row wins: a stale post-code row followed by a pre-code re-approval MUST return false.
	hash := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	pre := "| 2026-12-19 20:00 | approved | human:Pat | design=0123456789ab |\n"
	post := "| 2026-12-19 21:00 | approved | human:Pat | " + PostCodeApprovedDetail(hash) + " |\n"
	header := "# Provenance: f0714\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	if HasPostCodeApproval(header+pre, hash) {
		t.Fatalf("pre-code row alone must return false")
	}
	if !HasPostCodeApproval(header+pre+post, hash) {
		t.Fatalf("newest human post-code row must return true")
	}
	if HasPostCodeApproval(header+pre+post+pre, hash) {
		t.Fatalf("stale post-code row followed by pre-code re-approval must return false")
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
]==]

local APPROVE_WAIT_TEST = [==[package approve

import "testing"

func TestF0714ApproveWaitingOfModes(t *testing.T) {
	if got := WaitingOf(Fact{Stage: "built", Mode: "both", Approval: "holds", PostCodeApproved: false}); got.State != "waits" {
		t.Fatalf("both built without post-code row = %+v, want waits", got)
	}
	if got := WaitingOf(Fact{Stage: "built", Mode: "both", Approval: "holds", PostCodeApproved: true}); got.State != "clear" {
		t.Fatalf("both built with post-code row = %+v, want clear", got)
	}
	if got := WaitingOf(Fact{Stage: "built", Mode: "post-code", Approval: "none"}); got.State != "waits" {
		t.Fatalf("post-code built 0 guesses = %+v, want waits", got)
	}
	// Legacy empty Mode keeps existing behavior.
	if got := WaitingOf(Fact{Stage: "built", Approval: "none", PreCode: true}); got.State != "waits" {
		t.Fatalf("legacy PreCode = %+v, want waits", got)
	}
}
]==]

local INDEX_TEST = [==[package trackerindex

import (
	"strings"
	"testing"

	"znile/internal/trackerfmt"
)

func TestF0714TrackerIndexProvenanceAndWaiting(t *testing.T) {
	if !shouldReadItemFile("active", "f0010", "provenance.md") {
		t.Fatalf("shouldReadItemFile must include provenance.md")
	}
	hash := strings.Repeat("a", 64)
	provPre := "# Provenance: f0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-12-19 20:00 | approved | human:Pat | design=" + hash[:12] + " |\n"
	provPost := provPre + "| 2026-12-19 21:00 | approved | human:Pat | " + trackerfmt.PostCodeApprovedDetail(hash) + " |\n"

	// Real finalizeGraphAndAudit collapses [auto, both] -> both across raft members and sets ApprovalWhy.
	snap := &Snapshot{
		PreCodeApprovalOff: true,
		Items: map[string]*IndexedItem{
			"R0010": {ID: "R0010", Kind: "raft", Where: "active", Root: ".trackers/z-nile", Issues: []string{"f0010", "f0011"}},
			"f0010": {
				ID: "f0010", Kind: "issue", Where: "active", Root: ".trackers/z-nile", Project: "z-nile", Raft: "R0010",
				DocExists: true, Design: "ready", Risk: "easy", ApprovalMode: "auto", ApprovalState: "holds", Built: true,
				ProvenanceText: provPre, HasPostCodeApproval: false,
			},
			"f0011": {
				ID: "f0011", Kind: "issue", Where: "active", Root: ".trackers/z-nile", Project: "z-nile", Raft: "R0010",
				DocExists: true, Design: "ready", Risk: "normal", ApprovalMode: "both", ApprovalState: "holds", Built: true,
				ProvenanceText: provPre, HasPostCodeApproval: false,
			},
		},
	}
	finalizeGraphAndAudit(snap)
	if snap.Items["f0010"].UnitMode != "both" || snap.Items["f0011"].UnitMode != "both" {
		t.Fatalf("finalizeGraphAndAudit failed to collapse UnitMode to both: f0010=%q f0011=%q", snap.Items["f0010"].UnitMode, snap.Items["f0011"].UnitMode)
	}
	if !strings.Contains(snap.Items["f0010"].ApprovalWhy, "post-code") {
		t.Fatalf("expected f0010 ApprovalWhy under collapsed both to wait for post-code, got %q", snap.Items["f0010"].ApprovalWhy)
	}
	body, _ := encodeApprovalsView(snap)
	if !strings.Contains(string(body), "f0010") || !strings.Contains(string(body), "post-code") {
		t.Fatalf("encodeApprovalsView missing collapsed waiting state:\n%s", body)
	}

	// Once provenance.md carries newest stage=post-code row, waitingReason clears.
	item := snap.Items["f0010"]
	item.ProvenanceText = provPost
	item.HasPostCodeApproval = trackerfmt.HasPostCodeApproval(provPost, hash)
	if waits, _ := waitingReason(item, true, false); waits {
		t.Fatalf("trackerindex waitingReason must clear for both built with post-code approval")
	}
	// origin/main floor prevents branch downgrade below pre-code in EffectiveApprovalFloor.
	if floor := trackerfmt.EffectiveApprovalFloor("pre-code", "auto"); floor != "pre-code" {
		t.Fatalf("origin/main floor = %q, want pre-code", floor)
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

return t.spec("f0714 AC3: EvalApprovalWaiting, approve.WaitingOf, and trackerindex", function(it)
	it(
		"EvalApprovalWaiting, newest-row HasPostCodeApproval, approve.WaitingOf, and trackerindex honor all four modes, fail-closed unknown mode, triggers, collapsed unitMode, and provenance.md stage=post-code",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/trackerfmt/f0714_waiting_test.go`, WAITING_TEST)
			fs.writeFile(`{BASE}/go/internal/cmd/approve/f0714_waiting_test.go`, APPROVE_WAIT_TEST)
			fs.writeFile(`{BASE}/go/internal/trackerindex/f0714_waiting_test.go`, INDEX_TEST)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0714",
				"-v",
				"./internal/trackerfmt",
				"./internal/cmd/approve",
				"./internal/trackerindex",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{
					"TestF0714EvalApprovalWaitingAndNewestPostRow",
					"TestF0714ApproveWaitingOfModes",
					"TestF0714TrackerIndexProvenanceAndWaiting",
				}
			do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{r.stdout}`
				)
			end
		end
	)
end)
