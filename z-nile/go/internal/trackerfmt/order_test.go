package trackerfmt_test

import (
	"slices"
	"strings"
	"testing"

	"znile/internal/trackerfmt"
)

func TestOrderSection(t *testing.T) {
	t.Parallel()
	doc := strings.Join([]string{
		"---",
		"id: R0010",
		"---",
		"## Theme",
		"T",
		"## Order & dependencies",
		"",
		"c0010 first.",
		"### Note",
		"c0020 second.",
		"",
		"## Cross-raft waits",
		"c0099",
	}, "\n")
	want := "c0010 first.\n### Note\nc0020 second."
	if got := trackerfmt.OrderSection(doc); got != want {
		t.Fatalf("OrderSection() = %q, want %q", got, want)
	}
	if got := trackerfmt.OrderSection("## Theme\nOnly theme.\n"); got != "" {
		t.Fatalf("OrderSection(absent) = %q, want empty", got)
	}
}

func TestOrderProblemAndMembers(t *testing.T) {
	t.Parallel()
	pair := []trackerfmt.OrderMember{
		{ID: "c0010"},
		{ID: "c0020", DependsOn: []string{"c0010"}},
	}
	if err := trackerfmt.OrderProblem("R0010", "c0010, then c0020. R0099 is unrelated.", pair); err != nil {
		t.Fatalf("OrderProblem valid = %v", err)
	}
	if err := trackerfmt.OrderProblem("R0010", "c0010 and c0099", pair); err == nil || !strings.Contains(err.Error(), "c0099 is in R0010's Order and is not a member") {
		t.Fatalf("OrderProblem non-member = %v", err)
	}
	if err := trackerfmt.OrderProblem("R0010", "c0010 (`R0010/1/c0010`), then c0020", pair); err == nil || !strings.Contains(err.Error(), "c0010 is listed twice in R0010's Order") {
		t.Fatalf("OrderProblem duplicate = %v", err)
	}
	if err := trackerfmt.OrderProblem("R0010", "c0020, then c0010", pair); err == nil || !strings.Contains(err.Error(), "c0020 is listed before c0010, which it depends on") {
		t.Fatalf("OrderProblem dep order = %v", err)
	}

	cyclic := []trackerfmt.OrderMember{
		{ID: "c0050", DependsOn: []string{"c0060"}},
		{ID: "c0060", DependsOn: []string{"c0050"}},
	}
	// OrderProblem accepts unnamed cycles; OrderMembers refuses them.
	if err := trackerfmt.OrderProblem("R0020", "By id.", cyclic); err != nil {
		t.Fatalf("OrderProblem unnamed cycle = %v, want nil", err)
	}
	if _, err := trackerfmt.OrderMembers("R0020", "By id.", cyclic); err == nil || !strings.Contains(err.Error(), "dependency cycle among: c0050, c0060") {
		t.Fatalf("OrderMembers unnamed cycle = %v", err)
	}
	if _, err := trackerfmt.OrderMembers("R0010", "c0010 and c0099", pair); err == nil || !strings.Contains(err.Error(), "c0099 is in R0010's Order and is not a member") {
		t.Fatalf("OrderMembers non-member = %v", err)
	}
	if _, err := trackerfmt.OrderMembers("R0010", "c0010 (`R0010/1/c0010`), then c0020", pair); err == nil || !strings.Contains(err.Error(), "c0010 is listed twice in R0010's Order") {
		t.Fatalf("OrderMembers duplicate = %v", err)
	}
	if _, err := trackerfmt.OrderMembers("R0010", "c0020, then c0010", pair); err == nil || !strings.Contains(err.Error(), "c0020 is listed before c0010, which it depends on") {
		t.Fatalf("OrderMembers dep order = %v", err)
	}
	got, err := trackerfmt.OrderMembers("R0010", "c0010, then c0020", pair)
	if err != nil || !slices.Equal(got, []string{"c0010", "c0020"}) {
		t.Fatalf("OrderMembers valid = (%v, %v)", got, err)
	}
}
