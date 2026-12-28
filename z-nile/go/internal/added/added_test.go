package added

import (
	"slices"
	"strings"
	"testing"
)

func TestIsWaiting(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		fact Fact
		want bool
	}{
		{"plain", Fact{ID: "c0010"}, false},
		{"waiting", Fact{ID: "c0100", Waits: "approval"}, true},
		{"approved", Fact{ID: "c0100", Waits: "approval", Approved: true}, false},
		{"landed", Fact{ID: "c0100", Waits: "approval", Landed: true}, false},
		{"unknown", Fact{ID: "c0100", Waits: "other"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := IsWaiting(tc.fact); got != tc.want {
				t.Fatalf("IsWaiting(%+v) = %v, want %v", tc.fact, got, tc.want)
			}
		})
	}
}

func TestProblem(t *testing.T) {
	t.Parallel()
	facts := []Fact{
		{ID: "c0010"},
		{ID: "c0020", Landed: true},
		{ID: "c0100", Waits: "approval", Before: "c0010"},
		{ID: "c0101", Waits: "approval", Before: "c0100"},
	}
	for _, f := range facts {
		if p := Problem(f, facts); p != "" {
			t.Fatalf("unexpected problem for %s: %s", f.ID, p)
		}
	}
	bad := []struct {
		name string
		fact Fact
		all  []Fact
		want string
	}{
		{"unknown waits", Fact{ID: "c0100", Waits: "later"}, nil, "waits"},
		{"self before", Fact{ID: "c0100", Waits: "approval", Before: "c0100"}, []Fact{{ID: "c0100", Waits: "approval", Before: "c0100"}}, "itself"},
		{"missing before", Fact{ID: "c0100", Waits: "approval", Before: "c9999"}, []Fact{{ID: "c0100", Waits: "approval", Before: "c9999"}}, "c9999"},
		{"landed before", Fact{ID: "c0100", Waits: "approval", Before: "c0020"}, facts, "landed"},
		{"cycle", Fact{ID: "c0100", Waits: "approval", Before: "c0101"}, []Fact{
			{ID: "c0100", Waits: "approval", Before: "c0101"},
			{ID: "c0101", Waits: "approval", Before: "c0100"},
		}, "cyclic"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := Problem(tc.fact, tc.all)
			if p == "" || !strings.Contains(p, tc.want) {
				t.Fatalf("Problem(%+v) = %q, want substring %q", tc.fact, p, tc.want)
			}
		})
	}
}

func TestPlaceAndBlocker(t *testing.T) {
	t.Parallel()
	base := []string{"c0010", "c0020"}
	if got := Place(base, []Fact{{ID: "c0010"}, {ID: "c0020"}}); !slices.Equal(got, base) {
		t.Fatalf("Place(no added) = %v, want %v", got, base)
	}
	facts := []Fact{
		{ID: "c0010"},
		{ID: "c0020"},
		{ID: "c0102", Waits: "approval", Before: "c0010"},
		{ID: "c0101", Waits: "approval", Before: "c0010"},
		{ID: "c0103", Waits: "approval", Before: "c0101"},
		{ID: "c0104", Waits: "approval"},
	}
	got := Place(base, facts)
	want := []string{"c0103", "c0101", "c0102", "c0010", "c0020", "c0104"}
	if !slices.Equal(got, want) {
		t.Fatalf("Place() = %v, want %v", got, want)
	}
	blocker, below := Blocker(got, facts)
	if blocker != "c0103" || below != "" {
		t.Fatalf("Blocker(front) = (%q, %q), want (c0103, \"\")", blocker, below)
	}
	tailFacts := []Fact{{ID: "c0010"}, {ID: "c0020"}, {ID: "c0104", Waits: "approval"}}
	blocker, below = Blocker([]string{"c0010", "c0020", "c0104"}, tailFacts)
	if blocker != "c0104" || below != "c0020" {
		t.Fatalf("Blocker(tail) = (%q, %q), want (c0104, c0020)", blocker, below)
	}
}
