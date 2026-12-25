package tributaryplan

import (
	"slices"
	"strings"
	"testing"
)

func TestValidTributaryNameAndPaths(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile", ".trackers/pickman"}
	for _, good := range []string{"a", "pipeline", "alpha-work", "tier2-ops"} {
		if err := ValidTributaryName(good); err != nil {
			t.Errorf("ValidTributaryName(%q) unexpected error: %v", good, err)
		}
		rel, err := PlanRelPath(roots[0], good)
		if err != nil {
			t.Errorf("PlanRelPath(%q, %q) unexpected error: %v", roots[0], good, err)
		}
		gotRoot, gotTrib, ok := ParsePlanPath(rel, roots)
		if !ok || gotRoot != roots[0] || gotTrib != good {
			t.Errorf("ParsePlanPath(%q) = (%q, %q, %v), want (%q, %q, true)", rel, gotRoot, gotTrib, ok, roots[0], good)
		}
	}
	for _, bad := range []string{"", "Pipeline", "alpha--work", "-alpha", "alpha-", "a_b", "backlog", "active", "done", "closed", "retired", "unsorted", "earlier-work", "all"} {
		if err := ValidTributaryName(bad); err == nil {
			t.Errorf("ValidTributaryName(%q) succeeded, want error", bad)
		}
		if _, err := PlanRelPath(roots[0], bad); err == nil {
			t.Errorf("PlanRelPath(%q, %q) succeeded, want error", roots[0], bad)
		}
	}
	for _, badRoot := range []string{"", "/.trackers/z-nile", ".trackers/z-nile/", ".trackers/../x", ".trackers//z-nile", `.trackers\z-nile`} {
		if _, err := PlanRelPath(badRoot, "pipeline"); err == nil {
			t.Errorf("PlanRelPath(%q, pipeline) succeeded, want error", badRoot)
		}
	}
	for _, badPath := range []string{
		"",
		"/.trackers/z-nile/plans/pipeline.toml",
		".trackers/z-nile/plans/sub/pipeline.toml",
		".trackers/z-nile/plans/pipeline.md",
		".trackers/z-nile/plans/done.toml",
		".trackers/z-nile/plans/Bad.toml",
		".trackers/z-nile/plans/../plans/pipeline.toml",
		".trackers/other/plans/pipeline.toml",
		".trackers/z-nile/plans/a--b.toml",
	} {
		if _, _, ok := ParsePlanPath(badPath, roots); ok {
			t.Errorf("ParsePlanPath(%q) returned ok=true, want false", badPath)
		}
	}
}

func TestParseAndFormat(t *testing.T) {
	t.Parallel()
	empty := Format("pipeline", nil)
	p, err := Parse(empty)
	if err != nil {
		t.Fatalf("Parse empty formatted plan failed: %v", err)
	}
	if len(p.Order) != 0 {
		t.Fatalf("empty order = %v, want []", p.Order)
	}
	if !strings.Contains(empty, "order = []\n") {
		t.Fatalf("Format empty = %q, want order = []", empty)
	}

	want := []string{"R0050", "f0612", "c0010", "d0020"}
	formatted := Format("pipeline", want)
	p, err = Parse(formatted)
	if err != nil {
		t.Fatalf("Parse formatted plan failed: %v", err)
	}
	if !slices.Equal(p.Order, want) {
		t.Fatalf("Parse order = %v, want %v", p.Order, want)
	}

	cases := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"crlf", "order = [\"f0010\"]\r\n", "CRLF"},
		{"invalid toml", "order = [\n", "TOML"},
		{"unknown key", "order = []\nextra = 1\n", "extra"},
		{"missing order", "# nothing\n", "order"},
		{"non-array order", "order = \"f0010\"\n", "array"},
		{"non-string entry", "order = [123]\n", "string"},
		{"bad id syntax", "order = [\"x0010\"]\n", "x0010"},
		{"short id", "order = [\"f10\"]\n", "f10"},
		{"duplicate", "order = [\"f0010\", \"R0020\", \"f0010\"]\n", "positions 1 and 3"},
		{"subtable", "order = []\n[sub]\na = 1\n", "sub"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse(tc.input)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Parse(%q) err = %v, want substring %q", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestRank(t *testing.T) {
	t.Parallel()
	cands := []Candidate{
		{ID: "f0050", Band: 1, Unblocks: 9, Eligible: false}, // listed first, ineligible -> dropped
		{ID: "f0070", Band: 0, Unblocks: 5, Eligible: false}, // listed second, ineligible -> dropped
		{ID: "f0060", Band: 0, Unblocks: 0, Eligible: true},  // listed third -> comes 1st
		{ID: "f0010", Band: 0, Unblocks: 3, Eligible: true},  // unlisted, highest unblocks -> comes 2nd
		{ID: "R0020", Band: 0, Unblocks: 0, Eligible: true},  // unlisted, band 0, tie-break ID before f0030
		{ID: "f0030", Band: 0, Unblocks: 0, Eligible: true},
		{ID: "f0040", Band: 1, Unblocks: 10, Eligible: true}, // unlisted, band 1 -> after band 0
		{ID: "f0010", Band: 9, Unblocks: 0, Eligible: true},  // duplicate candidate -> keep first
	}
	got := Rank(cands, []string{"f0050", "f0070", "f0060", "f0060", "f9999"})
	want := []string{"f0060", "f0010", "R0020", "f0030", "f0040"}
	if !slices.Equal(got, want) {
		t.Fatalf("Rank = %v, want %v", got, want)
	}

	gotEmpty := Rank(cands, nil)
	wantEmpty := []string{"f0010", "R0020", "f0030", "f0060", "f0040"}
	if !slices.Equal(gotEmpty, wantEmpty) {
		t.Fatalf("Rank(empty plan) = %v, want %v", gotEmpty, wantEmpty)
	}

	// Band 0 with unblocks 0 beats band 1 with unblocks 10.
	if got := Rank([]Candidate{
		{ID: "f0010", Band: 1, Unblocks: 10, Eligible: true},
		{ID: "f0020", Band: 0, Unblocks: 0, Eligible: true},
	}, nil); !slices.Equal(got, []string{"f0020", "f0010"}) {
		t.Fatalf("Rank band ordering = %v, want [f0020 f0010]", got)
	}
}

func TestMutations(t *testing.T) {
	t.Parallel()
	got, err := ApplySet([]string{"f0020", "f0010"})
	if err != nil || !slices.Equal(got, []string{"f0020", "f0010"}) {
		t.Fatalf("ApplySet = %v, %v", got, err)
	}
	if _, err := ApplySet([]string{"f0010", "f0010"}); err == nil {
		t.Fatal("ApplySet accepted duplicate")
	}
	if _, err := ApplySet([]string{"bad"}); err == nil {
		t.Fatal("ApplySet accepted bad id")
	}

	// Add append, before, after.
	got, err = ApplyAdd(got, "f0030", "", "")
	if err != nil || !slices.Equal(got, []string{"f0020", "f0010", "f0030"}) {
		t.Fatalf("ApplyAdd append = %v, %v", got, err)
	}
	got, err = ApplyAdd(got, "f0040", "f0010", "")
	if err != nil || !slices.Equal(got, []string{"f0020", "f0040", "f0010", "f0030"}) {
		t.Fatalf("ApplyAdd before = %v, %v", got, err)
	}
	got, err = ApplyAdd(got, "f0050", "", "f0010")
	if err != nil || !slices.Equal(got, []string{"f0020", "f0040", "f0010", "f0050", "f0030"}) {
		t.Fatalf("ApplyAdd after = %v, %v", got, err)
	}
	if _, err := ApplyAdd(got, "f0010", "", ""); err == nil {
		t.Fatal("ApplyAdd accepted duplicate")
	}
	if _, err := ApplyAdd(got, "f0060", "f0010", "f0020"); err == nil {
		t.Fatal("ApplyAdd accepted both before and after")
	}
	if _, err := ApplyAdd(got, "f0060", "f0999", ""); err == nil {
		t.Fatal("ApplyAdd accepted missing anchor")
	}
	if _, err := ApplyAdd(got, "f0060", "f0060", ""); err == nil {
		t.Fatal("ApplyAdd accepted self anchor")
	}

	// Move top, bottom, before, after.
	got, err = ApplyMove(got, "f0010", "", "", true, false)
	if err != nil || !slices.Equal(got, []string{"f0010", "f0020", "f0040", "f0050", "f0030"}) {
		t.Fatalf("ApplyMove top = %v, %v", got, err)
	}
	got, err = ApplyMove(got, "f0010", "", "", false, true)
	if err != nil || !slices.Equal(got, []string{"f0020", "f0040", "f0050", "f0030", "f0010"}) {
		t.Fatalf("ApplyMove bottom = %v, %v", got, err)
	}
	got, err = ApplyMove(got, "f0010", "f0040", "", false, false)
	if err != nil || !slices.Equal(got, []string{"f0020", "f0010", "f0040", "f0050", "f0030"}) {
		t.Fatalf("ApplyMove before = %v, %v", got, err)
	}
	got, err = ApplyMove(got, "f0010", "", "f0050", false, false)
	if err != nil || !slices.Equal(got, []string{"f0020", "f0040", "f0050", "f0010", "f0030"}) {
		t.Fatalf("ApplyMove after = %v, %v", got, err)
	}
	for _, tc := range []struct {
		name, id, before, after string
		top, bottom             bool
	}{
		{"no flag", "f0010", "", "", false, false},
		{"two flags", "f0010", "", "", true, true},
		{"self before", "f0010", "f0010", "", false, false},
		{"self after", "f0010", "", "f0010", false, false},
		{"missing target", "f0999", "", "", true, false},
		{"missing anchor", "f0010", "f0999", "", false, false},
		{"bad id", "nope", "", "", true, false},
	} {
		if _, err := ApplyMove(got, tc.id, tc.before, tc.after, tc.top, tc.bottom); err == nil {
			t.Errorf("ApplyMove(%s) succeeded, want error", tc.name)
		}
	}

	// Remove (including stale ID not validated against tracker here).
	got, err = ApplyRemove(got, "f0040")
	if err != nil || !slices.Equal(got, []string{"f0020", "f0050", "f0010", "f0030"}) {
		t.Fatalf("ApplyRemove = %v, %v", got, err)
	}
	if _, err := ApplyRemove(got, "f0999"); err == nil {
		t.Fatal("ApplyRemove accepted absent id")
	}
}
