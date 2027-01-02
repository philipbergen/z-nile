// c0633's acceptance: the five dispatch goldens of c0594 mask only the questions.md span of the headless prompt. This
// file is copied beside port_golden_test.go in a copy of z-nile/go/internal/porttest (package porttest) and run there;
// it reads the package's goldens and its source as they are in that copy.
package porttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// c0633Five are the goldens whose record holds the dispatch prompt, written out here so a case dropped from the
// mask's own set fails.
var c0633Five = []string{"dispatch/chain-design", "dispatch/design-step", "dispatch/files-a-review", "dispatch/new",
	"dispatch/new-in-a-project"}

const (
	c0633Mask = "<QUESTIONS> "
	c0633From = "When a decision still needs the user"
	c0633To   = "A review that leaves a refutation"
	// c0633Span is c0528's questions.md sentence for capture cases, with its trailing space.
	c0633Span = "When a decision still needs the user (a scope change, a missing credential), write " +
		"`<FX>/main/.cache/dispatch/c0010/questions.md`, one `## Q<n>` heading per question with the options and what " +
		"each costs (including those 2 to 3 concrete alternatives, plain-English trade-offs, and your recommendation for " +
		"non-credential, non-tripwire blocks), and stop. "
	// c0633ItemSpan is c0250's escalation.md + ./zn block sentence for item cases, with its trailing space.
	c0633ItemSpan = "When a decision still needs the user (a scope change, a missing credential, a design gap, review rounds exhausted, or a repeated red gate), write " +
		"`escalation.md` in the item's folder and run `./zn block c0010 <reason>`, and stop. "
	// c0633F0504 is the sentence f0504 adds after the questions.md sentence; c0633F0627 stands for a read-first one.
	c0633F0504 = "Word each question and option as the `## Choice prompts` section of `z-nile/skills/zz-rules/SKILL.md` says. "
	c0633F0627 = "Read `handoff.md` in the raft's folder first, if there is one. "
)

func c0633SpanFor(name string) string {
	if name == "dispatch/new" || name == "dispatch/new-in-a-project" {
		return c0633Span
	}
	return c0633ItemSpan
}

// c0633Golden reads a golden of this package's testdata/port.
func c0633Golden(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "port", goldenName(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// c0633Record is what the command prints for a golden: the golden with its mask replaced by span.
func c0633Record(t *testing.T, golden, span string) string {
	t.Helper()
	if strings.Count(golden, c0633Mask) != 1 {
		t.Fatalf("the golden holds %q %d times, want once", c0633Mask, strings.Count(golden, c0633Mask))
	}
	return strings.Replace(golden, c0633Mask, span, 1)
}

func TestC0633MasksTheSpan(t *testing.T) {
	for _, name := range c0633Five {
		golden := c0633Golden(t, name)
		got, err := portQuestions(name, c0633Record(t, golden, c0633SpanFor(name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != golden {
			t.Errorf("%s: the masked record differs from its golden\n%s", name, portDiff(golden, got))
		}
	}
}

func TestC0633SentenceInsideKeepsTheGolden(t *testing.T) {
	for _, name := range c0633Five {
		golden := c0633Golden(t, name)
		base := c0633SpanFor(name)
		for _, span := range []string{base + c0633F0504, base + c0633F0627, base + c0633F0504 + c0633F0627} {
			got, err := portQuestions(name, c0633Record(t, golden, span))
			if err != nil {
				t.Fatalf("%s: a sentence added inside the span: %v", name, err)
			}
			if got != golden {
				t.Errorf("%s: a sentence added inside the span changed the masked record\n%s", name, portDiff(golden, got))
			}
		}
	}
}

func TestC0633ChangeOutsideFails(t *testing.T) {
	for _, name := range c0633Five {
		golden := c0633Golden(t, name)
		rec := c0633Record(t, golden, c0633SpanFor(name))
		at := strings.Index(rec, c0633From)
		end := strings.Index(rec, c0633To)
		nl := strings.Index(rec[end:], "\n") + end
		changed := map[string]string{
			"a byte just before the span":              rec[:at-1] + "!" + rec[at:],
			"a sentence added just before the span":    rec[:at] + c0633F0627 + rec[at:],
			"a byte just after the span's end anchor":  rec[:end+len(c0633To)] + "s" + rec[end+len(c0633To):],
			"a byte at the end of the prompt line":     rec[:nl] + "!" + rec[nl:],
			"a sentence added after the prompt line":   rec[:nl+1] + c0633F0627 + "\n" + rec[nl+1:],
			"a byte in the record's first line":        "!" + rec,
			"a byte at the record's end":               rec + "!",
			"the line after the prompt line dropped":   rec[:nl+1] + rec[nl+1+strings.Index(rec[nl+1:], "\n")+1:],
			"the end anchor's sentence moved off line": rec[:end] + "\n" + rec[end:],
		}
		for what, text := range changed {
			if text == rec {
				t.Fatalf("%s: %s left the record as it was", name, what)
			}
			if got, err := portQuestions(name, text); err == nil && got == golden {
				t.Errorf("%s: %s still matches the golden", name, what)
			}
		}
	}
}

func TestC0633MissingAnchorFails(t *testing.T) {
	for _, name := range c0633Five {
		rec := c0633Record(t, c0633Golden(t, name), c0633SpanFor(name))
		broken := map[string]string{
			"no start":            strings.Replace(rec, c0633From, "When a decision needs the user", 1),
			"no end":              strings.Replace(rec, c0633To, "A review that leaves a rebuttal", 1),
			"start twice":         rec + c0633From + "\n",
			"end twice":           rec + c0633To + "\n",
			"end before start":    strings.Replace(strings.Replace(rec, c0633To, "A REVIEW", 1), c0633From, c0633To+" "+c0633From, 1),
			"span over two lines": strings.Replace(rec, c0633From+" (a scope", c0633From+"\n(a scope", 1),
		}
		for what, text := range broken {
			if text == rec {
				t.Fatalf("%s: %s left the record as it was", name, what)
			}
			if got, err := portQuestions(name, text); err == nil {
				t.Errorf("%s: %s gave no error\n%.300s", name, what, got)
			}
		}
	}
}

func TestC0633SpanStillSaysWhatItMust(t *testing.T) {
	golden := c0633Golden(t, "dispatch/new")
	for _, cut := range [][2]string{
		{"/questions.md`", "/answers.md`"},
		{"2 to 3 concrete alternatives", "some alternatives"},
		{"your recommendation", "your choice"},
		{", and stop. ", ", and go on. "},
	} {
		span := strings.Replace(c0633Span, cut[0], cut[1], 1)
		if span == c0633Span {
			t.Fatalf("the span has no %q", cut[0])
		}
		if _, err := portQuestions("dispatch/new", c0633Record(t, golden, span)); err == nil {
			t.Errorf("a span without %q gave no error", cut[0])
		}
	}
	// the smallest span that still says all four, and none of c0528's other words, is accepted
	least := c0633From + ", write `x/questions.md` with 2 to 3 concrete alternatives and a recommendation, and stop. "
	got, err := portQuestions("dispatch/new", c0633Record(t, golden, least))
	if err != nil || got != golden {
		t.Errorf("the least span that says all four was refused: %v", err)
	}
}

func TestC0633OtherCasesUnmasked(t *testing.T) {
	rec := c0633Record(t, c0633Golden(t, "dispatch/new"), c0633Span)
	for _, name := range []string{"dispatch/questions", "dispatch/nested-review", "dispatch/other-review-modes",
		"dispatch/chain-ready", "approve/check", "dispatch/new-in-a", "dispatch/New", "new", ""} {
		got, err := portQuestions(name, rec)
		if err != nil || got != rec {
			t.Errorf("%q: the record of a case outside the five was changed (error %v)", name, err)
		}
		if got, err := portQuestions(name, "no anchors at all\n"); err != nil || got != "no anchors at all\n" {
			t.Errorf("%q: a record with no anchors was refused or changed (error %v)", name, err)
		}
	}
}

func TestC0633OnlyTheFiveGoldensHoldTheMask(t *testing.T) {
	five := map[string]bool{}
	for _, name := range c0633Five {
		five[goldenName(name)] = true
	}
	entries, err := os.ReadDir(filepath.Join("testdata", "port"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, e := range entries {
		text, err := os.ReadFile(filepath.Join("testdata", "port", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		s := string(text)
		n := strings.Count(s, "<QUESTIONS>")
		switch {
		case !five[e.Name()] && n != 0:
			t.Errorf("%s is not one of the five and holds the mask %d times", e.Name(), n)
		case five[e.Name()]:
			seen++
			i := strings.Index(s, c0633Mask)
			if n != 1 || i < 0 || !strings.HasPrefix(s[i+len(c0633Mask):], c0633To) || !strings.HasSuffix(s[:i], ". ") {
				t.Errorf("%s: want the mask once, after a sentence's end and right before %q", e.Name(), c0633To)
			}
			if strings.Contains(s, c0633From) {
				t.Errorf("%s still holds the span's start %q", e.Name(), c0633From)
			}
		}
	}
	if seen != len(c0633Five) {
		t.Errorf("%d of the five goldens found", seen)
	}
}

func TestC0633GoldenTestCallsTheMask(t *testing.T) {
	text, err := os.ReadFile("port_golden_test.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(text)
	call := "\t\t\tgot := f.text()\n\t\t\tif got, err = portQuestions(c.name, got); err != nil {\n\t\t\t\tt.Fatal(err)\n\t\t\t}\n"
	if strings.Count(s, call) != 1 {
		t.Errorf("TestPortGolden does not mask each record right after f.text(), once")
	}
	if n := strings.Count(s, "portQuestions("); n != 2 {
		t.Errorf("portQuestions( is in port_golden_test.go %d times, want 2 (its definition and its one call)", n)
	}
	body := s[strings.Index(s, "func TestPortGolden("):]
	body = body[:strings.Index(body, "\n}\n")]
	if !strings.Contains(body, call) || strings.Index(body, call) > strings.Index(body, "if got != string(want)") {
		t.Errorf("the mask is not applied inside TestPortGolden before the record is compared with its golden")
	}
}
