// c0633's whole-file pin: every file c0633 edits is its base text (the merge base with origin/main, which check.sh
// exports) with exactly c0633's change applied, byte for byte. Copied beside port_golden_test.go in a copy of
// z-nile/go/internal/porttest and run by check.sh only while the ticket's specs are sequestered.
//
//	C0633_BASE     a folder holding the base text of each edited file, at its path from z-nile/, the home
//	C0633_TREE     the home (z-nile/) whose files are judged
//	C0633_INSERTS  the folder holding insert-mask.txt and insert-call.txt
package porttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// c0633Read reads a file or fails the case.
func c0633Read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// c0633Once fails the case (the base moved) unless anchor is in text exactly once, and returns where.
func c0633Once(t *testing.T, file, text, anchor string) int {
	t.Helper()
	if n := strings.Count(text, anchor); n != 1 {
		t.Fatalf("the base moved: %s holds %q %d times, want once", file, anchor, n)
	}
	return strings.Index(text, anchor)
}

func TestC0633EditsOnTheBase(t *testing.T) {
	base, tree, inserts := os.Getenv("C0633_BASE"), os.Getenv("C0633_TREE"), os.Getenv("C0633_INSERTS")
	if base == "" || tree == "" || inserts == "" {
		t.Fatal("C0633_BASE, C0633_TREE and C0633_INSERTS must name folders")
	}
	mask := c0633Read(t, filepath.Join(inserts, "insert-mask.txt"))
	call := c0633Read(t, filepath.Join(inserts, "insert-call.txt"))
	const maskAt, callAfter = "// goldenName is the file of a case's golden.\n", "\t\t\tgot := f.text()\n"
	for _, dir := range []string{"tests/acceptance/c0594", "go/internal/porttest"} {
		file := filepath.Join(dir, "port_golden_test.go")
		was := c0633Read(t, filepath.Join(base, file))
		i := c0633Once(t, file, was, maskAt)
		j := c0633Once(t, file, was, callAfter) + len(callAfter)
		if j < i {
			t.Fatalf("the base moved: in %s the call site comes before %q", file, maskAt)
		}
		want := was[:i] + mask + was[i:j] + call + was[j:]
		if got := c0633Read(t, filepath.Join(tree, file)); got != want {
			t.Errorf("%s is not its base with c0633's two insertions\n%s", file, portDiff(want, got))
		}
	}
	for _, dir := range []string{"tests/acceptance/c0594", "go/internal/porttest/testdata/port"} {
		for _, name := range c0633Five {
			file := filepath.Join(dir, goldenName(name))
			was := c0633Read(t, filepath.Join(base, file))
			i := c0633Once(t, file, was, c0633From)
			j := c0633Once(t, file, was, c0633To)
			if j < i || strings.Contains(was[i:j], "\n") || !strings.HasSuffix(was[:i], ". ") {
				t.Fatalf("the base moved: in %s the span is not one line's text from a sentence's start to %q", file, c0633To)
			}
			want := was[:i] + c0633Mask + was[j:]
			if got := c0633Read(t, filepath.Join(tree, file)); got != want {
				t.Errorf("%s is not its base with exactly the questions.md span masked\n%s", file, portDiff(want, got))
			}
		}
	}
}
