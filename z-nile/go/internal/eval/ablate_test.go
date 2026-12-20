package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuleC7_RemoveSectionAndWithoutLessons(t *testing.T) {
	t.Parallel()
	doc := "# Top\n\n## Keep\nK\n~~~\n## Fenced\n~~~\n## Drop\nD\n### Sub\nS\n## End\nE\n"
	rev := Revision{
		"s/SKILL.md":     []byte(doc),
		"s/lessons/a.md": []byte("## Drop\nL\n"),
		"s/lessons/b.md": []byte("B\n"),
	}
	out, file, err := RemoveSection(rev, "## Drop  \t")
	if err != nil {
		t.Fatalf("RemoveSection failed: %v", err)
	}
	if file != "s/SKILL.md" {
		t.Fatalf("file=%q, want s/SKILL.md", file)
	}
	want := strings.Replace(doc, "## Drop\nD\n### Sub\nS\n", "", 1)
	if string(out["s/SKILL.md"]) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out["s/SKILL.md"], want)
	}
	// Fenced heading ignored.
	if _, _, err := RemoveSection(rev, "## Fenced"); err == nil {
		t.Fatal("fenced heading should not match")
	}
	// Duplicate heading reports both locations.
	dup := rev.With("s/extra.md", []byte("## Keep\nX\n"))
	if _, _, err := RemoveSection(dup, "## Keep"); err == nil || !strings.Contains(err.Error(), "s/SKILL.md:3") || !strings.Contains(err.Error(), "s/extra.md:1") {
		t.Fatalf("expected duplicate error with locations, got %v", err)
	}
	// Whole-file section leaves an empty file.
	whole, _, err := RemoveSection(Revision{"s/only.md": []byte("# Only\nbody\n")}, "# Only")
	if err != nil {
		t.Fatalf("whole-file RemoveSection failed: %v", err)
	}
	if v, ok := whole["s/only.md"]; !ok || len(v) != 0 {
		t.Fatalf("expected empty file kept, got ok=%v len=%d", ok, len(v))
	}
	// WithoutLessons.
	g := Grader{Target: "demo", Kind: "skill", Instructions: []string{"s"}}
	off, removed, err := WithoutLessons(rev, g)
	if err != nil {
		t.Fatalf("WithoutLessons failed: %v", err)
	}
	if got := strings.Join(removed, " "); got != "s/lessons/a.md s/lessons/b.md s/lessons/" {
		t.Fatalf("removed=%q", got)
	}
	if v, ok := off["s/lessons/"]; !ok || v != nil {
		t.Fatalf("missing removal key: ok=%v v=%v", ok, v)
	}
	if _, _, err := WithoutLessons(Revision{"s/SKILL.md": []byte(doc)}, g); err == nil {
		t.Fatal("expected refusal when no lessons exist")
	}
	if _, _, err := WithoutLessons(rev, Grader{Target: "demo", Kind: "alias"}); err == nil {
		t.Fatal("expected refusal for non-skill kind")
	}
}

func TestRuleC8_AblateReportAndTSV(t *testing.T) {
	t.Parallel()
	pass1, pass0, spread0 := 1.0, 0.0, 0.0
	rep := AblateReport{
		Target: "demo",
		Split:  "cases",
		Stamp:  "20261220-101500",
		Date:   "2026-12-20",
		Trials: 2,
		Ablate: AblateInfo{What: "section", Heading: "## Drop", Paths: []string{"s/SKILL.md"}},
		Models: []AblateModel{{
			Model: "m1",
			Judge: "j1",
			Scanned: struct {
				Subject bool `json:"subject"`
				Judge   bool `json:"judge"`
			}{Subject: true, Judge: true},
			Baseline: SideSummary{PassRate: &pass1, TrialSpread: &spread0, Tokens: jsonTokens{Subject: 60, Judge: 60, Total: 120}, WallSeconds: jsonWall{Subject: 1.0, Judge: 0.5, Total: 1.5}},
			Ablated:  SideSummary{PassRate: &pass0, TrialSpread: &spread0, Tokens: jsonTokens{Subject: 60, Judge: 0, Total: 60}, WallSeconds: jsonWall{Subject: 1.0, Total: 1.0}},
		}},
	}
	tsv := rep.TSV()
	for _, want := range []string{"m1\tpass_rate\t1.0000\t0.0000", "m1\tsubject_tokens\t60\t60", "m1\tjudge_tokens\t60\t0", "m1\twall_seconds\t1.5\t1.0"} {
		if !strings.Contains(tsv, want) {
			t.Fatalf("TSV missing %q:\n%s", want, tsv)
		}
	}
	raw, err := rep.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReport(raw); err == nil {
		t.Fatal("ReadReport must refuse zn-eval-ablate/1")
	}
}

func TestRuleC9_RevisionRemovalKeysAndEmptyFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, rel := range []string{"s/SKILL.md", "s/lessons/keep.md", "s/lessons/drop.md"} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rev := Revision{
		"s/lessons/": nil,
		"s/empty.md": nil,
		"s/zero.md":  []byte{},
	}
	diffFiles := map[string]bool{"s/lessons/keep.md": true}
	if err := overlayRevision(dir, rev, diffFiles); err != nil {
		t.Fatalf("overlayRevision failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "s/lessons/drop.md")); !os.IsNotExist(err) {
		t.Fatalf("drop.md should be removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "s/lessons/keep.md")); err != nil {
		t.Fatalf("keep.md (in diffFiles) should stay: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".eval-instructions/s/lessons")); !os.IsNotExist(err) {
		t.Fatalf("removal key must write nothing under .eval-instructions, err=%v", err)
	}
	for _, f := range []string{"s/empty.md", "s/zero.md", ".eval-instructions/s/empty.md", ".eval-instructions/s/zero.md"} {
		fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil || fi.Size() != 0 {
			t.Fatalf("%s expected empty regular file, fi=%v err=%v", f, fi, err)
		}
	}
}

func TestRuleC13_ModeReportDirsAndSchemas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	elsewhere := t.TempDir()
	modeDir := filepath.Join(dir, ".cache", "evals", "demo", "ablate")
	if err := os.MkdirAll(filepath.Dir(modeDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, modeDir); err != nil {
		t.Fatal(err)
	}
	if err := CheckModeReportDir(dir, "demo", "ablate"); err == nil {
		t.Fatal("expected symlink refusal for ablate dir")
	}
	if _, err := WriteABReport(t.TempDir(), ABReport{Target: "demo", Split: "cases", Stamp: "20261220-101500", Date: "2026-12-20"}); err != nil {
		t.Fatalf("WriteABReport failed: %v", err)
	}
	raw, err := (ABReport{Target: "demo"}).JSON()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReport(raw); err == nil {
		t.Fatal("ReadReport must refuse zn-eval-ab/1")
	}
}
