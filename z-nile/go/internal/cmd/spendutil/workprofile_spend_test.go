package spendutil

import (
	"strings"
	"testing"
)

func TestSpendTSVAndBufferProfiles(t *testing.T) {
	t.Parallel()
	plain := Row{When: "2026-12-25 10:00", Subject: "a", Added: 2, Removed: 1, Phase: "build", Unmeasured: "tokens,wall,cpu,ai"}
	fast := plain
	fast.WorkProfile = "fast"

	// Unprofiled stays 12-col.
	t12 := AppendTSV("", []Row{plain})
	if !strings.HasPrefix(t12, BufferHeader+"\n") || strings.Contains(t12, "work_profile") {
		t.Fatalf("expected 12-col TSV, got:\n%s", t12)
	}
	// Appending profiled row upgrades existing 12-col TSV to 13-col.
	t13 := AppendTSV(t12, []Row{fast})
	if !strings.HasPrefix(t13, ProfileBufferHeader+"\n") {
		t.Fatalf("expected upgraded 13-col TSV, got:\n%s", t13)
	}
	rows, err := ParseTSV(t13)
	if err != nil || len(rows) != 2 || rows[0].WorkProfile != "" || rows[1].WorkProfile != "fast" {
		t.Fatalf("ParseTSV upgraded = (%+v, %v)", rows, err)
	}

	// BufferLine stays 14-col when unprofiled, 15-col when profiled.
	w := 1.0
	bPlain := BufferLine{MS: 1000, Kind: "run", Phase: "build", Subject: "s", Wall: &w, CPU: &w, ID: "c0010"}
	bFast := bPlain
	bFast.WorkProfile = "fast"
	if got := len(strings.Split(RenderBufferLine(bPlain), "\t")); got != 14 {
		t.Fatalf("plain BufferLine cols = %d, want 14", got)
	}
	if got := len(strings.Split(RenderBufferLine(bFast), "\t")); got != 15 {
		t.Fatalf("fast BufferLine cols = %d, want 15", got)
	}
	parsed := ParseBuffer(RenderBufferLines([]BufferLine{bPlain, bFast}))
	folded := FoldBuffer(parsed, []string{"c0010"}, "main", "abc", 2000, true)
	if len(folded.Rows["c0010"]) != 2 {
		t.Fatalf("expected runs from distinct profiles to stay separate, got %+v", folded.Rows["c0010"])
	}
}
