package metrics

import (
	"slices"
	"testing"

	"znile/internal/cmd/spendutil"
)

func TestIssueWorkProfileAndOrdering(t *testing.T) {
	t.Parallel()
	if got := issueWorkProfile(nil); got != "none" {
		t.Fatalf("empty = %q", got)
	}
	if got := issueWorkProfile([]spendutil.Row{{}, {WorkProfile: ""}}); got != "none" {
		t.Fatalf("all empty = %q", got)
	}
	if got := issueWorkProfile([]spendutil.Row{{WorkProfile: ""}, {WorkProfile: "fast"}, {WorkProfile: "fast"}}); got != "fast" {
		t.Fatalf("single profile with unprofiled row = %q, want fast", got)
	}
	if got := issueWorkProfile([]spendutil.Row{{WorkProfile: "fast"}, {WorkProfile: "standard"}}); got != "mixed" {
		t.Fatalf("two profiles = %q, want mixed", got)
	}
	keys := orderedProfileKeys(map[string]bool{"mixed": true, "standard": true, "none": true, "fast": true})
	want := []string{"none", "fast", "standard", "mixed"}
	if !slices.Equal(keys, want) {
		t.Fatalf("orderedProfileKeys = %v, want %v", keys, want)
	}
}
