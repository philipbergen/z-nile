package outcomes

// f0706 AC1 (sequestered): internal/outcomes owns the outcome ledger format, 30-day window, qualifying path filter
// (excluding watch-map metadata), strict parser/appender, shared Score/ByTier inclusion rule (per-record counting),
// reviewer miss share, per-risk-tier rates, and tighten/loosen recommendations, using only the Go standard library
// with every exported identifier documented in one line.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestF0706AC1_OutcomesCore(t *testing.T) {
	t.Parallel()
	const baseSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const altSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	mergedAt := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC).Unix()
	day := int64(86400)

	t.Run("qualifying paths include project src tests and z-nile go and exclude watch files tracker and docs", func(t *testing.T) {
		t.Parallel()
		homes := []string{"pickman", "z-nile", "snake"}
		cases := []struct {
			path string
			home string
			ok   bool
		}{
			{"pickman/src/server/Main.luau", "pickman", true},
			{"pickman/tests/unit/Maze.spec.luau", "pickman", true},
			{"snake/src/shared/Board.luau", "snake", true},
			{"z-nile/go/internal/outcomes/outcomes.go", "z-nile", true},
			{"z-nile/tests/acceptance/f0101/a_test.go", "z-nile", true},
			{"z-nile/tests/acceptance/c0120/watch.txt", "", false},
			{"z-nile/tests/tooling/live-cli.watch.txt", "", false},
			{".trackers/z-nile/issues/f0101/f0101.md", "", false},
			{".trackers/pickman/outcomes.md", "", false},
			{"tracker/next", "", false},
			{"pickman/.tracker/issues/f0101/f0101.md", "", false},
			{"z-nile/skills/zz-stats/SKILL.md", "", false},
			{"pickman/architecture.md", "", false},
			{"unknown/src/foo.luau", "", false},
		}
		for _, tc := range cases {
			home, ok := QualifyingPath(tc.path, homes)
			if ok != tc.ok || home != tc.home {
				t.Errorf("QualifyingPath(%q) = (%q, %v), want (%q, %v)", tc.path, home, ok, tc.home, tc.ok)
			}
		}
	})

	t.Run("risk and approval helpers normalize deterministically", func(t *testing.T) {
		t.Parallel()
		if got := HighestRisk([]string{"easy", "", "risky"}); got != "risky" {
			t.Errorf("HighestRisk = %q, want risky", got)
		}
		if got := HighestRisk([]string{"easy", ""}); got != "normal" {
			t.Errorf("HighestRisk empty = %q, want normal", got)
		}
		if got := HighestRisk(nil); got != "unknown" {
			t.Errorf("HighestRisk nil = %q, want unknown", got)
		}
		if got := HighestRisk([]string{"bogus"}); got != "unknown" {
			t.Errorf("HighestRisk bogus = %q, want unknown", got)
		}
		if got := FormatApproval("pre-code", true); got != "pre-code:approved" {
			t.Errorf("FormatApproval = %q", got)
		}
		if got := FormatApproval("", false); got != "unknown:unapproved" {
			t.Errorf("FormatApproval empty = %q", got)
		}
	})

	t.Run("window accepts exact 30-day bounds and rejects before or after", func(t *testing.T) {
		t.Parallel()
		if !WithinWindow(mergedAt, mergedAt) {
			t.Error("same timestamp must be within window")
		}
		if !WithinWindow(mergedAt, mergedAt+WindowDays*day) {
			t.Error("exact 30-day boundary must be within window")
		}
		if WithinWindow(mergedAt, mergedAt-1) {
			t.Error("before merge must be outside window")
		}
		if WithinWindow(mergedAt, mergedAt+WindowDays*day+1) {
			t.Error("30 days + 1 second must be outside window")
		}
	})

	t.Run("append format parse round-trip and strict refusals with rule anchors", func(t *testing.T) {
		t.Parallel()
		empty, err := Parse(Header)
		if err != nil || len(empty) != 0 {
			t.Fatalf("Parse(Header) = (%+v, %v), want empty nil", empty, err)
		}
		rec := Record{
			Merged:   baseSHA,
			MergedAt: mergedAt,
			FiledAt:  mergedAt + 2*day,
			Kind:     "revert",
			Ref:      "d0201",
			Risk:     "normal",
			Approval: "post-code:approved",
			Findings: []string{"R0101/final-review-001:F1[high]", "f0101/design-review-001:F2[medium]"},
			Flagged:  true,
			Summary:  "reverted bad maze clamp",
		}
		text, err := Append("", false, rec)
		if err != nil {
			t.Fatalf("Append first: %v", err)
		}
		if !strings.HasPrefix(text, Header) {
			t.Fatalf("output missing canonical header:\n%s", text)
		}
		got, err := Parse(text)
		if err != nil {
			t.Fatalf("Parse round-trip: %v", err)
		}
		if len(got) != 1 || got[0].Merged != baseSHA || got[0].Kind != "revert" || !got[0].Flagged || len(got[0].Findings) != 2 {
			t.Fatalf("unexpected parsed record: %+v", got)
		}
		noFind, err := Append("", false, Record{
			Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "incident", Ref: "d0202",
			Risk: "normal", Approval: "auto:unapproved", Flagged: false, Summary: "unflagged incident",
		})
		if err != nil {
			t.Fatalf("Append empty findings: %v", err)
		}
		if !strings.Contains(noFind, "| - | no |") {
			t.Fatalf("empty findings must serialize as '-' and flagged=false as 'no':\n%s", noFind)
		}
		if parsedNoFind, err := Parse(noFind); err != nil || len(parsedNoFind) != 1 || len(parsedNoFind[0].Findings) != 0 {
			t.Fatalf("Parse empty findings: (%+v, %v)", parsedNoFind, err)
		}
		if _, err := Append(text, true, rec); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			t.Errorf("duplicate (merged, kind, ref) must mention duplicate, got %v", err)
		}
		badCases := []struct {
			name   string
			rec    Record
			anchor string
		}{
			{"bad kind", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "typo", Ref: "d1", Risk: "normal", Approval: "auto:unapproved", Summary: "s"}, "kind"},
			{"bad risk", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "incident", Ref: "d1", Risk: "severe", Approval: "auto:unapproved", Summary: "s"}, "risk"},
			{"bad approval", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "incident", Ref: "d1", Risk: "easy", Approval: "auto", Summary: "s"}, "approval"},
			{"flagged without findings", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "incident", Ref: "d1", Risk: "easy", Approval: "auto:unapproved", Flagged: true, Summary: "s"}, "flagged"},
			{"outside window", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt + 31*day, Kind: "revert", Ref: "d1", Risk: "easy", Approval: "auto:unapproved", Summary: "s"}, "window"},
			{"pipe in summary", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "revert", Ref: "d1", Risk: "easy", Approval: "auto:unapproved", Summary: "a | b"}, "summary"},
			{"empty summary", Record{Merged: baseSHA, MergedAt: mergedAt, FiledAt: mergedAt, Kind: "revert", Ref: "d1", Risk: "easy", Approval: "auto:unapproved", Summary: " "}, "summary"},
			{"bad sha", Record{Merged: "zzzzzzz", MergedAt: mergedAt, FiledAt: mergedAt, Kind: "revert", Ref: "d1", Risk: "easy", Approval: "auto:unapproved", Summary: "s"}, "sha"},
		}
		for _, tc := range badCases {
			_, err := Append("", false, tc.rec)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.anchor) {
				t.Errorf("%s: got %v, want error containing %q", tc.name, err, tc.anchor)
			}
		}
		if _, err := Parse("# Outcomes\nstray line\n"); err == nil {
			t.Error("stray line must fail Parse")
		}
		if _, err := Parse(text + "stray\n"); err == nil {
			t.Error("trailing garbage must fail Parse")
		}
	})

	t.Run("score and tier share inclusion rule with per-record counting", func(t *testing.T) {
		t.Parallel()
		var changes []MergedChange
		mkSHA := func(prefix string, i int) string {
			return fmt.Sprintf("%s%039d", prefix, i)
		}
		// easy: 10 merged, 0 outcomes -> loosen
		for i := 0; i < 10; i++ {
			changes = append(changes, MergedChange{SHA: mkSHA("e", i), MergedAt: mergedAt, Risk: "easy", Approval: "auto:unapproved", HasTicket: true})
		}
		// normal: 5 merged, 1 unflagged outcome (20%) -> tighten (orphan altSHA and +40d n1 excluded from both Score and ByTier)
		for i := 0; i < 5; i++ {
			changes = append(changes, MergedChange{SHA: mkSHA("n", i), MergedAt: mergedAt, Risk: "normal", Approval: "post-code:approved", HasTicket: true})
		}
		// risky: 4 merged, 2 distinct outcomes on same SHA r0 -> per-record count=2, hold (insufficient data)
		for i := 0; i < 4; i++ {
			changes = append(changes, MergedChange{SHA: mkSHA("r", i), MergedAt: mergedAt, Risk: "risky", Approval: "pre-code:approved", HasTicket: true})
		}
		// unknown: 6 merged, 0 outcomes -> hold (unlinked changes)
		for i := 0; i < 6; i++ {
			changes = append(changes, MergedChange{SHA: mkSHA("u", i), MergedAt: mergedAt, Risk: "unknown", Approval: "unknown:unapproved", HasTicket: false})
		}
		recs := []Record{
			{Merged: mkSHA("n", 0), MergedAt: mergedAt, FiledAt: mergedAt + day, Kind: "fix-forward", Ref: "d0101", Risk: "normal", Approval: "post-code:approved", Flagged: false, Summary: "missed edge"},
			{Merged: mkSHA("r", 0), MergedAt: mergedAt, FiledAt: mergedAt + day, Kind: "incident", Ref: "d0102", Risk: "risky", Approval: "pre-code:approved", Findings: []string{"R0101/final-review-001:F1[high]"}, Flagged: true, Summary: "known risk"},
			{Merged: mkSHA("r", 0), MergedAt: mergedAt, FiledAt: mergedAt + 2*day, Kind: "post-merge-check", Ref: "d0105", Risk: "risky", Approval: "pre-code:approved", Flagged: false, Summary: "second outcome same sha"},
			{Merged: altSHA, MergedAt: mergedAt, FiledAt: mergedAt + day, Kind: "revert", Ref: "d0103", Risk: "normal", Approval: "post-code:approved", Flagged: false, Summary: "orphan"},
			{Merged: mkSHA("n", 1), MergedAt: mergedAt, FiledAt: mergedAt + 40*day, Kind: "revert", Ref: "d0104", Risk: "normal", Approval: "post-code:approved", Flagged: false, Summary: "late"},
		}
		sc := Score(changes, recs)
		if !sc.HasOutcomes || sc.Outcomes != 3 || sc.Flagged != 1 || sc.Unflagged != 2 || sc.Orphans != 1 || sc.OutOfWindow != 1 || sc.Merged != 25 {
			t.Fatalf("unexpected score: %+v", sc)
		}
		tiers := ByTier(changes, recs)
		sumOut, sumUnf := 0, 0
		byRisk := map[string]TierSummary{}
		for _, ts := range tiers {
			byRisk[ts.Risk] = ts
			sumOut += ts.Outcomes
			sumUnf += ts.Unflagged
		}
		if sumOut != sc.Outcomes || sumUnf != sc.Unflagged {
			t.Fatalf("ByTier sums (%d/%d) != Score (%d/%d)", sumOut, sumUnf, sc.Outcomes, sc.Unflagged)
		}
		if byRisk["easy"].Recommendation != "loosen" || byRisk["easy"].Rate != 0 {
			t.Errorf("easy tier = %+v, want loosen at 0", byRisk["easy"])
		}
		if byRisk["normal"].Recommendation != "tighten" || byRisk["normal"].Rate != 0.2 || byRisk["normal"].Outcomes != 1 || byRisk["normal"].Unflagged != 1 {
			t.Errorf("normal tier = %+v, want tighten at 0.2 outcomes=1 unflagged=1", byRisk["normal"])
		}
		if byRisk["risky"].Recommendation != "hold (insufficient data)" || byRisk["risky"].Outcomes != 2 {
			t.Errorf("risky tier = %+v, want hold (insufficient data) outcomes=2", byRisk["risky"])
		}
		if byRisk["unknown"].Recommendation != "hold (unlinked changes)" {
			t.Errorf("unknown tier = %+v, want hold (unlinked changes)", byRisk["unknown"])
		}
		// An unflagged outcome on a 20-change easy tier (5% rate) blocks loosen.
		var moreEasy []MergedChange
		for i := 0; i < 20; i++ {
			moreEasy = append(moreEasy, MergedChange{SHA: mkSHA("a", i), MergedAt: mergedAt, Risk: "easy", Approval: "auto:unapproved", HasTicket: true})
		}
		easyRecs := []Record{{Merged: mkSHA("a", 0), MergedAt: mergedAt, FiledAt: mergedAt + day, Kind: "revert", Ref: "d0901", Risk: "easy", Approval: "auto:unapproved", Flagged: false, Summary: "unflagged"}}
		easyTier := ByTier(moreEasy, easyRecs)[0]
		if easyTier.Recommendation != "hold" {
			t.Errorf("unflagged outcome at 5%% must hold, not loosen: %+v", easyTier)
		}
	})

	t.Run("stdlib-only imports and documented exported identifiers", func(t *testing.T) {
		t.Parallel()
		entries, err := os.ReadDir(".")
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		found := 0
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
				continue
			}
			found++
			f, err := parser.ParseFile(fset, filepath.Clean(ent.Name()), nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parse %s: %v", ent.Name(), err)
			}
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if strings.HasPrefix(p, "znile") || strings.Contains(p, ".") {
					t.Errorf("%s imports non-stdlib package %q", ent.Name(), p)
				}
			}
			for _, decl := range f.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Name.IsExported() && d.Doc == nil {
						t.Errorf("%s: exported func %s lacks doc comment", ent.Name(), d.Name.Name)
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						switch s := spec.(type) {
						case *ast.TypeSpec:
							if s.Name.IsExported() && d.Doc == nil && s.Doc == nil {
								t.Errorf("%s: exported type %s lacks doc comment", ent.Name(), s.Name.Name)
							}
						case *ast.ValueSpec:
							for _, n := range s.Names {
								if n.IsExported() && d.Doc == nil && s.Doc == nil {
									t.Errorf("%s: exported value %s lacks doc comment", ent.Name(), n.Name)
								}
							}
						}
					}
				}
			}
		}
		if found == 0 {
			t.Fatal("no non-test .go files found in internal/outcomes")
		}
	})
}
