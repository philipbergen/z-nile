package deliveryutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHarvestProblemHints(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, content string) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Hint\nslug: hint\nreworks: untracked\n---\n# c0010\n")
	write(".trackers/z-nile/issues/c0010/design-review-001.md", "# Review 001\n### F1 [low] wording\nErred: z-design\nUpstream: none\nVerdict: approve\n")

	// Unharvested review finding hints the finding form, never - escape ...
	gotFinding := HarvestProblem(dir, []string{"c0010"})
	if !strings.Contains(gotFinding, "(- design-review-001 F1 (erred <skill>): ...)") {
		t.Fatalf("finding hint = %q, want (- design-review-001 F1 (erred <skill>): ...)", gotFinding)
	}
	if strings.Contains(gotFinding, "- escape ") {
		t.Fatalf("finding hint must not suggest - escape: %q", gotFinding)
	}

	// Once finding is harvested, unharvested rework escape hints - escape rework 1 ...
	write(".trackers/z-nile/issues/c0010/harvest.md", "- design-review-001 F1 (erred z-design): one-off: wording\n")
	gotEscape := HarvestProblem(dir, []string{"c0010"})
	if !strings.Contains(gotEscape, "(- escape rework 1 (erred <skill>): ...)") {
		t.Fatalf("escape hint = %q, want (- escape rework 1 (erred <skill>): ...)", gotEscape)
	}
}
