package f0530_acceptance_test

// AC3: the "## Avoid / Tried & rejected" section: check-design reads an issue's own section and refuses a line that is not a dated entry;
// every project design doc that carries the section keeps it well formed; and z-nile/README.md records z-nile's first rejection, the
// f0437 G40 ruling against clipping a design at 1,500 characters.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const avoidHeading = "## Avoid / Tried & rejected"

var entryRe = regexp.MustCompile(`^- (\d{4}-\d{2}-\d{2}), ([^:]+): (\S.*)$`)

func avoidDoc(body string) docSpec {
	return docSpec{id: "f0001", risk: "normal", steelman: goodSteelman, extra: avoidHeading + "\n" + body + "\n\n"}
}

func TestAC3_WellFormedAvoidSectionIsClean(t *testing.T) {
	body := "- 2026-11-23, f0437 G40: clipping a design at 1,500 characters in the approval walk.\n" +
		"  The walk shows every contract section whole.\n<!-- a note -->\n- 2026-12-01, owner: a second ledger file. One reader per format."
	out, code := checkDesign(t, avoidDoc(body), "f0001")
	if code != 0 || strings.Contains(out, "Avoid") {
		t.Fatalf("a well-formed Avoid section must pass: exit %d\n%s", code, out)
	}
}

func TestAC3_MalformedAvoidEntriesAreRefused(t *testing.T) {
	bad := map[string]string{
		"no date":         "- f0437 G40: clipping a design.",
		"impossible date": "- 2026-02-30, f0437 G40: clipping a design.",
		"no ref":          "- 2026-11-23: clipping a design.",
		"no approach":     "- 2026-11-23, f0437 G40: ",
		"prose line":      "Clipping a design was rejected.",
		"star bullet":     "* 2026-11-23, f0437 G40: clipping a design.",
	}
	for name, body := range bad {
		out, code := checkDesign(t, avoidDoc(body), "f0001")
		if code != 1 || !strings.Contains(out, "Avoid: line ") || !strings.Contains(out, "is not a dated entry") {
			t.Errorf("%s: exit %d, want an Avoid line refusal in:\n%s", name, code, out)
		}
	}
	out, code := checkDesign(t, avoidDoc("<!-- nothing yet -->"), "f0001")
	if code != 1 || !strings.Contains(out, `Avoid: the "`+avoidHeading+`" section has no entry`) {
		t.Errorf("an empty Avoid section: exit %d\n%s", code, out)
	}
	twice := avoidDoc("- 2026-11-23, f0437 G40: clipping.")
	twice.extra += avoidHeading + "\n- 2026-11-24, owner: another.\n\n"
	out, code = checkDesign(t, twice, "f0001")
	if code != 1 || !strings.Contains(out, `Avoid: the document has 2 "`+avoidHeading+`" sections`) {
		t.Errorf("two Avoid sections: exit %d\n%s", code, out)
	}
}

// avoidSection returns the body of the doc's Avoid sections outside fences, and how many there are.
func avoidSection(doc string) ([]string, int) {
	var body []string
	n, in, fenced := 0, false, false
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			in = strings.TrimSpace(line) == avoidHeading
			if in {
				n++
			}
			continue
		}
		if in && !fenced {
			body = append(body, line)
		}
	}
	return body, n
}

// checkAvoidRule is the format rule every project design doc's Avoid section keeps: one section, at least one entry, and every line a
// dated entry, a two-space continuation, a comment or blank.
func checkAvoidRule(t *testing.T, rel, doc string) int {
	t.Helper()
	body, n := avoidSection(doc)
	if n == 0 {
		return 0
	}
	if n > 1 {
		t.Errorf("%s has %d Avoid sections", rel, n)
	}
	text := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(strings.Join(body, "\n"), "")
	entries := 0
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.TrimSpace(line) == "", strings.HasPrefix(line, "  ") && entries > 0:
		case entryRe.MatchString(line):
			if _, err := time.Parse("2006-01-02", entryRe.FindStringSubmatch(line)[1]); err != nil {
				t.Errorf("%s: %q has no real date", rel, line)
			}
			entries++
		default:
			t.Errorf("%s: %q is not a dated entry", rel, line)
		}
	}
	if entries == 0 {
		t.Errorf("%s: its Avoid section has no entry", rel)
	}
	return entries
}

func TestAC3_ProjectDocsKeepTheRule(t *testing.T) {
	root := repoRoot(t)
	docs := []string{"z-nile/README.md", "arcade/architecture.md"}
	games, _ := filepath.Glob(filepath.Join(root, "*", "game-design.md"))
	if len(games) == 0 {
		t.Fatal("no <home>/game-design.md found")
	}
	for _, g := range games {
		rel, _ := filepath.Rel(root, g)
		docs = append(docs, filepath.ToSlash(rel))
	}
	for _, rel := range docs {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		checkAvoidRule(t, rel, string(raw))
	}
}

func TestAC3_ReadmeRecordsZnilesFirstRejection(t *testing.T) {
	readme := repoFile(t, "z-nile/README.md")
	if checkAvoidRule(t, "z-nile/README.md", readme) == 0 {
		t.Fatal("z-nile/README.md must carry z-nile's Avoid section with its first entry")
	}
	body, _ := avoidSection(readme)
	found := false
	for _, line := range body {
		if strings.HasPrefix(line, "- 2026-11-23, f0437 G40: ") && strings.Contains(line, "1,500") {
			found = true
		}
	}
	if !found {
		t.Error(`z-nile/README.md's Avoid section must hold "- 2026-11-23, f0437 G40: ..." naming the 1,500-character clip`)
	}
}
