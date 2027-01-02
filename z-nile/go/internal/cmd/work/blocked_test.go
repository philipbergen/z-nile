package work

import (
	"strings"
	"testing"
)

func TestReviewFixesWorkBlockedPrecedenceOverBlockAndRework(t *testing.T) {
	t.Parallel()
	readyBlock := "R0010 is blocked: ./zn resolve R0010 <decision> first"
	r := RaftFact{
		ID:      "R0010",
		Where:   "backlog",
		Status:  "blocked",
		Blocked: "design-gap",
		Issues:  []string{"c0010"},
		Block:   &readyBlock,
	}
	issue := IssueFact{
		ID:         "c0010",
		Raft:       "R0010",
		Status:     "blocked",
		ReworkOpen: &ReworkOpen{Summary: "design rework"},
	}
	in := &Input{Rafts: []RaftFact{r}, Issues: []IssueFact{issue}}

	// oneReason must report the blocked reason even when r.Block is populated and a member has ReworkOpen.
	why := oneReason(r, in.Issues, in)
	if !strings.Contains(why, "is blocked (design-gap): a human resolves it with ./zn resolve") {
		t.Errorf("oneReason = %q, want blocked reason", why)
	}

	// raftReworkMember must skip blocked rafts and blocked members.
	if m := raftReworkMember(r, in.Issues); m != nil {
		t.Errorf("raftReworkMember on blocked raft = %v, want nil", m)
	}

	// issuePick must skip blocked standalone issues even with ReworkOpen.
	solo := IssueFact{ID: "c0020", Status: "blocked", ReworkOpen: &ReworkOpen{Summary: "design rework"}}
	if act, why := issuePick(solo, []IssueFact{solo}, 1, true, nil); act != "" || why != "" {
		t.Errorf("issuePick on blocked issue = (%q, %q), want (\"\", \"\")", act, why)
	}

	// raftAnswer and issueAnswer must return owed (resolve), never rework-draft.
	ra := raftAnswer(r, in, nil)
	if ra.Kind != "owed" || !strings.Contains(ra.Why, "is blocked (design-gap)") {
		t.Errorf("raftAnswer on blocked raft = %+v, want owed blocked", ra)
	}
	ia := issueAnswer(solo, &Input{Issues: []IssueFact{solo}}, nil, nil)
	if ia.Kind != "owed" || !strings.Contains(ia.Why, "is blocked") {
		t.Errorf("issueAnswer on blocked issue = %+v, want owed blocked", ia)
	}
}
