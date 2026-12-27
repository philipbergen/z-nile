package approvalrules

import (
	"slices"
	"strings"
	"testing"
)

func TestParseAndRenderRoundTrip(t *testing.T) {
	t.Parallel()
	raw := `version = 1

[[rule]]
id = "chore-easy-pipeline-pre-code"
status = "approved"
summary = "Easy chores in pipeline (pre-code)"
type = ["chore"]
risk = ["easy"]
tributary = ["pipeline"]
approval_mode = ["pre-code"]
max_size = 200
path_prefixes = ["z-nile/skills/"]
source = "history"
evidence_count = 6
evidence_ids = ["c0101", "c0102", "c0103", "c0104", "c0105", "c0106"]
approved_by = "human:philip"
approved_at = "2026-12-24T20:00:00Z"
`
	rf, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if rf.Version != 1 || len(rf.Rules) != 1 {
		t.Fatalf("unexpected parsed file: %+v", rf)
	}
	rendered, err := Render(rf)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	rf2, err := Parse(rendered)
	if err != nil {
		t.Fatalf("re-Parse failed: %v\n%s", err, rendered)
	}
	if rf2.Rules[0].ID != rf.Rules[0].ID || rf2.Rules[0].ApprovedBy != "human:philip" || rf2.Rules[0].MaxSize != 200 {
		t.Fatalf("round-trip mismatch: %+v vs %+v", rf2.Rules[0], rf.Rules[0])
	}
}

func TestParseRejectsInvalidSchemas(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		toml string
	}{
		{"wrong-version", "version = 2\n"},
		{"missing-version", "[[rule]]\nid = \"a\"\nstatus = \"proposed\"\ntype = [\"chore\"]\n"},
		{"unknown-top-key", "version = 1\nextra = true\n"},
		{"unknown-rule-key", "version = 1\n[[rule]]\nid = \"a\"\nstatus = \"proposed\"\ntype = [\"chore\"]\nbogus = 1\n"},
		{"duplicate-id", "version = 1\n[[rule]]\nid = \"dup\"\nstatus = \"proposed\"\ntype = [\"chore\"]\n[[rule]]\nid = \"dup\"\nstatus = \"proposed\"\ntype = [\"defect\"]\n"},
		{"bad-id", "version = 1\n[[rule]]\nid = \"Bad_ID\"\nstatus = \"proposed\"\ntype = [\"chore\"]\n"},
		{"risky-disallowed", "version = 1\n[[rule]]\nid = \"r\"\nstatus = \"proposed\"\nrisk = [\"risky\"]\n"},
		{"empty-predicates", "version = 1\n[[rule]]\nid = \"empty\"\nstatus = \"proposed\"\n"},
		{"empty-array", "version = 1\n[[rule]]\nid = \"ea\"\nstatus = \"proposed\"\ntype = []\n"},
		{"negative-max-size", "version = 1\n[[rule]]\nid = \"neg\"\nstatus = \"proposed\"\nmax_size = -1\n"},
		{"leading-slash-prefix", "version = 1\n[[rule]]\nid = \"ps\"\nstatus = \"proposed\"\npath_prefixes = [\"/z-nile/\"]\n"},
		{"dot-slash-prefix", "version = 1\n[[rule]]\nid = \"pds\"\nstatus = \"proposed\"\npath_prefixes = [\"./z-nile/skills/\"]\n"},
		{"dot-prefix", "version = 1\n[[rule]]\nid = \"pdot\"\nstatus = \"proposed\"\npath_prefixes = [\".\"]\n"},
		{"double-slash-prefix", "version = 1\n[[rule]]\nid = \"p2s\"\nstatus = \"proposed\"\npath_prefixes = [\"z-nile//skills/\"]\n"},
		{"dotdot-prefix", "version = 1\n[[rule]]\nid = \"pd\"\nstatus = \"proposed\"\npath_prefixes = [\"z-nile/../x\"]\n"},
		{"backslash-prefix", "version = 1\n[[rule]]\nid = \"pbs\"\nstatus = \"proposed\"\npath_prefixes = [\"z-nile\\\\skills\"]\n"},
		{"non-human-approved", "version = 1\n[[rule]]\nid = \"nh\"\nstatus = \"approved\"\ntype = [\"chore\"]\napproved_by = \"agent:bot\"\napproved_at = \"2026-12-24T20:00:00Z\"\n"},
		{"missing-approved-at", "version = 1\n[[rule]]\nid = \"ma\"\nstatus = \"approved\"\ntype = [\"chore\"]\napproved_by = \"human:alice\"\n"},
		{"non-human-rejected", "version = 1\n[[rule]]\nid = \"nr\"\nstatus = \"rejected\"\ntype = [\"chore\"]\ndecided_by = \"bot\"\ndecided_at = \"2026-12-24T20:00:00Z\"\n"},
		{"bad-evidence-id", "version = 1\n[[rule]]\nid = \"be\"\nstatus = \"proposed\"\ntype = [\"chore\"]\nevidence_ids = [\"R0001\"]\n"},
		{"carriage-return", "version = 1\r\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := Parse(tc.toml); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestClassifyRulesAndBoundaries(t *testing.T) {
	t.Parallel()
	rf := RulesFile{
		Version: 1,
		Rules: []Rule{
			{
				ID:           "proposed-ignored",
				Status:       StatusProposed,
				Types:        []string{"chore"},
				Risks:        []string{"easy"},
				Tributaries:  []string{"pipeline"},
				PathPrefixes: []string{"z-nile/skills"},
			},
			{
				ID:            "skills-easy",
				Status:        StatusApproved,
				Types:         []string{"chore"},
				Risks:         []string{"easy"},
				Tributaries:   []string{"unsorted"},
				ApprovalModes: []string{"pre-code"},
				MaxSize:       100,
				PathPrefixes:  []string{"z-nile/skills/"},
				ApprovedBy:    "human:owner",
				ApprovedAt:    "2026-12-24T20:00:00Z",
			},
		},
	}

	// Clean match (empty tributary normalizes to "unsorted", trailing slash segment boundary works).
	got := Classify(TicketMeta{
		ID:           "c0001",
		Type:         "chore",
		Risk:         "easy",
		Tributary:    "",
		ApprovalMode: "pre-code",
		Size:         100,
		TouchedPaths: []string{"z-nile/skills/zz-rules/SKILL.md", "z-nile/skills"},
	}, rf)
	if got.Tier != TierLowRisk || got.RuleID != "skills-easy" {
		t.Fatalf("expected low-risk skills-easy, got %+v", got)
	}

	// Segment-boundary mismatch: z-nile/skills must NOT match z-nile/skills-other.
	if c := Classify(TicketMeta{ID: "c0002", Type: "chore", Risk: "easy", ApprovalMode: "pre-code", Size: 10, TouchedPaths: []string{"z-nile/skills-other/a.md"}}, rf); c.Tier != TierHighRisk {
		t.Fatalf("segment boundary mismatch should be high-risk, got %+v", c)
	}

	// Traversal, absolute, and backslash paths must fail closed to high-risk.
	for _, badPath := range []string{
		"z-nile/skills/../go/internal/publish/guard.go",
		"z-nile/skills/../skills/a.md",
		"/z-nile/skills/a.md",
		"./z-nile/skills/../../x",
		`z-nile\skills\a.md`,
	} {
		if c := Classify(TicketMeta{ID: "c0002", Type: "chore", Risk: "easy", ApprovalMode: "pre-code", Size: 10, TouchedPaths: []string{badPath}}, rf); c.Tier != TierHighRisk {
			t.Fatalf("path %q should fail closed to high-risk, got %+v", badPath, c)
		}
	}

	// Mixed touched paths: ALL paths must match, not just one.
	if c := Classify(TicketMeta{ID: "c0003", Type: "chore", Risk: "easy", ApprovalMode: "pre-code", Size: 10, TouchedPaths: []string{"z-nile/skills/a.md", "z-nile/go/b.go"}}, rf); c.Tier != TierHighRisk {
		t.Fatalf("mixed touched paths should be high-risk, got %+v", c)
	}

	// Empty touched paths fails closed when rule has path_prefixes.
	if c := Classify(TicketMeta{ID: "c0004", Type: "chore", Risk: "easy", ApprovalMode: "pre-code", Size: 10}, rf); c.Tier != TierHighRisk {
		t.Fatalf("empty touched paths should fail closed, got %+v", c)
	}

	// Zero/missing size fails closed when rule has max_size > 0; size > max_size fails closed.
	for _, sz := range []int{0, 101} {
		if c := Classify(TicketMeta{ID: "c0005", Type: "chore", Risk: "easy", ApprovalMode: "pre-code", Size: sz, TouchedPaths: []string{"z-nile/skills/a.md"}}, rf); c.Tier != TierHighRisk {
			t.Fatalf("size=%d should fail closed, got %+v", sz, c)
		}
	}

	// Risky or empty risk never matches.
	for _, rk := range []string{"risky", ""} {
		if c := Classify(TicketMeta{ID: "c0006", Type: "chore", Risk: rk, ApprovalMode: "pre-code", Size: 10, TouchedPaths: []string{"z-nile/skills/a.md"}}, rf); c.Tier != TierHighRisk {
			t.Fatalf("risk=%q should never match, got %+v", rk, c)
		}
	}

	// Proposed rule is never active.
	if c := Classify(TicketMeta{ID: "c0007", Type: "chore", Risk: "easy", Tributary: "pipeline", TouchedPaths: []string{"z-nile/skills/a.md"}}, rf); c.Tier != TierHighRisk {
		t.Fatalf("proposed rule must not classify low-risk, got %+v", c)
	}
}

func TestNotabilityAndBuildDigest(t *testing.T) {
	t.Parallel()
	reasons := NotabilityOf(NotabilityInput{
		ApprovalState:   "bad",
		Guesses:         1,
		GuessesParseErr: true,
		RejectCount:     1,
		FailedCheck:     "failed check (dispatch failed)",
		StackHeld:       true,
		HasOpenToHuman:  true,
	})
	want := []string{"bad approval.md", "failed check", "open guess", "open to human", "reject in history", "stack hold"}
	if !slices.Equal(reasons, want) {
		t.Fatalf("reasons = %v, want %v", reasons, want)
	}

	// Approved guess does not trigger "open guess".
	if r := NotabilityOf(NotabilityInput{ApprovalState: "holds", Guesses: 2}); len(r) != 0 {
		t.Fatalf("expected holds+guesses to be clean, got %v", r)
	}
	if r := NotabilityOf(NotabilityInput{ApprovalState: "guesses", Guesses: 0}); !slices.Contains(r, "open guess") {
		t.Fatalf("expected ApprovalState=guesses to flag open guess, got %v", r)
	}

	rf := RulesFile{
		Version: 1,
		Rules: []Rule{{
			ID: "r1", Status: StatusApproved, Types: []string{"chore"}, Risks: []string{"easy"},
			ApprovedBy: "human:owner", ApprovedAt: "2026-12-24T20:00:00Z",
		}},
	}
	plan := BuildDigest([]DigestCandidate{
		{Meta: TicketMeta{ID: "c0020", Type: "chore", Risk: "easy"}, Title: "B"},
		{Meta: TicketMeta{ID: "c0010", Type: "chore", Risk: "easy"}, Title: "A"},
		{Meta: TicketMeta{ID: "c0030", Type: "chore", Risk: "easy"}, Title: "C", Notability: NotabilityInput{RejectCount: 1}},
		{Meta: TicketMeta{ID: "f0040", Type: "feature", Risk: "normal"}, Title: "D"},
	}, rf)
	if len(plan.Covered) != 2 || plan.Covered[0].ID != "c0010" || plan.Covered[1].ID != "c0020" {
		t.Fatalf("unexpected covered: %+v", plan.Covered)
	}
	if len(plan.Individual) != 2 {
		t.Fatalf("unexpected individual: %+v", plan.Individual)
	}
}

func TestRuleIDForBucketTruncationAndNoCollision(t *testing.T) {
	t.Parallel()
	id1 := RuleIDForBucket("chore", "easy", "very-long-tributary-name-part-one-alpha", "pre-code")
	id2 := RuleIDForBucket("chore", "easy", "very-long-tributary-name-part-one-beta", "pre-code")
	if !ValidRuleID(id1) || !ValidRuleID(id2) {
		t.Fatalf("truncated ids must be valid: %q %q", id1, id2)
	}
	if id1 == id2 {
		t.Fatalf("truncated ids collided: %q", id1)
	}
	if len(id1) > 40 || len(id2) > 40 {
		t.Fatalf("truncated ids exceed 40 chars: %d %d", len(id1), len(id2))
	}
	if got := RuleIDForBucket("chore", "easy", "", "pre-code"); got != "chore-easy-unsorted-pre-code" {
		t.Fatalf("empty tributary id = %q", got)
	}
}

func TestProposeHistoryOnly(t *testing.T) {
	t.Parallel()
	var history []HistoryTicket
	// Bucket 1: 5 distinct tickets with approvals, 0 rejects -> proposed.
	for i := 1; i <= 5; i++ {
		history = append(history, HistoryTicket{
			ID: "c001" + string(rune('0'+i)), Type: "chore", Risk: "easy", Tributary: "pipeline", ApprovalMode: "pre-code", HumanApprovals: 1,
		})
	}
	// Duplicate ticket ID in bucket 2 (4 distinct, 5 rows) -> NOT proposed.
	for i := 1; i <= 4; i++ {
		history = append(history, HistoryTicket{
			ID: "c002" + string(rune('0'+i)), Type: "chore", Risk: "normal", Tributary: "pipeline", ApprovalMode: "pre-code", HumanApprovals: 1,
		})
	}
	history = append(history, HistoryTicket{
		ID: "c0021", Type: "chore", Risk: "normal", Tributary: "pipeline", ApprovalMode: "pre-code", HumanApprovals: 1,
	})
	// Bucket 3: 5 approvals + 1 reject -> disqualified.
	for i := 1; i <= 5; i++ {
		rej := 0
		if i == 5 {
			rej = 1
		}
		history = append(history, HistoryTicket{
			ID: "d003" + string(rune('0'+i)), Type: "defect", Risk: "easy", Tributary: "pipeline", ApprovalMode: "pre-code", HumanApprovals: 1, HumanRejects: rej,
		})
	}
	// Bucket 4: 5 risky approvals -> never proposed.
	for i := 1; i <= 5; i++ {
		history = append(history, HistoryTicket{
			ID: "f004" + string(rune('0'+i)), Type: "feature", Risk: "risky", Tributary: "pipeline", ApprovalMode: "pre-code", HumanApprovals: 1,
		})
	}
	// Bucket 5: 5 approvals, but already rejected in existing rules -> never re-proposed.
	for i := 1; i <= 5; i++ {
		history = append(history, HistoryTicket{
			ID: "c005" + string(rune('0'+i)), Type: "chore", Risk: "easy", Tributary: "other", ApprovalMode: "pre-code", HumanApprovals: 1,
		})
	}
	// Bucket 6: 5 approvals with non-ASCII tributary -> skipped so every proposal passes ValidateRule.
	for i := 1; i <= 5; i++ {
		history = append(history, HistoryTicket{
			ID: "c006" + string(rune('0'+i)), Type: "chore", Risk: "easy", Tributary: "caf\u00e9", ApprovalMode: "pre-code", HumanApprovals: 1,
		})
	}
	existing := RulesFile{
		Version: 1,
		Rules: []Rule{{
			ID: "chore-easy-other-pre-code", Status: StatusRejected, Types: []string{"chore"}, Risks: []string{"easy"},
			Tributaries: []string{"other"}, ApprovalModes: []string{"pre-code"},
			DecidedBy: "human:owner", DecidedAt: "2026-12-24T20:00:00Z",
		}},
	}
	got := Propose(history, existing, ProposeConfig{})
	if len(got) != 1 || got[0].ID != "chore-easy-pipeline-pre-code" || got[0].EvidenceCount != 5 || got[0].Status != StatusProposed || got[0].Source != SourceHistory {
		t.Fatalf("unexpected proposals: %+v", got)
	}
	for _, p := range got {
		if err := ValidateRule(p); err != nil {
			t.Fatalf("proposed rule %s failed ValidateRule: %v", p.ID, err)
		}
	}
	if !strings.Contains(got[0].Summary, "pipeline") {
		t.Fatalf("expected summary to mention pipeline, got %q", got[0].Summary)
	}
}

func TestValidateSingleRuleDeltaEmptyEvidenceIDs(t *testing.T) {
	t.Parallel()
	raw := `version = 1

[[rule]]
id = "manual-empty"
status = "approved"
type = ["chore"]
risk = ["easy"]
source = "manual"
evidence_count = 0
evidence_ids = []
approved_by = "human:alice"
approved_at = "2026-12-24T20:00:00Z"
`
	oldRF, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if oldRF.Rules[0].EvidenceIDs != nil {
		t.Fatalf("expected empty evidence_ids normalized to nil, got %#v", oldRF.Rules[0].EvidenceIDs)
	}
	next := RulesFile{
		Version: 1,
		Rules: append(slices.Clone(oldRF.Rules), Rule{
			ID: "other-rule", Status: StatusApproved, Types: []string{"defect"}, Risks: []string{"easy"},
			ApprovedBy: "human:alice", ApprovedAt: "2026-12-24T21:00:00Z",
		}),
	}
	rendered, err := Render(next)
	if err != nil {
		t.Fatalf("Render failed: %v", err)
	}
	newRF, err := Parse(rendered)
	if err != nil {
		t.Fatalf("re-Parse failed: %v", err)
	}
	if err := ValidateSingleRuleDelta(oldRF, newRF, "other-rule", StatusApproved); err != nil {
		t.Fatalf("ValidateSingleRuleDelta failed on empty evidence_ids round-trip: %v", err)
	}
	// Non-nil empty slice passed directly must also compare equal.
	oldDirect := oldRF
	oldDirect.Rules = slices.Clone(oldRF.Rules)
	oldDirect.Rules[0].EvidenceIDs = []string{}
	if !RulesEqual(oldDirect.Rules[0], newRF.Rules[0]) {
		t.Fatal("RulesEqual must treat nil and empty slices as equal")
	}
	// Negative: modifying unrelated rule must fail.
	bad := newRF
	bad.Rules = slices.Clone(newRF.Rules)
	bad.Rules[0].Summary = "changed"
	if err := ValidateSingleRuleDelta(oldRF, bad, "other-rule", StatusApproved); err == nil {
		t.Fatal("expected error when unrelated rule changed")
	}
}
