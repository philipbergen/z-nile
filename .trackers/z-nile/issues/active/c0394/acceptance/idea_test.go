package idea

import (
	"strings"
	"testing"
)

func TestAC15_ChallengePromptZnileRule(t *testing.T) {
	t.Parallel()

	doc := "---\nid: c0999\ntype: chore\nidea: unchallenged\n---\n\n# c0999: Test\n"
	findingDoc := "---\nid: c0998\ntype: chore\nidea: finding\nfound: R0010 c0010 review-001 F1\n---\n\n# c0998: Finding\n"

	// Keep 1-arg ChallengePrompt backward-compatible for promoted f0714/ac2-guards.spec.luau.
	compat := ChallengePrompt(doc)
	if !strings.Contains(compat, "approval:") {
		t.Fatalf("ChallengePrompt(doc) must stay 1-arg compatible and mention approval:, got: %s", compat)
	}
	if strings.Contains(strings.ToLower(compat), "first incident") {
		t.Fatalf("ChallengePrompt(doc) without project must not apply z-nile first-incident rule, got: %s", compat)
	}

	znilePrompt := ChallengePromptFor(doc, "z-nile")
	if !strings.Contains(strings.ToLower(znilePrompt), "not a ticket") || !strings.Contains(strings.ToLower(znilePrompt), "first incident") {
		t.Fatalf("ChallengePromptFor(z-nile) must instruct challenger about first-incident lesson rule, got: %s", znilePrompt)
	}

	pickmanPrompt := ChallengePromptFor(doc, "pickman")
	if strings.Contains(strings.ToLower(pickmanPrompt), "first incident") {
		t.Fatalf("ChallengePromptFor(pickman) must not apply z-nile first-incident rule, got: %s", pickmanPrompt)
	}

	findingPrompt := ChallengePromptFor(findingDoc, "z-nile")
	if strings.Contains(strings.ToLower(findingPrompt), "first incident") {
		t.Fatalf("ChallengePromptFor(z-nile, idea: finding) must skip first-incident rule, got: %s", findingPrompt)
	}
}
