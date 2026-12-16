package taste

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestRepositoryTasteWithinCap reads the checkout's taste.md (four folders above this package) and fails when it is missing or over
// the cap.
func TestRepositoryTasteWithinCap(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", File))
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatal("taste.md is missing at the checkout's top (z-nile/README.md, Owner taste)")
	}
	if err != nil {
		t.Fatal(err)
	}
	if problem := CapProblem(string(raw)); problem != "" {
		t.Fatal(problem)
	}
}
