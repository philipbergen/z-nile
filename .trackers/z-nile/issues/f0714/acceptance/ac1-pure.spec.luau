--!strict
-- f0714 AC1: pure approval mode parsing, strict total order, risk/type defaults, legacy pre_code_approval fallback,
-- StrictestApproval raft collapse, EffectiveApprovalFloor, IsBuiltLayer, fenced ApprovalDowngradeProblem,
-- ApprovalRaisedBy, FormatZeroApprovalDigest, and query/approval.go re-exports.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BASE = `{TOP}/z-nile/.cache/f0714-ac1`

local PURE_TEST = [==[package trackerfmt

import (
	"strings"
	"testing"
)

func TestF0714ParseAndOrder(t *testing.T) {
	if got, err := ParseApprovalMode(""); err != nil || got != "" {
		t.Fatalf("empty mode = (%q, %v), want (\"\", nil)", got, err)
	}
	wantOrder := []string{"auto", "post-code", "pre-code", "both"}
	for i, m := range wantOrder {
		got, err := ParseApprovalMode(m)
		if err != nil || got != m {
			t.Fatalf("ParseApprovalMode(%q) = (%q, %v)", m, got, err)
		}
		if ApprovalRank(m) != i {
			t.Fatalf("ApprovalRank(%q) = %d, want %d", m, ApprovalRank(m), i)
		}
	}
	if _, err := ParseApprovalMode("manual"); err == nil || !strings.Contains(err.Error(), "auto, post-code, pre-code or both") {
		t.Fatalf("invalid mode err = %v", err)
	}
	if ApprovalRank("manual") != -1 {
		t.Fatalf("ApprovalRank(manual) = %d, want -1", ApprovalRank("manual"))
	}
}

func TestF0714DefaultsAndResolve(t *testing.T) {
	cases := []struct {
		risk, typ, want string
	}{
		{"easy", "feature", "auto"},
		{"easy", "chore", "auto"},
		{"normal", "chore", "auto"},
		{"normal", "defect", "auto"},
		{"normal", "feature", "post-code"},
		{"normal", "", "post-code"},
		{"risky", "chore", "pre-code"},
		{"risky", "feature", "pre-code"},
	}
	for _, c := range cases {
		if got := DefaultApprovalMode(c.risk, c.typ); got != c.want {
			t.Fatalf("DefaultApprovalMode(%q, %q) = %q, want %q", c.risk, c.typ, got, c.want)
		}
	}
	// Explicit wins regardless of preCodeOff.
	for _, off := range []bool{false, true} {
		if got, err := ResolveApprovalMode("auto", "risky", "feature", off); err != nil || got != "auto" {
			t.Fatalf("explicit auto (off=%v) = (%q, %v)", off, got, err)
		}
		if got, err := ResolveApprovalMode("both", "easy", "chore", off); err != nil || got != "both" {
			t.Fatalf("explicit both (off=%v) = (%q, %v)", off, got, err)
		}
		if _, err := ResolveApprovalMode("bogus", "easy", "chore", off); err == nil {
			t.Fatalf("expected invalid explicit ResolveApprovalMode error (off=%v)", off)
		}
	}
	// Legacy omitted fallback preserves f0465/c0609 when preCodeOff=false.
	if got, err := ResolveApprovalMode("", "normal", "chore", false); err != nil || got != "pre-code" {
		t.Fatalf("omitted normal chore with pre_code_approval=on = (%q, %v), want pre-code", got, err)
	}
	if got, err := ResolveApprovalMode("", "easy", "chore", false); err != nil || got != "auto" {
		t.Fatalf("omitted easy chore with pre_code_approval=on = (%q, %v), want auto", got, err)
	}
	// Modern omitted defaults when preCodeOff=true.
	if got, err := ResolveApprovalMode("", "normal", "chore", true); err != nil || got != "auto" {
		t.Fatalf("omitted normal chore with pre_code_approval=off = (%q, %v), want auto", got, err)
	}
	if got, err := ResolveApprovalMode("", "normal", "feature", true); err != nil || got != "post-code" {
		t.Fatalf("omitted normal feature with pre_code_approval=off = (%q, %v), want post-code", got, err)
	}
	if got, err := ResolveApprovalMode("", "risky", "chore", true); err != nil || got != "pre-code" {
		t.Fatalf("omitted risky chore with pre_code_approval=off = (%q, %v), want pre-code", got, err)
	}
}

func TestF0714CollapseFloorBuiltDowngradeAndRaises(t *testing.T) {
	if got := StrictestApproval(nil); got != "auto" {
		t.Fatalf("empty collapse = %q, want auto", got)
	}
	if got := StrictestApproval([]string{"auto", "post-code"}); got != "post-code" {
		t.Fatalf("auto+post-code = %q, want post-code", got)
	}
	if got := StrictestApproval([]string{"pre-code", "post-code"}); got != "pre-code" {
		t.Fatalf("pre-code+post-code = %q, want pre-code (NOT both)", got)
	}
	if got := StrictestApproval([]string{"pre-code", "both"}); got != "both" {
		t.Fatalf("pre-code+both = %q, want both", got)
	}
	if got := EffectiveApprovalFloor("pre-code", "auto"); got != "pre-code" {
		t.Fatalf("floor(pre-code, auto) = %q, want pre-code", got)
	}
	// Canonical IsBuiltLayer predicate.
	if IsBuiltLayer(true, 1) || IsBuiltLayer(false, 0) || !IsBuiltLayer(false, 1) {
		t.Fatalf("IsBuiltLayer mismatch: (true,1)=%v (false,0)=%v (false,1)=%v", IsBuiltLayer(true, 1), IsBuiltLayer(false, 0), IsBuiltLayer(false, 1))
	}
	// Downgrade guard rejects fenced Approval decision line.
	fenced := "```md\nApproval decision (user, 2026-12-19): fake example\n```\n"
	if p := ApprovalDowngradeProblem("f0010", "pre-code", "post-code", fenced); p == "" {
		t.Fatalf("expected downgrade refusal when Approval decision is inside code fence")
	}
	if p := ApprovalDowngradeProblem("f0010", "pre-code", "post-code", "no ruling here"); p == "" {
		t.Fatalf("expected downgrade refusal without Approval decision line")
	}
	if p := ApprovalDowngradeProblem("f0010", "pre-code", "post-code", "Approval decision (user, 2026-12-19): owner approved"); p != "" {
		t.Fatalf("expected downgrade allowed with unfenced Approval decision line, got %q", p)
	}
	if p := ApprovalDowngradeProblem("f0010", "post-code", "pre-code", ""); p != "" {
		t.Fatalf("expected upgrade allowed, got %q", p)
	}
	// Single-member Approval: raise (ignores fenced block, never lowers).
	single, prob := ApprovalRaisedBy([]string{"```\nApproval: both\n```\nApproval: post-code\n"}, map[string]string{"f0010": "auto"})
	if prob != "" || single["f0010"] != "post-code" {
		t.Fatalf("single raise = (%v, %q)", single, prob)
	}
	lower, prob := ApprovalRaisedBy([]string{"Approval: auto\n"}, map[string]string{"f0010": "pre-code"})
	if prob != "" || len(lower) != 0 {
		t.Fatalf("lower should be ignored, got (%v, %q)", lower, prob)
	}
	// Multi-member bare line rejected.
	if _, prob := ApprovalRaisedBy([]string{"Approval: pre-code\n"}, map[string]string{"f0010": "auto", "f0011": "auto"}); prob == "" {
		t.Fatalf("expected bare Approval: line refusal in multi-member raft")
	}
	// Multi-member unknown ticket rejected.
	if _, prob := ApprovalRaisedBy([]string{"Approval: f9999 pre-code\n"}, map[string]string{"f0010": "auto", "f0011": "auto"}); prob == "" {
		t.Fatalf("expected unknown ticket refusal in ApprovalRaisedBy")
	}
	// Multi-member targeted raise accepted.
	multi, prob := ApprovalRaisedBy([]string{"Approval: f0011 both\n"}, map[string]string{"f0010": "auto", "f0011": "post-code"})
	if prob != "" || multi["f0011"] != "both" || multi["f0010"] != "" {
		t.Fatalf("multi raise = (%v, %q)", multi, prob)
	}
	// Unknown mode rejected.
	if _, prob := ApprovalRaisedBy([]string{"Approval: bogus\n"}, map[string]string{"f0010": "auto"}); prob == "" {
		t.Fatalf("expected invalid Approval mode refusal")
	}
}

func TestF0714ZeroApprovalDigest(t *testing.T) {
	got := FormatZeroApprovalDigest(ZeroApprovalDigest{
		Raft:    "R0100",
		Mode:    "auto",
		Risk:    "easy",
		Verdict: "approve",
		Guesses: 0,
		Rework:  0,
		Members: []ZeroApprovalMember{
			{ID: "c0010", Title: "One", Type: "chore", Risk: "easy", Approval: "auto"},
			{ID: "c0011", Title: "Two", Type: "defect", Risk: "normal", Approval: "auto"},
		},
	})
	wantSub := []string{
		"approval-digest: R0100 landed with 0 approvals (mode=auto, members=c0010,c0011, risk=easy, guesses=0, rework=0, review=approve)",
		"- c0010: One [type=chore, risk=easy, approval=auto]",
		"- c0011: Two [type=defect, risk=normal, approval=auto]",
	}
	for _, s := range wantSub {
		if !strings.Contains(got, s) {
			t.Fatalf("digest missing %q:\n%s", s, got)
		}
	}
}
]==]

local QUERY_TEST = [==[package query

import "testing"

func TestF0714QueryApprovalReexports(t *testing.T) {
	if got, err := ParseApprovalMode("both"); err != nil || got != "both" {
		t.Fatalf("query.ParseApprovalMode = (%q, %v)", got, err)
	}
	if got := StrictestApproval([]string{"pre-code", "post-code"}); got != "pre-code" {
		t.Fatalf("query.StrictestApproval = %q, want pre-code", got)
	}
	if !IsBuiltLayer(false, 2) || IsBuiltLayer(true, 1) {
		t.Fatalf("query.IsBuiltLayer mismatch")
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

return t.spec("f0714 AC1: pure approval rules in trackerfmt and query", function(it)
	it(
		"trackerfmt and query pure approval parsing, strict order, defaults, collapse, floor, fenced downgrade, review raises, built predicate, and zero-approval digest",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/trackerfmt/f0714_approval_test.go`, PURE_TEST)
			fs.writeFile(`{BASE}/go/internal/cmd/query/f0714_approval_reexport_test.go`, QUERY_TEST)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0714",
				"-v",
				"./internal/trackerfmt",
				"./internal/cmd/query",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{
					"TestF0714ParseAndOrder",
					"TestF0714DefaultsAndResolve",
					"TestF0714CollapseFloorBuiltDowngradeAndRaises",
					"TestF0714ZeroApprovalDigest",
					"TestF0714QueryApprovalReexports",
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
