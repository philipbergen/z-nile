package slowtier

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "z-nile", "tests")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "slow.tsv"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoad(t *testing.T) {
	t.Parallel()
	if got, err := Load(t.TempDir()); err != nil || len(got) != 0 {
		t.Fatalf("no manifest: %v %v, want an empty tier", got, err)
	}
	got, err := Load(write(t, "12.5\ttests/a.spec.luau\n3\ttests/b.spec.luau\n"))
	if err != nil || len(got) != 2 || !got["tests/a.spec.luau"] || !got["tests/b.spec.luau"] {
		t.Fatalf("two lines: %v %v", got, err)
	}
	for _, bad := range []string{"", "x\ttests/a.spec.luau\n", "1\ttests/a.spec.luau\n2\ttests/a.spec.luau\n", "1 tests/a.spec.luau\n"} {
		if _, err := Load(write(t, bad)); err == nil {
			t.Errorf("%q: want a refusal", bad)
		}
	}
}
