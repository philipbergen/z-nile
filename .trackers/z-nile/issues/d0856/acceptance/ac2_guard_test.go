package publish

import (
	"strings"
	"testing"
)

func TestD0856AC2_ValidateOpenRuleGuard(t *testing.T) {
	t.Parallel()

	roots := []string{".trackers/z-nile"}
	backlogPath := ".trackers/z-nile/issues/c0010/c0010.md"
	activePath := ".trackers/z-nile/issues/active/c0010/c0010.md"
	donePath := ".trackers/z-nile/issues/done/c0010/c0010.md"
	retiredPath := ".trackers/z-nile/issues/retired/c0010/c0010.md"
	existing := "---\nid: c0010\ntype: chore\ntitle: Needs ruling\nslug: needs-ruling\nidea: challenged\ndesign: draft\nstatus: new-a-b-c\n---\n\n# c0010\n\n## Open to the human\n- idea-review-001 F1: Needs ruling.\n"
	ruled := existing + "  Ruled (user, 2026-12-30): proceed\n"

	makeRead := func(path, content string) func(string) (string, bool, error) {
		return func(p string) (string, bool, error) {
			if p == path {
				return content, true, nil
			}
			return "", false, nil
		}
	}

	// Nil ValidateOpenRule fails closed.
	if err := ValidateChanges([]Change{{Path: backlogPath, Content: ruled}}, map[string]string{backlogPath: "100644"}, makeRead(backlogPath, existing), roots, "", GuardOptions{}); err == nil {
		t.Fatal("expected nil ValidateOpenRule to refuse non-status edit")
	}

	// Authorized hook allows backlog edit.
	allowOpts := GuardOptions{
		ValidateOpenRule: func(path, id, ex, ct string) (bool, error) {
			if path != backlogPath || id != "c0010" || ex != existing || ct != ruled {
				t.Errorf("unexpected hook args: path=%q id=%q", path, id)
			}
			return true, nil
		},
	}
	if err := ValidateChanges([]Change{{Path: backlogPath, Content: ruled}}, map[string]string{backlogPath: "100644"}, makeRead(backlogPath, existing), roots, "", allowOpts); err != nil {
		t.Fatalf("expected authorized backlog open rule edit to pass: %v", err)
	}

	// Hook error refuses publish.
	denyOpts := GuardOptions{
		ValidateOpenRule: func(_, _, _, _ string) (bool, error) {
			return true, errString("duplicate ruling")
		},
	}
	if err := ValidateChanges([]Change{{Path: backlogPath, Content: ruled}}, map[string]string{backlogPath: "100644"}, makeRead(backlogPath, existing), roots, "", denyOpts); err == nil || !strings.Contains(err.Error(), "duplicate ruling") {
		t.Fatalf("expected hook error to refuse publish, got %v", err)
	}

	// Unhandled hook falls through to ValidateExistingEdit (fails closed).
	unhandledOpts := GuardOptions{
		ValidateOpenRule: func(_, _, _, _ string) (bool, error) {
			return false, nil
		},
	}
	if err := ValidateChanges([]Change{{Path: backlogPath, Content: ruled}}, map[string]string{backlogPath: "100644"}, makeRead(backlogPath, existing), roots, "", unhandledOpts); err == nil {
		t.Fatal("expected unhandled ValidateOpenRule to fail closed")
	}

	// Active, done, and retired paths are never routed to ValidateOpenRule.
	for _, p := range []string{activePath, donePath, retiredPath} {
		called := false
		opts := GuardOptions{
			ValidateOpenRule: func(_, _, _, _ string) (bool, error) {
				called = true
				return true, nil
			},
		}
		if err := ValidateChanges([]Change{{Path: p, Content: ruled}}, map[string]string{p: "100644"}, makeRead(p, existing), roots, "", opts); err == nil {
			t.Errorf("expected %s to be refused", p)
		}
		if called {
			t.Errorf("ValidateOpenRule must not be called for %s", p)
		}
	}

	// Closed backlog issue is refused even when hook would allow it.
	closedDoc := strings.Replace(existing, "status: new-a-b-c", "status: closed-a-b-c\nwont_do: obsolete", 1)
	closedRuled := closedDoc + "  Ruled (user, 2026-12-30): nope\n"
	if err := ValidateChanges([]Change{{Path: backlogPath, Content: closedRuled}}, map[string]string{backlogPath: "100644"}, makeRead(backlogPath, closedDoc), roots, "", allowOpts); err == nil {
		t.Fatal("expected closed backlog issue edit to be refused")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
