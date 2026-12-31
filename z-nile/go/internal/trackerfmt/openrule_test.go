package trackerfmt

import (
	"strings"
	"testing"
)

func TestApplyAndValidateOpenRule(t *testing.T) {
	t.Parallel()

	docNoTrailingNL := strings.Join([]string{
		"---",
		"id: d0010",
		"type: defect",
		"title: Sample",
		"slug: sample",
		"idea: challenged",
		"design: draft",
		"status: new-a-b-c",
		"---",
		"",
		"# d0010: Sample",
		"",
		"## Open to the human",
		"- idea-review-001 F1: Finding one.",
		"  Answer: disputed.",
		"",
		"  Not part of F1.",
		"- F2: Second finding.",
	}, "\n")

	// Preserves absence of trailing newline and attaches right after last non-blank continuation line.
	got, err := ApplyOpenRule(docNoTrailingNL, "idea-review-001 F1", "2026-12-30", "  proceed  ")
	if err != nil {
		t.Fatalf("ApplyOpenRule(no trailing NL): %v", err)
	}
	if strings.HasSuffix(got, "\n") {
		t.Fatalf("expected trailing newline absence preserved, got %q", got)
	}
	want := "  Answer: disputed.\n  Ruled (user, 2026-12-30): proceed\n\n  Not part of F1."
	if !strings.Contains(got, want) {
		t.Fatalf("unexpected placement:\ngot:\n%s", got)
	}
	if handled, verr := ValidateOpenRuleEdit(docNoTrailingNL, got); !handled || verr != nil {
		t.Fatalf("ValidateOpenRuleEdit valid: handled=%v err=%v", handled, verr)
	}

	// Trailing newline preserved when present.
	withNL := docNoTrailingNL + "\n"
	gotNL, err := ApplyOpenRule(withNL, "F2", "2026-12-30", "ok")
	if err != nil {
		t.Fatalf("ApplyOpenRule(with trailing NL): %v", err)
	}
	if !strings.HasSuffix(gotNL, "- F2: Second finding.\n  Ruled (user, 2026-12-30): ok\n") {
		t.Fatalf("unexpected trailing newline result:\n%q", gotNL)
	}

	// Inline Ruled line counts as already ruled.
	inlineRuled := strings.Replace(withNL, "- F2: Second finding.", "- F2: Second finding. Ruled (user, 2026-12-29): earlier", 1)
	if _, err := ApplyOpenRule(inlineRuled, "F2", "2026-12-30", "again"); err == nil {
		t.Fatal("expected inline-ruled bullet to be rejected")
	}

	// CR in doc is rejected.
	if _, err := ApplyOpenRule(strings.ReplaceAll(withNL, "\n", "\r\n"), "F2", "2026-12-30", "ok"); err == nil {
		t.Fatal("expected CR in doc to be rejected")
	}

	// Missing ## Open to the human section.
	if _, err := ApplyOpenRule("---\nid: d0010\n---\n\n# d0010\n", "F1", "2026-12-30", "ok"); err == nil {
		t.Fatal("expected missing section to be rejected")
	}

	// Non-calendar date (Feb 30) is rejected.
	if _, err := ApplyOpenRule(withNL, "F2", "2026-02-30", "ok"); err == nil {
		t.Fatal("expected invalid calendar date 2026-02-30 to be rejected")
	}
	// Leap day valid in leap year, invalid in non-leap year.
	if _, err := ApplyOpenRule(withNL, "F2", "2024-02-29", "ok"); err != nil {
		t.Fatalf("expected valid leap date 2024-02-29 to succeed: %v", err)
	}
	if _, err := ApplyOpenRule(withNL, "F2", "2026-02-29", "ok"); err == nil {
		t.Fatal("expected invalid leap date 2026-02-29 to be rejected")
	}

	// ValidateOpenRuleEdit returns (false, nil) for unrelated single-line edits.
	unrelated := strings.Replace(withNL, "# d0010: Sample", "# d0010: Sample\nextra line", 1)
	if handled, verr := ValidateOpenRuleEdit(withNL, unrelated); handled || verr != nil {
		t.Fatalf("expected unrelated edit unhandled=(false, nil), got handled=%v err=%v", handled, verr)
	}

	// ValidateOpenRuleEdit returns (true, err) for bad date inside Ruled line.
	badDate := strings.Replace(withNL, "- F2: Second finding.", "- F2: Second finding.\n  Ruled (user, 2026-02-30): nope", 1)
	if handled, verr := ValidateOpenRuleEdit(withNL, badDate); !handled || verr == nil {
		t.Fatalf("expected bad Ruled date handled=(true, err), got handled=%v err=%v", handled, verr)
	}

	// ValidateOpenRuleEdit rejects detached Ruled line after blank line inside section.
	detached := strings.Replace(withNL, "  Not part of F1.", "  Not part of F1.\n  Ruled (user, 2026-12-30): detached", 1)
	if handled, verr := ValidateOpenRuleEdit(withNL, detached); !handled || verr == nil {
		t.Fatalf("expected detached Ruled line handled=(true, err), got handled=%v err=%v", handled, verr)
	}
}
