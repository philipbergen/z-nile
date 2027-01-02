package lessons

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestQuestionEscapeParsingScanningAndCounts(t *testing.T) {
	t.Parallel()

	// parseEscapeLine accepts escape question <n>, rejects upkeep: and invalid <n>.
	e, prob, matched := parseEscapeLine("c0010", "- escape question 2 (erred z-design): one-off: missed edge")
	if !matched || prob != "" || e.EscapeKind != "question" || e.EscapeN != 2 {
		t.Fatalf("parseEscapeLine valid question: (%+v, %q, %v)", e, prob, matched)
	}
	if _, prob, matched := parseEscapeLine("c0010", "- escape question 1 (erred z-design): upkeep: bad"); !matched || !strings.Contains(prob, "upkeep") {
		t.Errorf("expected upkeep refusal on question escape, got (%q, %v)", prob, matched)
	}
	if _, prob, matched := parseEscapeLine("c0010", "- escape question 0 (erred z-design): one-off: zero"); !matched || prob == "" {
		t.Errorf("expected refusal for question 0, got (%q, %v)", prob, matched)
	}

	// ItemAt scans escalation files, transfers amend-design/split raft ownership to Layer, and fails closed on parse errors.
	dir := t.TempDir()
	issueDir := filepath.Join(dir, "issues", "c0010")
	raftDir := filepath.Join(dir, "rafts", "retired", "R0090")
	layerDir := filepath.Join(dir, "issues", "c0020")
	for _, d := range []string{issueDir, raftDir, layerDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	body := "\n## Question\nQ?\n\n## What was tried\nTried.\n\n## Open findings or error\nErr.\n\n## Options\n- retry: r (recommended)\n"
	mustWrite := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// question 1: design not-avoidable (not an escape)
	mustWrite(filepath.Join(issueDir, "escalation-001.md"), "Item: c0010\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: api\n"+body)
	// question 2: design avoidable (escape, Found: design)
	mustWrite(filepath.Join(issueDir, "escalation-002.md"), "Item: c0010\nStage: design\nAvoidable: avoidable\nAvoidable reason: missed\n"+body)
	// question 3: implementation (escape, Found: implementation)
	mustWrite(filepath.Join(issueDir, "escalation.md"), "Item: c0010\nStage: implementation\n"+body)
	mustWrite(filepath.Join(issueDir, "harvest.md"), "- escape question 2 (erred z-idea): one-off: idea gap\n- escape question 3 (erred z-design): one-off: design gap\n")

	// Unfolded amend-design note copied from R0090 to c0020 belongs only to c0020.
	unfolded := "Item: R0090\nLayer: c0020\nStage: implementation\n" + body + "\n## Resolution\nDecision: amend-design\nAnswer: ok\nBy: human:Ada\nWhen: 2026-12-27 10:00\n"
	mustWrite(filepath.Join(raftDir, "escalation.md"), unfolded)
	mustWrite(filepath.Join(layerDir, "escalation.md"), unfolded)

	it10, any10 := ItemAt("c0010", issueDir)
	if !any10 || !slices.Equal(it10.QuestionEscapes, []int{2, 3}) {
		t.Fatalf("c0010 QuestionEscapes = %v (any=%v), want [2 3]", it10.QuestionEscapes, any10)
	}
	itR90, _ := ItemAt("R0090", raftDir)
	if len(itR90.QuestionEscapes) != 0 {
		t.Errorf("R0090 should transfer unfolded note ownership, got %v", itR90.QuestionEscapes)
	}
	it20, any20 := ItemAt("c0020", layerDir)
	if !any20 || !slices.Equal(it20.QuestionEscapes, []int{1}) {
		t.Errorf("c0020 QuestionEscapes = %v (any=%v), want [1]", it20.QuestionEscapes, any20)
	}

	// UncoveredEscapes reports c0020 question 1, not covered c0010 questions or R0090.
	uncov := UncoveredEscapes([]Item{it10, it20, itR90})
	if !slices.Equal(uncov, []string{"c0020 escape question 1"}) {
		t.Errorf("UncoveredEscapes = %v, want [c0020 escape question 1]", uncov)
	}

	// Escapes and EscapeCounts map design question to Found: "design" and implementation question to Found: "implementation".
	escs := Escapes(it10)
	if len(escs) != 2 {
		t.Fatalf("Escapes(c0010) = %+v, want 2 question escapes", escs)
	}
	if escs[0].Kind != "question" || escs[0].Ref != "question 2" || escs[0].Made != StageIdea || escs[0].Found != string(StageDesign) {
		t.Errorf("escs[0] = %+v, want question 2 Made=idea Found=design", escs[0])
	}
	if escs[1].Kind != "question" || escs[1].Ref != "question 3" || escs[1].Made != StageDesign || escs[1].Found != string(StageImpl) {
		t.Errorf("escs[1] = %+v, want question 3 Made=design Found=implementation", escs[1])
	}
	counts := EscapeCounts([]Item{it10})
	cell := func(made, found string) int {
		for _, c := range counts {
			if c.Made == made && c.Found == found {
				return c.Count
			}
		}
		return 0
	}
	if cell("idea", "design") != 1 || cell("design", "implementation") != 1 {
		t.Errorf("EscapeCounts = %+v, want idea->design=1 and design->implementation=1", counts)
	}

	// checkEscapeEntry rejects non-escape question 1 and missing question 99.
	var probs []string
	tree := Tree{Skills: map[string]bool{"z-design": true}, Lessons: map[string]string{}}
	checkEscapeEntry(it10, Entry{Item: "c0010", EscapeKind: "question", EscapeN: 1, Erred: "z-design", OneOff: "x"}, tree, func(string, string, string) bool { return false }, func(s string) { probs = append(probs, s) })
	if len(probs) == 0 || !strings.Contains(probs[0], "no question escape 1") {
		t.Errorf("expected checkEscapeEntry refusal for non-escape question 1, got %v", probs)
	}

	// Unreadable escalation.md sets EscalationErr and fails closed in UncoveredEscapes.
	badDir := filepath.Join(dir, "issues", "c0030")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(filepath.Join(badDir, "escalation.md"), "not a valid header line\n")
	it30, any30 := ItemAt("c0030", badDir)
	if !any30 || it30.EscalationErr == "" {
		t.Fatalf("expected EscalationErr on unreadable escalation.md, got %+v (any=%v)", it30, any30)
	}
	if u := UncoveredEscapes([]Item{it30}); len(u) != 1 || !strings.Contains(u[0], "c0030/escalation.md:") {
		t.Errorf("UncoveredEscapes did not fail closed on EscalationErr: %v", u)
	}
}
