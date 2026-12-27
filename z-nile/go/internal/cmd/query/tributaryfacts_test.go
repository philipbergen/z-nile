package query

import (
	"reflect"
	"slices"
	"testing"
)

func TestCheckTributaries(t *testing.T) {
	t.Parallel()
	got := CheckTributaries([]Tributary{
		{Name: "fine-name", Purpose: "p", Deadline: "2027-01-15", POC: "philip", Assignees: []string{"alice", "bob"}},
		{Name: "fine-name", Purpose: "p"}, {Purpose: "p"},
		{Name: "done", Purpose: "p"}, {Name: "Bad", Purpose: "p"}, {Name: "a--b", Purpose: "p"}, {Name: "x"},
		{Name: "bad-own", Purpose: "p", Deadline: "2026-02-30", POC: "   ", Assignees: []string{"a", "a"}},
	})
	want := []string{
		"tributary fine-name is named twice",
		"a tributary has an empty name",
		"tributary done uses a reserved word (backlog, active, done, closed, retired, unsorted, earlier-work, all)",
		"tributary Bad: a name is lowercase words joined by hyphens",
		"tributary a--b: a name is lowercase words joined by hyphens",
		"tributary x has no purpose",
		`tributary bad-own has an invalid deadline: invalid calendar date "2026-02-30"`,
		"tributary bad-own has an invalid poc: must not be empty or blank",
		`tributary bad-own has invalid assignees: duplicate assignee "a"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems = %q", got)
	}
	defined := []Tributary{{Name: "a"}}
	if CheckTributaryUnit(defined, "c0001", "a")+CheckTributaryUnit(defined, "c0001", "") != "" {
		t.Error("a defined or missing tributary is a problem")
	}
	if got := CheckTributaryUnit(defined, "c0001", "b"); got != "c0001 has tributary: b, which tributaries.toml does not define" {
		t.Errorf("problem = %q", got)
	}
}

func TestCommonTributary(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		declared []string
		want     string
	}{{nil, ""}, {[]string{"a", "a"}, "a"}, {[]string{"a", "b"}, ""}, {[]string{"a", ""}, ""}} {
		if got := CommonTributary(c.declared); got != c.want {
			t.Errorf("CommonTributary(%q) = %q, want %q", c.declared, got, c.want)
		}
	}
}

func TestClassifyUnitOrder(t *testing.T) {
	t.Parallel()
	u := UnitFact{Done: true, Active: true, Asks: true, Holders: 1, Approval: true}
	for _, want := range []Standing{StandingDone, StandingOwner, StandingApproval, StandingFlight, StandingFlight, StandingOpen} {
		if got := ClassifyUnit(u); got != want {
			t.Errorf("ClassifyUnit(%+v) = %s, want %s", u, got, want)
		}
		switch { // take away what decided, so the next rule does
		case u.Done:
			u.Done = false
		case u.Asks:
			u.Asks = false
		case u.Approval:
			u.Approval = false
		case u.Active:
			u.Active = false
		default:
			u.Holders = 0
		}
	}
}

func TestCountTributaries(t *testing.T) {
	t.Parallel()
	list := []Tributary{
		{Name: "a", Purpose: "pa", Deadline: "2027-01-15", POC: "philip", Assignees: []string{"alice"}},
		{Name: "b", Purpose: "pb"},
	}
	rows := CountTributaries(list, []TributaryMember{
		{"a", StandingDone}, {"a", StandingFlight}, {"a", StandingOwner}, {"a", StandingApproval}, {"a", StandingOpen},
		{"gone", StandingOpen}, {TributaryEarlier, StandingDone},
	})
	want := []TributaryRow{
		{Name: "a", Purpose: "pa", Deadline: "2027-01-15", POC: "philip", Assignees: []string{"alice"}, Done: 1, InFlight: 1, Waiting: 2, NotStarted: 1},
		{Name: "b", Purpose: "pb"},
		{Name: TributaryUnsorted, Purpose: UnsortedPurpose, Implicit: true, NotStarted: 1},
		{Name: TributaryEarlier, Purpose: EarlierPurpose, Implicit: true, Done: 1},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v, want %+v", rows, want)
	}
	if got := CountTributaries(list, nil); len(got) != 2 {
		t.Errorf("an implicit tributary with no units is a row: %+v", got)
	}
}
