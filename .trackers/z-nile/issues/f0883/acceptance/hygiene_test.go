package hygiene_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAC5_HygieneAndMockup checks that z-nile/settings.toml declares [targets], internal/stats/targets.go stays pure
// (no os or os/exec), and the clickable HTML mockup exists with zero purple.
func TestAC5_HygieneAndMockup(t *testing.T) {
	t.Parallel()

	top := os.Getenv("ZN_ROOT")
	if top == "" {
		wd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		top = filepath.Clean(filepath.Join(wd, "..", ".."))
	}

	// 1. z-nile/settings.toml includes [targets] defaults.
	settingsRaw, err := os.ReadFile(filepath.Join(top, "z-nile", "settings.toml"))
	if err != nil {
		t.Fatalf("read z-nile/settings.toml: %v", err)
	}
	for _, want := range []string{
		"[targets]",
		"ai_wait_max_pct",
		"blocked_wait_max_pct",
		"human_wait_max_pct",
		"stage_idea_design_pct",
		"stage_code_pct",
		"stage_review_pct",
		"rework_max_pct",
		"escapes_max",
	} {
		if !strings.Contains(string(settingsRaw), want) {
			t.Errorf("z-nile/settings.toml missing %q", want)
		}
	}

	// 2. internal/stats/targets.go stays pure (no os or os/exec imports).
	targetsGo, err := os.ReadFile(filepath.Join(top, "z-nile", "go", "internal", "stats", "targets.go"))
	if err != nil {
		t.Fatalf("read z-nile/go/internal/stats/targets.go: %v", err)
	}
	src := string(targetsGo)
	if strings.Contains(src, `"os"`) || strings.Contains(src, `"os/exec"`) {
		t.Errorf("internal/stats/targets.go must stay pure (no os or os/exec imports)")
	}

	// 3. Mockup exists with zero purple.
	mockupDir := os.Getenv("F0883_ITEM_DIR")
	if mockupDir == "" {
		mockupDir = filepath.Join(top, ".trackers", "z-nile", "issues", "f0883")
	}
	mockPath := filepath.Join(mockupDir, "mockup", "index.html")
	mockRaw, err := os.ReadFile(mockPath)
	if err != nil {
		t.Fatalf("read mockup %s: %v", mockPath, err)
	}
	low := strings.ToLower(string(mockRaw))
	if strings.Contains(low, "purple") || strings.Contains(low, "violet") {
		t.Errorf("mockup/index.html must contain zero purple/violet")
	}
}
