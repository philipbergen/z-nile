package idea

import (
	"strings"
	"testing"
)

func TestDefectIdeaPreservationAndPrompts(t *testing.T) {
	t.Parallel()
	doc := "---\nid: d0010\ntype: defect\n---\n# d0010\n\n## Problem\n- Something broke.\n- **Reproduction**: `go test ./pkg` fails today.\n- **Root cause**: bad default introduced by c0001.\n\n## Solution\n- Fix it.\n"
	preserved := PreservedProblemLines(doc)
	if len(preserved) != 2 {
		t.Fatalf("expected 2 preserved lines, got %v", preserved)
	}
	draftText := "## Problem\n- Something broke.\n- **Reproduction**: `go test ./pkg` fails today.\n- **Root cause**: bad default introduced by c0001.\n\n## Solution\n- Fix it.\n\n## Non-goals\n- Leave other packages alone.\n"
	draft, problem := ParseDraftPreserving(draftText, preserved)
	if problem != "" || draft == nil {
		t.Fatalf("expected valid draft preserving defect lines, got %q", problem)
	}
	dropped := "## Problem\n- Something broke.\n\n## Solution\n- Fix it.\n\n## Non-goals\n- Leave other packages alone.\n"
	if d, prob := ParseDraftPreserving(dropped, preserved); d != nil || !strings.Contains(prob, "Reproduction") {
		t.Fatalf("expected refusal when Reproduction dropped, got draft=%v prob=%q", d, prob)
	}

	// Non-defect prompts remain byte-for-byte unchanged.
	if got, want := AuthorPromptFor("rough", nil, false), AuthorPromptWithPreserved("rough", nil); got != want {
		t.Errorf("non-defect AuthorPromptFor changed:\ngot:  %q\nwant: %q", got, want)
	}
	findings := []Finding{{ID: "F1", Text: "too vague"}}
	if got, want := AnswerPromptFor("rough", findings, nil, false), AnswerPromptWithPreserved("rough", findings, nil); got != want {
		t.Errorf("non-defect AnswerPromptFor changed:\ngot:  %q\nwant: %q", got, want)
	}

	// Defect prompts include Reproduction and Root cause instructions.
	for name, p := range map[string]string{
		"author": AuthorPromptFor("rough", nil, true),
		"answer": AnswerPromptFor("rough", findings, nil, true),
	} {
		if !strings.Contains(p, "Reproduction") || !strings.Contains(p, "Root cause") {
			t.Errorf("defect %s prompt missing Reproduction/Root cause guidance:\n%s", name, p)
		}
	}
}
