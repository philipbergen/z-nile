package lessons

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func writeLessonFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLessonsCheckAndSearch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\n---\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/sample-rule.md"), `---
title: Sample rule
when: both
tags: [testing, sample]
check: Did you check the sample rule?
from: c0010
---
Body text here.
`)
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/legacy-lessons.txt"), "zz-test/sample-rule\n")
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/design-review-001.md"), `### F1 [low] small issue
Erred: zz-test
Upstream: none
`)
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/harvest.md"), "- design-review-001 F1 (erred zz-test): zz-test/sample-rule\n")

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--check": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("--check failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	if strings.TrimSpace(out.String()) != "lessons: 1 lessons, 1 harvest entries, ok" {
		t.Fatalf("unexpected --check output: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"sample"}, map[string][]string{}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "zz-test/sample-rule") {
		t.Fatalf("search failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestQuestionsEscapeHarvest(t *testing.T) {
	t.Parallel()

	// R1: ParseHarvest grammar, mismatches, duplicates.
	harvest := strings.Join([]string{
		"- questions.md Q2 (erred z-design): z-design/sample-design",
		"- questions.md Q10 (erred host, upstream z-design): z-design/sample-design",
		"- questions.md Q3 (erred none): one-off: emergent question",
		"- questions.md Q4 (erred host): one-off: host quirk",
		"- questions.md Q5: one-off: ungrouped question",
		"- questions.md F1 (erred z-design): one-off: bad ref",
		"- design-review-001 Q1 (erred z-design): one-off: bad ref",
		"- questions.md Q2 (erred z-design): one-off: duplicate q2",
		"- questions.md Q6 (erred z-design, upstream host): one-off: upstream host",
		"- questions.md Q7 (erred none): z-design/sample-design",
		"- questions.md Q8 (erred none, upstream z-design): one-off: none with upstream",
	}, "\n") + "\n"

	entries, probs := ParseHarvest("R0010", harvest)
	if len(entries) != 5 {
		t.Fatalf("expected 5 valid entries, got %d: %+v (probs=%v)", len(entries), entries, probs)
	}
	if entries[0].Review != "questions.md" || entries[0].Finding != "Q2" || entries[0].Erred != "z-design" {
		t.Fatalf("unexpected Q2 entry: %+v", entries[0])
	}
	if entries[1].Review != "questions.md" || entries[1].Finding != "Q10" || entries[1].Erred != "host" || entries[1].Upstream != "z-design" {
		t.Fatalf("unexpected Q10 entry: %+v", entries[1])
	}
	joinedProbs := strings.Join(probs, "\n")
	for _, want := range []string{
		"not an entry: - questions.md F1",
		"not an entry: - design-review-001 Q1",
		"questions.md Q2: a second entry for the same finding",
		"upstream is a skill name, or left out for none",
		"erred none names no lesson",
		"erred none has no upstream",
	} {
		if !strings.Contains(joinedProbs, want) {
			t.Fatalf("expected problem containing %q, got:\n%s", want, joinedProbs)
		}
	}

	// R2: Sources numeric sort, Uncovered ignores questions.md, Unattributed flags ungrouped.
	items := []Item{
		{
			ID:         "R0010",
			Reviews:    map[string]string{"design-review-001": "### F1 [low] ok\nErred: z-design\nUpstream: none\n"},
			HasHarvest: true,
			Harvest: strings.Join([]string{
				"- design-review-001 F1 (erred z-design): one-off: fine",
				"- questions.md Q10 (erred z-design): z-design/sample-design",
				"- questions.md Q2 (erred z-design): z-design/sample-design",
				"- questions.md Q5: one-off: ungrouped",
			}, "\n") + "\n",
		},
	}
	srcs := Sources(items)["z-design/sample-design"]
	wantSrcs := "R0010 questions.md Q2,R0010 questions.md Q10"
	if got := strings.Join(srcs, ","); got != wantSrcs {
		t.Fatalf("Sources = %q, want %q", got, wantSrcs)
	}
	if uncov := Uncovered(items); len(uncov) != 0 {
		t.Fatalf("Uncovered = %v, want empty", uncov)
	}
	unattr := Unattributed(items)
	if len(unattr) != 1 || unattr[0] != "R0010 questions.md Q5" {
		t.Fatalf("Unattributed = %v, want [R0010 questions.md Q5]", unattr)
	}

	// R3 & R4: Check validation without questions.md file, host/none/design-step/recurs rules.
	tree := Tree{
		Skills: map[string]bool{
			"z-idea":     true,
			"z-design":   true,
			"zz-execute": true,
		},
		Found: map[string]bool{"R0010": true, "R0020": true},
		Lessons: map[string]string{
			"z-design/sample-design": "---\ntitle: Sample design\nwhen: design\ntags: [design]\ncheck: Did design check it?\nfrom: R0010\n---\nBody.\n",
			"z-design/build-only":    "---\ntitle: Build only\nwhen: build\ntags: [design]\ncheck: Did build check it?\nrecurs: R0020 questions.md Q3\n---\nBody.\n",
			"zz-execute/exec-rule":   "---\ntitle: Exec rule\nwhen: build\ntags: [exec]\ncheck: Did exec check it?\nfrom: R0010\n---\nBody.\n",
		},
		Legacy: "z-design/sample-design\nzz-execute/exec-rule\n",
		Items: []Item{
			{
				ID:         "R0010",
				Reviews:    map[string]string{"design-review-001": "### F1 [low] rev\nErred: host\nUpstream: none\n"},
				HasHarvest: true,
				Harvest: strings.Join([]string{
					"- design-review-001 F1 (erred host): one-off: host on review",
					"- note something (erred host): one-off: host on note",
					"- questions.md Q1 (erred z-design): z-design/sample-design",
					"- questions.md Q2 (erred host, upstream z-design): z-design/sample-design",
					"- questions.md Q3 (erred host): z-design/sample-design",
					"- questions.md Q4 (erred host, upstream z-design): host/quirk",
					"- questions.md Q5: one-off: ungrouped",
					"- questions.md Q6 (erred z-design): z-design/build-only",
					"- questions.md Q7 (erred zz-execute): zz-execute/exec-rule",
					"- questions.md Q8 (erred none): one-off: emergent",
				}, "\n") + "\n",
			},
			{
				ID:         "R0020",
				Reviews:    map[string]string{},
				HasHarvest: true,
				Harvest:    "- questions.md Q3 (erred z-design): one-off: earlier question\n",
			},
		},
	}

	checkProbs := strings.Join(Check(tree), "\n")
	for _, want := range []string{
		"design-review-001 F1: no skill host",
		"note something: no skill host",
		"R0010/harvest.md: questions.md Q3: erred host names no lesson",
		"R0010/harvest.md: questions.md Q4: erred host names no lesson",
		"R0010/harvest.md: questions.md Q5: questions.md entry must carry an (erred <phase>[, upstream <skill>]) group",
		"R0010/harvest.md: questions.md Q6: lesson z-design/build-only is when: build",
	} {
		if !strings.Contains(checkProbs, want) {
			t.Fatalf("expected Check problem containing %q, got:\n%s", want, checkProbs)
		}
	}
	for _, forbid := range []string{
		"questions.md Q1:",
		"questions.md Q2:",
		"questions.md Q7:",
		"questions.md Q8:",
		"z-design/build-only: recurs:",
		"no questions.md.md",
	} {
		if strings.Contains(checkProbs, forbid) {
			t.Fatalf("unexpected Check problem containing %q in:\n%s", forbid, checkProbs)
		}
	}
}

func TestMatchRuledAndRuledStaging(t *testing.T) {
	t.Parallel()
	all := []Lesson{
		{ID: "z-design/a-low", Skill: "z-design", When: "design", Tags: []string{"ruled"}, Title: "Retry timing", Check: "Check retry?"},
		{ID: "z-design/b-high-overlap", Skill: "z-design", When: "design", Tags: []string{"ruled"}, Title: "Retry backoff queue", Check: "Check retry backoff queue?"},
		{ID: "z-design/c-tie-more-srcs", Skill: "z-design", When: "design", Tags: []string{"ruled"}, Title: "Retry backoff", Check: "Check retry backoff?"},
		{ID: "z-design/d-tie-fewer-srcs", Skill: "z-design", When: "design", Tags: []string{"ruled"}, Title: "Retry backoff", Check: "Check retry backoff?"},
		{ID: "z-design/e-not-ruled", Skill: "z-design", When: "design", Tags: []string{"design"}, Title: "Retry backoff queue", Check: "Check?"},
	}
	sources := map[string][]string{
		"z-design/a-low":            {"f0001"},
		"z-design/b-high-overlap":   {"f0001"},
		"z-design/c-tie-more-srcs":  {"f0001", "f0002"},
		"z-design/d-tie-fewer-srcs": {"f0001"},
		"z-design/e-not-ruled":      {"f0001", "f0002", "f0003"},
	}
	// Stop-words ("the", "and", "for") ignored; top 3 returned by overlap desc, then source count desc, then ID.
	hits := MatchRuled(all, sources, "the retry and backoff for queue", 3)
	if len(hits) != 3 {
		t.Fatalf("want 3 hits (capped), got %d: %+v", len(hits), hits)
	}
	want := []string{"z-design/b-high-overlap", "z-design/c-tie-more-srcs", "z-design/d-tie-fewer-srcs"}
	for i, w := range want {
		if hits[i].ID != w {
			t.Errorf("hits[%d] = %q, want %q", i, hits[i].ID, w)
		}
	}

	// Check exempts 1-source ruled lessons from 2-item staging, but still rejects 1-source untagged lessons.
	tree := Tree{
		Skills: map[string]bool{"z-design": true},
		Found:  map[string]bool{"f0010": true},
		Lessons: map[string]string{
			"z-design/ruled-one":    "---\ntitle: Ruled one\nwhen: design\ntags: [guess, ruled]\ncheck: Did you check?\n---\n\nBody.\n",
			"z-design/untagged-one": "---\ntitle: Untagged one\nwhen: design\ntags: [design]\ncheck: Did you check?\n---\n\nBody.\n",
		},
		Items: []Item{
			{
				ID:         "f0010",
				Reviews:    map[string]string{},
				HasHarvest: true,
				Harvest: "- note rework W1 none overruled by the owner (erred z-design): z-design/ruled-one\n" +
					"- note ordinary (erred z-design): z-design/untagged-one\n",
			},
		},
	}
	probs := strings.Join(Check(tree), "\n")
	if strings.Contains(probs, "z-design/ruled-one") {
		t.Fatalf("ruled 1-source lesson should pass Check, got:\n%s", probs)
	}
	if !strings.Contains(probs, "z-design/untagged-one: staging:") {
		t.Fatalf("untagged 1-source lesson should fail staging, got:\n%s", probs)
	}
}
