package briefs

import (
	"strings"
	"testing"
)

func TestReadSteelmanBasicAndContinuation(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"## Solution",
		"Do it.",
		"",
		"## Steelman",
		"Premise: the ask assumes `foo.go`",
		"exists already.",
		"",
		"Simpler: edit the skill",
		"directly.",
		"",
		"## Design",
		"Details.",
	}, "\n")
	s := ReadSteelman(doc)
	if s.Sections != 1 || len(s.Problems) != 0 {
		t.Fatalf("unexpected sections/problems: %+v", s)
	}
	if s.Premise != "the ask assumes `foo.go` exists already." {
		t.Fatalf("premise = %q", s.Premise)
	}
	if s.Simpler != "edit the skill directly." {
		t.Fatalf("simpler = %q", s.Simpler)
	}
}

func TestReadSteelmanIgnoresCommentsFencesBulletsAndSubheadings(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"## Steelman",
		"<!-- Simpler: in comment -->",
		"<!--",
		"Premise: multi-line comment",
		"-->",
		"```md",
		"Premise: fenced",
		"Simpler: fenced",
		"```",
		"- Premise: bullet",
		"- Simpler: bullet",
		"## Design",
		"### Steelman",
		"Simpler: under design",
	}, "\n")
	s := ReadSteelman(doc)
	if s.Sections != 1 {
		t.Fatalf("sections = %d, want 1", s.Sections)
	}
	if s.Premise != "" || s.Simpler != "" {
		t.Fatalf("expected empty labels, got %+v", s)
	}
	if len(s.Problems) != 0 {
		t.Fatalf("unexpected problems: %v", s.Problems)
	}
}

func TestReadSteelmanKeepsTextAroundInlineComment(t *testing.T) {
	t.Parallel()
	doc := "## Steelman\nSimpler: <!-- note -->keep this\n"
	s := ReadSteelman(doc)
	if s.Simpler != "keep this" {
		t.Fatalf("simpler = %q, want %q", s.Simpler, "keep this")
	}
}

func TestReadSteelmanProblems(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"## Steelman",
		"Premise: none found",
		"Premise: second one",
		"## Steelman",
		"Simpler: first",
		"Simpler: second",
	}, "\n")
	s := ReadSteelman(doc)
	if s.Sections != 2 {
		t.Fatalf("sections = %d, want 2", s.Sections)
	}
	if s.Premise != "none found" || s.Simpler != "first" {
		t.Fatalf("expected first values kept, got %+v", s)
	}
	want := []string{
		`the document has 2 "## Steelman" sections; keep one`,
		`"Premise:" is given twice`,
		`"Simpler:" is given twice`,
	}
	if strings.Join(s.Problems, "|") != strings.Join(want, "|") {
		t.Fatalf("problems = %v, want %v", s.Problems, want)
	}
}

func TestPremiseHolds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text string
		want bool
	}{
		{"", false},
		{"   ", false},
		{"no evidence here", false},
		{"`` empty backticks", false},
		{`"" empty quotes`, false},
		{"none found", true},
		{"None found: checked origin/main", true},
		{"  NONE FOUND.", true},
		{"see `file.go` line 1", true},
		{`quoted "line here" in doc`, true},
	}
	for _, tc := range cases {
		if got := PremiseHolds(tc.text); got != tc.want {
			t.Errorf("PremiseHolds(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestReadAvoidWellFormedAndMalformed(t *testing.T) {
	t.Parallel()
	good := strings.Join([]string{
		"## Avoid / Tried & rejected",
		"<!-- comment allowed -->",
		"- 2026-11-23, f0437 G40: clipping text.",
		"  Keep it whole.",
		"",
	}, "\n")
	a := ReadAvoid(good)
	if a.Sections != 1 || len(a.Problems) != 0 || len(a.Entries) != 1 {
		t.Fatalf("unexpected good Avoid: %+v", a)
	}
	if a.Entries[0].Line != 3 || a.Entries[0].Date != "2026-11-23" || a.Entries[0].Ref != "f0437 G40" {
		t.Fatalf("unexpected entry: %+v", a.Entries[0])
	}
	if a.Entries[0].Text != "clipping text. Keep it whole." {
		t.Fatalf("entry text = %q", a.Entries[0].Text)
	}

	bad := strings.Join([]string{
		"## Avoid / Tried & rejected",
		"  orphan continuation",
		"- 2026-02-30, f0001: impossible date",
		"- 2026-11-23, f0002: ",
		"## Avoid / Tried & rejected",
	}, "\n")
	b := ReadAvoid(bad)
	if b.Sections != 2 || len(b.Entries) != 0 {
		t.Fatalf("unexpected bad Avoid: %+v", b)
	}
	if len(b.Problems) != 6 {
		t.Fatalf("expected 6 problems (doubled + 3 bad lines + 2 empty sections), got %d: %v", len(b.Problems), b.Problems)
	}
}

func TestAgentFiled(t *testing.T) {
	t.Parallel()
	if AgentFiled("## Problem\nhi\n") {
		t.Fatal("expected false")
	}
	if AgentFiled("<!--\n## Filed by (agent)\n-->\n") {
		t.Fatal("expected false inside comment")
	}
	if AgentFiled("```\n## Filed by (agent)\n```\n") {
		t.Fatal("expected false inside fence")
	}
	if !AgentFiled("## Problem\nhi\n\n## Filed by (agent)\nsource\n") {
		t.Fatal("expected true")
	}
}
