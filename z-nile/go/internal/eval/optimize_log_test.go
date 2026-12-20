package eval

import (
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestRuleO14_SkillDiffAndLogBlocks(t *testing.T) {
	t.Parallel()
	diff := SkillDiff("z-nile/skills/zz-demo/SKILL.md", []byte("# Demo\n\nVARIANT: base\n"), []byte("# Demo\n\nVARIANT: v1\n"))
	for _, want := range []string{"--- a/z-nile/skills/zz-demo/SKILL.md\n", "+++ b/z-nile/skills/zz-demo/SKILL.md\n", "@@ ", "-VARIANT: base\n", "+VARIANT: v1\n"} {
		if !strings.Contains(diff, want) {
			t.Fatalf("SkillDiff missing %q:\n%s", want, diff)
		}
	}
	if SkillDiff("p", []byte("same\n"), []byte("same\n")) != "" {
		t.Fatal("equal texts must yield empty diff")
	}

	req := OptimizeRequest{
		Subject:       guardutil.Spec{CLI: "claude", Model: "sub-m", Effort: "high"},
		Proposer:      guardutil.Spec{CLI: "claude", Model: "prop-m", Effort: "high"},
		ProposerLevel: "risky",
		MaxIters:      10,
		MaxCost:       5000,
		Trials:        1,
		Start:         "0123456789abcdef0123456789abcdef01234567",
		Stamp:         "20261215-101500",
		Date:          "2026-12-15",
	}
	hdr := OptimizeLogHeader("demo", "z-nile/skills/zz-demo/SKILL.md", req, "judge-m-high", "eval: sub-m-high: judge not calibrated", 4, 5, 1000)
	for _, want := range []string{
		"## Run 20261215-101500: demo\n",
		"- skill: z-nile/skills/zz-demo/SKILL.md\n",
		"- branch: eval-optimize/demo-20261215-101500 (offered only when the holdout holds)\n",
		"- subject: sub-m-high; judge: judge-m-high; proposer: prop-m-high (design/risky)\n",
		"- max iterations: 10; max cost: 5000 tokens; cost margin: 10% (grader.md)\n",
		"- judge not calibrated\n",
	} {
		if !strings.Contains(hdr, want) {
			t.Fatalf("OptimizeLogHeader missing %q:\n%s", want, hdr)
		}
	}

	ib := IterationBlock(Iteration{
		N: 1, Outcome: "reverted", Why: "the tuning pass rate did not rise: 4/4, best 4/4",
		ProposerTokens: 150, ProposerWall: 0.4, Passed: 4, Total: 4, SubjectTokens: 60, Tokens: 120,
		Diff: strings.Repeat("+x\n", 25000), Spent: 375,
	}, 60, 1000, 5000)
	if !strings.Contains(ib, "(diff cut at 65536 bytes)") {
		t.Fatalf("IterationBlock did not cut oversized diff")
	}

	hb := HoldoutBlock(
		Measured{Records: []TrialRecord{{Status: "pass", SubjectTokens: 10}}, Result: ModelResult{Tokens: map[string]int{"total": 10}}},
		Measured{Records: []TrialRecord{{Status: "fail", SubjectTokens: 12}}, Result: ModelResult{Tokens: map[string]int{"total": 12}}},
		500, 5000,
	)
	if !strings.Contains(hb, "### Holdout\n") || !strings.Contains(hb, "- start: 1/1 passed (1.0000); tokens 10\n") || !strings.Contains(hb, "- final: 0/1 passed (0.0000); tokens 12\n") {
		t.Fatalf("HoldoutBlock unexpected:\n%s", hb)
	}

	ob := OutcomeBlock(OptimizeResult{Stop: "iteration cap 1", Result: "no edit kept; no branch", Spent: 105, Exit: 1}, 100)
	if !strings.Contains(ob, "- spent: 105 of 100 tokens, over by 5\n") || !strings.Contains(ob, "- exit: 1\n") {
		t.Fatalf("OutcomeBlock unexpected:\n%s", ob)
	}
}
