package guardutil

import (
	"bytes"
	"strings"
	"testing"
)

func TestEnvIsTTY(t *testing.T) {
	t.Parallel()
	if (Env{Stdin: &bytes.Buffer{}}).IsTTY() {
		t.Fatal("buffer stdin must not report TTY")
	}
	if !(Env{StdinIsTTY: func() bool { return true }}).IsTTY() {
		t.Fatal("StdinIsTTY true override must return true")
	}
	if (Env{StdinIsTTY: func() bool { return false }}).IsTTY() {
		t.Fatal("StdinIsTTY false override must return false")
	}
}

func TestProvenanceAndReworkCanonicalParsers(t *testing.T) {
	t.Parallel()
	rec, err := RecordProvenance("", false, "c0010", "unblocked", "human:Ada", "note|1", "2026-12-07 10:00")
	if err != nil {
		t.Fatalf("RecordProvenance failed: %v", err)
	}
	rows, err := ParseProvenance(rec)
	if err != nil || len(rows) != 1 || rows[0].Detail != "note/1" {
		t.Fatalf("ParseProvenance got rows=%+v err=%v", rows, err)
	}

	hash64 := strings.Repeat("a", 64)
	rw, n, err := AppendRework("", NewReworkEntry{
		Stage:    "design",
		When:     "2026-12-07T10:00:00Z",
		Guess:    "G1",
		Rejected: hash64,
		Owner:    "Keep it simple",
		Lesson:   "Check simplicity.",
		Ask:      "Is it minimal?",
	})
	if err != nil || n != 1 {
		t.Fatalf("AppendRework failed: n=%d err=%v", n, err)
	}
	entries, err := ParseRework(rw)
	if err != nil || len(entries) != 1 || entries[0].Owner != "Keep it simple" {
		t.Fatalf("ParseRework got entries=%+v err=%v", entries, err)
	}
	if _, _, err := AppendRework(rw, NewReworkEntry{
		Stage:    "code",
		When:     "2026-12-07T10:00:01Z",
		Guess:    "none",
		Rejected: "not-a-patch",
		Owner:    "Bad",
	}); err == nil {
		t.Fatal("expected invalid code rejected patch to fail")
	}
}
