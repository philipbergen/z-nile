package outcomes

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestOutcomesValidationAndFormatting(t *testing.T) {
	t.Parallel()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Unix()
	day := int64(86400)

	t.Run("validates kinds risks and approval pairs", func(t *testing.T) {
		t.Parallel()
		for _, k := range Kinds {
			if !IsValidKind(k) {
				t.Errorf("IsValidKind(%q) = false", k)
			}
		}
		if IsValidKind("rollback") {
			t.Error("unexpected valid kind rollback")
		}
		for _, r := range RiskTiers {
			if !IsValidRisk(r) {
				t.Errorf("IsValidRisk(%q) = false", r)
			}
		}
		if IsValidRisk("critical") {
			t.Error("unexpected valid risk critical")
		}
		for _, a := range []string{"auto:approved", "auto:unapproved", "post-code:approved", "pre-code:unapproved", "both:approved", "unknown:unapproved"} {
			if !IsValidApproval(a) {
				t.Errorf("IsValidApproval(%q) = false", a)
			}
		}
		for _, bad := range []string{"auto", "auto:yes", "bogus:approved", ":approved"} {
			if IsValidApproval(bad) {
				t.Errorf("IsValidApproval(%q) = true", bad)
			}
		}
	})

	t.Run("normalizes and sorts findings on format and append", func(t *testing.T) {
		t.Parallel()
		rec := Record{
			Merged:   sha,
			MergedAt: base,
			FiledAt:  base + day,
			Kind:     "fix-forward",
			Ref:      "d0501",
			Risk:     "normal",
			Approval: "post-code:approved",
			Findings: []string{"f0102/review-001:F2[low]", "R0101/final-review-001:F1[high]", "f0102/review-001:F2[low]"},
			Flagged:  true,
			Summary:  "fixed edge case",
		}
		out, err := Append("", false, rec)
		if err != nil {
			t.Fatalf("Append: %v", err)
		}
		parsed, err := Parse(out)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		wantFind := "R0101/final-review-001:F1[high],f0102/review-001:F2[low]"
		if strings.Join(parsed[0].Findings, ",") != wantFind {
			t.Fatalf("findings = %v, want %s", parsed[0].Findings, wantFind)
		}
		if got := Format(parsed); got != out {
			t.Fatalf("Format mismatch:\ngot:\n%s\nwant:\n%s", got, out)
		}
	})

	t.Run("parse rejects malformed header timestamp cr ref and duplicate rows", func(t *testing.T) {
		t.Parallel()
		valid, err := Append("", false, Record{
			Merged: sha, MergedAt: base, FiledAt: base, Kind: "revert", Ref: "d1001",
			Risk: "easy", Approval: "auto:unapproved", Summary: "ok",
		})
		if err != nil {
			t.Fatal(err)
		}
		badTexts := []struct {
			name string
			text string
			want string
		}{
			{"empty", "", "header"},
			{"bare cr", strings.ReplaceAll(valid, "\n", "\r"), "carriage"},
			{"bad timestamp", strings.Replace(valid, "2026-12-01T10:00:00Z", "2026-12-01 10:00:00", 1), "merged_at"},
			{"dup row", valid + strings.TrimPrefix(valid, Header), "duplicate"},
			{"uppercase sha", strings.Replace(valid, sha, strings.ToUpper(sha), 1), "sha"},
			{"whitespace ref", strings.Replace(valid, "d1001", "d 1001", 1), "ref"},
		}
		for _, tc := range badTexts {
			if _, err := Parse(tc.text); err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Errorf("%s: got %v, want substring %q", tc.name, err, tc.want)
			}
		}
		if _, err := Append("", true, Record{Merged: sha, MergedAt: base, FiledAt: base, Kind: "revert", Ref: "d1", Risk: "easy", Approval: "auto:unapproved", Summary: "s"}); err == nil {
			t.Error("Append with hasExisting=true and empty text must fail")
		}
	})

	t.Run("short hex sha between 7 and 40 is accepted", func(t *testing.T) {
		t.Parallel()
		if _, err := Append("", false, Record{
			Merged: "abcdef1", MergedAt: base, FiledAt: base + day, Kind: "incident", Ref: "PR#42",
			Risk: "unknown", Approval: "unknown:unapproved", Summary: "short sha ok",
		}); err != nil {
			t.Fatalf("7-hex SHA should be accepted: %v", err)
		}
		if _, err := Append("", false, Record{
			Merged: "abcdef", MergedAt: base, FiledAt: base + day, Kind: "incident", Ref: "PR#42",
			Risk: "unknown", Approval: "unknown:unapproved", Summary: "too short",
		}); err == nil {
			t.Error("6-hex SHA should be refused")
		}
	})

	t.Run("qualifying path handles nested tracker and multiple homes", func(t *testing.T) {
		t.Parallel()
		homes := []string{"pickman", "z-nile", "arcade"}
		if h, ok := QualifyingPath("arcade/tests/unit/watch.txt", homes); ok || h != "" {
			t.Errorf("watch.txt must be excluded: (%q, %v)", h, ok)
		}
		if h, ok := QualifyingPath("arcade/src/Logic/Foo.luau", homes); !ok || h != "arcade" {
			t.Errorf("arcade/src must qualify: (%q, %v)", h, ok)
		}
		if h, ok := QualifyingPath("../pickman/src/a.luau", homes); ok || h != "" {
			t.Errorf("traversal path must be excluded: (%q, %v)", h, ok)
		}
		if h, ok := QualifyingPath("z-nile/go/cmd/zn/main.go", []string{"pickman"}); ok || h != "" {
			t.Errorf("z-nile/go must require z-nile registered: (%q, %v)", h, ok)
		}
	})

	t.Run("score handles empty inputs and duplicate refs count", func(t *testing.T) {
		t.Parallel()
		sc := Score(nil, nil)
		if sc.HasOutcomes || sc.Outcomes != 0 || sc.Merged != 0 || sc.UnflaggedShare != 0 {
			t.Fatalf("unexpected empty score: %+v", sc)
		}
		tiers := ByTier(nil, nil)
		if len(tiers) != 4 || tiers[0].Risk != "easy" || tiers[3].Risk != "unknown" {
			t.Fatalf("unexpected empty tiers: %+v", tiers)
		}
		if tiers[0].Recommendation != "hold (insufficient data)" || tiers[3].Recommendation != "hold (unlinked changes)" {
			t.Fatalf("unexpected empty recommendations: %+v", tiers)
		}
		var changes []MergedChange
		for i := 0; i < 10; i++ {
			changes = append(changes, MergedChange{SHA: fmt.Sprintf("a%039d", i), MergedAt: base, Risk: "normal"})
		}
		// 1 flagged outcome out of 10 (10%): above 5%, below 20% -> hold.
		rec := []Record{{
			Merged: fmt.Sprintf("a%039d", 0), MergedAt: base, FiledAt: base + day, Kind: "revert", Ref: "d1",
			Risk: "normal", Approval: "post-code:approved", Findings: []string{"R0001/final-review-001:F1[high]"}, Flagged: true, Summary: "s",
		}}
		sc = Score(changes, append(rec, rec[0]))
		if sc.DuplicateRefs != 1 || sc.Outcomes != 1 || sc.Flagged != 1 {
			t.Fatalf("Score dup = %+v, want DuplicateRefs=1 Outcomes=1 Flagged=1", sc)
		}
		tiersWithDup := ByTier(changes, append(rec, rec[0]))
		normal := tiersWithDup[1]
		if normal.Outcomes != 1 || normal.Unflagged != 0 || normal.Recommendation != "hold" {
			t.Fatalf("normal 10%% tier with dup = %+v, want Outcomes=1 Unflagged=0 hold", normal)
		}
		sumO, sumU := 0, 0
		for _, ts := range tiersWithDup {
			sumO += ts.Outcomes
			sumU += ts.Unflagged
		}
		if sumO != sc.Outcomes || sumU != sc.Unflagged {
			t.Fatalf("tier sums (%d,%d) != Score (%d,%d)", sumO, sumU, sc.Outcomes, sc.Unflagged)
		}
	})
}
