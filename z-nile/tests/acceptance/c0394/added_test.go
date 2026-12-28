package added

import (
	"slices"
	"strings"
	"testing"
)

func TestAC1_AddedOrderAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("unknown waits value is refused", func(t *testing.T) {
		t.Parallel()
		facts := []Fact{
			{ID: "c0010"},
			{ID: "c0020", Waits: "maybe"},
		}
		got := Problem(facts[1], facts)
		if got == "" || !strings.Contains(got, "c0020") || !strings.Contains(got, "approval") {
			t.Fatalf("Problem(waits=maybe) = %q, want refusal naming c0020 and approval", got)
		}
	})

	t.Run("invalid self and cyclic before are refused while landed is ignored", func(t *testing.T) {
		t.Parallel()
		facts := []Fact{
			{ID: "c0010", Landed: true},
			{ID: "c0020"},
			{ID: "c0030", Waits: "approval", Before: "c0010"}, // landed target
			{ID: "c0040", Waits: "approval", Before: "c0040"}, // self
			{ID: "c0050", Waits: "approval", Before: "c0060"}, // cycle
			{ID: "c0060", Waits: "approval", Before: "c0050"},
			{ID: "c0070", Waits: "approval", Before: "c0010", Landed: true}, // landed item not judged
		}
		for _, tc := range []struct {
			idx  int
			want bool
		}{
			{2, true},
			{3, true},
			{4, true},
			{5, true},
			{6, false},
		} {
			got := Problem(facts[tc.idx], facts)
			if (got != "") != tc.want {
				t.Errorf("%s Problem = %q, wantErr=%v", facts[tc.idx].ID, got, tc.want)
			}
		}
	})

	t.Run("place preserves base order when none wait and supports before another added issue with lowest id tiebreak", func(t *testing.T) {
		t.Parallel()
		base := []string{"c0010", "c0020"}
		if got := Place(base, []Fact{{ID: "c0010"}, {ID: "c0020"}}); !slices.Equal(got, base) {
			t.Fatalf("Place(no added) = %v, want %v", got, base)
		}
		facts := []Fact{
			{ID: "c0010"},
			{ID: "c0020"},
			{ID: "c0040", Waits: "approval", Before: "c0010"},
			{ID: "c0030", Waits: "approval", Before: "c0010"},
			{ID: "c0050", Waits: "approval", Before: "c0030"},
			{ID: "c0070", Waits: "approval"},
			{ID: "c0060", Waits: "approval"},
		}
		got := Place(base, facts)
		want := []string{"c0050", "c0030", "c0040", "c0010", "c0020", "c0060", "c0070"}
		if !slices.Equal(got, want) {
			t.Fatalf("Place = %v, want %v", got, want)
		}
	})

	t.Run("blocker names first waiting member and member below it and ignores approved", func(t *testing.T) {
		t.Parallel()
		order := []string{"c0010", "c0020", "c0030", "c0040"}
		facts := []Fact{
			{ID: "c0010"},
			{ID: "c0020", Waits: "approval", Approved: true},
			{ID: "c0030", Waits: "approval", Approved: false},
			{ID: "c0040"},
		}
		if IsWaiting(facts[1]) {
			t.Fatal("approved added issue must not be waiting")
		}
		if !IsWaiting(facts[2]) {
			t.Fatal("unapproved unlanded added issue must be waiting")
		}
		blocker, below := Blocker(order, facts)
		if blocker != "c0030" || below != "c0020" {
			t.Fatalf("Blocker = (%q, %q), want (c0030, c0020)", blocker, below)
		}
	})
}
