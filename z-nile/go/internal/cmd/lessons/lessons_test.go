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
