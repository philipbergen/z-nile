package trackerfmt

import (
	"strings"
	"testing"
)

func TestRecordPathsAndDesignRecord(t *testing.T) {
	t.Parallel()
	doc := "---\nid: c0010\ntype: chore\nstatus: new-a-b\nraft: \ndesign: draft\ntributary: t\ncohort: c\n---\n\n## Design\nHello.\n"
	files := map[string]string{
		"c0010.md":             doc,
		"check.sh":             "#!/usr/bin/env bash\n",
		"acceptance/a_test.go": "package a\n",
		"experiments/p.txt":    "exp\n",
		"design-review-001.md": "Verdict: approve\n",
		"design-refute-001.md": "- F1: fixed; consequences: none\n",
		"harvest.md":           "note\n",
		"spend.md":             "spend\n",
		"spend.d/1.md":         "row\n",
		"guesses.md":           "guess\n",
		"approval.md":          "app\n",
		"decisions.md":         "dec\n",
		"rework.md":            "rw\n",
		"explainer.html":       "<html/>\n",
		"prompt.md":            "prompt\n",
	}
	got := RecordPaths("c0010", files, false)
	want := []string{"acceptance/a_test.go", "c0010.md", "check.sh", "experiments/p.txt"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("RecordPaths(false) = %v, want %v", got, want)
	}
	gotSpecs := RecordPaths("c0010", files, true)
	wantSpecs := []string{"acceptance/a_test.go", "check.sh"}
	if strings.Join(gotSpecs, ",") != strings.Join(wantSpecs, ",") {
		t.Fatalf("RecordPaths(true) = %v, want %v", gotSpecs, wantSpecs)
	}

	base := DesignRecord("c0010", files)
	if !hex12OnlyRe.MatchString(base) {
		t.Fatalf("DesignRecord = %q, want 12 lowercase hex", base)
	}

	// Process frontmatter changes do not change DesignRecord.
	doc2 := strings.Replace(doc, "status: new-a-b", "status: preparing-x-y", 1)
	doc2 = strings.Replace(doc2, "raft: ", "raft: R0010", 1)
	doc2 = strings.Replace(doc2, "design: draft", "design: ready", 1)
	files2 := map[string]string{
		"c0010.md":             doc2,
		"check.sh":             files["check.sh"],
		"acceptance/a_test.go": files["acceptance/a_test.go"],
		"experiments/p.txt":    files["experiments/p.txt"],
		"design-review-001.md": "DIFFERENT REVIEW\n",
	}
	if h2 := DesignRecord("c0010", files2); h2 != base {
		t.Fatalf("DesignRecord changed on ignored fields/files: got %s, want %s", h2, base)
	}

	// Body change changes DesignRecord.
	files2["c0010.md"] = strings.Replace(doc2, "Hello.", "World.", 1)
	if h3 := DesignRecord("c0010", files2); h3 == base {
		t.Fatalf("DesignRecord did not change on body edit")
	}

	// StripFrontLines does not touch body lines after closing ---.
	stripped := StripFrontLines("---\nstatus: a\n---\n\nstatus: kept\n", "status:")
	if strings.Contains(stripped, "status: a") || !strings.Contains(stripped, "status: kept") {
		t.Fatalf("StripFrontLines wrong output: %q", stripped)
	}
}

func TestRoundLines(t *testing.T) {
	t.Parallel()
	v, r, p := RoundLines("# R\n\n  Verdict: ignored\nVerdict: approve\nDesign record: 0123456789ab\r\n")
	if p != "" || v != "approve" || r != "0123456789ab" {
		t.Fatalf("got (%q, %q, %q)", v, r, p)
	}
	if _, _, p := RoundLines("Verdict: approve\nVerdict: changes\n"); !strings.Contains(p, "two") {
		t.Fatalf("expected duplicate verdict error, got %q", p)
	}
	if _, _, p := RoundLines("Design record: 0123456789ab\nDesign record: 0123456789ab\n"); !strings.Contains(p, "two") {
		t.Fatalf("expected duplicate record error, got %q", p)
	}
	if _, _, p := RoundLines("Design record: 0123456789ab extra\n"); p == "" {
		t.Fatalf("expected extra text error")
	}
	if _, _, p := RoundLines("Design record: ABCDEF123456\n"); p == "" {
		t.Fatalf("expected uppercase hex error")
	}
}

func TestLatestDesignReview(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"design-review-001.md":     "r1",
		"design-review-010.md":     "r10",
		"design-review-002.md":     "r2",
		"sub/design-review-999.md": "ignored",
		"design-review-99.md":      "ignored",
		"design-review-999.md.bak": "ignored",
		"review-999.md":            "ignored",
		"idea-review-001.md":       "ignored",
	}
	name, text, ok := LatestDesignReview(files)
	if !ok || name != "design-review-010.md" || text != "r10" {
		t.Fatalf("got (%q, %q, %v)", name, text, ok)
	}
}

func TestIsDefectClosureAndRequired(t *testing.T) {
	t.Parallel()
	closure := "---\nid: d0010\ntype: defect\nrisk: easy\n---\n\n## Design\nNo code change. Could not repro.\n"
	if !IsDefectClosure(closure) || !DesignReviewRequired(closure) {
		t.Fatalf("expected defect closure to require design review")
	}
	fenced := "---\nid: d0010\ntype: defect\nrisk: easy\n---\n\n## Design\n```\nNo code change.\n```\nActual fix.\n"
	if IsDefectClosure(fenced) {
		t.Fatalf("fenced text must not trigger IsDefectClosure")
	}
	commented := "---\nid: d0010\ntype: defect\nrisk: easy\n---\n\n## Design\n<!-- No code change. -->\nActual fix.\n"
	if IsDefectClosure(commented) {
		t.Fatalf("commented text must not trigger IsDefectClosure")
	}
	risky := "---\nid: f0010\ntype: feature\nrisk: risky\n---\n\n## Design\nBig change.\n"
	if IsDefectClosure(risky) || !DesignReviewRequired(risky) {
		t.Fatalf("expected risky feature to require design review without being defect closure")
	}
	normal := "---\nid: c0010\ntype: chore\nrisk: normal\n---\n\n## Design\nNo code change.\n"
	if IsDefectClosure(normal) || DesignReviewRequired(normal) {
		t.Fatalf("non-defect chore must not be defect closure")
	}
	impliedDefect := "---\nid: d0011\nrisk: easy\n---\n\n## Design\n- **Close without code change**: dup.\n"
	if !IsDefectClosure(impliedDefect) {
		t.Fatalf("d-prefix with empty type should be defect closure")
	}
}

func TestDesignReviewProblemAndPreparedReadProblem(t *testing.T) {
	t.Parallel()
	normalDoc := "---\nid: c0010\ntype: chore\nrisk: normal\n---\n\n## Design\nFix.\n"
	if p := DesignReviewProblem(map[string]string{}, normalDoc, "0123456789ab"); p != "" {
		t.Fatalf("unreviewed normal should pass, got %q", p)
	}
	closureDoc := "---\nid: d0010\ntype: defect\nrisk: easy\n---\n\n## Design\nNo code change.\n"
	if p := DesignReviewProblem(map[string]string{}, closureDoc, "0123456789ab"); !strings.Contains(p, "design-review-001.md") {
		t.Fatalf("unreviewed closure should fail, got %q", p)
	}
	if p := DesignReviewProblem(map[string]string{
		"design-review-001.md": "Verdict: approve\nDesign record: 0123456789ab\n",
	}, closureDoc, "0123456789ab"); p != "" {
		t.Fatalf("matching approve should pass, got %q", p)
	}
	if p := DesignReviewProblem(map[string]string{
		"design-review-001.md": "Verdict: approve\nDesign record: 000000000000\n",
	}, normalDoc, "0123456789ab"); !strings.Contains(p, "000000000000") || !strings.Contains(p, "0123456789ab") {
		t.Fatalf("mismatch should name both hashes, got %q", p)
	}
	// PreparedReadProblem exempts unquoted history.
	if p := PreparedReadProblem(map[string]string{
		"design-review-001.md": "Verdict: changes\n",
	}, "0123456789ab"); p != "" {
		t.Fatalf("unquoted review must be exempt, got %q", p)
	}
	// Quoted earlier round triggers check on latest round.
	if p := PreparedReadProblem(map[string]string{
		"design-review-001.md": "Verdict: approve\nDesign record: 0123456789ab\n",
		"design-review-002.md": "Verdict: changes\nDesign record: 0123456789ab\n",
	}, "0123456789ab"); !strings.Contains(p, "design-review-002.md") {
		t.Fatalf("latest changes round should fail, got %q", p)
	}
}

func TestRewriteDesignRecord(t *testing.T) {
	t.Parallel()
	in := "# R\nDesign record: 111111111111\r\nDesign record: 222222222222\n  Design record: 111111111111\n"
	out, changed := RewriteDesignRecord(in, "111111111111", "aaaaaaaaaaaa")
	if !changed {
		t.Fatalf("expected changed=true")
	}
	want := "# R\nDesign record: aaaaaaaaaaaa\r\nDesign record: 222222222222\n  Design record: 111111111111\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if out2, ch := RewriteDesignRecord(in, "999999999999", "aaaaaaaaaaaa"); ch || out2 != in {
		t.Fatalf("expected unchanged when oldHash missing")
	}
}
