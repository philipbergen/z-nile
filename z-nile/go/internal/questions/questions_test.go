package questions_test

import (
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
}
