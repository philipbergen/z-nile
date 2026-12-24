package completion

import (
	"slices"
	"strings"
	"testing"
)

func TestRequiresReview(t *testing.T) {
	t.Parallel()
	cases := []struct {
		risk string
		want bool
	}{
		{"", false},
		{"easy", false},
		{"normal", false},
		{"risky", true},
		{"RISKY", false},
	}
	for _, tc := range cases {
		if got := RequiresReview(tc.risk); got != tc.want {
			t.Errorf("RequiresReview(%q) = %v, want %v", tc.risk, got, tc.want)
		}
	}
}

func TestLayer(t *testing.T) {
	t.Parallel()
	const (
		sha1   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		sha2   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		patch1 = "1111111111111111111111111111111111111111"
		patch2 = "2222222222222222222222222222222222222222"
	)
	stampedApprove := "Commit: " + sha1 + "\nPatch: " + patch1 + "\n# Review 001\nVerdict: approve\n"
	backlog := func(id string) bool { return id == "c0099" }

	t.Run("non-risky skips review", func(t *testing.T) {
		t.Parallel()
		for _, risk := range []string{"", "easy", "normal"} {
			if got := Layer(LayerInput{Risk: risk, FinishSHA: sha1, PatchID: patch1}); got != "" {
				t.Errorf("risk %q: got refusal %q, want empty", risk, got)
			}
		}
	})

	t.Run("risky without review fails", func(t *testing.T) {
		t.Parallel()
		got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1})
		if !strings.Contains(got, "review-NNN.md") {
			t.Errorf("got %q, want mention of review-NNN.md", got)
		}
	})

	t.Run("risky missing verdict fails", func(t *testing.T) {
		t.Parallel()
		rev := "Commit: " + sha1 + "\nPatch: " + patch1 + "\n# Review 001\nNo verdict.\n"
		got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, ReviewName: "review-001.md"})
		if !strings.Contains(got, "Verdict:") {
			t.Errorf("got %q, want mention of Verdict:", got)
		}
	})

	t.Run("risky approve and current passes", func(t *testing.T) {
		t.Parallel()
		got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: stampedApprove, ReviewName: "review-001.md", IsBacklog: backlog})
		if got != "" {
			t.Errorf("got %q, want empty", got)
		}
	})

	t.Run("missing stamp fails closed", func(t *testing.T) {
		t.Parallel()
		rev := "# Review 001\nVerdict: approve\n"
		got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, ReviewName: "review-001.md"})
		if got == "" || !strings.Contains(got, "stamp") {
			t.Errorf("got %q, want stamp refusal", got)
		}
	})

	t.Run("finding rules use issue doc", func(t *testing.T) {
		t.Parallel()
		rev := "Commit: " + sha1 + "\nPatch: " + patch1 + "\n# Review 001\nVerdict: changes\n\n### F1 [high] bug\n"
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); !strings.Contains(got, "F1") {
			t.Errorf("unanswered: got %q", got)
		}
		badFixed := "- F1: fixed: did it\n"
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, Refute: badFixed, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); !strings.Contains(got, "consequences") {
			t.Errorf("fixed without consequences: got %q", got)
		}
		badDefer := "- F1: deferred c0099: later\n"
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, Refute: badDefer, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); !strings.Contains(got, "high") {
			t.Errorf("deferred high: got %q", got)
		}
		refuted := "- F1: refuted: wrong\n"
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, Refute: refuted, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); !strings.Contains(got, "F1") {
			t.Errorf("unruled refuted: got %q", got)
		}
		doc := "## Open to the human\n- F1: bug. Answer: refuted. Decision: keep?\nRuled (user, 2026-12-20): keep\n"
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha1, PatchID: patch1, Review: rev, Refute: refuted, Doc: doc, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); got != "" {
			t.Errorf("ruled in issue doc: got %q, want empty", got)
		}
		// Clean restack: commit SHA changed, patch-id unchanged.
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha2, PatchID: patch1, Review: rev, Refute: refuted, Doc: doc, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); got != "" {
			t.Errorf("same patch after restack: got %q, want empty", got)
		}
		// Changed patch with only refuted answer fails closed.
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha2, PatchID: patch2, Review: rev, Refute: "Commit: " + sha2 + "\nPatch: " + patch2 + "\n" + refuted, Doc: doc, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); got == "" {
			t.Errorf("refuted-only refute carried to changed patch, want refusal")
		}
		// Changed patch with fixed answer stamped at new patch passes.
		fixedRef := "Commit: " + sha2 + "\nPatch: " + patch2 + "\n- F1: fixed abcdef1: fixed it; consequences: none\n"
		if got := Layer(LayerInput{Risk: "risky", FinishSHA: sha2, PatchID: patch2, Review: rev, Refute: fixedRef, ReviewName: "review-001.md", RefuteName: "refute-001.md", IsBacklog: backlog}); got != "" {
			t.Errorf("fixed refute stamped at new patch: got %q, want empty", got)
		}
	})
}

func TestStampsAndCurrent(t *testing.T) {
	t.Parallel()
	const (
		sha1   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		sha2   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		patch1 = "1111111111111111111111111111111111111111"
		patch2 = "2222222222222222222222222222222222222222"
	)
	stamped := Stamp("# Review\nVerdict: approve\n", sha1, patch1)
	if !HasStamp(stamped) {
		t.Fatalf("expected stamp in %q", stamped)
	}
	if Stamp(stamped, sha2, patch2) != stamped {
		t.Fatalf("Stamp modified already-stamped text")
	}
	c, p := StampsOf(stamped)
	if c != sha1 || p != patch1 {
		t.Fatalf("StampsOf = (%q, %q), want (%q, %q)", c, p, sha1, patch1)
	}
	// Stamp past line 12 is ignored.
	late := strings.Repeat("x\n", 12) + "Commit: " + sha1 + "\nPatch: " + patch1 + "\n"
	if HasStamp(late) {
		t.Fatalf("stamp past line 12 should not count")
	}
	// Refute never carries approve with no findings.
	if Current(stamped, "Commit: "+sha2+"\nPatch: "+patch2+"\n- F1: fixed x; consequences: none\n", sha2, patch2) {
		t.Fatalf("approve with no findings must not carry via refute")
	}
	// Refute never carries deferred-only review.
	defRev := "Commit: " + sha1 + "\nPatch: " + patch1 + "\n### F1 [low] nit\n"
	defRef := "Commit: " + sha2 + "\nPatch: " + patch2 + "\n- F1: deferred c0099: later\n"
	if Current(defRev, defRef, sha2, patch2) {
		t.Fatalf("deferred-only refute must not carry to changed patch")
	}
	// Stamped refute carrying a tagged fixed answer is accepted.
	tagRev := "Commit: " + sha1 + "\nPatch: " + patch1 + "\n### F1 [high] bug\n"
	tagRef := "Commit: " + sha2 + "\nPatch: " + patch2 + "\n- F1 [high]: fixed abc; consequences: none\n"
	if !Current(tagRev, tagRef, sha2, patch2) {
		t.Fatalf("expected Current to accept stamped refute with tagged fixed answer")
	}
}

func TestReviewedShas(t *testing.T) {
	t.Parallel()
	text := "# Review\nInputs: abcdef1, deadbeef1234 short12 nothex12 1234567\nOther: 9999999\n"
	want := []string{"abcdef1", "deadbeef1234", "1234567"}
	got := ReviewedShas(text)
	if !slices.Equal(got, want) {
		t.Fatalf("ReviewedShas = %v, want %v", got, want)
	}
}

func TestBindMembers(t *testing.T) {
	t.Parallel()
	ordered := []string{"c0010", "c0020", "c0030"}
	got, err := BindMembers(ordered, map[string]bool{}, "c0020")
	if err != nil || !slices.Equal(got, []string{"c0010", "c0020"}) {
		t.Fatalf("prefix: got %v, %v", got, err)
	}
	got, err = BindMembers(ordered, map[string]bool{"c0010": true}, "")
	if err != nil || !slices.Equal(got, []string{"c0020", "c0030"}) {
		t.Fatalf("rest: got %v, %v", got, err)
	}
	if _, err := BindMembers(ordered, map[string]bool{}, "c9999"); err == nil {
		t.Fatalf("expected error for non-member")
	}
	if _, err := BindMembers(ordered, map[string]bool{"c0010": true}, "c0010"); err == nil {
		t.Fatalf("expected error for already-landed")
	}
	if _, err := BindMembers(ordered, map[string]bool{"c0020": true}, "c0030"); err == nil {
		t.Fatalf("expected error for non-contiguous gap")
	}
}

func TestNextRound(t *testing.T) {
	t.Parallel()
	if got := NextRound(nil, nil); got != 1 {
		t.Fatalf("empty = %d, want 1", got)
	}
	if got := NextRound([]int{1, 3}, []int{2}); got != 4 {
		t.Fatalf("mixed = %d, want 4", got)
	}
}

func TestFirstParagraphAndPRBody(t *testing.T) {
	t.Parallel()
	p := FirstParagraph("<!-- comment -->\n\nFirst line\nsecond line.\n\nSecond paragraph.\n")
	if p != "First line second line." {
		t.Fatalf("FirstParagraph = %q", p)
	}
	body := PRBody(PRBodyInput{
		RaftID: "R0010",
		Title:  "Stacked",
		Theme:  "The stack theme.",
		Order:  "c0010\nc0020",
		Here:   1,
		Rows: []StackRow{
			{Position: 1, Issue: "c0010", Branch: "R0010/1/c0010", PR: "#11", State: "complete"},
			{Position: 2, Issue: "c0020", Branch: "R0010/2/c0020", PR: "-", State: "missing"},
		},
	})
	for _, want := range []string{"R0010", "The stack theme.", "c0010", "c0020", "## Stack", "R0010/1/c0010", "complete", "this PR"} {
		if !strings.Contains(body, want) {
			t.Errorf("PRBody missing %q in:\n%s", want, body)
		}
	}
}
