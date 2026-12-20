package handoff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPartsAndCap(t *testing.T) {
	t.Parallel()
	if Parts != [4]string{"Decided and why", "Done and left", "Key files", "Tried and failed"} || MaxLines != 60 {
		t.Errorf("Parts %q MaxLines %d", Parts, MaxLines)
	}
}

// TestInstructionsCarryTheSentences pins ReadFirst and WriteAtStop in every place that starts a worker on a raft.
func TestInstructionsCarryTheSentences(t *testing.T) {
	t.Parallel()
	// affected: local (reads repository skills and prompt template outside module when present)
	top := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(top, "skills")); err != nil {
		t.Skip("the module stands alone, without z-nile's skills")
	}
	for _, rel := range []string{"skills/zz-execute/SKILL.md", "skills/z-work/SKILL.md", "templates/prompt.md"} {
		raw, err := os.ReadFile(filepath.Join(top, rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{ReadFirst, WriteAtStop} {
			if !strings.Contains(string(raw), s) {
				t.Errorf("%s lacks %q", rel, s)
			}
		}
	}
}

// TestNoteWritersUseTheParts runs WriterProblems over the module, so c0250 and c0277 meet it whenever they land.
func TestNoteWritersUseTheParts(t *testing.T) {
	t.Parallel()
	// affected: local (walks z-nile/go sources to verify WriterProblems on the module)
	root := filepath.Join("..", "..")
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".go") {
			raw, rerr := os.ReadFile(p)
			if rerr != nil {
				return rerr
			}
			rel, _ := filepath.Rel(root, p)
			files[filepath.ToSlash(rel)] = string(raw)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := WriterProblems(files); len(p) != 0 {
		t.Error(strings.Join(p, "\n"))
	}
}
