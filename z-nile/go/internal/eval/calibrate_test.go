package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleCalibration(rev Revision) Calibration {
	rows := make([]CalibrationRow, 10)
	for i := range rows {
		r := CalibrationRow{
			N:      i + 1,
			Case:   "c1-catch",
			Trial:  i + 1,
			Owner:  "PASS",
			Grader: "PASS",
		}
		if i == 2 {
			r.Grader = "FAIL"
			r.Failed = []string{"verdict", "expect"}
		}
		if i == 4 {
			r.Grader = "FAIL"
			r.Failed = []string{"D1", "Q2"}
		}
		rows[i] = r
	}
	return Calibration{
		Target:   "demo",
		Date:     "2026-12-20",
		Stamp:    "20261220-101500",
		Split:    "cases",
		Seed:     "seed-1",
		Subject:  "claude-opus-5-5-high",
		Judge:    "claude-fable-5-2-high",
		Grader:   strings.Repeat("a", 64),
		Revision: RevisionEntries(rev),
		Rows:     rows,
	}
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestRuleC5_CalibrationRoundTripAndStrict(t *testing.T) {
	t.Parallel()
	rev := Revision{"s/SKILL.md": []byte("# Skill\n"), "s/lessons/a.md": []byte("L\n"), "s/lessons/": nil}
	c := sampleCalibration(rev)
	text := c.Render()
	if c.Agreement() != 8 {
		t.Fatalf("Agreement=%d, want 8", c.Agreement())
	}
	got, err := ParseCalibration(text, "demo", "p.md")
	if err != nil {
		t.Fatalf("ParseCalibration valid failed: %v", err)
	}
	if got.Render() != text {
		t.Fatalf("round trip mismatch:\ngot:\n%s\nwant:\n%s", got.Render(), text)
	}
	// Empty revision renders (none).
	alias := c
	alias.Revision = nil
	aliasText := alias.Render()
	if !strings.Contains(aliasText, "\n## Revision\n\n(none)\n\n## Outputs\n") {
		t.Fatalf("empty revision:\n%s", aliasText)
	}
	if _, err := ParseCalibration(aliasText, "demo", "alias.md"); err != nil {
		t.Fatalf("alias ParseCalibration failed: %v", err)
	}
	// Rejection cases.
	bads := []struct {
		name string
		mut  func(string) string
	}{
		{"crlf", func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }},
		{"trailing space", func(s string) string { return strings.Replace(s, "- seed: seed-1\n", "- seed: seed-1 \n", 1) }},
		{"bad agreement", func(s string) string { return strings.Replace(s, "- agreement: 8/10\n", "- agreement: 9/10\n", 1) }},
		{"missing newline", func(s string) string { return strings.TrimSuffix(s, "\n") }},
		{"unknown key", func(s string) string {
			return strings.Replace(s, "- split: cases\n", "- split: cases\n- extra: x\n", 1)
		}},
		{"dup row", func(s string) string {
			return strings.Replace(s, "| 2 | c1-catch | 2 |", "| 2 | c1-catch | 1 |", 1)
		}},
		{"bad failed id", func(s string) string { return strings.Replace(s, "D1,Q2", "D0,Q2", 1) }},
		{"dup failed id", func(s string) string { return strings.Replace(s, "D1,Q2", "Q2,Q2", 1) }},
	}
	for _, b := range bads {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseCalibration(b.mut(text), "demo", "bad.md"); err == nil || !strings.Contains(err.Error(), "bad.md:") {
				t.Fatalf("expected error naming bad.md:, got %v", err)
			}
		})
	}
	if _, err := ParseCalibration(text, "other", "other.md"); err == nil {
		t.Fatal("expected target mismatch error")
	}
}

func TestRuleC6_StaleAndCalibrationLine(t *testing.T) {
	t.Parallel()
	rev := Revision{"s/SKILL.md": []byte("v1"), "s/notes.txt": []byte("n")}
	c := sampleCalibration(rev)
	if stale := Stale(c, strings.Repeat("a", 64), "claude-fable-5-2-high", rev); len(stale) != 0 {
		t.Fatalf("expected fresh, got %v", stale)
	}
	freshLine := CalibrationLine("m", &c, nil, strings.Repeat("a", 64), "claude-fable-5-2-high", rev)
	if freshLine != "eval: m: judge calibrated: 80% agreement with the owner (8/10, 2026-12-20)" {
		t.Fatalf("freshLine=%q", freshLine)
	}
	changed := rev.With("s/SKILL.md", []byte("v2")).With("s/added.md", []byte("a"))
	delete(changed, "s/notes.txt")
	stale := Stale(c, strings.Repeat("b", 64), "gemini-4-carbon-high", changed)
	want := "grader.md changed; judge claude-fable-5-2-high -> gemini-4-carbon-high; s/SKILL.md changed; s/added.md added; s/notes.txt removed"
	if got := strings.Join(stale, "; "); got != want {
		t.Fatalf("stale=%q, want %q", got, want)
	}
	// Missing file -> nil, nil.
	dir := t.TempDir()
	got, err := ReadCalibration(dir, "demo")
	if got != nil || err != nil {
		t.Fatalf("missing ReadCalibration=(%v,%v), want nil,nil", got, err)
	}
	if line := CalibrationLine("m", nil, nil, "", "", rev); line != "eval: m: judge not calibrated (no calibration record)" {
		t.Fatalf("none line=%q", line)
	}
	// Symlink refused.
	target := filepath.Join(dir, "real.md")
	if err := os.WriteFile(target, []byte(c.Render()), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, filepath.FromSlash(CalibrationPath("demo")))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCalibration(dir, "demo"); err == nil {
		t.Fatal("expected symlink refusal")
	}
	// CalibrationOrder matches SHA-256.
	if gotOrder, wantOrder := CalibrationOrder("s1", "c1-catch", 2), sha256Hex("s1\nc1-catch\n2"); gotOrder != wantOrder {
		t.Fatalf("CalibrationOrder=%q, want %q", gotOrder, wantOrder)
	}
}
