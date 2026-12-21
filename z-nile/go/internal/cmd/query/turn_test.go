package query

import (
	"os"
	"path/filepath"
	"testing"

	"znile/internal/store"
)

func TestTurnFor(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	write(".trackers/demo/rafts/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: r\nslug: r\nissues: [f0042, c0007]\n---\n")
	write(".trackers/demo/issues/f0042/f0042.md", "---\nid: f0042\ntype: chore\ntitle: a\nslug: a\nraft: R0020\n---\n")
	write(".trackers/demo/issues/c0007/c0007.md", "---\nid: c0007\ntype: chore\ntitle: b\nslug: b\nraft: R0020\n---\n")
	write(".trackers/demo/issues/f0099/f0099.md", "---\nid: f0099\ntype: chore\ntitle: c\nslug: c\n---\n")

	tr, err := store.OpenTracker(dir)
	if err != nil {
		t.Fatal(err)
	}
	f42, err := tr.Get("f0042")
	if err != nil {
		t.Fatal(err)
	}
	f99, err := tr.Get("f0099")
	if err != nil {
		t.Fatal(err)
	}
	r20, err := tr.Get("R0020")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := TurnFor(dir, tr, f42, "code"); err != nil || got != 7 {
		t.Errorf("TurnFor f0042 code = %d %v, want 7", got, err)
	}
	if got, err := TurnFor(dir, tr, f42, "design"); err != nil || got != 42 {
		t.Errorf("TurnFor f0042 design = %d %v, want 42", got, err)
	}
	if got, err := TurnFor(dir, tr, r20, "final-review"); err != nil || got != 7 {
		t.Errorf("TurnFor R0020 final-review = %d %v, want 7", got, err)
	}
	if got, err := TurnFor(dir, tr, f99, "code"); err != nil || got != 99 {
		t.Errorf("TurnFor f0099 code = %d %v, want 99", got, err)
	}
	if got, err := TurnFor(dir, tr, nil, "code"); err != nil || got != 0 {
		t.Errorf("TurnFor nil = %d %v, want 0", got, err)
	}
}
