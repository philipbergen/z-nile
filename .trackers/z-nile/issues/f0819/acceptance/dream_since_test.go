package f0819_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "zn")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root from %s", wd)
		}
		dir = parent
	}
}

func runDream(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(root, "zn"), append([]string{"dream"}, args...)...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestDreamSinceRanges(t *testing.T) {
	root := repoRoot(t)

	// Invalid values must be rejected with exit non-zero and a clear error.
	bad := []string{"0d", "-1d", "d", "1x", "1w2d", "1.5d", "99999999999999999999d"}
	for _, s := range bad {
		out, err := runDream(t, root, "--since", s)
		if err == nil {
			t.Errorf("expected error for --since %q, got success: %s", s, out)
		}
		if !strings.Contains(strings.ToLower(out), "since") {
			t.Errorf("expected error mentioning --since for %q, got: %s", s, out)
		}
	}

	// Usage text must document the supported units.
	out, err := runDream(t, root, "--bogus-flag")
	if err == nil {
		t.Fatalf("expected usage error for --bogus-flag, got success")
	}
	for _, unit := range []string{"d", "w", "m", "q", "y"} {
		if !strings.Contains(out, unit) {
			t.Errorf("usage output missing unit %q: %s", unit, out)
		}
	}
	if strings.Contains(out, "1d|7d") {
		t.Errorf("usage output still says 1d|7d: %s", out)
	}
}
