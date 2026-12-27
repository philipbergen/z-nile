package dispatch

import (
	"fmt"
	"strings"
	"testing"
)

func TestExchangeFormatAndOrdering(t *testing.T) {
	t.Parallel()
	const okDate = "2026-12-26T00:00:00Z"

	name, err := ExchangeName(1, "ask")
	if err != nil || name != "001-ask.md" {
		t.Fatalf("ExchangeName(1, ask) = %q, %v", name, err)
	}
	if _, err := ExchangeName(0, "ask"); err == nil {
		t.Error("ExchangeName(0) accepted")
	}
	if _, err := ExchangeName(1000, "answer"); err == nil {
		t.Error("ExchangeName(1000) accepted")
	}
	if _, err := ExchangeName(1, "note"); err == nil {
		t.Error("ExchangeName(note) accepted")
	}

	raw, err := RenderExchange("question", okDate, "z-design", "## Q1\nKeep spaces  ")
	if err != nil {
		t.Fatalf("RenderExchange question: %v", err)
	}
	ent, err := ParseExchangeEntry("001-question.md", raw)
	if err != nil {
		t.Fatalf("ParseExchangeEntry question: %v", err)
	}
	if ent.N != 1 || ent.Kind != "question" || ent.Date != okDate || ent.Step != "z-design" || ent.Body != "## Q1\nKeep spaces  " {
		t.Fatalf("unexpected entry: %+v", ent)
	}

	// Render refuses loose dates and misplaced step headers.
	if _, err := RenderExchange("ask", "2026-12-26 00:00:00Z", "", "hi"); err == nil {
		t.Error("loose date accepted")
	}
	if _, err := RenderExchange("ask", okDate, "z-ticket", "hi"); err == nil {
		t.Error("step on ask accepted")
	}
	if _, err := RenderExchange("answer", okDate, "z-design", "hi"); err == nil {
		t.Error("step on answer accepted")
	}
	if _, err := RenderExchange("question", okDate, "", "hi"); err == nil {
		t.Error("question without step accepted")
	}

	// Ordering skips dotfiles and enforces contiguous alternation.
	ordered, err := OrderExchangeNames([]string{".DS_Store", "003-answer.md", "001-ask.md", "002-question.md"})
	if err != nil || strings.Join(ordered, ",") != "001-ask.md,002-question.md,003-answer.md" {
		t.Fatalf("OrderExchangeNames = %v, %v", ordered, err)
	}
	for _, bad := range [][]string{
		{"001-ask.md", "notes.md"},
		{"001-ask.md", "003-question.md"},
		{"001-ask.md", "001-question.md"},
		{"001-answer.md"},
		{"001-question.md", "002-ask.md"},
		{"001-question.md", "002-question.md"},
	} {
		if _, err := OrderExchangeNames(bad); err == nil {
			t.Errorf("OrderExchangeNames(%v) accepted", bad)
		}
	}

	// 999 cap.
	many := make([]string, 0, ExchangeMaxMessages)
	many = append(many, "001-ask.md")
	for i := 2; i <= 998; i += 2 {
		many = append(many, fmt.Sprintf("%03d-question.md", i), fmt.Sprintf("%03d-answer.md", i+1))
	}
	if _, err := NextExchangeNumber(many, "question"); err == nil || !strings.Contains(err.Error(), "999") {
		t.Errorf("expected 999 cap refusal, got %v", err)
	}
}

func TestExchangeSealDiffAndValidation(t *testing.T) {
	t.Parallel()
	texts := map[string]string{
		"001-ask.md":      "date: 2026-12-26T00:00:00Z\n\nask",
		"002-question.md": "date: 2026-12-26T00:00:00Z\nstep: z-design\n\nq",
	}
	sealed := SealExchange(texts)
	if got := ExchangeDiff(sealed, texts); got != "" {
		t.Fatalf("identical diff = %q", got)
	}
	changed := map[string]string{
		"001-ask.md":      "date: 2026-12-26T00:00:00Z\n\nask",
		"002-question.md": "date: 2026-12-26T00:00:00Z\nstep: z-design\n\nq2",
	}
	if got := ExchangeDiff(sealed, changed); got != "changed 002-question.md" {
		t.Errorf("changed diff = %q", got)
	}
	added := map[string]string{
		"001-ask.md":      texts["001-ask.md"],
		"002-question.md": texts["002-question.md"],
		"003-answer.md":   "x",
	}
	if got := ExchangeDiff(sealed, added); got != "added 003-answer.md" {
		t.Errorf("added diff = %q", got)
	}
	removed := map[string]string{"001-ask.md": texts["001-ask.md"]}
	if got := ExchangeDiff(sealed, removed); got != "removed 002-question.md" {
		t.Errorf("removed diff = %q", got)
	}

	if AnswerRefusal("  \t\n") == "" || AnswerRefusal("a\x00b") == "" || AnswerRefusal(strings.Repeat("x", ExchangeMaxBytes+1)) == "" {
		t.Error("AnswerRefusal failed to refuse invalid input")
	}
	if AnswerRefusal(strings.Repeat("x", ExchangeMaxBytes)) != "" {
		t.Error("AnswerRefusal refused exact 64 KiB boundary")
	}
	if QuestionRefusal("") == "" || QuestionRefusal("q\x00") == "" || QuestionRefusal(strings.Repeat("q", ExchangeMaxBytes+1)) == "" {
		t.Error("QuestionRefusal failed to refuse invalid input")
	}
	if NormalizeForCompare("line 1  \r\nline 2\t\r\n\n") != "line 1\nline 2" {
		t.Errorf("unexpected NormalizeForCompare: %q", NormalizeForCompare("line 1  \r\nline 2\t\r\n\n"))
	}
}

func TestPromptExchangeParagraphs(t *testing.T) {
	t.Parallel()
	base := PromptInput{Step: "z-design", ID: "c0010", SkillPath: "z-nile/skills/z-design/SKILL.md", Worktree: "/wt", StateDir: "/st"}
	plain := Prompt(base)
	withNil := Prompt(PromptInput{Step: "z-design", ID: "c0010", SkillPath: "z-nile/skills/z-design/SKILL.md", Worktree: "/wt", StateDir: "/st", Exchange: &ExchangeInfo{Dir: "/st/exchange"}})
	if plain != withNil {
		t.Fatal("empty Exchange changed Prompt output")
	}

	// Unknown reply guidance.
	pUnk := Prompt(PromptInput{
		Step: "z-design", ID: "c0010", SkillPath: "s", Worktree: "/wt", StateDir: "/st",
		Exchange: &ExchangeInfo{
			Dir: "/st/exchange", Files: []string{"001-question.md", "002-answer.md"},
			AskStep: "z-design", LastStep: "z-design", ReplyKind: "unknown-reply",
		},
	})
	if !strings.Contains(pUnk, "read the answer in the question file") {
		t.Errorf("unknown-reply prompt missing guidance:\n%s", pUnk)
	}

	// Nested ask-only parent paragraph.
	pNest := Prompt(PromptInput{
		Step: "zz-review", ID: "c0010", Mode: "design", SkillPath: "s", Worktree: "/wt", StateDir: "/st/r",
		Exchange: &ExchangeInfo{
			Dir:    "/st/r/exchange",
			Parent: &ExchangeInfo{Dir: "/st/exchange", Files: []string{"001-ask.md"}},
		},
	})
	if !strings.Contains(pNest, "/st/exchange/001-ask.md") || !strings.Contains(pNest, "No step of that run has asked the user anything yet. You only read it.") {
		t.Errorf("nested ask-only prompt missing guidance:\n%s", pNest)
	}

	// Question last (no reply).
	pQ := Prompt(PromptInput{
		Step: "z-design", ID: "c0010", SkillPath: "s", Worktree: "/wt", StateDir: "/st",
		Exchange: &ExchangeInfo{
			Dir: "/st/exchange", Files: []string{"001-question.md"},
			AskStep: "z-design", LastStep: "z-design",
		},
	})
	if !strings.Contains(pQ, "it has no reply") {
		t.Errorf("question-last prompt missing guidance:\n%s", pQ)
	}
}
