package c0247_acceptance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("C0247_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	t.Fatal("neither C0247_ROOT nor ZN_ROOT is set")
	return ""
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func confirmParagraph(t *testing.T, doc string) (para string, startIdx int) {
	t.Helper()
	const marker = "**Confirm intent first.**"
	idx := strings.Index(doc, marker)
	if idx < 0 {
		t.Fatalf("z-idea/SKILL.md is missing %q", marker)
	}
	end := strings.Index(doc[idx:], "\n\n")
	if end < 0 {
		return doc[idx:], idx
	}
	return doc[idx : idx+end], idx
}

func requireContains(t *testing.T, where, text string, anchors ...string) {
	t.Helper()
	for _, a := range anchors {
		if !strings.Contains(text, a) {
			t.Errorf("%s is missing anchor %q", where, a)
		}
	}
}

func extractStepHeadings(doc string) []string {
	re := regexp.MustCompile(`(?m)^([0-9]+\. \*\*[^*]+\*\*)`)
	matches := re.FindAllStringSubmatch(doc, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

func TestAC1_RestatesRequiredFieldsBeforeCreation(t *testing.T) {
	t.Parallel()
	doc := readFile(t, repoRoot(t), "z-nile/skills/z-idea/SKILL.md")
	para, _ := confirmParagraph(t, doc)
	lower := strings.ToLower(para)
	requireContains(t, "confirm-intent paragraph", lower,
		"words of the user",
		"before anything is created",
		"no worktree",
		"zn new",
		"title",
		"outcome",
		"who is affected",
		"non-goals",
		"solution ideas",
		"type (feature, defect or chore)",
		"project",
		"zn list backlog",
		"overlap",
		"approves or corrects",
		"approved version",
		"restate again",
	)
}

func TestAC2_EnvironmentPrecedenceAndPlanMode(t *testing.T) {
	t.Parallel()
	doc := readFile(t, repoRoot(t), "z-nile/skills/z-idea/SKILL.md")
	para, _ := confirmParagraph(t, doc)

	dispatchIdx := strings.Index(para, "Under `zn dispatch`")
	planIdx := strings.Index(para, "EnterPlanMode")
	fallbackIdx := strings.Index(para, "Without it,")

	if dispatchIdx < 0 || planIdx < 0 || fallbackIdx < 0 {
		t.Fatalf("missing environment branch marker: dispatch=%d plan=%d fallback=%d", dispatchIdx, planIdx, fallbackIdx)
	}
	if !(dispatchIdx < planIdx && planIdx < fallbackIdx) {
		t.Errorf("branches out of precedence order: dispatch=%d plan=%d fallback=%d", dispatchIdx, planIdx, fallbackIdx)
	}

	dispatchPart := para[dispatchIdx:planIdx]
	requireContains(t, "dispatch branch", dispatchPart,
		"ZN_DISPATCH=1",
		"never use plan mode",
		"never only print",
		"questions.md",
		"stop",
	)

	planPart := para[planIdx:fallbackIdx]
	requireContains(t, "plan-mode branch", planPart,
		"ToolSearch",
		"not already in plan mode",
		"plan file",
		"Next: capture with the z-idea skill, steps 0 to 6; build nothing.",
		"ExitPlanMode",
		"rejection",
		"restate",
	)

	fallbackPart := para[fallbackIdx:]
	requireContains(t, "fallback branch", fallbackPart,
		"declines plan mode",
		"already in plan mode",
		"leave its plan alone",
		"print the restatement",
		"stop until the user answers",
		"subagent returns the restatement to its lead",
	)
}

func TestAC3_BatchScopeApprovalAndAgentFindingExemption(t *testing.T) {
	t.Parallel()
	doc := readFile(t, repoRoot(t), "z-nile/skills/z-idea/SKILL.md")
	para, _ := confirmParagraph(t, doc)
	lower := strings.ToLower(para)
	requireContains(t, "confirm-intent paragraph", lower,
		"several tickets",
		"one restatement covering all of them",
		"one block per ticket",
		"adds no design and no scope",
		"already approved counts",
		"in this conversation",
		"brief",
		"zn dispatch retry",
		"only from your own finding",
		"review finding",
		"failed step",
		"graph miss",
		"filed at once",
	)
}

func TestAC4_SingleParagraphBeforeStepZeroAndStepZeroWaits(t *testing.T) {
	t.Parallel()
	doc := readFile(t, repoRoot(t), "z-nile/skills/z-idea/SKILL.md")
	const marker = "**Confirm intent first.**"
	if n := strings.Count(doc, marker); n != 1 {
		t.Fatalf("expected %q exactly once, found %d", marker, n)
	}
	para, idx := confirmParagraph(t, doc)
	titleIdx := strings.Index(doc, "# Make an issue")
	step0Idx := strings.Index(doc, "\n0. **Open a capture worktree first**")
	if titleIdx < 0 || step0Idx < 0 {
		t.Fatalf("missing title (%d) or step 0 (%d)", titleIdx, step0Idx)
	}
	if !(titleIdx < idx && idx < step0Idx) {
		t.Errorf("confirm paragraph (idx=%d) must appear between title (%d) and step 0 (%d)", idx, titleIdx, step0Idx)
	}
	if strings.Contains(para, "<!--") || strings.Contains(para, "-->") {
		t.Errorf("confirm paragraph must not contain HTML comments")
	}
	between := doc[titleIdx:step0Idx]
	if strings.Contains(between, "<!--") || strings.Contains(between, "-->") {
		t.Errorf("text between title and step 0 must not wrap confirm paragraph in HTML comments")
	}
	step0End := strings.Index(doc[step0Idx+1:], "\n")
	step0Line := doc[step0Idx+1:]
	if step0End >= 0 {
		step0Line = step0Line[:step0End]
	}
	if !strings.Contains(step0Line, "after the confirmation above") {
		t.Errorf("step 0 line must wait for confirmation above, got: %q", step0Line)
	}
}

func TestAC5_ReadmeAndAliasConsistency(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	readme := readFile(t, root, "z-nile/README.md")

	var tableRow, flowLine string
	for _, line := range strings.Split(readme, "\n") {
		if strings.HasPrefix(line, "| `z-idea` | 1 |") {
			tableRow = line
		}
		if strings.HasPrefix(line, "1. **z-idea**") {
			flowLine = line
		}
	}
	if tableRow == "" {
		t.Fatal("z-nile/README.md is missing Skills table row for `z-idea`")
	}
	if flowLine == "" {
		t.Fatal("z-nile/README.md is missing Flow step 1 for `z-idea`")
	}
	requireContains(t, "README z-idea table row", strings.ToLower(tableRow),
		"confirms a restatement of the request",
		"capture-<slug>",
		"publish",
	)
	requireContains(t, "README flow step 1", strings.ToLower(flowLine),
		"confirms a restatement of the request first",
		"plan mode in claude code",
		"capture-<slug>",
		"design: draft",
	)

	alias := readFile(t, root, "z-nile/skills/z-ticket/SKILL.md")
	requireContains(t, "z-ticket alias", alias, "z-nile/skills/z-idea/SKILL.md")
	if strings.Contains(alias, "**Confirm intent first.**") {
		t.Errorf("z-ticket alias must stay a redirect and not duplicate the confirm-intent paragraph")
	}
}

func TestAC6_SequentialStepsStartingAtStepZero(t *testing.T) {
	t.Parallel()
	curDoc := readFile(t, repoRoot(t), "z-nile/skills/z-idea/SKILL.md")
	got := extractStepHeadings(curDoc)
	if len(got) < 7 {
		t.Fatalf("expected at least 7 numbered step headings (0..6), got %d: %v", len(got), got)
	}
	if got[0] != "0. **Open a capture worktree first**" {
		t.Errorf("expected step 0 heading first, got %q", got[0])
	}
	for i, heading := range got {
		dot := strings.Index(heading, ".")
		if dot <= 0 {
			t.Fatalf("invalid step heading %q", heading)
		}
		n, err := strconv.Atoi(heading[:dot])
		if err != nil {
			t.Fatalf("non-numeric step heading %q: %v", heading, err)
		}
		if n != i {
			t.Errorf("step heading %d has number %d (%q); want sequential numbering starting at 0 (%s)", i, n, heading, fmt.Sprintf("%d.", i))
		}
	}
}
