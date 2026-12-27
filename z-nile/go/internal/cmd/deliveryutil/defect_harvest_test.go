package deliveryutil

import (
	"strings"
	"testing"
)

func TestDefectReworkHarvestProblemAndReadyCheck(t *testing.T) {
	t.Parallel()
	defectDoc := "---\nid: d0010\ntype: defect\nreworks: untracked\ndesign: ready\nrisk: normal\n---\n# d0010\n"
	choreDoc := "---\nid: c0010\ntype: chore\nreworks: untracked\ndesign: ready\nrisk: easy\n---\n# c0010\n"

	if got := DefectReworkHarvestProblem("c0010", choreDoc, "", false); got != "" {
		t.Errorf("chore expected empty, got %q", got)
	}
	if got := DefectReworkHarvestProblem("d0010", defectDoc, "", false); !strings.Contains(got, "rework 1 (idea)") || !strings.Contains(got, "erred z-idea") {
		t.Errorf("missing all stages expected idea hint, got %q", got)
	}
	two := "- escape rework 1 (erred z-idea): one-off: a\n- escape rework 1 (erred z-design): one-off: b\n"
	if got := DefectReworkHarvestProblem("d0010", defectDoc, two, true); !strings.Contains(got, "rework 1 (implementation)") || !strings.Contains(got, "erred zz-execute") {
		t.Errorf("missing impl expected implementation hint, got %q", got)
	}
	three := two + "- escape rework 1 (erred zz-execute): one-off: c\n"
	if got := DefectReworkHarvestProblem("d0010", defectDoc, three, true); got != "" {
		t.Errorf("all three stages expected empty, got %q", got)
	}

	// ReadyCheckReason refuses a defect missing a rework stage when HarvestOn is true.
	rr := ReadyRaft{
		ID:        "R0010",
		Where:     "backlog",
		Status:    "prepared",
		Dir:       ".trackers/z-nile/rafts/R0010",
		Design:    "ready",
		Doc:       "---\nid: R0010\n---\n## Order & dependencies\nd0010\n",
		Listed:    []string{"d0010"},
		Loaded:    true,
		HarvestOn: true,
		Files:     map[string]string{"check.sh": "check \"RC1: ok\" true\nfinish\n"},
		Members: []ReadyMember{{
			ID:     "d0010",
			Design: "ready",
			Doc:    defectDoc,
			Files: map[string]string{
				"check.sh":   "check \"AC1: ok\" true\nfinish\n",
				"harvest.md": two,
			},
		}},
	}
	why, complete := ReadyCheckReason(rr)
	if !complete || !strings.Contains(why, "rework 1 (implementation)") {
		t.Errorf("ReadyCheckReason expected implementation refusal, got complete=%v why=%q", complete, why)
	}
}
