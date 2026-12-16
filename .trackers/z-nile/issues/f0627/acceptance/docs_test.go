package handoff

// f0627 AC7: every place that starts a worker on a raft carries the read-first sentence and the write-at-stop sentence
// byte for byte (zz-execute, z-work, the raft prompt; the dispatch prompt is AC6), zz-execute and z-work say who writes
// at each stop, z-stop says what stop prints, and the README states the format, the landing and the notes that stand in
// for it. The checkout is read from $ZN_ROOT (ac.sh sets it), read only. check.sh copies this file into
// z-nile/go/internal/handoff.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func f0627Read(t *testing.T, rel string) string {
	t.Helper()
	root := os.Getenv("ZN_ROOT")
	if root == "" {
		t.Fatal("ZN_ROOT is not set: run this through the ticket's check.sh")
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

// f0627Section is text from the line that starts with from up to the next line that starts with one of to ("" when from is missing).
func f0627Section(text, from string, to ...string) string {
	i := strings.Index(text, "\n"+from)
	if i < 0 {
		return ""
	}
	rest := text[i+1:]
	end := len(rest)
	for _, t := range to {
		if j := strings.Index(rest[len(from):], "\n"+t); j >= 0 && len(from)+j < end {
			end = len(from) + j
		}
	}
	return rest[:end]
}

func f0627Has(t *testing.T, where, text string, needles ...string) {
	t.Helper()
	if text == "" {
		t.Errorf("%s: the section is missing", where)
		return
	}
	for _, n := range needles {
		if !strings.Contains(text, n) {
			t.Errorf("%s lacks %q", where, n)
		}
	}
}

func TestF0627ZzExecuteReadsFirstAndSaysWhoWrites(t *testing.T) {
	ex := f0627Read(t, "z-nile/skills/zz-execute/SKILL.md")
	f0627Has(t, "zz-execute Phase 0", f0627Section(ex, "## Phase 0", "## "), "4. **Read the handoff first** (f0627). "+ReadFirst)
	f0627Has(t, "zz-execute Handoff note", f0627Section(ex, "## Handoff note (f0627)", "## "),
		WriteAtStop, "**Who writes it.**", "a person who stops a raft from a terminal writes none", "z-work step 5",
		"(z-work, Handoff)", "a `questions.md` stop included", "**Never written.**", "a killed worker cannot write one",
		"does not summarise transcripts", "the quota leaves none", "neither does a raise-stop", "`handoff.Parse`",
		"never refuses for it", "`./zn done` removes it in the binding commit", "`escalation.md` (c0250)", "(c0277)",
		"`handoff.Render`", "`handoff.NoteProblems`", "`handoff.WriterProblems`", "Until c0250 lands")
	if i, j := strings.Index(ex, "\n## Stop conditions"), strings.Index(ex, "\n## Handoff note (f0627)"); i < 0 || j < i {
		t.Error("zz-execute's Handoff note does not follow its Stop conditions")
	}
}

func TestF0627ZWorkReadsFirstAndWritesAtAQuotaSwitch(t *testing.T) {
	work := f0627Read(t, "z-nile/skills/z-work/SKILL.md")
	f0627Has(t, "z-work Handoff", f0627Section(work, "## Handoff (f0627)", "## "), ReadFirst+" "+WriteAtStop,
		"**A quota switch.**", "(kind `quota`)", "`./zn work next <R>`", "A CLI cut off before it could write leaves none",
		"**A stop.**", "(kind `stop`)", "A raise-stop writes none")
	if i, j := strings.Index(work, "\n## Handoff (f0627)"), strings.Index(work, "\n## Guess mode"); i < 0 || j < i {
		t.Error("z-work's Handoff section is not before Guess mode")
	}
	if embedded := f0627Read(t, "z-nile/go/internal/cmd/work/z-work.md"); embedded != work {
		t.Error("z-nile/go/internal/cmd/work/z-work.md is not z-nile/skills/z-work/SKILL.md: copy it again")
	}
}

func TestF0627ZStopSaysWhatStopPrints(t *testing.T) {
	stop := f0627Read(t, "z-nile/skills/z-stop/SKILL.md")
	f0627Has(t, "z-stop step 2", f0627Section(stop, "2. **Sync, then stop", "3. **"), "**Handoff first (f0627).**", "a raise-stop and a person stopping from a terminal write none")
	f0627Has(t, "z-stop step 3", f0627Section(stop, "3. **Report**", "4. **"), "`handoff: <layer>:<path> holds <n> entries, the last <heading>: the next worker reads it first`", "It never refuses for it")
	f0627Has(t, "z-stop step 4", f0627Section(stop, "4. **Re-readying.**", "5. **"), "**The handoff goes with the branch (f0627).**", "Starting fresh deletes it with the branch")
}

func TestF0627RaftPromptCarriesTheSentencesBeforeItsPlaceholders(t *testing.T) {
	tpl := f0627Read(t, "z-nile/templates/prompt.md")
	first := strings.Index(tpl, "{{")
	if first < 0 {
		t.Fatal("the raft prompt template has no placeholder")
	}
	rule := "9. **Handoff (f0627).** " + ReadFirst + " " + WriteAtStop
	if i := strings.Index(tpl, rule); i < 0 || i > first {
		t.Errorf("the raft prompt's static Hard rules lack %q", rule)
	}
}

func TestF0627ReadmeStatesTheNote(t *testing.T) {
	readme := f0627Read(t, "z-nile/README.md")
	sec := f0627Section(readme, "### Handoff note", "### ", "## ")
	needles := []string{"*exists* (f0627)", "`./zn stop`", "quota", "dispatched step", "`handoff.md`", "`## YYYY-MM-DD, <the layer's issue>, <stop|quota|step>`",
		fmt.Sprintf("at most %d lines each", MaxLines), "`z-nile/go/internal/handoff`", "`ReadFirst`", "`WriteAtStop`",
		"`./zn done` removes it in the binding commit", "`escalation.md` (c0250)", "(c0277)", "`handoff.Render`", "`handoff.NoteProblems`",
		"`handoff.WriterProblems`", "A crash, kill, `/clear`, or context or time exhaustion writes none"}
	for _, p := range Parts {
		needles = append(needles, "`### "+p+"`")
	}
	f0627Has(t, "README Handoff note", sec, needles...)
	if i, j := strings.Index(readme, "\n### Escalation to the human"), strings.Index(readme, "\n### Handoff note"); i < 0 || j < i {
		t.Error("the README's Handoff note does not follow Escalation to the human")
	}
}

// The package's own tests (run by every gate's go test) pin the four parts, the cap and the read-first sentence in
// every place, so the pin outlives this ticket's sequestered copy.
func TestF0627OwnTestsPinTheSentences(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	own := ""
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_test.go") && !strings.HasPrefix(e.Name(), "f0627_") {
			raw, _ := os.ReadFile(e.Name())
			own += string(raw)
		}
	}
	for _, n := range []string{"MaxLines", "Parts", "ReadFirst", "WriteAtStop", "zz-execute/SKILL.md", "z-work/SKILL.md", "templates/prompt.md", "WriterProblems("} {
		if !strings.Contains(own, n) {
			t.Errorf("internal/handoff's own tests do not name %q", n)
		}
	}
}
