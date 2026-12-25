package publish

import (
	"errors"
	"strings"
	"testing"
)

func TestPlanPublishGuard(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	planPath := ".trackers/z-nile/plans/alpha.toml"
	valid := "order = [\"f0010\"]\n"
	noRead := func(string) (string, bool, error) { return "", false, nil }
	empty := map[string]string{}

	if !Allowed(planPath, roots, CounterFile) {
		t.Fatalf("Allowed rejected valid plan path %s", planPath)
	}
	for _, bad := range []string{
		".trackers/z-nile/plans/sub/alpha.toml",
		".trackers/z-nile/plans/done.toml",
		".trackers/other/plans/alpha.toml",
		".trackers/z-nile/plans/../plans/alpha.toml",
	} {
		if Allowed(bad, roots, CounterFile) {
			t.Fatalf("Allowed accepted bad plan path %s", bad)
		}
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, GuardOptions{}); err == nil || !strings.Contains(err.Error(), "ValidatePlan") {
		t.Fatalf("nil ValidatePlan err = %v, want ValidatePlan refusal", err)
	}
	var gotRoot, gotTrib, gotExisting string
	var gotHas bool
	accept := GuardOptions{ValidatePlan: func(_, root, trib, existing string, hasExisting bool, _ string) error {
		gotRoot, gotTrib, gotExisting, gotHas = root, trib, existing, hasExisting
		return nil
	}}
	readOld := func(p string) (string, bool, error) {
		if p == planPath {
			return "order = []\n", true, nil
		}
		return "", false, nil
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100644"}}, empty, readOld, roots, CounterFile, accept); err != nil {
		t.Fatalf("valid plan write rejected: %v", err)
	}
	if gotRoot != ".trackers/z-nile" || gotTrib != "alpha" || gotExisting != "order = []\n" || !gotHas {
		t.Fatalf("ValidatePlan received (%q, %q, %q, %v)", gotRoot, gotTrib, gotExisting, gotHas)
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid}}, empty, noRead, roots, CounterFile, accept); err != nil {
		t.Fatalf("empty mode plan write rejected: %v", err)
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: "order = [\"f0010\"]\r\n", Mode: "100644"}}, empty, noRead, roots, CounterFile, accept); err == nil {
		t.Fatal("CRLF plan write accepted")
	}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100755"}}, empty, noRead, roots, CounterFile, accept); err == nil {
		t.Fatal("executable mode 100755 plan write accepted")
	}
	reject := GuardOptions{ValidatePlan: func(_, _, _, _ string, _ bool, _ string) error { return errors.New("denied") }}
	if err := ValidateChanges([]Change{{Path: planPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, reject); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("denied ValidatePlan err = %v, want denied", err)
	}
}
