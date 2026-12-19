package spendutil

import (
	"testing"
)

func TestHistoryFirstAtMovedAndCompactionCut(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	t.Run("moved document keeps its first add", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/f0001/f0001.md b/.trackers/z-nile/issues/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-02T10:00:00Z bbb222\n" +
			"diff --git a/.trackers/z-nile/issues/f0001/f0001.md b/.trackers/z-nile/issues/f0001/f0001.md\n" +
			"deleted file mode 100644\n" +
			"diff --git a/.trackers/z-nile/issues/active/f0001/f0001.md b/.trackers/z-nile/issues/active/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: active-d-e-f\n" +
			"@@C 2026-12-03T10:00:00Z ccc333\n" +
			"diff --git a/.trackers/z-nile/issues/active/f0001/f0001.md b/.trackers/z-nile/issues/active/f0001/f0001.md\n" +
			"deleted file mode 100644\n" +
			"diff --git a/.trackers/z-nile/issues/done/f0001/f0001.md b/.trackers/z-nile/issues/done/f0001/f0001.md\n" +
			"new file mode 100644\n" +
			"+status: done-g-h-i\n"
		h := ParseHistory(logText, roots, nil)
		wantFirst := ISOSeconds("2026-12-01T10:00:00Z")
		if got := h.FirstAt["f0001"]; got != wantFirst {
			t.Fatalf("FirstAt[f0001] = %v, want %v", got, wantFirst)
		}
		wantDone := ISOSeconds("2026-12-03T10:00:00Z")
		if got := h.DoneAt["f0001"]; got != wantDone {
			t.Fatalf("DoneAt[f0001] = %v, want %v", got, wantDone)
		}
	})

	t.Run("compaction-cut life has no FirstAt", func(t *testing.T) {
		t.Parallel()
		logText := "" +
			"@@C 2026-12-01T10:00:00Z aaa111\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-02T10:00:00Z bbb222\n" +
			"diff --git a/.trackers/compaction.txt b/.trackers/compaction.txt\n" +
			"new file mode 100644\n" +
			"+f0010 -> f0002\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: new-a-b-c\n" +
			"@@C 2026-12-03T10:00:00Z ccc333\n" +
			"diff --git a/.trackers/z-nile/issues/f0002/f0002.md b/.trackers/z-nile/issues/f0002/f0002.md\n" +
			"deleted file mode 100644\n" +
			"diff --git a/.trackers/z-nile/issues/done/f0002/f0002.md b/.trackers/z-nile/issues/done/f0002/f0002.md\n" +
			"new file mode 100644\n" +
			"+status: done-g-h-i\n"
		readMap := func(_, _ string) (string, bool) {
			return "f0010 -> f0002\n", true
		}
		h := ParseHistory(logText, roots, readMap)
		if got, ok := h.FirstAt["f0002"]; ok {
			t.Fatalf("FirstAt[f0002] = %v, want absent after compaction cut", got)
		}
	})
}
