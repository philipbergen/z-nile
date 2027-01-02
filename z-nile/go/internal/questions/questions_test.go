package questions_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/questions"
)

func TestParseFailClosedAndSections(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"empty":        "",
		"whitespace":   "   \n\t\n",
		"heading only": "# questions\n",
		"duplicate key": "## Q1: First\n- **A**\nAnswer: A\n" +
			"## Q1: Second\n- **B**\nAnswer: B\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc := questions.Parse(raw)
			if doc.Answered || !questions.IsUnanswered(raw) {
				t.Fatalf("%s: expected Answered=false, got %+v", name, doc)
			}
			if doc.Sections == nil {
				t.Fatalf("%s: Sections must be non-nil", name)
			}
		})
	}

	raw := "## Q1: Port strategy\nPick one.\n- **Dynamic** (cost: low): ephemeral\n- **Fixed** (cost: high): static\n## Q2: Confirm\n- Option A (cost: small)\n- Option B:\n"
	doc := questions.Parse(raw)
	if doc.Answered {
		t.Fatal("expected unanswered multi-section doc")
	}
	if len(doc.Sections) != 2 {
		t.Fatalf("got %d sections, want 2", len(doc.Sections))
	}
	if len(doc.Sections[0].Options) != 2 || doc.Sections[0].Options[0].Key != "Dynamic" || doc.Sections[0].Options[0].Cost != "low" {
		t.Fatalf("unexpected Q1 options: %+v", doc.Sections[0].Options)
	}
	if len(doc.Sections[1].Options) != 2 || doc.Sections[1].Options[0].Key != "Option A" || doc.Sections[1].Options[1].Key != "Option B" {
		t.Fatalf("unexpected Q2 options: %+v", doc.Sections[1].Options)
	}
	if len(doc.SHA256) != 64 {
		t.Fatalf("expected 64-hex sha256, got %q", doc.SHA256)
	}
}

func TestApplyAnswersAndValidatePublishEdit(t *testing.T) {
	t.Parallel()
	raw := "# Decisions\n\n## Q1: Port\n- **Dynamic** (cost: low)\n- **Fixed** (cost: high)\n\n## Q2: Keep\n- **Yes**\n- **No**\n"
	out1, err := questions.ApplyAnswers(raw, []questions.AnswerInput{{Key: "Q1", Choice: "Dynamic", Note: "safe"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out1, "**Answer:** Dynamic — safe") || !questions.IsUnanswered(out1) {
		t.Fatalf("expected partial answer to remain unanswered:\n%s", out1)
	}
	out2, err := questions.ApplyAnswers(out1, []questions.AnswerInput{{Key: "Q2", Choice: "Yes"}})
	if err != nil {
		t.Fatal(err)
	}
	if questions.IsUnanswered(out2) {
		t.Fatalf("expected complete answers to mark doc answered:\n%s", out2)
	}
	if err := questions.ValidatePublishEdit(raw, out2); err != nil {
		t.Fatalf("ValidatePublishEdit failed on valid answer: %v", err)
	}
	if err := questions.ValidatePublishEdit(raw, "## Q1: Port\n**Answer:** Dynamic\n"); err == nil {
		t.Fatal("ValidatePublishEdit should refuse dropped ## heading")
	}
	if err := questions.ValidatePublishEdit(raw, strings.ReplaceAll(out2, "\n", "\r\n")); err == nil {
		t.Fatal("ValidatePublishEdit should refuse CR")
	}
	// Replace existing Answer: tail instead of duplicating.
	out3, err := questions.ApplyAnswers(out2, []questions.AnswerInput{{Key: "Q1", Choice: "Fixed"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out3, "**Answer:**") != 2 {
		t.Fatalf("expected 2 Answer markers after replace, got:\n%s", out3)
	}
	// Refusals
	if _, err := questions.ApplyAnswers(raw, []questions.AnswerInput{{Key: "Q99", Choice: "x"}}); err == nil {
		t.Fatal("expected unknown key error")
	}
	if _, err := questions.ApplyAnswers(raw, []questions.AnswerInput{{Key: "Q1", Choice: "a\x00b"}}); err == nil {
		t.Fatal("expected NUL byte error")
	}
	if _, err := questions.ApplyAnswers("## Q1: A\n## Q1: B\n", []questions.AnswerInput{{Key: "Q1", Choice: "x"}}); err == nil {
		t.Fatal("expected duplicate key error")
	}
}

func TestDispatchQuestionFilesAndArchive(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	topDir := filepath.Join(root, ".cache", "dispatch", "c0001")
	nestDir := filepath.Join(root, ".cache", "dispatch", "c0002", "z-design-design-c0002-1")
	if err := os.MkdirAll(topDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nestDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(topDir, "questions.md"), []byte("## Q1: A\n**Answer:** yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestDir, "state.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestDir, "questions.md"), []byte("## Q1: B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := questions.DispatchQuestionFiles(root)
	if len(got) != 2 || got[0].ID != "c0001" || got[1].ID != "c0002" {
		t.Fatalf("unexpected discovered files: %+v", got)
	}
	if !questions.HasUnansweredDispatch(filepath.Join(root, ".cache", "dispatch", "c0002")) {
		t.Fatal("expected nested unanswered dispatch question to be detected")
	}
	if questions.HasUnansweredDispatch(topDir) {
		t.Fatal("expected answered top-level dispatch question to be answered")
	}

	// DispatchQuestionPaths returns sorted regular questions.md paths (top-level and one-level nested).
	bothDir := filepath.Join(root, ".cache", "dispatch", "c0003")
	subA := filepath.Join(bothDir, "step-a")
	subB := filepath.Join(bothDir, "step-b")
	for _, d := range []string{subA, subB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	topQ := filepath.Join(bothDir, "questions.md")
	subAQ := filepath.Join(subA, "questions.md")
	if err := os.WriteFile(topQ, []byte("## Q1\nTop.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subAQ, []byte("## Q1\nSub A.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subB, "state.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := questions.DispatchQuestionPaths(bothDir)
	if len(paths) != 2 || paths[0] != topQ || paths[1] != subAQ {
		t.Fatalf("DispatchQuestionPaths = %v, want [%s %s]", paths, topQ, subAQ)
	}
}

func TestParseSubsectionFilteringDescriptionsAndDetails(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"## Q1: Decide",
		"Context summary.",
		"",
		"- **Root note**: must stay in prompt when an alternatives heading exists.",
		"",
		"### Observed evidence",
		"- **Evidence one**: exit `0`.",
		"- **Evidence two**: clean tree.",
		"",
		"```markdown",
		"### Alternatives",
		"- **Fenced fake**: not a real option.",
		"```",
		"",
		"~~~md",
		"### Options",
		"- **Tilde fake**: not a real option.",
		"~~~",
		"",
		"### Option A — singular heading is not a container",
		"- **Not an option**: stays in prompt.",
		"",
		"### Alternatives",
		"- **Option A (Recommended)**: Run `./zn approve c0524` now.",
		"  - *Trade-off*: Lands in one pass.",
		"",
		"  - *Follow-up*: Zero extra sessions.",
		"- **Dynamic** (cost: low): ephemeral port",
		"- Option A (cost: small): fast path",
		"- Option C (Recommended): non-bold option with paren",
		"- Option B:",
		"1. **Numbered one**: numbered desc",
		"   - *Pros*: works in numbered lists.",
		"2. **Numbered two** (cost: med): second numbered",
		"3. Option D (cost: tiny): numbered key paren",
		"4. Option E: numbered key colon",
		"",
		"Trailing prose.",
		"### Recommendation",
		"Choose Option A.",
	}, "\n") + "\n"

	doc := questions.Parse(raw)
	if len(doc.Sections) != 1 {
		t.Fatalf("got %d sections, want 1", len(doc.Sections))
	}
	sec := doc.Sections[0]
	if len(sec.Options) != 9 {
		t.Fatalf("got %d options, want 9: %+v", len(sec.Options), sec.Options)
	}

	got0 := sec.Options[0]
	if got0.Key != "Option A (Recommended)" || got0.Label != "Option A (Recommended)" || got0.Cost != "" || got0.Description != "Run `./zn approve c0524` now." {
		t.Fatalf("opt 0 mismatch: %+v", got0)
	}
	if len(got0.Details) != 2 || got0.Details[0] != "*Trade-off*: Lands in one pass." || got0.Details[1] != "*Follow-up*: Zero extra sessions." {
		t.Fatalf("opt 0 details mismatch: %+v", got0.Details)
	}

	if sec.Options[1].Key != "Dynamic" || sec.Options[1].Cost != "low" || sec.Options[1].Description != "ephemeral port" {
		t.Fatalf("opt 1 mismatch: %+v", sec.Options[1])
	}
	if sec.Options[2].Key != "Option A" || sec.Options[2].Cost != "small" || sec.Options[2].Description != "fast path" {
		t.Fatalf("opt 2 mismatch: %+v", sec.Options[2])
	}
	if sec.Options[3].Key != "Option C (Recommended)" || sec.Options[3].Label != "Option C (Recommended)" || sec.Options[3].Cost != "" || sec.Options[3].Description != "non-bold option with paren" {
		t.Fatalf("opt 3 mismatch: %+v", sec.Options[3])
	}
	if sec.Options[4].Key != "Option B" || sec.Options[4].Description != "" || len(sec.Options[4].Details) != 0 {
		t.Fatalf("opt 4 mismatch: %+v", sec.Options[4])
	}
	if sec.Options[5].Key != "Numbered one" || sec.Options[5].Description != "numbered desc" || len(sec.Options[5].Details) != 1 || sec.Options[5].Details[0] != "*Pros*: works in numbered lists." {
		t.Fatalf("opt 5 mismatch: %+v", sec.Options[5])
	}
	if sec.Options[6].Key != "Numbered two" || sec.Options[6].Cost != "med" || sec.Options[6].Description != "second numbered" {
		t.Fatalf("opt 6 mismatch: %+v", sec.Options[6])
	}
	if sec.Options[7].Key != "Option D" || sec.Options[7].Cost != "tiny" || sec.Options[7].Description != "numbered key paren" {
		t.Fatalf("opt 7 mismatch: %+v", sec.Options[7])
	}
	if sec.Options[8].Key != "Option E" || sec.Options[8].Cost != "" || sec.Options[8].Description != "numbered key colon" {
		t.Fatalf("opt 8 mismatch: %+v", sec.Options[8])
	}

	for _, want := range []string{"Root note", "### Observed evidence", "Evidence one", "Fenced fake", "Tilde fake", "### Option A — singular heading", "Not an option", "Trailing prose.", "### Recommendation", "Choose Option A."} {
		if !strings.Contains(sec.Prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, sec.Prompt)
		}
	}
	if strings.Count(sec.Prompt, "### Alternatives") != 1 {
		t.Fatalf("expected only the fenced ### Alternatives in prompt (count 1), got:\n%s", sec.Prompt)
	}
	for _, unwanted := range []string{"*Trade-off*", "*Follow-up*", "*Pros*"} {
		if strings.Contains(sec.Prompt, unwanted) {
			t.Fatalf("prompt leaked %q:\n%s", unwanted, sec.Prompt)
		}
	}

	// Empty ### Alternatives subsection keeps its heading in prompt.
	emptyAlt := "## Q1: Empty alt\n### Alternatives\nNo bullets yet.\n"
	emptyDoc := questions.Parse(emptyAlt)
	if len(emptyDoc.Sections[0].Options) != 0 || !strings.Contains(emptyDoc.Sections[0].Prompt, "### Alternatives") {
		t.Fatalf("empty alternatives heading should remain in prompt: %+v", emptyDoc.Sections[0])
	}

	// Headingless doc must NOT parse numbered list items as options.
	legacyNum := "## Q1: Steps\n1. **Step one**: do A\n2. **Step two**: do B\n"
	lnDoc := questions.Parse(legacyNum)
	if len(lnDoc.Sections[0].Options) != 0 {
		t.Fatalf("headingless numbered list should not become options: %+v", lnDoc.Sections[0].Options)
	}

	// Empty description and details omit JSON keys.
	rawJSON, err := json.Marshal(questions.Parse("## Q1\n- Option B:\n").Sections[0].Options[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), `"description"`) || strings.Contains(string(rawJSON), `"details"`) {
		t.Fatalf("expected description and details omitted when empty, got %s", rawJSON)
	}
}
