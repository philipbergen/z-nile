package escalation

import (
	"strings"
	"testing"

	"znile/internal/cmd/cli"
	"znile/internal/escalation"
)

func TestResolveStageFieldsFlagVsDraftDisagreementAndEmptyFlags(t *testing.T) {
	t.Parallel()
	parse := func(args ...string) map[string][]string {
		_, opts := cli.ParseFlags(args, map[string]bool{
			"--layer":            true,
			"--stage":            true,
			"--avoidable":        true,
			"--avoidable-reason": true,
			"--check-cost":       false,
		})
		return opts
	}
	draftNo := escalation.Note{Stage: "design", Avoidable: "not-avoidable", AvoidableReason: "api", CheckCost: false, CheckCostSet: true}
	draftYes := escalation.Note{Stage: "design", Avoidable: "not-avoidable", AvoidableReason: "api", CheckCost: true, CheckCostSet: true}
	draftOmit := escalation.Note{Stage: "design", Avoidable: "not-avoidable", AvoidableReason: "api"}

	// --check-cost disagrees with explicit Check cost: no.
	if _, _, _, _, _, err := resolveStageFields(parse("--check-cost"), draftNo); err == nil || !strings.Contains(err.Error(), "--check-cost") {
		t.Errorf("--check-cost vs Check cost: no should refuse naming --check-cost, got %v", err)
	}
	// --check-cost agrees with Check cost: yes.
	if _, _, _, cc, set, err := resolveStageFields(parse("--check-cost"), draftYes); err != nil || !cc || !set {
		t.Errorf("--check-cost vs Check cost: yes => (%v, %v, %v)", cc, set, err)
	}
	// --check-cost works when Check cost: is omitted from draft.
	if _, _, _, cc, set, err := resolveStageFields(parse("--check-cost"), draftOmit); err != nil || !cc || !set {
		t.Errorf("--check-cost vs omitted => (%v, %v, %v)", cc, set, err)
	}
	// Omitted --check-cost inherits both Check cost: yes and Check cost: no.
	if _, _, _, cc, set, err := resolveStageFields(parse(), draftYes); err != nil || !cc || set {
		t.Errorf("omitted flag vs Check cost: yes => (%v, %v, %v)", cc, set, err)
	}
	if _, _, _, cc, set, err := resolveStageFields(parse(), draftNo); err != nil || cc || set {
		t.Errorf("omitted flag vs Check cost: no => (%v, %v, %v)", cc, set, err)
	}

	// Empty or trailing valued flags fail closed instead of inheriting draft headers.
	for name, args := range map[string][]string{
		"empty stage":               {"--stage", ""},
		"trailing stage":            {"--stage"},
		"empty avoidable":           {"--avoidable", ""},
		"trailing avoidable":        {"--avoidable"},
		"empty avoidable-reason":    {"--avoidable-reason", "   "},
		"trailing avoidable-reason": {"--avoidable-reason"},
	} {
		if _, _, _, _, _, err := resolveStageFields(parse(args...), draftYes); err == nil {
			t.Errorf("case %q: expected refusal for empty flag, got nil", name)
		}
	}
}
