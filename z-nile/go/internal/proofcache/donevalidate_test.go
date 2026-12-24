package proofcache

import "testing"

func TestPlanPathIsTrackerFile(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	if !isTrackerFilePath(".trackers/z-nile/plans/pipeline.toml", roots) {
		t.Error("expected plans/pipeline.toml to be treated as tracker file path")
	}
	if !isTrackerEntry(lsEntry{mode: "040000", kind: "tree", name: ".trackers/z-nile/plans"}, roots) {
		t.Error("expected plans tree entry to be treated as tracker entry")
	}
	if isTrackerFilePath("z-nile/go/internal/tributaryplan/plan.go", roots) {
		t.Error("source file must not be treated as tracker file path")
	}
}
