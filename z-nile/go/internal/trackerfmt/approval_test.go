package trackerfmt

import (
	"strings"
	"testing"
)

func TestApprovalParseOrderAndDefaults(t *testing.T) {
	t.Parallel()
	if got, err := ParseApprovalMode(""); err != nil || got != "" {
		t.Fatalf("empty mode = (%q, %v)", got, err)
	}
	for i, m := range ApprovalModeOrder {
		if got, err := ParseApprovalMode(m); err != nil || got != m {
			t.Fatalf("ParseApprovalMode(%q) = (%q, %v)", m, got, err)
		}
		if ApprovalRank(m) != i {
			t.Fatalf("ApprovalRank(%q) = %d, want %d", m, ApprovalRank(m), i)
		}
	}
	if _, err := ParseApprovalMode("manual"); err == nil || !strings.Contains(err.Error(), "auto, post-code, pre-code or both") {
		t.Fatalf("invalid mode err = %v", err)
	}
	if got := DefaultApprovalMode("normal", "feature"); got != "post-code" {
		t.Fatalf("default normal feature = %q", got)
	}
	if got := DefaultApprovalMode("normal", "chore"); got != "auto" {
		t.Fatalf("default normal chore = %q", got)
	}
	if got := DefaultApprovalMode("normal", "defect"); got != "auto" {
		t.Fatalf("default normal defect = %q", got)
	}
	if got := StrictestApproval([]string{"pre-code", "post-code"}); got != "pre-code" {
		t.Fatalf("collapse pre-code+post-code = %q, want pre-code", got)
	}
	if got := EffectiveApprovalFloor("pre-code", "auto"); got != "pre-code" {
		t.Fatalf("floor(pre-code, auto) = %q, want pre-code", got)
	}
	if IsBuiltLayer(true, 1) || IsBuiltLayer(false, 0) || !IsBuiltLayer(false, 1) {
		t.Fatalf("IsBuiltLayer mismatch")
	}
}

func TestApprovalDowngradeAndRaises(t *testing.T) {
	t.Parallel()
	fenced := "```md\nApproval decision (user, 2026-12-19): fake\n```\n"
	if p := ApprovalDowngradeProblem("f0010", "pre-code", "auto", fenced); p == "" {
		t.Fatalf("fenced decision must not allow downgrade")
	}
	if p := ApprovalDowngradeProblem("f0010", "pre-code", "auto", "Approval decision (user, 2026-12-19): ok"); p != "" {
		t.Fatalf("unfenced decision failed: %q", p)
	}
	tildeFenced := "~~~\nApproval decision (user, 2026-12-19): fake\n~~~\n"
	if p := ApprovalDowngradeProblem("f0010", "pre-code", "auto", tildeFenced); p == "" {
		t.Fatalf("tilde-fenced decision must not allow downgrade")
	}
	raises, prob := ApprovalRaisedBy([]string{"```\nApproval: both\n```\nApproval: post-code\n"}, map[string]string{"f0010": "auto"})
	if prob != "" || raises["f0010"] != "post-code" {
		t.Fatalf("single raise = (%v, %q)", raises, prob)
	}
	if _, prob := ApprovalRaisedBy([]string{"Approval: pre-code\n"}, map[string]string{"f0010": "auto", "f0011": "auto"}); prob == "" {
		t.Fatalf("expected bare multi-member line refusal")
	}
	if _, prob := ApprovalRaisedBy([]string{"Approval: f9999 pre-code\n"}, map[string]string{"f0010": "auto", "f0011": "auto"}); prob == "" {
		t.Fatalf("expected unknown ticket refusal")
	}
	if _, prob := ApprovalRaisedBy([]string{"Approval: f0010 invalid\n"}, map[string]string{"f0010": "auto", "f0011": "auto"}); prob == "" {
		t.Fatalf("expected invalid mode refusal")
	}
	multi, prob := ApprovalRaisedBy([]string{"Approval: f0011 both\n"}, map[string]string{"f0010": "auto", "f0011": "pre-code"})
	if prob != "" || multi["f0011"] != "both" {
		t.Fatalf("multi raise = (%v, %q)", multi, prob)
	}
}

func TestHasPostCodeApprovalNewestRowWins(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a", 64)
	header := "# Provenance: f0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n"
	pre := "| 2026-12-19 20:00 | approved | human:Pat | design=" + hash[:12] + " |\n"
	post := "| 2026-12-19 21:00 | approved | human:Pat | " + PostCodeApprovedDetail(hash) + " |\n"
	agentPost := "| 2026-12-19 21:00 | approved | agent:opus effort high | " + PostCodeApprovedDetail(hash) + " |\n"
	if HasPostCodeApproval(header+pre, hash) {
		t.Fatalf("pre row alone must be false")
	}
	if !HasPostCodeApproval(header+pre+post, hash) {
		t.Fatalf("newest human post row must be true")
	}
	if HasPostCodeApproval(header+pre+post+pre, hash) {
		t.Fatalf("stale post row before pre row must be false")
	}
	if HasPostCodeApproval(header+pre+agentPost, hash) {
		t.Fatalf("agent post row must be false")
	}
	if HasPostCodeApproval("bad provenance", hash) {
		t.Fatalf("unparseable provenance must fail closed")
	}
}

func TestEvalApprovalWaitingChangedAndUnknownFailClosed(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"auto", "post-code", "pre-code", "both"} {
		v := EvalApprovalWaiting(ApprovalWaitInput{
			Stage:            "built",
			Mode:             mode,
			Approval:         "changed",
			Changed:          []string{"guesses"},
			PostCodeApproved: true,
		})
		if v.State != "waits" || v.Why != "changed: guesses" {
			t.Fatalf("mode %s with changed approval = %+v, want waits (changed: guesses)", mode, v)
		}
		vEmpty := EvalApprovalWaiting(ApprovalWaitInput{
			Stage:    "built",
			Mode:     mode,
			Approval: "changed",
		})
		if vEmpty.State != "waits" || vEmpty.Why != "changed: design" {
			t.Fatalf("mode %s with changed (empty parts) = %+v, want waits (changed: design)", mode, vEmpty)
		}
	}
	vUnknown := EvalApprovalWaiting(ApprovalWaitInput{
		Stage:    "built",
		Mode:     "auto",
		Approval: "unexpected",
	})
	if vUnknown.State != "waits" || !strings.Contains(vUnknown.Why, "unknown approval state") {
		t.Fatalf("unknown approval state = %+v, want waits", vUnknown)
	}
}
