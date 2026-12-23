package pdi

import (
	"slices"
	"strings"
	"testing"
)

func sampleDoc() string {
	doc, err := RenderDoc(PDI{
		ID:      "P0001",
		Title:   "Slow board load",
		Slug:    "slow-board-load",
		Project: "z-nile",
		Status:  StatusOpen,
		Created: "2026-12-23",
	}, "Board feels slow.", []string{"Is it IO bound?"})
	if err != nil {
		panic(err)
	}
	return doc
}

func sampleReport() string {
	return `# Report: P0001

## Scope
Read-only investigation for P0001.

## Findings
### Measurements
12ms scan time.

### Code inspection
Checked commands.go.

### Logs
none — no warnings.

### Web research & prior art
Reviewed RFC style docs.

## Recommendation
promote — reproducible latency.
`
}

func TestIDAndSlugHelpers(t *testing.T) {
	t.Parallel()
	if !IsID("P0001") || IsID("p0001") || IsID("P001") || IsID("P00001") || IsID("f0001") {
		t.Fatal("IsID mismatch")
	}
	if !ValidSlug("slow-board-2") || ValidSlug("Slow") || ValidSlug("a_b") || ValidSlug("1abc") || ValidSlug("") {
		t.Fatal("ValidSlug mismatch")
	}
	if !ValidStatus(StatusOpen) || !ValidStatus(StatusReported) || !ValidStatus(StatusPromoted) || !ValidStatus(StatusClosed) || ValidStatus("bogus") {
		t.Fatal("ValidStatus mismatch")
	}
	if got := FormatID(7); got != "P0007" {
		t.Fatalf("FormatID(7) = %q", got)
	}
	if got := NextNumber([]string{"P0002", "P0010", "invalid", "P0005"}); got != 11 {
		t.Fatalf("NextNumber = %d, want 11", got)
	}
	if got := NextNumber(nil); got != 1 {
		t.Fatalf("NextNumber(nil) = %d, want 1", got)
	}
	if got := SlugToTitle("slow-board-load"); got != "Slow board load" {
		t.Fatalf("SlugToTitle = %q", got)
	}
	if got := DocPath(".trackers/z-nile/", "P0001"); got != ".trackers/z-nile/pdis/P0001/P0001.md" {
		t.Fatalf("DocPath = %q", got)
	}
	if got := ReportPath(".trackers/z-nile", "P0001"); got != ".trackers/z-nile/pdis/P0001/report.md" {
		t.Fatalf("ReportPath = %q", got)
	}
}

func TestParseDocValidation(t *testing.T) {
	t.Parallel()
	p, err := ParseDoc(sampleDoc())
	if err != nil {
		t.Fatalf("ParseDoc valid failed: %v", err)
	}
	if p.ID != "P0001" || p.Status != StatusOpen || p.Slug != "slow-board-load" {
		t.Fatalf("unexpected parsed PDI: %+v", p)
	}

	cases := []struct {
		name string
		doc  string
	}{
		{"missing opener", "id: P0001\n---\n"},
		{"unclosed", "---\nid: P0001\n"},
		{"unknown key", strings.Replace(sampleDoc(), "slug: slow-board-load", "slug: slow-board-load\nextra: x", 1)},
		{"duplicate key", strings.Replace(sampleDoc(), "slug: slow-board-load", "slug: slow-board-load\nslug: other", 1)},
		{"bad status", strings.Replace(sampleDoc(), "status: open", "status: bogus", 1)},
		{"stray promoted_issue", strings.Replace(sampleDoc(), "promoted_issue:", "promoted_issue: f0001", 1)},
		{"stray close_reason", strings.Replace(sampleDoc(), "close_reason:", "close_reason: nope", 1)},
		{"promoted missing issue", strings.Replace(sampleDoc(), "status: open", "status: promoted", 1)},
		{"promoted bad issue", strings.Replace(strings.Replace(sampleDoc(), "status: open", "status: promoted", 1), "promoted_issue:", "promoted_issue: x9999", 1)},
		{"closed missing reason", strings.Replace(sampleDoc(), "status: open", "status: closed", 1)},
	}
	for _, tc := range cases {
		if _, err := ParseDoc(tc.doc); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}
}

func TestValidateReport(t *testing.T) {
	t.Parallel()
	if probs := ValidateReport(sampleReport()); len(probs) != 0 {
		t.Fatalf("valid report reported problems: %v", probs)
	}
	tmpl := RenderReportTemplate("P0001", "Slow board load")
	if probs := ValidateReport(tmpl); len(probs) == 0 {
		t.Fatal("unfilled template must fail validation")
	}
	for _, missing := range []string{"## Scope", "## Findings", "### Measurements", "### Code inspection", "### Logs", "### Web research & prior art", "## Recommendation"} {
		bad := strings.Replace(sampleReport(), missing, "## Other", 1)
		if probs := ValidateReport(bad); len(probs) == 0 {
			t.Errorf("missing %q should fail validation", missing)
		}
	}
	// Empty section fails.
	empty := strings.Replace(sampleReport(), "12ms scan time.", "   ", 1)
	if probs := ValidateReport(empty); len(probs) == 0 {
		t.Fatal("empty Measurements section should fail validation")
	}
}

func TestTransitions(t *testing.T) {
	t.Parallel()
	doc := sampleDoc()
	// Cannot promote from open.
	if _, err := TransitionPromoted(doc, "f0100", ".trackers/z-nile/pdis/P0001/report.md"); err == nil {
		t.Fatal("expected promote from open to fail")
	}
	reported, err := TransitionReported(doc, "Latency measured at 12ms.")
	if err != nil {
		t.Fatalf("TransitionReported failed: %v", err)
	}
	p, err := ParseDoc(reported)
	if err != nil || p.Status != StatusReported {
		t.Fatalf("expected reported, got %+v err=%v", p, err)
	}
	if !strings.Contains(p.Body, "Latency measured at 12ms.") {
		t.Fatalf("missing evidence summary in body:\n%s", p.Body)
	}

	promoted, err := TransitionPromoted(reported, "f0100", ".trackers/z-nile/pdis/P0001/report.md")
	if err != nil {
		t.Fatalf("TransitionPromoted failed: %v", err)
	}
	p, err = ParseDoc(promoted)
	if err != nil || p.Status != StatusPromoted || p.PromotedIssue != "f0100" {
		t.Fatalf("unexpected promoted doc: %+v err=%v", p, err)
	}
	if _, err := TransitionReported(promoted, "x"); err == nil {
		t.Fatal("expected report on promoted to fail")
	}
	if _, err := TransitionClosed(promoted, "x"); err == nil {
		t.Fatal("expected close on promoted to fail")
	}

	closed, err := TransitionClosed(doc, "not worth pursuing")
	if err != nil {
		t.Fatalf("TransitionClosed failed: %v", err)
	}
	p, err = ParseDoc(closed)
	if err != nil || p.Status != StatusClosed || p.CloseReason != "not worth pursuing" {
		t.Fatalf("unexpected closed doc: %+v err=%v", p, err)
	}
	if _, err := TransitionClosed(doc, "   "); err == nil {
		t.Fatal("expected blank reason to fail")
	}
	if _, err := TransitionClosed(doc, "a\nb"); err == nil {
		t.Fatal("expected multiline reason to fail")
	}
	if _, err := TransitionClosed(closed, "again"); err == nil {
		t.Fatal("expected close on closed to fail")
	}
}

func TestValidateDiff(t *testing.T) {
	t.Parallel()
	dir := ".trackers/z-nile/pdis/P0001"
	if probs := ValidateDiff([]string{dir + "/P0001.md", dir + "/report.md"}, dir); len(probs) != 0 {
		t.Fatalf("expected valid diff, got %v", probs)
	}
	bad := []string{
		"README.md",
		dir + "/../P0002/P0002.md",
		"/etc/passwd",
		`a\b`,
		dir + "//report.md",
		".models.toml",
		dir + "/.luaurc",
	}
	probs := ValidateDiff(bad, dir)
	if len(probs) != len(bad) {
		t.Fatalf("got %d problems (%v), want %d", len(probs), probs, len(bad))
	}
	for _, p := range bad {
		if !slices.ContainsFunc(probs, func(msg string) bool { return strings.Contains(msg, p) }) {
			t.Errorf("problems %v did not name offending path %q", probs, p)
		}
	}
}

func TestFormatListAndPromoteDesc(t *testing.T) {
	t.Parallel()
	out := FormatList([]Entry{
		{ID: "P0002", Project: "pickman", DocData: PDI{Status: StatusPromoted, Title: "Ghost turn", PromotedIssue: "d0042"}},
		{ID: "P0001", Project: "z-nile", DocData: PDI{Status: StatusOpen, Title: "Slow board"}},
	})
	want := "P0001\topen\tz-nile\tSlow board\nP0002\tpromoted\tpickman\tGhost turn\td0042\n"
	if out != want {
		t.Fatalf("FormatList:\ngot:  %q\nwant: %q", out, want)
	}
	desc := PromoteDesc("Slow board", "P0001", ".trackers/z-nile/pdis/P0001/report.md")
	if desc != "Slow board (from P0001: .trackers/z-nile/pdis/P0001/report.md)" {
		t.Fatalf("PromoteDesc = %q", desc)
	}
}
