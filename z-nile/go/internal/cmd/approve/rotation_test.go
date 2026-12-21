package approve

import "testing"

func TestWalkTurn(t *testing.T) {
	t.Parallel()
	if got := walkTurn(nil); got != 0 {
		t.Errorf("walkTurn(nil) = %d, want 0", got)
	}
	rows := []QueueRow{{ID: "f0042"}, {ID: "c0013"}, {ID: "d0099"}}
	if got := walkTurn(rows); got != 13 {
		t.Errorf("walkTurn = %d, want 13", got)
	}
}
