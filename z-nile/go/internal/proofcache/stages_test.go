package proofcache

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// R0310 final-review-001 F7: the Go list is the gate's (check.sh's gate_tracker_stages), as proof-cache.spec holds the
// Luau one to it.
func TestProofCacheTrackerStages(t *testing.T) {
	t.Parallel()
	// affected: z-nile/check.sh
	gate, err := os.ReadFile("../../../check.sh")
	if err != nil {
		t.Fatalf("read z-nile/check.sh: %v", err)
	}
	body := regexp.MustCompile(`(?s)\ngate_tracker_stages\(\) \{(.*?)\n\}\n`).FindSubmatch(gate)
	if body == nil {
		t.Fatal("z-nile/check.sh defines no gate_tracker_stages function")
	}
	var inGate []string
	for _, m := range regexp.MustCompile(`(?:\./)?zn ([\w-]+)`).FindAllSubmatch(body[1], -1) {
		inGate = append(inGate, string(m[1]))
	}
	if got, want := strings.Join(TrackerStages, ","), strings.Join(inGate, ","); got != want {
		t.Fatalf("TrackerStages = %s, the gate runs %s", got, want)
	}
	args := TrackerStageCommands("abc")
	if len(args) != 2 || strings.Join(args[0], " ") != "watch-check" || strings.Join(args[1], " ") != "reach-check --base abc" {
		t.Fatalf("TrackerStageCommands(abc) = %v", args)
	}
	if got := strings.Join(TrackerStageCommands("")[1], " "); got != "reach-check" {
		t.Fatalf("TrackerStageCommands() reach-check = %q", got)
	}
}

func TestProofCacheSpecsMissingFromResults(t *testing.T) {
	t.Parallel()
	homes := map[string]string{"z-nile": "z-nile", "root": "."}
	slow := map[string]map[string]bool{"z-nile": {"tests/slow.spec.luau": true}}
	results := "z-nile/tests/a.spec.luau\n\tcase\ntests/b.spec.luau\n\tcase\nz-nile/tests/suspended.spec.luau\n"
	cases := []struct {
		selected []string
		results  string
		missing  string
	}{
		{[]string{"z-nile:tests/a.spec.luau", "root:tests/b.spec.luau"}, results, ""},
		{nil, "", ""},
		{[]string{"z-nile:tests/a.spec.luau", "z-nile:tests/meta/architecture.spec.luau"}, results, "z-nile:tests/meta/architecture.spec.luau"},
		{[]string{"z-nile:tests/b.spec.luau"}, results, "z-nile:tests/b.spec.luau"},
		{[]string{"nobody:tests/a.spec.luau"}, results, "nobody:tests/a.spec.luau"},
		{[]string{"z-nile:tests/a.spec.luau"}, "\tcase without a spec\n", "z-nile:tests/a.spec.luau"},
		// the gate runs its selection with --exclude-slow: a slow-tier spec finish did not run earns the receipt
		{[]string{"z-nile:tests/a.spec.luau", "z-nile:tests/slow.spec.luau"}, results, ""},
		// the tier is z-nile's: the same path in another project is not slow
		{[]string{"root:tests/slow.spec.luau"}, results, "root:tests/slow.spec.luau"},
		// a spec the runner recorded with no case (suspended, skipped as the gate skips it) counts as passed
		{[]string{"z-nile:tests/suspended.spec.luau"}, results, ""},
	}
	for i, c := range cases {
		if got := strings.Join(SpecsMissingFromResults(c.selected, homes, slow, c.results), ","); got != c.missing {
			t.Errorf("case %d: missing %q, want %q", i+1, got, c.missing)
		}
	}
}
