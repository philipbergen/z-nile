package decisions

import (
	"strings"
	"testing"
)

func TestParseAndRenderRoundTrip(t *testing.T) {
	t.Parallel()
	sentinel := Render(Document{None: true})
	if sentinel != "# decisions\n\nNo interesting choices.\n" {
		t.Fatalf("unexpected sentinel render: %q", sentinel)
	}
	doc, probs := Parse(sentinel)
	if len(probs) != 0 {
		t.Fatalf("unexpected parse problems on sentinel: %v", probs)
	}
	if !doc.None || len(doc.Entries) != 0 {
		t.Fatalf("unexpected sentinel doc: %+v", doc)
	}

	text, id, err := Append(sentinel, "design", "2026-12-22", "Store in decisions.md", "choice", "Use sibling file", "Extend guesses.md", "Keeps approvals stable", "Adds one file", "none")
	if err != nil {
		t.Fatalf("Append D1 failed: %v", err)
	}
	if id != "D1" {
		t.Fatalf("expected D1, got %s", id)
	}
	text2, id2, err := Append(text, "implementation", "2026-12-23", "Line parser", "assumption", "Parse line by line", "Monolithic regex", "Clear errors", "More code", "G1, G2")
	if err != nil {
		t.Fatalf("Append D2 failed: %v", err)
	}
	if id2 != "D2" {
		t.Fatalf("expected D2, got %s", id2)
	}
	doc2, probs2 := Parse(text2)
	if len(probs2) != 0 {
		t.Fatalf("unexpected parse problems: %v", probs2)
	}
	if doc2.None || len(doc2.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %+v", doc2)
	}
	if got := Render(doc2); got != text2 {
		t.Fatalf("render round-trip mismatch:\ngot:\n%s\nwant:\n%s", got, text2)
	}
}

func TestParseRejectsInvalidForms(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		text string
		want string
	}{
		{"empty", "", "missing header"},
		{"wrong header", "# guesses\n", "first line must be"},
		{"header only", "# decisions\n", "must contain either"},
		{"mixed sentinel and entry", "# decisions\n\nNo interesting choices.\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "cannot mix"},
		{"gap in id", "# decisions\n\n## D2 | idea | 2026-12-22 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "out of sequence"},
		{"bad date", "# decisions\n\n## D1 | idea | 2026-02-30 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "calendar date"},
		{"non monotonic date", "# decisions\n\n## D1 | idea | 2026-12-23 | A\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n\n## D2 | design | 2026-12-22 | B\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "precedes previous"},
		{"pipe in title", "# decisions\n\n## D1 | idea | 2026-12-22 | A | B\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "title must not contain '|'"},
		{"placeholder alt none", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: none\n- Pros: c\n- Cons: d\n- Ref: none\n", "placeholder"},
		{"placeholder alt na", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: N/A\n- Pros: c\n- Cons: d\n- Ref: none\n", "placeholder"},
		{"placeholder alt dash", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: -\n- Pros: c\n- Cons: d\n- Ref: none\n", "placeholder"},
		{"bad trigger", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: hunch\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "invalid Trigger"},
		{"bad ref zero", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: guess\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: G01\n", "invalid"},
		{"dup ref", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: guess\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: G1, G1\n", "duplicated"},
		{"out of order field", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Choice: a\n- Trigger: choice\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "out of order"},
		{"missing field", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: choice\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n", "missing required field Ref"},
		{"unknown field", "# decisions\n\n## D1 | idea | 2026-12-22 | T\n- Trigger: choice\n- Extra: x\n- Choice: a\n- Alternatives: b\n- Pros: c\n- Cons: d\n- Ref: none\n", "unknown field"},
		{"unclosed fence", "# decisions\n\n```markdown\nfoo\n", "unclosed fenced code block"},
		{"stray text", "# decisions\n\nhello\n", "stray text"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, probs := Parse(tc.text)
			if len(probs) == 0 {
				t.Fatalf("expected parse error containing %q, got none", tc.want)
			}
			joined := strings.Join(probs, "; ")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("expected %q in problems %q", tc.want, joined)
			}
		})
	}
}

func TestMarkNoneAndAppendOnly(t *testing.T) {
	t.Parallel()
	s, err := MarkNone("")
	if err != nil {
		t.Fatalf("MarkNone empty failed: %v", err)
	}
	if _, err := MarkNone(s); err != nil {
		t.Fatalf("MarkNone sentinel idempotent failed: %v", err)
	}
	d1, _, err := Append(s, "idea", "2026-12-22", "First", "choice", "A", "B", "P", "C", "none")
	if err != nil {
		t.Fatalf("Append D1 failed: %v", err)
	}
	if _, err := MarkNone(d1); err == nil {
		t.Fatalf("expected MarkNone to refuse overwriting D1")
	}
	if err := VerifyAppendOnly(s, d1); err != nil {
		t.Fatalf("expected sentinel -> D1 to pass VerifyAppendOnly: %v", err)
	}
	if err := VerifyAppendOnly(d1, s); err == nil {
		t.Fatalf("expected D1 -> sentinel to fail VerifyAppendOnly")
	}
	d2, _, err := Append(d1, "design", "2026-12-22", "Second", "assumption", "X", "Y", "PX", "CY", "G1")
	if err != nil {
		t.Fatalf("Append D2 failed: %v", err)
	}
	if err := VerifyAppendOnly(d1, d2); err != nil {
		t.Fatalf("expected D1 -> D1,D2 to pass VerifyAppendOnly: %v", err)
	}
	if err := VerifyAppendOnly(d2, d1); err == nil {
		t.Fatalf("expected shrink D1,D2 -> D1 to fail VerifyAppendOnly")
	}
	mutated := strings.Replace(d2, "Choice: A", "Choice: Z", 1)
	if err := VerifyAppendOnly(d2, mutated); err == nil {
		t.Fatalf("expected modified D1 to fail VerifyAppendOnly")
	}
}

func TestAppendRejectsInvalidInputs(t *testing.T) {
	t.Parallel()
	if _, _, err := Append("bad", "idea", "2026-12-22", "T", "choice", "a", "b", "c", "d", "none"); err == nil {
		t.Fatalf("expected malformed existing text to fail")
	}
	if _, _, err := Append("", "review", "2026-12-22", "T", "choice", "a", "b", "c", "d", "none"); err == nil {
		t.Fatalf("expected invalid stage to fail")
	}
	if _, _, err := Append("", "idea", "2026-12-22", "A | B", "choice", "a", "b", "c", "d", "none"); err == nil {
		t.Fatalf("expected pipe in title to fail")
	}
	if _, _, err := Append("", "idea", "2026-12-22", "T", "choice", "a", "none", "c", "d", "none"); err == nil {
		t.Fatalf("expected placeholder alternative to fail")
	}
}
