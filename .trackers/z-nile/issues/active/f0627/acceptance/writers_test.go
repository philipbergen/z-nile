package handoff

// f0627 AC2: the rule that binds c0250's escalation.md and c0277's recovery note whenever they land: a package that
// names such a note uses the handoff's four parts. check.sh copies this file into z-nile/go/internal/handoff.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const writerWith = `package escalation

import "znile/internal/handoff"

// Note is a blocked raft's note.
func Note(parts [4]string) string { return "# escalation.md\n" + handoff.Render(2, parts) }
`

const writerWithout = `package escalation

// File is the note's name.
const File = "escalation.md"
`

const writerAliased = `package takeover

import h "znile/internal/handoff"

const marker = ".cache/discarded"

var parts = h.Parts
`

const commentOnly = `package other

// escalation.md is written by c0250; this file only mentions it in a comment.
func F() {}
`

func TestF0627WriterProblems(t *testing.T) {
	if p := WriterProblems(map[string]string{"internal/escalation/note.go": writerWith}); len(p) != 0 {
		t.Errorf("a writer that renders the parts: %q", p)
	}
	p := WriterProblems(map[string]string{"internal/escalation/file.go": writerWithout})
	if len(p) != 1 || !strings.HasPrefix(p[0], `internal/escalation: file.go names "escalation.md", but no file of the package uses handoff.Render, handoff.NoteProblems or handoff.Parts`) {
		t.Errorf("a writer that does not: %q", p)
	}
	// the rule is per package: another file of the same package may render the parts
	if p := WriterProblems(map[string]string{"internal/escalation/file.go": writerWithout, "internal/escalation/note.go": writerWith}); len(p) != 0 {
		t.Errorf("a package whose other file renders the parts: %q", p)
	}
	// an aliased import and handoff.Parts count; c0277's marker counts
	if p := WriterProblems(map[string]string{"internal/takeover/t.go": writerAliased}); len(p) != 0 {
		t.Errorf("an aliased import using Parts: %q", p)
	}
	for _, m := range NoteMarkers {
		src := "package x\n\nconst f = \"a" + m + "b\"\n"
		if p := WriterProblems(map[string]string{"internal/x/x.go": src}); len(p) != 1 {
			t.Errorf("marker %q: %q", m, p)
		}
	}
	// a comment is not a name, a test file and the handoff package itself are skipped
	skipped := map[string]string{
		"internal/other/other.go":          commentOnly,
		"internal/escalation/file_test.go": writerWithout,
		"internal/handoff/handoff.go":      writerWithout,
		"internal/escalation/README.md":    writerWithout,
	}
	if p := WriterProblems(skipped); len(p) != 0 {
		t.Errorf("skipped files: %q", p)
	}
	// a calling package that does not import handoff, or uses another name, does not count
	fake := "package escalation\n\nvar handoff struct{ Render func(int, [4]string) string }\n\nconst f = \"escalation.md\"\n\nvar s = handoff.Render\n"
	if p := WriterProblems(map[string]string{"internal/escalation/fake.go": fake}); len(p) != 1 {
		t.Errorf("a local variable named handoff: %q", p)
	}
	if p := WriterProblems(map[string]string{"internal/x/bad.go": "package x\nfunc {"}); len(p) != 1 || !strings.Contains(p[0], "internal/x/bad.go: does not parse") {
		t.Errorf("a file that does not parse: %q", p)
	}
}

// The rule holds on the module as it stands: z-nile/go's own sources, read from the copy check.sh runs in.
func TestF0627WriterProblemsOnTheModule(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && p != root {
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
	if len(files) < 100 || files["internal/handoff/handoff.go"] == "" {
		t.Fatalf("read %d Go files from %s: not the module", len(files), root)
	}
	if p := WriterProblems(files); len(p) != 0 {
		t.Errorf("the module: %q", p)
	}
	// the package's own tests keep this rule at every gate
	found := false
	entries, _ := os.ReadDir(".")
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_test.go") && !strings.HasPrefix(e.Name(), "f0627_") {
			raw, _ := os.ReadFile(e.Name())
			if strings.Contains(string(raw), "WriterProblems(") {
				found = true
			}
		}
	}
	if !found {
		t.Error("no test of internal/handoff's own (a *_test.go other than f0627's copies) runs WriterProblems over the module")
	}
}
