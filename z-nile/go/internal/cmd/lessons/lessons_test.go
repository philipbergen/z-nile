package lessons

import (
	"bytes"
	"context"
	"os"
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
