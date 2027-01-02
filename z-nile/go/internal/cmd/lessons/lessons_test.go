package lessons

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/lessonareas"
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

func TestRelevanceHelpersAndPathsParsing(t *testing.T) {
	t.Parallel()

	// Valid paths: frontmatter.
	l, errMsg := Parse("z-design/explicit", "---\ntitle: Explicit\nwhen: design\ntags: [gate]\npaths: [z-nile/go/internal/cmd/lessons, scripts]\ncheck: Does explicit path match lessons?\n---\nBody.\n")
	if errMsg != "" || l == nil {
		t.Fatalf("expected valid Parse, got %q", errMsg)
	}
	if len(l.Paths) != 2 || l.Paths[0] != "z-nile/go/internal/cmd/lessons" {
		t.Fatalf("unexpected Paths: %v", l.Paths)
	}

	// Rejected paths: frontmatter.
	for _, tc := range []struct {
		name, paths, want string
	}{
		{"not list", "paths: z-nile/check.sh", "paths must be a [p, q] list"},
		{"empty", "paths: []", "paths needs at least one path"},
		{"invalid", "paths: [../escape]", "not a repository path"},
		{"sentinel", "paths: [@skill]", "not a repository path"},
		{"repeat", "paths: [scripts, scripts]", "is repeated"},
	} {
		_, em := Parse("z-design/bad", "---\ntitle: Bad\nwhen: design\ntags: [gate]\n"+tc.paths+"\ncheck: Is this check valid enough?\n---\nBody.\n")
		if !strings.Contains(em, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, em, tc.want)
		}
	}

	areas := lessonareas.Parse(strings.Join([]string{
		"core: process",
		"mode design: zz-review",
		"skill pickman-arch: pickman/src",
		"gate: z-nile/check.sh",
		"item-area: @item",
		"skill-area: @skill",
	}, "\n"))
	coreLesson := Lesson{ID: "z-design/core", Skill: "z-design", When: "both", Tags: []string{"process"}, Check: "Is core rule satisfied?"}
	explicitLesson := Lesson{ID: "z-design/explicit", Skill: "z-design", When: "design", Tags: []string{"gate"}, Paths: []string{"z-nile/go/internal/cmd/lessons"}, Check: "Does explicit path match?"}
	itemLesson := Lesson{ID: "z-design/item", Skill: "z-design", When: "design", Tags: []string{"item-area"}, Check: "Does item sentinel match?"}
	gameLesson := Lesson{ID: "pickman-arch/logic", Skill: "pickman-arch", When: "build", Tags: []string{"skill-area"}, Check: "Is logic layer pure?"}
	all := []Lesson{coreLesson, explicitLesson, itemLesson, gameLesson}
	folders := map[string]string{"z-design": "z-nile/skills/z-design", "pickman-arch": "pickman/skills/pickman-arch"}

	// Empty q.Paths behaves like Select.
	if got := SelectWithAreas(all, nil, Query{}, folders, &areas); len(got) != len(all) {
		t.Fatalf("empty q.Paths returned %d, want %d", len(got), len(all))
	}
	if !IsCore(coreLesson, &areas) || IsCore(explicitLesson, &areas) {
		t.Fatal("IsCore mismatch")
	}
	// Explicit paths: overrides tags (z-nile/check.sh does NOT match explicitLesson even though tag is gate).
	if PathMatches(explicitLesson, []string{"z-nile/check.sh"}, folders["z-design"], &areas) {
		t.Fatal("explicit paths: must not fall back to tag or skill folder")
	}
	if !PathMatches(explicitLesson, []string{"z-nile/go/internal/cmd/lessons/lessons.go"}, folders["z-design"], &areas) {
		t.Fatal("explicit paths: should match overlapping file")
	}
	if !PathMatches(itemLesson, []string{".trackers/z-nile/issues/c0166/c0166.md"}, folders["z-design"], &areas) {
		t.Fatal("@item sentinel should match tracker issue path")
	}
	if !Relevant(coreLesson, []string{"pickman/src/Main.luau"}, folders["z-design"], &areas) {
		t.Fatal("Relevant should match core lesson")
	}
	sel := SelectWithAreas(all, nil, Query{Paths: []string{"pickman/src/Main.luau"}, Exercised: []string{"zz-review"}}, folders, &areas)
	if len(sel) != 2 || sel[0].ID != "pickman-arch/logic" || sel[1].ID != "z-design/core" {
		t.Fatalf("SelectWithAreas unexpected: %+v", sel)
	}
}

func TestRecurrenceAndPromptNotes(t *testing.T) {
	t.Parallel()
	if LaterCount(0) != 0 || LaterCount(1) != 0 || LaterCount(3) != 2 {
		t.Fatal("LaterCount mismatch")
	}
	if !Recurred(true, false) || Recurred(true, true) || Recurred(false, false) {
		t.Fatal("Recurred mismatch")
	}
	if !StaleSource(true, true, false) || StaleSource(false, true, false) || StaleSource(true, true, true) {
		t.Fatal("StaleSource mismatch")
	}
	doc := "# c0010\n\n## Prompt failure\n- design rounds reached max (2) at design-review-002.md: the capture prompt was unclear: \"vague goal\".\n\n## Other\n- design rounds reached max (2) at design-review-002.md: the capture prompt was unclear: \"ignored\".\n"
	bullets := PromptFailure(doc)
	if len(bullets) != 1 {
		t.Fatalf("PromptFailure = %v, want 1 bullet", bullets)
	}
	notes := PromptNoteEntries("c0010", "- note max design rounds (2), capture prompt unclear (erred z-idea): z-idea/clear-goal\n")
	if len(notes) != 1 || notes[0].Kind != "design" || notes[0].Count != 2 || notes[0].Step != "capture" {
		t.Fatalf("PromptNoteEntries = %+v", notes)
	}
	known := map[string]bool{"z-idea/clear-goal": true}
	if NeedsPromptNote("design", 1, 2, 2, bullets, notes, known) {
		t.Fatal("expected satisfied prompt note")
	}
	if !NeedsPromptNote("design", 1, 2, 2, bullets, notes, map[string]bool{}) {
		t.Fatal("expected unknown lesson ID to still require prompt note")
	}
	if NeedsPromptNote("design", 2, 3, 2, nil, nil, known) {
		t.Fatal("expected already-past-max not to re-trigger")
	}
	if !NeedsPromptNote("design", 1, 2, 2, nil, nil, known) {
		t.Fatal("expected missing bullet to require prompt note")
	}
}

func TestFailClosedMissingAreasAndStaleDelta(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/z-design/SKILL.md"), "---\nname: z-design\n---\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/z-design/lessons/rule-one.md"), "---\ntitle: Rule one\nwhen: design\ntags: [process]\ncheck: Did design verify rule one?\nfrom: c0010\n---\nBody.\n")
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/c0010/c0010.md"), "---\nid: c0010\ntype: chore\ntitle: T\nslug: t\n---\n\n### Touched modules\n- `z-nile/check.sh`\n")

	// Missing z-nile/lesson-areas.md fails closed on --for and --mode.
	for _, flag := range []struct{ k, v string }{{"--for", "c0010"}, {"--mode", "design"}} {
		var out, errBuf bytes.Buffer
		code := Run(context.Background(), nil, map[string][]string{flag.k: {flag.v}}, query.Options{
			Dir:    dir,
			Stdout: &out,
			Stderr: &errBuf,
			Env:    []string{"ZN_LESSONS_HARVEST=on"},
		})
		if code != 1 || !strings.Contains(errBuf.String(), "missing z-nile/lesson-areas.md") {
			t.Errorf("%s %s without areas table: code=%d stderr=%q", flag.k, flag.v, code, errBuf.String())
		}
	}

	// Missing origin remote warns on --stale.
	writeLessonFile(t, filepath.Join(dir, "z-nile/lesson-areas.md"), "core: process\nprocess: @skill\n")
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), nil, map[string][]string{"--stale": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
		Env:    []string{"ZN_LESSONS_HARVEST=on"},
	})
	if code != 0 || !strings.Contains(errBuf.String(), "no origin remote") {
		t.Errorf("--stale without origin remote: code=%d out=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestNoteName(t *testing.T) {
	t.Parallel()
	good := []struct {
		name, wantDate, wantLabel string
	}{
		{"2026-11-09-c0291-design-review-001-f2.md", "2026-11-09", "c0291-design-review-001-f2"},
		{"2026-01-01-a.md", "2026-01-01", "a"},
		{"2026-12-31-note-123.md", "2026-12-31", "note-123"},
	}
	for _, tc := range good {
		date, label, ok := NoteName(tc.name)
		if !ok || date != tc.wantDate || label != tc.wantLabel {
			t.Errorf("NoteName(%q) = (%q, %q, %v), want (%q, %q, true)", tc.name, date, label, ok, tc.wantDate, tc.wantLabel)
		}
	}

	bad := []string{
		"",
		"also.md",
		"2026-11-09-.md",
		"2026-11-09-a-.md",
		"2026-11-09--a.md",
		"2026-11-09-a--b.md",
		"2026-11-09-Upper.md",
		"2026-11-09-a_b.md",
		"2026-11-09-a.txt",
		"2026-13-01-a.md",
		"2026-00-10-a.md",
		"2026-11-00-a.md",
		"2026-11-32-a.md",
		"26-11-09-a.md",
		"sub/2026-11-09-a.md",
	}
	for _, name := range bad {
		if date, label, ok := NoteName(name); ok {
			t.Errorf("NoteName(%q) = (%q, %q, true), want false", name, date, label)
		}
	}
}

func TestComposeAndText(t *testing.T) {
	t.Parallel()
	raw := "---\ntitle: T\n---\nBody without newline"
	if got := Compose(raw, nil); got != raw {
		t.Fatalf("Compose(raw, nil) = %q, want %q", got, raw)
	}
	if got := Compose(raw, []Note{}); got != raw {
		t.Fatalf("Compose(raw, []) = %q, want %q", got, raw)
	}

	notes := []Note{
		{Name: "2026-11-10-b.md", Text: "Second note"},
		{Name: "2026-11-09-a.md", Text: "First note.\n"},
	}
	got := Compose(raw, notes)
	want := "---\ntitle: T\n---\nBody without newline\n\nFirst note.\n\nSecond note\n"
	if got != want {
		t.Fatalf("Compose = %q, want %q", got, want)
	}
	// Caller slice must not be mutated.
	if notes[0].Name != "2026-11-10-b.md" || notes[1].Name != "2026-11-09-a.md" {
		t.Fatalf("Compose mutated caller slice: %+v", notes)
	}

	rawNL := "Body with newline.\n"
	if gotNL := Compose(rawNL, []Note{{Name: "2026-11-09-a.md", Text: "Note.\n"}}); gotNL != "Body with newline.\n\nNote.\n" {
		t.Fatalf("Compose(rawNL) = %q", gotNL)
	}

	tree := Tree{
		Lessons: map[string]string{"zz-test/a": raw},
		Notes:   map[string][]Note{"zz-test/a": notes},
	}
	if txt, ok := Text(tree, "zz-test/a"); !ok || txt != want {
		t.Fatalf("Text(present) = (%q, %v), want (%q, true)", txt, ok, want)
	}
	if txt, ok := Text(tree, "zz-test/missing"); ok || txt != "" {
		t.Fatalf("Text(missing) = (%q, %v), want (\"\", false)", txt, ok)
	}
}

func TestLoadAndCheckNotesFolders(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\n---\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule.md"), "---\ntitle: Rule\nwhen: both\ntags: [testing]\ncheck: Did every test follow the rule?\nfrom: c0010\n---\nBody.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule/2026-11-10-b.md"), "UniqueNeedleB.")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule/2026-11-09-a.md"), "UniqueNeedleA.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule/.DS_Store"), "junk\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/legacy-lessons.txt"), "zz-test/rule\n")

	tree, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(tree.Problems) != 0 {
		t.Fatalf("unexpected Load problems: %v", tree.Problems)
	}
	if got := tree.Notes["zz-test/rule"]; len(got) != 2 {
		t.Fatalf("expected 2 non-hidden notes, got %+v", got)
	}
	if probs := Check(tree); len(probs) != 0 {
		t.Fatalf("expected clean Check, got %v", probs)
	}

	// Search finds note-only words and --full prints composed text under the lesson path.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), []string{"uniqueneedleb"}, map[string][]string{}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "zz-test/rule") {
		t.Fatalf("search for note word failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), []string{"zz-test/rule"}, map[string][]string{"--full": {"true"}}, query.Options{
		Dir:    dir,
		Stdout: &out,
		Stderr: &errBuf,
	})
	wantFull := "== z-nile/skills/zz-test/lessons/rule.md\nsources: c0010\n---\ntitle: Rule\nwhen: both\ntags: [testing]\ncheck: Did every test follow the rule?\nfrom: c0010\n---\nBody.\n\nUniqueNeedleA.\n\nUniqueNeedleB.\n"
	if code != 0 || out.String() != wantFull {
		t.Fatalf("--full failed: code=%d\ngot:\n%q\nwant:\n%q\nerr=%q", code, out.String(), wantFull, errBuf.String())
	}

	// Add invalid cases: empty orphan folder, non-empty orphan folder, nested dir, misnamed, empty note, empty lesson body with valid note.
	if err := os.MkdirAll(filepath.Join(dir, "z-nile/skills/zz-test/lessons/empty-orphan"), 0o755); err != nil {
		t.Fatalf("mkdir empty-orphan: %v", err)
	}
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/orphan/2026-11-09-a.md"), "Orphan.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule/nested/2026-11-09-a.md"), "Nested.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule/also.md"), "Misnamed.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/rule/2026-11-11-empty.md"), "  \t\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/not-a-lesson.txt"), "junk\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/empty-body.md"), "---\ntitle: Empty\nwhen: both\ntags: [testing]\ncheck: Empty?\nfrom: c0010\n---\n\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/empty-body/2026-11-09-valid.md"), "Note text.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/legacy-lessons.txt"), "zz-test/rule\nzz-test/empty-body\n")

	tree, err = Load(dir)
	if err != nil {
		t.Fatalf("Load invalid: %v", err)
	}
	probs := strings.Join(Check(tree), "\n")
	for _, want := range []string{
		"z-nile/skills/zz-test/lessons/not-a-lesson.txt: not a lesson file",
		"z-nile/skills/zz-test/lessons/empty-orphan/: notes with no lesson empty-orphan.md",
		"z-nile/skills/zz-test/lessons/orphan/: notes with no lesson orphan.md",
		"z-nile/skills/zz-test/lessons/rule/nested: not a note file",
		"z-nile/skills/zz-test/lessons/rule/also.md: not a note file (a note is <YYYY-MM-DD>-<label>.md)",
		"z-nile/skills/zz-test/lessons/rule/2026-11-11-empty.md: the note is empty",
		"zz-test/empty-body: the body is empty",
	} {
		if !strings.Contains(probs, want) {
			t.Errorf("Check missing %q:\n%s", want, probs)
		}
	}
}

func TestEscapeRulesAndHelpers(t *testing.T) {
	t.Parallel()

	// StageOfStep and ReviewStage mapping rules.
	for _, tc := range []struct {
		skill string
		want  Stage
	}{
		{"z-idea", StageIdea},
		{"z-ticket", StageIdea},
		{"z-design", StageDesign},
		{"z-raft", StageDesign},
		{"zz-execute", StageImpl},
		{"zz-test", StageImpl},
		{"none", ""},
		{"", ""},
	} {
		if got := StageOfStep(tc.skill); got != tc.want {
			t.Errorf("StageOfStep(%q) = %q, want %q", tc.skill, got, tc.want)
		}
	}
	if got := ReviewStage("design-review-001"); got != StageDesign {
		t.Errorf("ReviewStage(design-review-001) = %q, want design", got)
	}
	if got := ReviewStage("final-review-001"); got != StageImpl {
		t.Errorf("ReviewStage(final-review-001) = %q, want implementation", got)
	}

	// ParseHarvest rejects upkeep on stop/rework/finding/note and duplicate escapes.
	bad := strings.Join([]string{
		"- escape redesign 2 (erred z-design): upkeep: pre-build rebase",
		"- escape redesign 2 (erred z-design): one-off: dup",
		"- escape redesign 3 (erred z-design): upkeep: ",
		"- escape stop 1 (erred zz-execute): upkeep: illegal on stop",
		"- escape rework 1 (erred zz-execute): upkeep: illegal on rework",
		"- design-review-001 F1 (erred z-design): upkeep: illegal on finding",
		"- note some note (erred z-design): upkeep: z-design/escape-rule",
		"- note another note (erred z-design): upkeep: pre-build rebase",
		"- note fixed upkeep: check (erred zz-execute): zz-execute/some-lesson",
		"- escape bogus 1 (erred z-design): one-off: bad kind",
		"- escape stop 0 (erred zz-execute): one-off: zero",
	}, "\n") + "\n"
	entries, probs := ParseHarvest("c0010", bad)
	if len(entries) != 2 || entries[0].Upkeep != "pre-build rebase" || !entries[1].HasNote || entries[1].Note != "fixed upkeep: check" {
		t.Fatalf("entries = %+v, want 1 upkeep redesign entry and 1 valid note mentioning upkeep:", entries)
	}
	joined := strings.Join(probs, "\n")
	for _, want := range []string{
		"a second entry for the same escape",
		"an upkeep entry needs a reason",
		"escape stop 1: upkeep: is allowed only on escape redesign entries",
		"escape rework 1: upkeep: is allowed only on escape redesign entries",
		"design-review-001 F1: upkeep: is allowed only on escape redesign entries",
		"note some note: upkeep: is allowed only on escape redesign entries",
		"note another note: upkeep: is allowed only on escape redesign entries",
		"unknown escape kind bogus",
		"escape number must be a positive integer",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected problem containing %q, got:\n%s", want, joined)
		}
	}

	// ItemAt reads unparseable approval.md and invalid stops: as errors even with no harvest/review.
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "approval.md"), "not-a-valid-tsv\n")
	writeLessonFile(t, filepath.Join(dir, "R0099.md"), "---\nid: R0099\nstops: abc\n---\n")
	it, any := ItemAt("R0099", dir)
	if !any || it.ApprovalErr == "" || it.StopsErr == "" {
		t.Fatalf("ItemAt expected errors and any=true, got any=%v ApprovalErr=%q StopsErr=%q", any, it.ApprovalErr, it.StopsErr)
	}

	// EscapeCounts keeps implementation x implementation, excludes upkeep, counts unharvested findings.
	items := []Item{
		{
			ID:               "c0050",
			State:            "done",
			ChangedApprovals: []int{2},
			RedesignFound:    map[int]string{2: "design"},
			HasHarvest:       true,
			Harvest:          "- escape redesign 2 (erred z-design): upkeep: rebase\n",
		},
		{
			ID:         "R0050",
			State:      "done",
			Stops:      1,
			HasHarvest: true,
			Harvest:    "- escape stop 1 (erred zz-execute): one-off: stopped\n",
		},
		{
			ID:      "c0051",
			State:   "done",
			Reviews: map[string]string{"design-review-001": "### F1 [low] old unharvested\n"},
		},
	}
	cells := EscapeCounts(items)
	got := make(map[string]int, len(cells))
	for _, c := range cells {
		got[c.Made+"->"+c.Found] = c.Count
	}
	if got["implementation->implementation"] != 1 {
		t.Errorf("implementation->implementation = %d, want 1", got["implementation->implementation"])
	}
	if got["design->design"] != 0 {
		t.Errorf("design->design = %d, want 0 (upkeep excluded)", got["design->design"])
	}
	if got["not harvested->design"] != 1 {
		t.Errorf("not harvested->design = %d, want 1", got["not harvested->design"])
	}

	// Load includes backlog issues whose only escape fact is a stale 1-row approval.md (PendingRedesign == 2).
	loadDir := t.TempDir()
	writeLessonFile(t, filepath.Join(loadDir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(loadDir, ".trackers/z-nile/issues/c0060/c0060.md"),
		"---\nid: c0060\ntype: chore\ntitle: Stale\nslug: stale\ndesign: ready\n---\n# c0060\n\n## Problem\nchanged\n\n## Solution\ns\n\n## Design\nd\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\nMutants: mutants.md\n")
	writeLessonFile(t, filepath.Join(loadDir, ".trackers/z-nile/issues/c0060/approval.md"),
		"# approval\nwhen\twho\thash\tparts\n2026-12-01T00:00:00Z\tOwner\t"+strings.Repeat("a", 64)+"\tdesign="+strings.Repeat("1", 64)+"\n")
	loaded, lerr := Load(loadDir)
	if lerr != nil {
		t.Fatalf("Load failed: %v", lerr)
	}
	foundC60 := false
	for _, item := range loaded.Items {
		if item.ID == "c0060" {
			foundC60 = true
			if item.PendingRedesign != 2 {
				t.Errorf("c0060.PendingRedesign = %d, want 2", item.PendingRedesign)
			}
		}
	}
	if !foundC60 {
		t.Fatalf("Load omitted backlog item c0060 with stale 1-row approval.md")
	}
}

func TestLoadRuledShortCircuitAndTieBreak(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\n---\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/plain.md"),
		"---\ntitle: Plain rule\nwhen: both\ntags: [testing]\ncheck: Did it pass?\nfrom: c0010\n---\nBody.\n")
	// Malformed approval.md in .trackers/ proves LoadRuled short-circuits without walking .trackers/ when no ruled lesson exists.
	// Wait: Load doesn't fail on bad approval.md, so instead check that sources map is empty even when a harvest.md cites plain.md.
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0010/harvest.md"),
		"- review-001 F1 (erred zz-test): zz-test/plain\n")

	all, sources, err := LoadRuled(dir)
	if err != nil {
		t.Fatalf("LoadRuled (no ruled): %v", err)
	}
	if len(all) != 1 || all[0].ID != "zz-test/plain" {
		t.Fatalf("LoadRuled (no ruled) lessons = %+v; want [zz-test/plain]", all)
	}
	if len(sources) != 0 {
		t.Fatalf("LoadRuled (no ruled) unexpectedly loaded tracker sources: %+v", sources)
	}

	// Add two ruled lessons and harvest sources so tie-breaking by distinct source count must load .trackers/.
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/alpha.md"),
		"---\ntitle: Alpha cache rule\nwhen: both\ntags: [ruled]\ncheck: Use cache alpha?\nfrom: c0010\n---\nCache.\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/lessons/beta.md"),
		"---\ntitle: Beta cache rule\nwhen: both\ntags: [ruled]\ncheck: Use cache beta?\nfrom: c0010\n---\nCache.\n")
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0010/harvest.md"),
		"- review-001 F1 (erred zz-test): zz-test/beta\n")
	writeLessonFile(t, filepath.Join(dir, ".trackers/z-nile/issues/done/c0011/harvest.md"),
		"- review-001 F1 (erred zz-test): zz-test/beta\n")

	all2, sources2, err := LoadRuled(dir)
	if err != nil {
		t.Fatalf("LoadRuled (with ruled): %v", err)
	}
	if len(all2) != 3 {
		t.Fatalf("LoadRuled (with ruled) len = %d; want 3", len(all2))
	}
	if got := len(sources2["zz-test/beta"]); got != 2 {
		t.Fatalf("LoadRuled (with ruled) beta sources = %v; want 2", sources2["zz-test/beta"])
	}
	matched := MatchRuled(all2, sources2, "cache", 2)
	if len(matched) != 2 || matched[0].ID != "zz-test/beta" {
		t.Fatalf("MatchRuled tie-break = %+v; want zz-test/beta first", matched)
	}
}

func TestRunApprovalFlagsAndStageLookup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeLessonFile(t, filepath.Join(dir, "z-nile/projects.toml"), "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeLessonFile(t, filepath.Join(dir, "z-nile/skills/zz-test/SKILL.md"), "---\nname: zz-test\n---\n")

	run := func(pos []string, flags map[string][]string, extraEnv []string) (int, string, string) {
		var out, errBuf bytes.Buffer
		rc := Run(context.Background(), pos, flags, query.Options{
			Dir:    dir,
			Env:    extraEnv,
			Stdout: &out,
			Stderr: &errBuf,
		})
		return rc, out.String(), errBuf.String()
	}

	// Mutual exclusion and bad --limit exit 2 naming --approval.
	for _, tc := range []struct {
		name  string
		flags map[string][]string
	}{
		{"with-check", map[string][]string{"--approval": {"true"}, "--check": {"true"}}},
		{"with-tag", map[string][]string{"--approval": {"true"}, "--tag": {"x"}}},
		{"limit-without-approval", map[string][]string{"--limit": {"3"}}},
		{"limit-zero", map[string][]string{"--approval": {"true"}, "--limit": {"0"}}},
		{"limit-nonint", map[string][]string{"--approval": {"true"}, "--limit": {"abc"}}},
	} {
		rc, _, errOut := run(nil, tc.flags, nil)
		if rc != 2 || !strings.Contains(errOut, "--approval") {
			t.Errorf("%s: got rc=%d stderr=%q, want rc=2 naming --approval", tc.name, rc, errOut)
		}
	}

	// Missing issue ID exits 1 naming the ID.
	rc, _, errOut := run([]string{"f0999"}, map[string][]string{"--approval": {"true"}}, nil)
	if rc != 1 || !strings.Contains(errOut, "f0999") {
		t.Fatalf("missing issue ID: got rc=%d stderr=%q, want rc=1 naming f0999", rc, errOut)
	}

	// Stage-first target lookup via ZN_STAGE_DIR finds staged issue even when absent from worktree.
	realGit := os.Getenv("ZN_REAL_GIT")
	if realGit == "" {
		realGit = "git"
	}
	initCmd := exec.Command(realGit, "init", "-q", "-b", "main")
	initCmd.Dir = dir
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	stageDir := t.TempDir()
	writeLessonFile(t, filepath.Join(stageDir, ".zn-stage.json"),
		`{"version":1,"kind":"prep","id":"f0888","base_sha":"`+strings.Repeat("a", 40)+`","root":".trackers/z-nile","item_dir":".trackers/z-nile/issues/f0888","stage_ref":"refs/zn/stage/f0888","created_at":"2026-12-20T00:00:00Z"}`+"\n")
	writeLessonFile(t, filepath.Join(stageDir, ".trackers/z-nile/issues/f0888/f0888.md"), "---\nid: f0888\ntype: feature\nrisk: normal\ntributary: pipeline\n---\n")
	rc, out, errOut := run([]string{"f0888"}, map[string][]string{"--approval": {"true"}}, []string{"ZN_STAGE_DIR=" + stageDir})
	if rc != 0 || !strings.Contains(out, "(none)") {
		t.Fatalf("stage-first lookup: got rc=%d stdout=%q stderr=%q, want rc=0 and (none)", rc, out, errOut)
	}
}
