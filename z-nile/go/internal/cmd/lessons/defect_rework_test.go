package lessons

import (
	"strings"
	"testing"
)

func TestDefectThreeStageReworkEscape(t *testing.T) {
	t.Parallel()

	// UncoveredEscapes lists all three stages for a defect and only missing ones.
	dMissing := Item{ID: "d0010", Reworks: "untracked"}
	got := UncoveredEscapes([]Item{dMissing})
	want := []string{
		"d0010 escape rework 1 (idea)",
		"d0010 escape rework 1 (design)",
		"d0010 escape rework 1 (implementation)",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("UncoveredEscapes(d0010) = %v, want %v", got, want)
	}

	// upstream does NOT satisfy a second stage.
	dUpstream := Item{
		ID:         "d0010",
		Reworks:    "untracked",
		HasHarvest: true,
		Harvest:    "- escape rework 1 (erred zz-execute, upstream z-design): one-off: missed guard\n",
	}
	gotUp := UncoveredEscapes([]Item{dUpstream})
	if len(gotUp) != 2 || gotUp[0] != "d0010 escape rework 1 (idea)" || gotUp[1] != "d0010 escape rework 1 (design)" {
		t.Fatalf("upstream must not cover design stage; got %v", gotUp)
	}

	// Duplicate stage on defect is refused by ParseHarvest.
	_, probs := ParseHarvest("d0010",
		"- escape rework 1 (erred z-design): one-off: first\n- escape rework 1 (erred z-raft): one-off: second\n")
	if len(probs) != 1 || !strings.Contains(probs[0], "a second entry for the same escape (design)") {
		t.Fatalf("expected duplicate design stage error, got %v", probs)
	}

	// Non-defect keeps single rework 1 duplicate refusal.
	_, cProbs := ParseHarvest("c0010",
		"- escape rework 1 (erred z-idea): one-off: first\n- escape rework 1 (erred z-design): one-off: second\n")
	if len(cProbs) != 1 || !strings.Contains(cProbs[0], "a second entry for the same escape") || strings.Contains(cProbs[0], "(design)") {
		t.Fatalf("expected non-defect single rework 1 duplicate error, got %v", cProbs)
	}

	// Escapes emits ONE row per defect: Made="" if incomplete, earliest lesson stage if any lesson, StageImpl if all one-off.
	if escs := Escapes(dUpstream); len(escs) != 1 || escs[0].Made != "" || escs[0].Found != "merged" {
		t.Fatalf("incomplete defect escape = %+v, want single Made='' Found='merged'", escs)
	}
	dLesson := Item{
		ID:         "d0011",
		Reworks:    "c0001",
		HasHarvest: true,
		Harvest: "- escape rework 1 (erred z-idea): one-off: idea ok\n" +
			"- escape rework 1 (erred z-design): z-design/check-sibs\n" +
			"- escape rework 1 (erred zz-execute): zz-execute/add-guard\n",
	}
	if escs := Escapes(dLesson); len(escs) != 1 || escs[0].Made != StageDesign || escs[0].Found != "merged" {
		t.Fatalf("lesson defect escape = %+v, want single Made=design Found='merged'", escs)
	}
	dAllOneOff := Item{
		ID:         "d0012",
		Reworks:    "untracked",
		HasHarvest: true,
		Harvest: "- escape rework 1 (erred z-idea): one-off: a\n" +
			"- escape rework 1 (erred z-design): one-off: b\n" +
			"- escape rework 1 (erred zz-execute): one-off: c\n",
	}
	if escs := Escapes(dAllOneOff); len(escs) != 1 || escs[0].Made != StageImpl || escs[0].Found != "merged" {
		t.Fatalf("all-one-off defect escape = %+v, want single Made=implementation Found='merged'", escs)
	}

	// Sources formats defect rework escape with stage.
	srcs := Sources([]Item{dLesson})
	if got := srcs["z-design/check-sibs"]; len(got) != 1 || got[0] != "d0011 escape rework 1 (design)" {
		t.Fatalf("Sources design = %v, want [d0011 escape rework 1 (design)]", got)
	}
	if got := srcs["zz-execute/add-guard"]; len(got) != 1 || got[0] != "d0011 escape rework 1 (implementation)" {
		t.Fatalf("Sources impl = %v, want [d0011 escape rework 1 (implementation)]", got)
	}

	// Check rejects erred none on defect rework 1.
	tree := Tree{
		Lessons: map[string]string{},
		Skills:  map[string]bool{"z-idea": true, "z-design": true, "zz-execute": true},
		Found:   map[string]bool{"d0010": true},
		Items: []Item{{
			ID:         "d0010",
			Reworks:    "untracked",
			HasHarvest: true,
			Harvest:    "- escape rework 1 (erred none): one-off: bad\n",
		}},
	}
	checkProbs := Check(tree)
	foundNone := false
	for _, p := range checkProbs {
		if strings.Contains(p, "not none") {
			foundNone = true
		}
	}
	if !foundNone {
		t.Fatalf("expected Check to reject erred none on defect rework 1, got %v", checkProbs)
	}
}
