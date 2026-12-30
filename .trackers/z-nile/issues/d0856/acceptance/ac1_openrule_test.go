package trackerfmt

import (
	"strings"
	"testing"
)

func TestD0856AC1_OpenRuleFormat(t *testing.T) {
	t.Parallel()

	base := strings.Join([]string{
		"---",
		"id: c0010",
		"type: chore",
		"title: Needs ruling",
		"slug: needs-ruling",
		"idea: challenged",
		"design: draft",
		"status: new-a-b-c",
		"---",
		"",
		"# c0010: Needs ruling",
		"",
		"## Problem",
		"- Fix something.",
		"",
		"## Open to the human",
		"- idea-review-001 F1: Not a ticket. Answer: disputed: concrete chore.",
		"- idea-review-001 F2: Second finding.",
		"  Answer: still open.",
		"- F3: Plain bullet.",
		"- JC1: Judged criterion.",
		"",
		"## Notes",
		"- Keep untouched.",
		"",
	}, "\n")

	// Qualified ref: inserts exactly one Ruled line under F1 and clears only F1 from OpenPending.
	got, err := ApplyOpenRule(base, "idea-review-001 F1", "2026-12-30", "proceed as chore")
	if err != nil {
		t.Fatalf("ApplyOpenRule(idea-review-001 F1): unexpected error: %v", err)
	}
	wantLine := "  Ruled (user, 2026-12-30): proceed as chore"
	if !strings.Contains(got, "- idea-review-001 F1: Not a ticket. Answer: disputed: concrete chore.\n"+wantLine+"\n- idea-review-001 F2:") {
		t.Fatalf("ApplyOpenRule placed ruling unexpectedly:\n%s", got)
	}
	if handled, verr := ValidateOpenRuleEdit(base, got); !handled || verr != nil {
		t.Fatalf("ValidateOpenRuleEdit valid single ruling: handled=%v err=%v", handled, verr)
	}
	if pending := OpenPending(got); strings.Join(pending, ",") != "idea-review-001 F2,F3,JC1" {
		t.Fatalf("OpenPending after ruling F1 = %v, want [idea-review-001 F2 F3 JC1]", pending)
	}

	// Multiline bullet: attaches after continuation line.
	got2, err := ApplyOpenRule(got, "idea-review-001 F2", "2026-12-30", "keep scoped")
	if err != nil {
		t.Fatalf("ApplyOpenRule(idea-review-001 F2): %v", err)
	}
	if !strings.Contains(got2, "  Answer: still open.\n  Ruled (user, 2026-12-30): keep scoped\n- F3:") {
		t.Fatalf("ApplyOpenRule multiline bullet placement:\n%s", got2)
	}
	if handled, verr := ValidateOpenRuleEdit(got, got2); !handled || verr != nil {
		t.Fatalf("ValidateOpenRuleEdit multiline bullet: handled=%v err=%v", handled, verr)
	}

	// Plain F3 and JC1 refs succeed.
	got3, err := ApplyOpenRule(got2, "F3", "2026-12-30", "accepted")
	if err != nil {
		t.Fatalf("ApplyOpenRule(F3): %v", err)
	}
	if _, err := ApplyOpenRule(got3, "JC1", "2026-12-30", "pass"); err != nil {
		t.Fatalf("ApplyOpenRule(JC1): %v", err)
	}

	// Refusal cases for ApplyOpenRule.
	for _, tc := range []struct {
		name, doc, ref, date, note string
	}{
		{"missing bullet", base, "idea-review-001 F9", "2026-12-30", "ok"},
		{"already ruled", got, "idea-review-001 F1", "2026-12-30", "again"},
		{"duplicate bullet", base + "\n", "idea-review-001 F1", "2026-12-30", "ok"},
		{"empty note", base, "F3", "2026-12-30", "   "},
		{"multiline note", base, "F3", "2026-12-30", "line1\nline2"},
		{"cr in note", base, "F3", "2026-12-30", "line1\rline2"},
		{"invalid date", base, "F3", "2026-13-45", "ok"},
		{"bad ref", base, "not-a-ref", "2026-12-30", "ok"},
	} {
		doc := tc.doc
		if tc.name == "duplicate bullet" {
			doc = strings.Replace(doc, "- F3: Plain bullet.", "- idea-review-001 F1: Dup.\n- F3: Plain bullet.", 1)
		}
		if _, err := ApplyOpenRule(doc, tc.ref, tc.date, tc.note); err == nil {
			t.Errorf("ApplyOpenRule(%s): expected error, got nil", tc.name)
		}
	}

	// ValidateOpenRuleEdit rejects edits that violate the single-added-Ruled-line invariant.
	badEdits := []struct {
		name, before, after string
	}{
		{"no-op", base, base},
		{"frontmatter change", base, strings.Replace(base, "status: new-a-b-c", "status: preparing-x-y-z", 1)},
		{"two rulings at once", base, got2},
		{"duplicate ruling on already-ruled bullet", got, strings.Replace(got, wantLine+"\n", wantLine+"\n  Ruled (user, 2026-12-30): second\n", 1)},
		{"ruled line outside section", base, strings.Replace(base, "## Notes\n- Keep untouched.", "## Notes\n- Keep untouched.\n  Ruled (user, 2026-12-30): sneaky", 1)},
		{"ruled line with empty note", base, strings.Replace(base, "- F3: Plain bullet.", "- F3: Plain bullet.\n  Ruled (user, 2026-12-30):   ", 1)},
		{"ruled line with invalid date", base, strings.Replace(base, "- F3: Plain bullet.", "- F3: Plain bullet.\n  Ruled (user, 2026-99-01): bad", 1)},
		{"cr byte", base, strings.Replace(got, "\n", "\r\n", 1)},
		{"ruled line with no owning bullet", strings.Replace(base, "- idea-review-001 F1:", "Plain note:", 1), strings.Replace(strings.Replace(base, "- idea-review-001 F1:", "Plain note:", 1), "Plain note: Not a ticket. Answer: disputed: concrete chore.", "Plain note: Not a ticket. Answer: disputed: concrete chore.\n  Ruled (user, 2026-12-30): orphan", 1)},
		{"ruled line after blank line inside section", base, strings.Replace(base, "- JC1: Judged criterion.\n\n", "- JC1: Judged criterion.\n\n  Ruled (user, 2026-12-30): detached\n", 1)},
	}
	for _, tc := range badEdits {
		handled, verr := ValidateOpenRuleEdit(tc.before, tc.after)
		if handled && verr == nil {
			t.Errorf("ValidateOpenRuleEdit(%s): expected refusal (handled=false or err!=nil), got handled=true err=nil", tc.name)
		}
	}
}
