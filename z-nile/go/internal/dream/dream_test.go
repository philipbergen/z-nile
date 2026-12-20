package dream

import (
	"strings"
	"testing"
	"time"
)

func TestDreamPureHelpers(t *testing.T) {
	t.Parallel()
	if d, err := ParseSince("1d"); err != nil || d != 1 {
		t.Fatalf("ParseSince(1d) = %d, %v", d, err)
	}
	if _, err := ParseSince("3d"); err == nil {
		t.Fatal("ParseSince(3d) succeeded")
	}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	w := NewWindow(now, 7)
	if !w.Has(w.From) || !w.Has(w.To) || w.Has(w.From.Add(-time.Second)) {
		t.Fatal("Window.Has boundary mismatch")
	}
	if Normalize("  Hello   WORLD \t") != "hello world" {
		t.Fatal("Normalize mismatch")
	}
	if Kebab("One, Two! Three Four", 3) != "one-two-three" {
		t.Fatal("Kebab mismatch")
	}
}

func TestDreamLessonAndTasteCandidates(t *testing.T) {
	t.Parallel()
	cands := LessonCandidates([]OneOff{
		{Item: "c0101", Ref: "review-001 F1", Cause: "missed zz-test/foo check", Erred: "zz-test"},
		{Item: "c0102", Ref: "note", Cause: "  Missed   zz-test/foo Check ", Erred: "zz-test"},
	}, map[string]bool{"zz-test/foo": true}, map[string]bool{"c0102": true}, nil)
	if len(cands) != 2 {
		t.Fatalf("got %d candidates, want 2 (cause + cited lesson)", len(cands))
	}
	if !strings.Contains(cands[0].NoteText("2026-12-15"), "Recurs as a one-off in 2 done items") {
		t.Fatalf("NoteText unexpected:\n%s", cands[0].NoteText("2026-12-15"))
	}

	line, ok := CorrectionLine("Don't skip tests\nmore")
	if !ok || line != "Don't skip tests" {
		t.Fatalf("CorrectionLine = %q, %v", line, ok)
	}
	tc := TasteCandidates([]Correction{
		{Source: "claude/11111111", Owner: "s1", At: time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), Text: "Don't skip tests"},
		{Source: "c0101 rework W1", Owner: "c0101", At: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), Text: "don't skip tests"},
	})
	if len(tc) != 1 || !strings.HasPrefix(tc[0].Line(), "- 2026-12-15, dream ") {
		t.Fatalf("TasteCandidates unexpected: %+v", tc)
	}
}

func TestDreamAuditAndScanCall(t *testing.T) {
	t.Parallel()
	p := Paths{
		First:   func(s string) bool { return s == "z-nile" },
		Exists:  func(r string) bool { return r == "z-nile/ok.sh" },
		Ignored: func(string) bool { return false },
		Literal: func(s string) bool { return s == "consent.md" },
		Known:   map[string]bool{"sync": true},
	}
	doc := "ok `z-nile/ok.sh` `./zn sync`\nbad `z-nile/gone.sh` `./zn nope` `z-nile/consent.md`\n```\n`z-nile/fenced.sh`\n```\n"
	refs := DeadRefs("AGENTS.md", doc, p)
	if len(refs) != 3 {
		t.Fatalf("got %d dead refs (%+v), want 3", len(refs), refs)
	}
	if !ScanCall(ToolCall{Name: "Read", Inputs: map[string]string{"file_path": "docs/AGENTS.md"}}, "claude-cli", []string{"/w"}) {
		t.Fatal("valid Read rejected")
	}
	if ScanCall(ToolCall{Name: "Read", Inputs: map[string]string{"file_path": "/etc/passwd"}}, "claude-cli", []string{"/w"}) {
		t.Fatal("outside Read allowed")
	}
	if ScanCall(ToolCall{Name: "Bash", Inputs: map[string]string{"command": "cat docs/../x"}}, "claude-cli", []string{"/w"}) {
		t.Fatal("traversal Bash allowed")
	}
}
