package lessons

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestTokenizeBM25(t *testing.T) {
	t.Parallel()

	got := TokenizeBM25("The Quartz-Checksum v2 API, with a 1-char x and BM25_score for c0516!")
	want := []string{"quartz", "checksum", "v2", "api", "char", "bm25", "score", "c0516"}
	if !slices.Equal(got, want) {
		t.Fatalf("TokenizeBM25() = %v, want %v", got, want)
	}

	stopOnly := TokenizeBM25("the and for that this with from into are was were not but has have had can will its all any one per use uses used a b 1")
	if len(stopOnly) != 0 {
		t.Fatalf("TokenizeBM25(stopwords) = %v, want empty", stopOnly)
	}
}

func TestExtractTicketQuery(t *testing.T) {
	t.Parallel()

	doc := strings.Join([]string{
		"---",
		"id: c0516",
		"title: FrontmatterTrap",
		"---",
		"",
		"# c0516: TitleTrap",
		"",
		"## Problem",
		"- Quartz checksum digest frames fail.",
		"",
		"## Non-goals",
		"- Zebra telemetry unicorn widgets.",
		"",
		"## Solution",
		"- SolutionOnlyToken.",
		"",
		"## Steelman",
		"- SteelmanOnlyToken.",
		"",
		"## Design",
		"Top-level design note.",
		"### Architecture",
		"- Validate quartz checksum frames.",
		"### Touched modules",
		"- `z-nile/go/internal/cmd/lessons/bm25.go`",
		"",
		"## Acceptance criteria",
		"- CriteriaOnlyToken.",
		"",
		"## Verification log",
		"- VerificationOnlyToken.",
	}, "\r\n")

	got := ExtractTicketQuery(doc)
	for _, want := range []string{
		"Quartz checksum digest frames fail.",
		"Top-level design note.",
		"### Architecture",
		"Validate quartz checksum frames.",
		"### Touched modules",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ExtractTicketQuery missing %q in:\n%s", want, got)
		}
	}
	for _, forbid := range []string{
		"FrontmatterTrap",
		"TitleTrap",
		"Zebra telemetry",
		"SolutionOnlyToken",
		"SteelmanOnlyToken",
		"CriteriaOnlyToken",
		"VerificationOnlyToken",
	} {
		if strings.Contains(got, forbid) {
			t.Errorf("ExtractTicketQuery unexpectedly included %q in:\n%s", forbid, got)
		}
	}

	t.Run("fenced headings inside Design do not truncate section", func(t *testing.T) {
		t.Parallel()
		fencedDoc := strings.Join([]string{
			"## Design",
			"BeforeFenceToken.",
			"```text",
			"## InsideFence",
			"FencedExampleToken.",
			"```",
			"AfterBacktickFenceToken.",
			"````markdown",
			"```",
			"## InsideNestedFence",
			"```",
			"````",
			"AfterNestedFenceToken.",
			"~~~",
			"## InsideTildeFence",
			"~~~",
			"AfterTildeFenceToken.",
			"",
			"## Non-goals",
			"- ExcludedAfterClosedFence.",
			"```markdown",
			"## Design",
			"- ExcludedFencedDesignInNonGoals.",
			"```",
		}, "\n")
		fencedGot := ExtractTicketQuery(fencedDoc)
		for _, want := range []string{
			"BeforeFenceToken.",
			"FencedExampleToken.",
			"AfterBacktickFenceToken.",
			"AfterNestedFenceToken.",
			"AfterTildeFenceToken.",
		} {
			if !strings.Contains(fencedGot, want) {
				t.Errorf("ExtractTicketQuery missing %q in:\n%s", want, fencedGot)
			}
		}
		for _, forbid := range []string{
			"ExcludedAfterClosedFence",
			"ExcludedFencedDesignInNonGoals",
		} {
			if strings.Contains(fencedGot, forbid) {
				t.Errorf("ExtractTicketQuery unexpectedly included %q in:\n%s", forbid, fencedGot)
			}
		}
	})
}

func TestScoreBM25(t *testing.T) {
	t.Parallel()

	t.Run("rare term IDF and deterministic tie-break", func(t *testing.T) {
		t.Parallel()
		docs := []BM25Doc{
			{ID: "skill/common-only-b", Text: "common token shared everywhere"},
			{ID: "skill/common-only-a", Text: "common token shared everywhere"},
			{ID: "skill/rare-hit", Text: "common token quartz checksum"},
			{ID: "skill/zero-z", Text: "unrelated boilerplate text"},
			{ID: "skill/zero-a", Text: "unrelated boilerplate text"},
		}
		scored := ScoreBM25(docs, "common quartz checksum", BM25K1, BM25B)
		if len(scored) != len(docs) {
			t.Fatalf("len(scored) = %d, want %d", len(scored), len(docs))
		}
		wantOrder := []string{
			"skill/rare-hit",
			"skill/common-only-a",
			"skill/common-only-b",
			"skill/zero-a",
			"skill/zero-z",
		}
		gotOrder := make([]string, len(scored))
		for i, s := range scored {
			gotOrder[i] = s.ID
			if math.IsNaN(s.Score) || math.IsInf(s.Score, 0) {
				t.Fatalf("invalid score for %s: %v", s.ID, s.Score)
			}
		}
		if !slices.Equal(gotOrder, wantOrder) {
			t.Fatalf("ScoreBM25 order = %v, want %v (scores=%+v)", gotOrder, wantOrder, scored)
		}
		if scored[0].Score <= scored[1].Score {
			t.Fatalf("rare-hit score %v should exceed common-only score %v", scored[0].Score, scored[1].Score)
		}
		if scored[3].Score != 0 || scored[4].Score != 0 {
			t.Fatalf("zero-match docs should score 0, got %v and %v", scored[3].Score, scored[4].Score)
		}
	})

	t.Run("empty and zero-token docs", func(t *testing.T) {
		t.Parallel()
		if got := ScoreBM25(nil, "quartz", BM25K1, BM25B); len(got) != 0 {
			t.Fatalf("ScoreBM25(nil) = %v, want empty", got)
		}
		docs := []BM25Doc{
			{ID: "skill/b", Text: "the and a"},
			{ID: "skill/a", Text: ""},
		}
		got := ScoreBM25(docs, "quartz", BM25K1, BM25B)
		wantIDs := []string{"skill/a", "skill/b"}
		gotIDs := []string{got[0].ID, got[1].ID}
		if !slices.Equal(gotIDs, wantIDs) {
			t.Fatalf("zero-token order = %v, want %v", gotIDs, wantIDs)
		}
		for _, s := range got {
			if math.IsNaN(s.Score) || s.Score != 0 {
				t.Fatalf("zero-token score for %s = %v, want 0", s.ID, s.Score)
			}
		}
	})

	t.Run("IDF isolation: rare term strictly outscores common term at equal length and TF", func(t *testing.T) {
		t.Parallel()
		docs := []BM25Doc{
			{ID: "skill/common-doc", Text: "commonterm alpha beta gamma"},
			{ID: "skill/rare-doc", Text: "rareterm alpha beta gamma"},
			{ID: "skill/filler-1", Text: "commonterm delta epsilon zeta"},
			{ID: "skill/filler-2", Text: "commonterm eta theta iota"},
			{ID: "skill/filler-3", Text: "commonterm kappa lambda mu"},
		}
		scored := ScoreBM25(docs, "rareterm commonterm", BM25K1, BM25B)
		if scored[0].ID != "skill/rare-doc" {
			t.Fatalf("expected rare-doc first, got %+v", scored)
		}
		if scored[0].Score <= scored[1].Score {
			t.Fatalf("expected rare-doc score (%v) > common-doc score (%v)", scored[0].Score, scored[1].Score)
		}
	})

	t.Run("length normalization: shorter doc strictly outscores longer doc at equal TF", func(t *testing.T) {
		t.Parallel()
		docs := []BM25Doc{
			{ID: "skill/long-doc", Text: "quartz alpha beta gamma delta epsilon zeta eta theta iota"},
			{ID: "skill/short-doc", Text: "quartz alpha"},
		}
		scored := ScoreBM25(docs, "quartz", BM25K1, BM25B)
		if scored[0].ID != "skill/short-doc" {
			t.Fatalf("expected short-doc first, got %+v", scored)
		}
		if scored[0].Score <= scored[1].Score {
			t.Fatalf("expected short-doc score (%v) > long-doc score (%v)", scored[0].Score, scored[1].Score)
		}
	})

	t.Run("permutation-invariant ordering across equal and closely spaced scores", func(t *testing.T) {
		t.Parallel()
		base := []BM25Doc{
			{ID: "skill/a", Text: "quartz alpha beta gamma delta"},
			{ID: "skill/b", Text: "quartz alpha beta gamma"},
			{ID: "skill/c", Text: "quartz alpha beta gamma"},
			{ID: "skill/d", Text: "quartz alpha beta"},
			{ID: "skill/e", Text: "unrelated filler text"},
			{ID: "skill/f", Text: "unrelated filler text"},
		}
		baseline := ScoreBM25(base, "quartz", BM25K1, BM25B)
		wantIDs := make([]string, len(baseline))
		for i, s := range baseline {
			wantIDs[i] = s.ID
		}

		// Reversed order.
		rev := make([]BM25Doc, len(base))
		for i := range base {
			rev[i] = base[len(base)-1-i]
		}
		// Rotated orders.
		perms := [][]BM25Doc{rev}
		for shift := 1; shift < len(base); shift++ {
			rot := make([]BM25Doc, len(base))
			for i := range base {
				rot[i] = base[(i+shift)%len(base)]
			}
			perms = append(perms, rot)
		}
		for idx, perm := range perms {
			got := ScoreBM25(perm, "quartz", BM25K1, BM25B)
			gotIDs := make([]string, len(got))
			for i, s := range got {
				gotIDs[i] = s.ID
			}
			if !slices.Equal(gotIDs, wantIDs) {
				t.Fatalf("permutation %d order = %v, want %v", idx, gotIDs, wantIDs)
			}
		}
	})
}

func TestRankAndCap(t *testing.T) {
	t.Parallel()

	matched := []Lesson{
		{ID: "core/beta", Title: "Core beta", Tags: []string{"process"}, Check: "Core beta?", Body: "Always read."},
		{ID: "core/alpha", Title: "Core alpha", Tags: []string{"review"}, Check: "Core alpha?", Body: "Always read."},
		{ID: "arch/best", Title: "Quartz checksum", Tags: []string{"lessons"}, Check: "Verify quartz checksum?", Body: "Quartz checksum digest frames."},
		{ID: "arch/second", Title: "Checksum frames", Tags: []string{"lessons"}, Check: "Check frames?", Body: "Checksum parsing."},
	}
	for i := 1; i <= 18; i++ {
		matched = append(matched, Lesson{
			ID:    fmt.Sprintf("arch/filler-%02d", i),
			Title: "Filler",
			Tags:  []string{"lessons"},
			Check: "Generic check?",
			Body:  "Generic boilerplate.",
		})
	}
	isCore := func(l Lesson) bool {
		return strings.HasPrefix(l.ID, "core/")
	}
	queryText := "Corrupted quartz checksum digest frames"

	t.Run("default cap 15 keeps all core plus top 15 non-core", func(t *testing.T) {
		t.Parallel()
		got := RankAndCap(matched, isCore, queryText, DefaultBM25Limit)
		if len(got) != 17 {
			t.Fatalf("len(got) = %d, want 17", len(got))
		}
		wantPrefix := []string{"core/alpha", "core/beta", "arch/best", "arch/second", "arch/filler-01"}
		gotPrefix := make([]string, len(wantPrefix))
		for i := range wantPrefix {
			gotPrefix[i] = got[i].ID
		}
		if !slices.Equal(gotPrefix, wantPrefix) {
			t.Fatalf("prefix = %v, want %v", gotPrefix, wantPrefix)
		}
	})

	t.Run("limit 0 and negative limit keep core only", func(t *testing.T) {
		t.Parallel()
		wantCore := []string{"core/alpha", "core/beta"}
		for _, lim := range []int{0, -5} {
			got := RankAndCap(matched, isCore, queryText, lim)
			gotIDs := make([]string, len(got))
			for i, l := range got {
				gotIDs[i] = l.ID
			}
			if !slices.Equal(gotIDs, wantCore) {
				t.Fatalf("limit=%d IDs = %v, want %v", lim, gotIDs, wantCore)
			}
		}
	})

	t.Run("custom limit 2", func(t *testing.T) {
		t.Parallel()
		got := RankAndCap(matched, isCore, queryText, 2)
		want := []string{"core/alpha", "core/beta", "arch/best", "arch/second"}
		gotIDs := make([]string, len(got))
		for i, l := range got {
			gotIDs[i] = l.ID
		}
		if !slices.Equal(gotIDs, want) {
			t.Fatalf("limit=2 IDs = %v, want %v", gotIDs, want)
		}
	})
}
