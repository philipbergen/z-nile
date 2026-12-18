package query

import "testing"

// F7 (final-review-001): one reader decides what a review's verdict word means; only the exact lowercase "approve"
// settles a round, as legacy rounds.luau reads it.
func TestVerdictApproves(t *testing.T) {
	t.Parallel()
	for verdict, want := range map[string]bool{"approve": true, "Approve": false, "changes": false, "": false, "approved": false} {
		if got := VerdictApproves(verdict); got != want {
			t.Errorf("VerdictApproves(%q) = %v, want %v", verdict, got, want)
		}
	}
}
