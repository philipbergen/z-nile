package guardutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPoolModels = `[dispatch]
stall_seconds = 60
tool_seconds = 60

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agy]
max_calls = 7
max_minutes = 9
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }

[clis.agy.review]
heavy = { model = "gemini-4-carbon-medium" }

[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.raft-review]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 1000
easy = "heavy"
normal = "heavy"
risky = "heavy"
[activities.final-review]
max_tokens = 2500
easy = "heavy"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 1000
all = "heavy"
`

func poolLayers(t *testing.T) []ModelsLayer {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ModelsFile), []byte(testPoolModels), 0o644); err != nil {
		t.Fatal(err)
	}
	ls, err := WalkLayers(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	return ls
}

func TestRule10_PickReviewer(t *testing.T) {
	t.Parallel()
	ls := poolLayers(t)
	all := func(string) bool { return true }

	sp, _, err := PickReviewer(ls, []string{"claude", "agy"}, "final-review", "risky", []string{"claude-opus-5-5"}, all)
	if err != nil || sp == nil || sp.CLI != "claude" || sp.Model != "claude-fable-5-2" || sp.SameAsAuthor {
		t.Fatalf("expected other-family claude pick, got %+v err=%v", sp, err)
	}

	// Same family on first CLI skips to second usable CLI of another family.
	sp, _, err = PickReviewer(ls, []string{"claude", "agy"}, "final-review", "risky", []string{"claude-fable-5-2"}, all)
	if err != nil || sp == nil || sp.CLI != "agy" || sp.Model != "gemini-4-carbon-high" || sp.SameAsAuthor {
		t.Fatalf("expected cross-family agy pick, got %+v err=%v", sp, err)
	}

	// Effort is ignored in family match (c0325).
	sp, _, err = PickReviewer(ls, []string{"claude", "agy"}, "final-review", "risky", []string{"claude-fable-5-2-low"}, all)
	if err != nil || sp == nil || sp.CLI != "agy" || sp.SameAsAuthor {
		t.Fatalf("effort must be ignored when checking same-family: got %+v err=%v", sp, err)
	}

	// Undeliverable CLI is skipped.
	sp, why, err := PickReviewer(ls, []string{"grok", "claude"}, "final-review", "risky", []string{"claude-opus-5-5"}, all)
	if err != nil || sp == nil || sp.CLI != "claude" || len(why) == 0 {
		t.Fatalf("expected grok skipped with reason and claude picked, got %+v why=%v err=%v", sp, why, err)
	}

	// When every usable deliverer is the author's family, first one is returned flagged SameAsAuthor.
	noAgy := func(c string) bool { return c != "agy" }
	sp, _, err = PickReviewer(ls, []string{"claude", "agy"}, "final-review", "risky", []string{"claude-fable-5-2"}, noAgy)
	if err != nil || sp == nil || sp.CLI != "claude" || !sp.SameAsAuthor || sp.Writer != "claude-fable-5-2" {
		t.Fatalf("expected flagged same-family fallback, got %+v err=%v", sp, err)
	}

	// When no CLI is usable or able to deliver, returns nil with reasons.
	sp, why, err = PickReviewer(ls, []string{"agy", "grok"}, "final-review", "risky", []string{"claude-opus-5-5"}, noAgy)
	if err != nil || sp != nil || len(why) < 2 {
		t.Fatalf("expected nil with reasons, got %+v why=%v err=%v", sp, why, err)
	}
	if !strings.Contains(strings.Join(why, "; "), "agy") || !strings.Contains(strings.Join(why, "; "), "grok") {
		t.Fatalf("expected reasons naming agy and grok, got %v", why)
	}
}

func TestRule17_PickReviewerMatchesResolveReviewAndActivityAlias(t *testing.T) {
	t.Parallel()
	ls := poolLayers(t)
	all := func(string) bool { return true }

	for _, author := range []string{"claude-opus-5-5", "claude-fable-5-2"} {
		one, _, err := PickReviewer(ls, []string{"claude"}, "final-review", "risky", []string{author}, all)
		want, _, rerr := ResolveReview(ls, "claude", "final-review", "risky", []string{author}, "")
		if err != nil || rerr != nil || one == nil || want == nil {
			t.Fatalf("author %s: one=%+v (%v) want=%+v (%v)", author, one, err, want, rerr)
		}
		if one.CLI != want.CLI || one.Model != want.Model || one.Effort != want.Effort ||
			one.SameAsAuthor != want.SameAsAuthor || one.Writer != want.Writer ||
			one.MaxTokens != want.MaxTokens || one.MaxCalls != want.MaxCalls || one.MaxMinutes != want.MaxMinutes {
			t.Fatalf("pool of one differed from ResolveReview: got %+v want %+v", one, want)
		}
	}

	// Review activity reads [clis.agy.review] first and carries activity/CLI caps.
	rev, why, err := ResolveActivityAlias(ls, "agy", "final-review", "heavy")
	want, _, werr := ResolveActivityErr(ls, "agy", "final-review", "normal", "", "")
	if err != nil || werr != nil || rev == nil || want == nil {
		t.Fatalf("ResolveActivityAlias review: %+v why=%q err=%v want=%+v werr=%v", rev, why, err, want, werr)
	}
	if rev.Model != "gemini-4-carbon-medium" {
		t.Fatalf("expected review table model, got %s", rev.Model)
	}
	if rev.MaxTokens != 2500 || rev.MaxCalls != 7 || rev.MaxMinutes != 9 ||
		rev.MaxTokens != want.MaxTokens || rev.MaxCalls != want.MaxCalls || rev.MaxMinutes != want.MaxMinutes {
		t.Fatalf("caps mismatch: got %d/%d/%d want %d/%d/%d",
			rev.MaxTokens, rev.MaxCalls, rev.MaxMinutes, want.MaxTokens, want.MaxCalls, want.MaxMinutes)
	}

	// Non-review activity reads [clis.agy] plain table.
	code, why, err := ResolveActivityAlias(ls, "agy", "code", "heavy")
	if err != nil || code == nil || code.Model != "gemini-4-neon-high" || code.MaxTokens != 1000 {
		t.Fatalf("ResolveActivityAlias code: %+v why=%q err=%v", code, why, err)
	}

	// Missing alias refuses.
	sp, why, err := ResolveActivityAlias(ls, "grok", "final-review", "heavy")
	if err != nil || sp != nil || !strings.Contains(why, "heavy") {
		t.Fatalf("expected missing alias refusal, got %+v why=%q err=%v", sp, why, err)
	}

	// Bad alias refuses.
	sp, why, err = ResolveActivityAlias(ls, "claude", "final-review", "mega")
	if err != nil || sp != nil || !strings.Contains(why, "mega") {
		t.Fatalf("expected bad alias refusal, got %+v why=%q err=%v", sp, why, err)
	}
}
