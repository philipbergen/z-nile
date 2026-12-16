package handoff

// f0627 AC1: the handoff.md format. check.sh copies this file into z-nile/go/internal/handoff (a copy of the module
// under z-nile/.cache) and runs its TestF0627 cases there.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// entry builds one well-formed entry with body lines of filler in its last part.
func entry(heading string, filler int) string {
	var b strings.Builder
	b.WriteString("## " + heading + "\n")
	b.WriteString("### Decided and why\n- kept the reader pure: the stop and the landing share it\n")
	b.WriteString("### Done and left\n- the reader is done; the stop report is left\n")
	b.WriteString("### Key files\n- `z-nile/go/internal/handoff/handoff.go`\n")
	b.WriteString("### Tried and failed\n")
	if filler == 0 {
		b.WriteString("none\n")
	}
	for i := range filler {
		fmt.Fprintf(&b, "- attempt %d failed\n", i+1)
	}
	return b.String()
}

func has(t *testing.T, problems []string, needles ...string) {
	t.Helper()
	all := strings.Join(problems, "\n")
	for _, n := range needles {
		if !strings.Contains(all, n) {
			t.Errorf("no problem says %q; got:\n%s", n, all)
		}
	}
}

func TestF0627PartsCapAndKinds(t *testing.T) {
	if Parts != [4]string{"Decided and why", "Done and left", "Key files", "Tried and failed"} {
		t.Errorf("Parts = %q", Parts)
	}
	if MaxLines != 60 {
		t.Errorf("MaxLines = %d, want 60", MaxLines)
	}
	if Kinds != [3]string{"stop", "quota", "step"} {
		t.Errorf("Kinds = %q", Kinds)
	}
	if FileName != "handoff.md" {
		t.Errorf("FileName = %q", FileName)
	}
}

func TestF0627ParseReadsAppendedEntries(t *testing.T) {
	text := "# Handoff: R0120\n\n" + entry("2026-12-15, c0230, stop", 0) + "\n" + entry("2026-12-16, c0231, quota", 2) + "\n" +
		entry("2026-12-16, c0231, step", 1) + "\n"
	entries, problems := Parse(text)
	if len(problems) != 0 {
		t.Fatalf("problems on a good file: %q", problems)
	}
	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(entries))
	}
	first := entries[0]
	if first.Line != 3 || first.Date != "2026-12-15" || first.Issue != "c0230" || first.Kind != "stop" {
		t.Errorf("first entry = %+v", first)
	}
	if first.Parts[0] != "- kept the reader pure: the stop and the landing share it" || first.Parts[3] != "none" {
		t.Errorf("first entry's parts = %q", first.Parts)
	}
	if first.Lines != 9 {
		t.Errorf("first entry's lines = %d, want 9 (its heading to its last non-blank line)", first.Lines)
	}
	if entries[1].Parts[3] != "- attempt 1 failed\n- attempt 2 failed" {
		t.Errorf("second entry's Tried and failed = %q", entries[1].Parts[3])
	}
	if got := entries[2].Heading(); got != "2026-12-16, c0231, step" {
		t.Errorf("Heading() = %q", got)
	}
	last, ok := Latest(text)
	if !ok || last.Kind != "step" || last.Line != entries[2].Line {
		t.Errorf("Latest = %+v, %v", last, ok)
	}
	if _, ok := Latest("# Handoff\n"); ok {
		t.Error("Latest found an entry in a file with none")
	}
	// CRLF line ends read the same
	if e, p := Parse(strings.ReplaceAll(text, "\n", "\r\n")); len(p) != 0 || len(e) != 3 {
		t.Errorf("CRLF: %d entries, problems %q", len(e), p)
	}
}

func TestF0627ParseCapsEachEntryAtSixtyLines(t *testing.T) {
	// 8 lines of heading and parts, then filler: 52 filler lines make 60, 53 make 61
	at, p := Parse(entry("2026-12-15, c0230, stop", 52))
	if len(p) != 0 || at[0].Lines != 60 {
		t.Fatalf("a 60-line entry: lines %d, problems %q", at[0].Lines, p)
	}
	_, p = Parse(entry("2026-12-15, c0230, stop", 53))
	has(t, p, "entry at line 1 has 61 lines; the cap is 60")
	// the cap is per entry: two entries of 60 lines each pass
	two := entry("2026-12-15, c0230, stop", 52) + "\n" + entry("2026-12-16, c0230, stop", 52)
	if _, p := Parse(two); len(p) != 0 {
		t.Errorf("two 60-line entries: %q", p)
	}
	// trailing blank lines are not counted
	if at, p := Parse(entry("2026-12-15, c0230, stop", 52) + "\n\n\n"); len(p) != 0 || at[0].Lines != 60 {
		t.Errorf("trailing blanks: lines %d, problems %q", at[0].Lines, p)
	}
}

func TestF0627ParseNamesEveryBrokenRule(t *testing.T) {
	good := entry("2026-12-15, c0230, stop", 0)
	cases := []struct {
		name, text string
		want       []string
	}{
		{"empty", "", []string{"handoff.md holds no entry"}},
		{"bad heading", strings.Replace(good, "2026-12-15, c0230, stop", "2026-12-15 c0230 stop", 1),
			[]string{`line 1: "## 2026-12-15 c0230 stop" is not an entry heading (## YYYY-MM-DD, <issue>, <stop|quota|step>)`}},
		{"bad kind", strings.Replace(good, ", stop", ", crash", 1), []string{"is not an entry heading"}},
		{"not a date", strings.Replace(good, "2026-12-15", "2026-02-30", 1), []string{"is not an entry heading"}},
		{"text before the first entry", "notes\n" + good, []string{`line 1: "notes" comes before the first entry`}},
		{"two titles", "# Handoff\n# Again\n" + good, []string{`line 2: "# Again" comes before the first entry`}},
		{"missing part", strings.Replace(good, "### Key files\n- `z-nile/go/internal/handoff/handoff.go`\n", "", 1),
			[]string{`"### Tried and failed" where "### Key files" comes`, `entry at line 1 lacks "### Tried and failed"`}},
		{"parts out of order", strings.Replace(strings.Replace(good, "### Done and left", "### X", 1), "### Decided and why", "### Done and left", 1),
			[]string{`line 2: "### Done and left" where "### Decided and why" comes`}},
		{"part twice", good + "### Tried and failed\nagain\n", []string{`"### Tried and failed" where no further part comes`}},
		{"empty part", strings.Replace(good, "- the reader is done; the stop report is left\n", "", 1),
			[]string{`entry at line 1: "### Done and left" is empty: write none when it has nothing`}},
		{"text before the first part", strings.Replace(good, "### Decided and why", "stray\n### Decided and why", 1),
			[]string{`line 2: text before "### Decided and why"`}},
		{"out of date order", entry("2026-12-16, c0230, stop", 0) + entry("2026-12-15, c0230, stop", 0),
			[]string{"the entry dated 2026-12-15 comes after one dated 2026-12-16: entries are appended, oldest first"}},
		{"unclosed fence", strings.Replace(good, "none\n", "```\nnone\n", 1), []string{"a fenced block is never closed"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, p := Parse(c.text)
			if len(p) == 0 {
				t.Fatalf("no problem for %q", c.text)
			}
			has(t, p, c.want...)
		})
	}
	// a heading inside a fenced block is text, not a part or an entry
	fenced := strings.Replace(good, "none\n", "```\n## 2026-01-01, c0001, stop\n### Decided and why\n```\n", 1)
	if e, p := Parse(fenced); len(p) != 0 || len(e) != 1 || !strings.Contains(e[0].Parts[3], "### Decided and why") {
		t.Errorf("fenced headings: %d entries, problems %q", len(e), p)
	}
}

func TestF0627RenderShowsTheFourParts(t *testing.T) {
	got := Render(2, [4]string{"kept it pure", "", "  `a.go`  ", "retried the lock"})
	want := "## Decided and why\nkept it pure\n\n## Done and left\nnone\n\n## Key files\n`a.go`\n\n## Tried and failed\nretried the lock\n"
	if got != want {
		t.Errorf("Render(2) =\n%s\nwant\n%s", got, want)
	}
	if !strings.HasPrefix(Render(3, [4]string{}), "### Decided and why\nnone\n") {
		t.Errorf("Render(3) = %q", Render(3, [4]string{}))
	}
	if NoteProblems(Render(2, [4]string{})) != nil {
		t.Errorf("a rendered note has problems: %q", NoteProblems(Render(2, [4]string{})))
	}
}

func TestF0627NoteProblems(t *testing.T) {
	note := "# Escalation: R0120\nReason: red-gate\n\n## Question\nWhich?\n\n" + Render(2, [4]string{"a", "b", "c", "d"}) + "\n## Options\n- retry (recommended)\n"
	if p := NoteProblems(note); len(p) != 0 {
		t.Fatalf("a note with the four parts: %q", p)
	}
	if p := NoteProblems(strings.Replace(note, "## Key files\nc\n\n", "", 1)); !slices.ContainsFunc(p, func(s string) bool {
		return strings.Contains(s, `the note lacks "Key files"`)
	}) {
		t.Errorf("missing part: %q", p)
	}
	twice := note + "\n## Done and left\nagain\n"
	has(t, NoteProblems(twice), `"Done and left" is given 2 times`)
	swapped := strings.Replace(strings.Replace(note, "## Decided and why", "## TMP", 1), "## Done and left", "## Decided and why", 1)
	swapped = strings.Replace(swapped, "## TMP", "## Done and left", 1)
	has(t, NoteProblems(swapped), `"Done and left" comes before the part it follows`)
	long := "## Decided and why\na\n## Done and left\nb\n## Key files\nc\n## Tried and failed\n" + strings.Repeat("- x\n", 53) + "## Options\n- retry\n"
	if p := NoteProblems(long); len(p) != 0 {
		t.Errorf("a note whose four parts take 60 lines: %q", p)
	}
	over := strings.Replace(long, "## Options", "- y\n## Options", 1)
	has(t, NoteProblems(over), "the four parts run to 61 lines; the cap is 60")
	// a part heading inside a fenced block is not a part
	fenced := "```\n## Decided and why\n## Done and left\n## Key files\n## Tried and failed\n```\n"
	has(t, NoteProblems(fenced), `the note lacks "Decided and why"`)
}

func TestF0627TheTwoSentences(t *testing.T) {
	for _, n := range []string{"`handoff.md`", "Tried and failed", "what differs this time", "`./zn stop`"} {
		if !strings.Contains(ReadFirst, n) {
			t.Errorf("ReadFirst lacks %q", n)
		}
	}
	for _, n := range []string{"`./zn stop`", "quota", "dispatched step", "`## YYYY-MM-DD, <the layer's issue>, <stop|quota|step>`",
		fmt.Sprint(MaxLines), "never editing an earlier entry", "`./zn commit`"} {
		if !strings.Contains(WriteAtStop, n) {
			t.Errorf("WriteAtStop lacks %q", n)
		}
	}
	for _, p := range Parts {
		if !strings.Contains(WriteAtStop, "`### "+p+"`") {
			t.Errorf("WriteAtStop lacks the part %q", p)
		}
	}
}
