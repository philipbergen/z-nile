package trackerfmt

import (
	"slices"
	"strings"
	"testing"
)

func TestModelConsentParseRenderValidate(t *testing.T) {
	t.Parallel()
	rows := []ConsentRow{
		{
			When:    "2026-12-27T09:00:00Z",
			Who:     "Tester",
			CLI:     "agy",
			Kind:    "review",
			Needed:  "ultra",
			StandIn: []string{"gemini-4-neon-medium"},
			Answer:  "yes",
		},
		{
			When:    "2026-12-27T09:05:00Z",
			Who:     "Tester",
			CLI:     "grok",
			Kind:    "writing",
			Needed:  "heavy",
			StandIn: []string{"grok-4.7-high", "grok-4.7"},
			Answer:  "no",
		},
	}
	rendered, err := RenderConsent(rows)
	if err != nil {
		t.Fatalf("RenderConsent: %v", err)
	}
	parsed, err := ParseConsent(rendered, ConsentFile)
	if err != nil {
		t.Fatalf("ParseConsent: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("got %d rows, want 2", len(parsed))
	}
	if !slices.Equal(parsed[1].StandIn, []string{"grok-4.7-high", "grok-4.7"}) {
		t.Fatalf("stand-in mismatch: %+v", parsed[1].StandIn)
	}
	if latest := LatestConsent(parsed, "grok", "writing", "heavy"); latest == nil || latest.Answer != "no" {
		t.Fatalf("LatestConsent = %+v, want answer=no", latest)
	}

	// RenderConsent rejects tab/CR/LF in who.
	for _, badWho := range []string{"a\tb", "a\nb", "a\rb", ""} {
		bad := []ConsentRow{{When: "2026-12-27T09:00:00Z", Who: badWho, CLI: "grok", Kind: "writing", Needed: "heavy", StandIn: []string{"grok-4.7-high"}, Answer: "yes"}}
		if _, err := RenderConsent(bad); err == nil {
			t.Fatalf("RenderConsent accepted bad who %q", badWho)
		}
	}

	// ValidateConsentEdit rules: non-empty initial, no no-op append, no prefix mutation, requireCLI, no CR.
	emptyHeader := "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n"
	if err := ValidateConsentEdit("", false, emptyHeader, ConsentFile, "grok"); err == nil {
		t.Fatal("expected error for empty initial file")
	}
	if err := ValidateConsentEdit(rendered, true, rendered, ConsentFile, ""); err == nil {
		t.Fatal("expected error for 0-row append")
	}
	if err := ValidateConsentEdit(strings.ReplaceAll(rendered, "\n", "\r\n"), true, rendered, ConsentFile, ""); err == nil {
		t.Fatal("expected error for CR in oldText")
	}
	if err := ValidateConsentEdit(rendered, true, strings.ReplaceAll(rendered, "\n", "\r\n"), ConsentFile, ""); err == nil {
		t.Fatal("expected error for CR in newText")
	}
	appended := rendered + "2026-12-27T09:10:00Z\tTester\tgrok\treview\theavy\tgrok-4.7-high\tyes\n"
	if err := ValidateConsentEdit(rendered, true, appended, ConsentFile, "agy"); err == nil {
		t.Fatal("expected error for CLI mismatch")
	}
	if err := ValidateConsentEdit(rendered, true, appended, ConsentFile, "grok"); err != nil {
		t.Fatalf("ValidateConsentEdit valid append failed: %v", err)
	}
	mutated := strings.Replace(appended, "\tyes\n", "\tno\n", 1)
	if err := ValidateConsentEdit(rendered, true, mutated, ConsentFile, "grok"); err == nil {
		t.Fatal("expected error for mutated prefix row")
	}
}

func TestAppendSubstitutionGuessDedup(t *testing.T) {
	t.Parallel()
	txt1, id1, added1, err := AppendSubstitutionGuess("", "build", "2026-12-27", "code", "heavy", "light", "grok-4.7-high")
	if err != nil || !added1 || id1 != "G1" {
		t.Fatalf("first append = (%q, %v, %v)", id1, added1, err)
	}
	txt2, id2, added2, err := AppendSubstitutionGuess(txt1, "build", "2026-12-28", "code", "heavy", "light", "grok-4.7-high")
	if err != nil || added2 || id2 != "G1" || txt2 != txt1 {
		t.Fatalf("duplicate append = (%q, %v, %v)", id2, added2, err)
	}
	// Different step or model appends a new guess.
	txt3, id3, added3, err := AppendSubstitutionGuess(txt1, "design", "2026-12-27", "design", "heavy", "light", "grok-4.7-high")
	if err != nil || !added3 || id3 != "G2" || !strings.Contains(txt3, "- G2 ") {
		t.Fatalf("distinct step append = (%q, %v, %v)", id3, added3, err)
	}
}
