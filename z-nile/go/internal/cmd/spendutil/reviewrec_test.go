package spendutil

import (
	"slices"
	"testing"
)

func TestCompletedReviewModelsFiltering(t *testing.T) {
	t.Parallel()

	rows := []Row{
		{Phase: "design-review", Model: "claude-opus-5-5-high", Subject: "design-review-001"},
		{Phase: "design-review", Model: "gemini-4-neon-high", Subject: "R0010 design-review-001"},
		{Phase: "design-review", Model: "claude-sonnet-5-6-medium", Subject: "design-refute-001"},
		{Phase: "design-review", Model: "grok-4.7-xhigh", Subject: "dispatch zz-review (quota)"},
		{Phase: "code-review", Model: "claude-haiku-5-5-low", Subject: "R0010: final-review-001"},
		{Phase: "code-review", Model: "gemini-4-neon-high", Subject: "R0010: final-review-002"},
		{Phase: "code-review", Model: "claude-fable-5-2-high", Subject: "R0010: final-refute-002"},
		{Phase: "code-review", Model: "kimi-code-k3.1-pro", Subject: "c0100: review-001"},
	}

	if got := CompletedReviewModels(rows, "design-review", "", 1); !slices.Equal(got, []string{"claude-opus-5-5-high"}) {
		t.Fatalf("design-review = %v, want [claude-opus-5-5-high]", got)
	}
	if got := CompletedReviewModels(rows, "raft-review", "R0010", 1); !slices.Equal(got, []string{"gemini-4-neon-high"}) {
		t.Fatalf("raft-review = %v, want [gemini-4-neon-high]", got)
	}
	if got := CompletedReviewModels(rows, "final-review", "R0010", 2); !slices.Equal(got, []string{"gemini-4-neon-high"}) {
		t.Fatalf("final-review(minRound=2) = %v, want [gemini-4-neon-high]", got)
	}
	if got := CompletedReviewModels(rows, "code-review", "", 1); !slices.Equal(got, []string{"kimi-code-k3.1-pro"}) {
		t.Fatalf("code-review = %v, want [kimi-code-k3.1-pro]", got)
	}

	// Corpus author-fix and mismatched-raft rows must not count as completed reviews (F3).
	corpus := []Row{
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "c0135: fix final-review-001 F1 and F2"},
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "R0259: restore the final-review-001 F2 fakeengine fix"},
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "c0144: address final-review-001 F1-F4"},
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "c0136: note (final-review-001 F2)"},
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "R0094: review-001 fixes (F1)"},
		{Phase: "design-review", Model: "claude-opus-5-5-high", Subject: "answer design-review-001 F1"},
		{Phase: "code-review", Model: "gemini-4-neon-high", Subject: "R9999: final-review-002"},
		{Phase: "code-review", Model: "claude-fable-5-2-high", Subject: "R0010: trace and final-review-001"},
	}
	if got := CompletedReviewModels(corpus, "final-review", "R0010", 1); !slices.Equal(got, []string{"claude-fable-5-2-high"}) {
		t.Fatalf("corpus final-review = %v, want [claude-fable-5-2-high]", got)
	}
	if got := CompletedReviewModels(corpus, "code-review", "", 1); len(got) != 0 {
		t.Fatalf("corpus code-review = %v, want empty", got)
	}
	if got := CompletedReviewModels(corpus, "design-review", "", 1); len(got) != 0 {
		t.Fatalf("corpus design-review = %v, want empty", got)
	}
}
