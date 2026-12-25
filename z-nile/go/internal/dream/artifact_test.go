package dream

import (
	"fmt"
	"strings"
	"testing"
)

func f64p(v float64) *float64 { return &v }
func i64p(v int64) *int64     { return &v }

func TestRedactTasteCandidates(t *testing.T) {
	t.Parallel()
	cs := []TasteCandidate{
		{Date: "2026-12-21", Text: "Don't add extra flags", Sources: []string{"f0110 rework W1", "f0111 rework W1"}},
		{Date: "2026-12-21", Text: "No, never leak CANARY-XYZ", Sources: []string{"claude/aaaaaaaa", "claude/bbbbbbbb"}},
		{Date: "2026-12-21", Text: "No, mixed secret", Sources: []string{"claude/cccccccc", "f0112 rework W1"}},
	}
	got := RedactTasteCandidates(cs)
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3", len(got))
	}
	if got[0] != cs[0].Line() {
		t.Errorf("rework-only line = %q, want %q", got[0], cs[0].Line())
	}
	want1 := "- 2026-12-21, dream claude/aaaaaaaa, claude/bbbbbbbb: [redacted transcript correction (2 sources)]"
	if got[1] != want1 {
		t.Errorf("claude line = %q, want %q", got[1], want1)
	}
	want2 := "- 2026-12-21, dream claude/cccccccc, f0112 rework W1: [redacted transcript correction (2 sources)]"
	if got[2] != want2 {
		t.Errorf("mixed line = %q, want %q", got[2], want2)
	}
	if strings.Contains(got[1], "CANARY-XYZ") || strings.Contains(got[2], "mixed secret") {
		t.Errorf("redacted line leaked transcript text: %v", got)
	}
}

func TestDiffLines(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		prev, next string
		wantAdd    int
		wantRem    int
	}{
		{"both empty", "", "", 0, 0},
		{"new file", "", "a\nb\nc\n", 3, 0},
		{"delete all", "a\nb\n", "", 0, 2},
		{"identical", "a\nb\n", "a\nb\n", 0, 0},
		{"trailing newline ignored", "a\nb", "a\nb\n", 0, 0},
		{"insert middle", "a\nc\n", "a\nb\nc\n", 1, 0},
		{"replace middle", "a\nb\nc\nd\n", "a\nx\ny\nd\n", 2, 2},
		{"reorder", "a\nb\nc\n", "c\nb\na\n", 2, 2},
	}
	for _, tc := range cases {
		add, rem := DiffLines(tc.prev, tc.next)
		if add != tc.wantAdd || rem != tc.wantRem {
			t.Errorf("%s: DiffLines = (%d, %d), want (%d, %d)", tc.name, add, rem, tc.wantAdd, tc.wantRem)
		}
	}

	// Trigger multiset fallback (> 4096 x 4096 interior).
	var p, n strings.Builder
	for i := 0; i < 4200; i++ {
		fmt.Fprintf(&p, "old-%d\n", i)
		fmt.Fprintf(&n, "new-%d\n", i)
	}
	add, rem := DiffLines(p.String(), n.String())
	if add != 4200 || rem != 4200 {
		t.Errorf("large fallback: DiffLines = (%d, %d), want (4200, 4200)", add, rem)
	}
}

func TestSpendTSVFormatAppendAndParse(t *testing.T) {
	t.Parallel()
	if strings.Contains(strings.ToLower(DreamSpendHeader), "energy") {
		t.Fatalf("header must not contain energy: %q", DreamSpendHeader)
	}
	if got := len(strings.Split(DreamSpendHeader, "\t")); got != 14 {
		t.Fatalf("header has %d columns, want 14", got)
	}

	m1 := RunMetrics{
		When:    "2026-12-21T03:30:12Z",
		Subject: "dream 2026-12-21 (1d)\twith\nws",
		Added:   48,
		Removed: 2,
		Minutes: 0.2,
		Records: 1,
		Tokens:  i64p(12345),
		Model:   "claude-sonnet-5-5-medium",
		Wall:    f64p(12.345),
		CPU:     f64p(0.412),
		AI:      f64p(11.9),
		Test:    nil,
		CostUSD: f64p(0.042),
	}
	m2 := RunMetrics{
		When:    "2026-12-21T04:00:01Z",
		Subject: "dream 2026-12-21 (1d)",
		Added:   2,
		Removed: 1,
		Minutes: 0.0,
		Records: 1,
		Wall:    f64p(0.18),
	}

	tsv, err := AppendSpendTSV("", m1)
	if err != nil {
		t.Fatalf("AppendSpendTSV first: %v", err)
	}
	tsv2, err := AppendSpendTSV(tsv, m2)
	if err != nil {
		t.Fatalf("AppendSpendTSV second: %v", err)
	}
	if !strings.HasPrefix(tsv2, tsv) {
		t.Fatalf("second append did not preserve prior content:\nfirst:\n%s\nsecond:\n%s", tsv, tsv2)
	}

	rows, err := ParseSpendTSV(tsv2)
	if err != nil {
		t.Fatalf("ParseSpendTSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	if rows[0].Subject != "dream 2026-12-21 (1d)withws" {
		t.Errorf("sanitized subject = %q", rows[0].Subject)
	}
	if rows[0].CostUSD == nil || *rows[0].CostUSD != 0.042 {
		t.Errorf("row 0 CostUSD = %v, want 0.042", rows[0].CostUSD)
	}
	if rows[0].Tokens == nil || *rows[0].Tokens != 12345 {
		t.Errorf("row 0 Tokens = %v, want 12345", rows[0].Tokens)
	}
	if rows[0].Test != nil {
		t.Errorf("row 0 Test = %v, want nil", rows[0].Test)
	}
	if rows[1].Tokens != nil || rows[1].CPU != nil || rows[1].AI != nil || rows[1].CostUSD != nil || rows[1].Test != nil {
		t.Errorf("row 1 should have nil optional model fields: %+v", rows[1])
	}
	if rows[1].Wall == nil || *rows[1].Wall != 0.18 {
		t.Errorf("row 1 Wall = %v, want 0.18", rows[1].Wall)
	}
	line2 := strings.Split(strings.TrimSuffix(tsv2, "\n"), "\n")[2]
	if !strings.HasSuffix(line2, "\tai,cost_usd,cpu,test,tokens") {
		t.Errorf("row 2 unmeasured suffix = %q", line2)
	}

	// Malformed header errors must name DreamSpendPath.
	if _, err := AppendSpendTSV("bad\theader\n", m1); err == nil || !strings.Contains(err.Error(), DreamSpendPath) {
		t.Errorf("AppendSpendTSV bad header err = %v, want mention of %s", err, DreamSpendPath)
	}
	for _, bad := range []string{
		"",
		"bad\theader\n",
		DreamSpendHeader + "\nonly\ttwo\n",
		DreamSpendHeader + "\n2026-12-21T00:00:00Z\tdream\tabc\t0\t0.0\t1\t\t\t0.100\t\t\t\t\tai,cost_usd,cpu,test,tokens\n",
		DreamSpendHeader + "\n2026-12-21T00:00:00Z\tdream\t1\t0\t0.0\t1\t\t\t0.100\t\t\t\t\tbogus\n",
	} {
		if _, err := ParseSpendTSV(bad); err == nil {
			t.Errorf("ParseSpendTSV(%q) succeeded, want error", bad)
		}
	}
}
