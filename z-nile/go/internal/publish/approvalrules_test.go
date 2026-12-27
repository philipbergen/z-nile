package publish

import (
	"errors"
	"strings"
	"testing"
)

func TestApprovalRulesPublishGuard(t *testing.T) {
	t.Parallel()
	roots := []string{".trackers/z-nile"}
	rulesPath := ".trackers/z-nile/approval-rules.toml"
	valid := "version = 1\n"
	noRead := func(string) (string, bool, error) { return "", false, nil }
	empty := map[string]string{}

	if !Allowed(rulesPath, roots, CounterFile) {
		t.Fatalf("Allowed rejected valid rules path %s", rulesPath)
	}
	for _, bad := range []string{
		".trackers/z-nile/sub/approval-rules.toml",
		".trackers/other/approval-rules.toml",
		".trackers/z-nile/../z-nile/approval-rules.toml",
		"approval-rules.toml",
	} {
		if Allowed(bad, roots, CounterFile) {
			t.Fatalf("Allowed accepted bad rules path %s", bad)
		}
	}
	if err := ValidateChanges([]Change{{Path: rulesPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, GuardOptions{}); err == nil || !strings.Contains(err.Error(), "ValidateApprovalRules") {
		t.Fatalf("nil ValidateApprovalRules err = %v, want ValidateApprovalRules refusal", err)
	}
	var gotRoot, gotExisting string
	var gotHas bool
	accept := GuardOptions{ValidateApprovalRules: func(_, root, existing string, hasExisting bool, _ string) error {
		gotRoot, gotExisting, gotHas = root, existing, hasExisting
		return nil
	}}
	readOld := func(p string) (string, bool, error) {
		if p == rulesPath {
			return "version = 1\n", true, nil
		}
		return "", false, nil
	}
	if err := ValidateChanges([]Change{{Path: rulesPath, Content: valid, Mode: "100644"}}, empty, readOld, roots, CounterFile, accept); err != nil {
		t.Fatalf("valid rules write rejected: %v", err)
	}
	if gotRoot != ".trackers/z-nile" || gotExisting != "version = 1\n" || !gotHas {
		t.Fatalf("ValidateApprovalRules received (%q, %q, %v)", gotRoot, gotExisting, gotHas)
	}
	if err := ValidateChanges([]Change{{Path: rulesPath, Content: valid}}, empty, noRead, roots, CounterFile, accept); err != nil {
		t.Fatalf("empty mode rules write rejected: %v", err)
	}
	if err := ValidateChanges([]Change{{Path: rulesPath, Content: "version = 1\r\n", Mode: "100644"}}, empty, noRead, roots, CounterFile, accept); err == nil {
		t.Fatal("CRLF rules write accepted")
	}
	if err := ValidateChanges([]Change{{Path: rulesPath, Content: valid, Mode: "100755"}}, empty, noRead, roots, CounterFile, accept); err == nil {
		t.Fatal("executable mode 100755 rules write accepted")
	}
	reject := GuardOptions{ValidateApprovalRules: func(_, _, _ string, _ bool, _ string) error { return errors.New("denied") }}
	if err := ValidateChanges([]Change{{Path: rulesPath, Content: valid, Mode: "100644"}}, empty, noRead, roots, CounterFile, reject); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("denied ValidateApprovalRules err = %v, want denied", err)
	}
}
