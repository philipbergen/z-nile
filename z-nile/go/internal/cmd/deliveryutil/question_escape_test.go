package deliveryutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHarvestProblemForDirsQuestionEscapes(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "c0010")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "Item: c0010\nStage: implementation\n\n## Question\nQ?\n\n## What was tried\nTried.\n\n## Open findings or error\nErr.\n\n## Options\n- retry: r (recommended)\n"
	escPath := filepath.Join(dir, "escalation.md")
	if err := os.WriteFile(escPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	// Uncovered question escape blocks harvest gate.
	if got := harvestProblemForDirs([]string{"c0010"}, map[string]string{"c0010": dir}); !strings.Contains(got, "c0010 escape question 1") {
		t.Errorf("expected uncovered question 1 problem, got %q", got)
	}

	// Covering harvest entry clears harvest gate.
	if err := os.WriteFile(filepath.Join(dir, "harvest.md"), []byte("- escape question 1 (erred z-design): one-off: gap\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := harvestProblemForDirs([]string{"c0010"}, map[string]string{"c0010": dir}); got != "" {
		t.Errorf("covered question escape should pass, got %q", got)
	}

	// Corrupt escalation.md fails closed even when harvest.md exists.
	if err := os.WriteFile(escPath, []byte("malformed header\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := harvestProblemForDirs([]string{"c0010"}, map[string]string{"c0010": dir}); !strings.Contains(got, "c0010/escalation.md:") {
		t.Errorf("corrupt escalation.md should fail closed, got %q", got)
	}
}
