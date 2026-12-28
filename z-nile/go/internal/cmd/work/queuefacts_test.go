package work

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestClassifyClaim(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		liveState  string
		hasCarrier bool
		age        int64
		wantState  string
		wantRel    bool
	}{
		{"silent worker", "lost", true, 10, "silent", true},
		{"active worker", "working", false, 99999, "active", false},
		{"orphaned fresh carrier", "", true, 30, "orphaned", true},
		{"orphaned boundary", "", true, Stale, "orphaned", true},
		{"expired old carrier", "", true, Stale + 1, "expired", true},
		{"expired no carrier", "", false, 0, "expired", true},
		{"expired negative age", "", true, -5, "expired", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st, rel, why := ClassifyClaim(tc.liveState, tc.hasCarrier, tc.age, Stale)
			if st != tc.wantState || rel != tc.wantRel || why == "" {
				t.Fatalf("ClassifyClaim(%q,%v,%d) = (%q,%v,%q), want (%q,%v,non-empty)",
					tc.liveState, tc.hasCarrier, tc.age, st, rel, why, tc.wantState, tc.wantRel)
			}
		})
	}
}

func TestBuildQueueFactsOrderAndClaims(t *testing.T) {
	t.Parallel()
	in := Input{
		Rafts: []RaftFact{
			{ID: "R0001", Where: "active", Status: "active", DesignReady: true, DepsMet: true, Issues: []string{"c0001"},
				Layers: []LayerFact{{Position: 1, Issue: "c0001", Name: "R0001/1/c0001", OnlyStart: true}}},
			{ID: "R0002", Where: "backlog", Status: "preparing-abc", DesignReady: true, DepsMet: true},
		},
		Issues: []IssueFact{
			{ID: "c0001", Status: "active", Raft: "R0001", DesignReady: true},
			{ID: "c0002", Status: "preparing-def", DesignReady: false},
			{ID: "c0003", Status: "new", DesignReady: false, DraftBlock: ""},
			{ID: "c0004", Status: "new", DesignReady: false, DraftBlock: ""},
		},
		Carriers: map[string]Carrier{
			"R0002": {Session: "s1", Age: 100},
		},
	}
	hints := []LiveClaimHint{
		{Unit: "R0001", Worker: "w-live", State: "working", SinceSec: 2000},
		{Unit: "c0003", Worker: "w-lost", State: "lost", SinceSec: 1000},
	}
	facts := BuildQueueFacts(in, hints, "abc123", 2500)
	if facts.Version != QueueFactsVersion {
		t.Fatalf("version = %d, want %d", facts.Version, QueueFactsVersion)
	}
	// Check non-nil JSON slices
	raw, err := json.Marshal(facts)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{`"next_picks":null`, `"skipped":null`, `"claims":null`} {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("nil slice in %s", raw)
		}
	}
	// Rank 1 pick must match unnamed Decide(in with live hints)
	d := Decide(Input{
		Rafts: in.Rafts, Issues: in.Issues, Carriers: in.Carriers,
		Claims: map[string]string{"c0003": "w-lost"},
	})
	wantUnit := d.Raft
	if wantUnit == "" {
		wantUnit = d.Ticket
	}
	if len(facts.NextPicks) == 0 || facts.NextPicks[0].Unit != wantUnit {
		t.Fatalf("NextPicks[0] = %+v, want unit %q", facts.NextPicks, wantUnit)
	}
	// No duplicate picks
	seen := map[string]bool{}
	for _, p := range facts.NextPicks {
		if seen[p.Unit] {
			t.Fatalf("duplicate unit %q in NextPicks", p.Unit)
		}
		seen[p.Unit] = true
	}
	// Claims sorted silent -> expired -> orphaned -> active
	wantOrder := []string{"silent", "expired", "orphaned", "active"}
	gotOrder := make([]string, 0, len(facts.Claims))
	for _, c := range facts.Claims {
		gotOrder = append(gotOrder, c.State)
	}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("claim states = %v, want %v (claims: %+v)", gotOrder, wantOrder, facts.Claims)
	}
}

func TestBuildQueueFactsPauseAndLiveHintSkipped(t *testing.T) {
	t.Parallel()
	in := Input{
		Rafts: []RaftFact{
			{ID: "R0001", Where: "active", Status: "active", DesignReady: true, DepsMet: true, Issues: []string{"c0001"},
				Layers: []LayerFact{{Position: 1, Issue: "c0001", Name: "R0001/1/c0001", OnlyStart: true}}},
			{ID: "R0002", Where: "backlog", Status: "prepared", DesignReady: true, DepsMet: true},
		},
		Issues: []IssueFact{
			{ID: "c0001", Status: "active", Raft: "R0001", DesignReady: true},
			{ID: "c0002", Status: "new", DesignReady: false},
		},
	}

	// F3: unit held only via liveHints appears in Skipped with Category "held".
	hints := []LiveClaimHint{
		{Unit: "R0001", Worker: "w-live", State: "working", SinceSec: 100},
	}
	facts := BuildQueueFacts(in, hints, "abc123", 200)
	foundHeld := false
	for _, s := range facts.Skipped {
		if s.Unit == "R0001" && s.Category == "held" {
			foundHeld = true
		}
	}
	if !foundHeld {
		t.Fatalf("expected live-held R0001 in Skipped as held, got %+v", facts.Skipped)
	}

	// F1: global pause returns wait and empty NextPicks.
	inGlobal := in
	inGlobal.Paused = true
	d := Decide(inGlobal)
	if d.Action != "wait" || !strings.Contains(d.Why, "paused by owner") {
		t.Fatalf("Decide(paused) = %+v, want wait/paused by owner", d)
	}
	pausedFacts := BuildQueueFacts(inGlobal, nil, "abc123", 200)
	if len(pausedFacts.NextPicks) != 0 {
		t.Fatalf("expected empty NextPicks when globally paused, got %+v", pausedFacts.NextPicks)
	}

	// F1: per-unit pause skips only that unit with "paused by owner" / category "held".
	inUnit := in
	inUnit.PausedUnits = map[string]bool{"R0002": true}
	unitFacts := BuildQueueFacts(inUnit, nil, "abc123", 200)
	foundPaused := false
	for _, s := range unitFacts.Skipped {
		if s.Unit == "R0002" && s.Category == "held" && strings.Contains(s.Why, "paused by owner") {
			foundPaused = true
		}
	}
	if !foundPaused {
		t.Fatalf("expected paused R0002 in Skipped as held/paused by owner, got %+v", unitFacts.Skipped)
	}
	for _, p := range unitFacts.NextPicks {
		if p.Unit == "R0002" {
			t.Fatalf("paused unit R0002 must not appear in NextPicks: %+v", unitFacts.NextPicks)
		}
	}
}
