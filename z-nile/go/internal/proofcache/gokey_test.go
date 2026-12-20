package proofcache

import (
	"strings"
	"testing"
)

// The Go stages test what cmd/goaffected selects from the changed paths (f0615), so a gate receipt whose Go checks
// ran is keyed by the paths that selection reads: two runs at the same tree whose changes select different packages
// (a narrower --base) never share a receipt (final-review-001 F2).
func TestGateKeyHoldsTheGoSelectionsInputs(t *testing.T) {
	t.Parallel()
	in := GateKeyInput{
		PickedProjects: []string{"z-nile"},
		BlastDigest:    strings.Repeat("a", 64),
		TrackerLuauSHA: strings.Repeat("b", 64),
		LuauScopeSHA:   strings.Repeat("e", 64),
		ToolPins:       sampleToolPins(),
		GateState:      sampleGateState(),
		GoChecks:       true,
	}
	key := func(goChecks bool, inputs ...string) string {
		t.Helper()
		c := in
		c.GoChecks, c.GoInputs = goChecks, inputs
		k, ok := GateKey(c)
		if !ok {
			t.Fatalf("GateKey refused %+v", c)
		}
		return k
	}
	plain := key(true)
	leaf := key(true, "z-nile/go/cmd/sigguard/main.go")
	both := key(true, "z-nile/go/cmd/sigguard/main.go", "z-nile/go/internal/goaffected/goaffected_test.go")
	if plain == leaf || leaf == both || plain == both {
		t.Errorf("different Go selection inputs share a key: none %s, leaf %s, both %s", plain, leaf, both)
	}
	if again := key(true, "z-nile/go/internal/goaffected/goaffected_test.go", "z-nile/go/cmd/sigguard/main.go", "z-nile/go/cmd/sigguard/main.go"); again != both {
		t.Errorf("the inputs are a set: order and repeats change the key (%s, %s)", again, both)
	}
	if off := key(false, "z-nile/go/cmd/sigguard/main.go"); off != key(false) {
		t.Errorf("with no Go checks the inputs key nothing: %s, %s", off, key(false))
	}
}

// Which changed paths the Go selection reads, and whether the Go stages run when the caller does not say: the paths
// under the module and under a goaffected.WatchedScripts row, while z-nile and its module are in the run.
func TestGoSelection(t *testing.T) {
	t.Parallel()
	changed := []string{"pickman/src/a.luau", "z-nile/go/cmd/zn/main.go", "pickman/skills/pickman-arch/SKILL.md", "z-nile/lib/fence.sh", "z-nile/README.md", "z-nile/go/cmd/zn/main.go"}
	yes, no := true, false
	for _, c := range []struct {
		name     string
		zGo      bool
		changed  []string
		override *bool
		checks   bool
		inputs   string
	}{
		{"derived: a module file and watched files", true, changed, nil, true, "pickman/skills/pickman-arch/SKILL.md z-nile/go/cmd/zn/main.go z-nile/lib/fence.sh"},
		{"derived: a watched file alone runs the Go stages", true, []string{"pickman/skills/x/SKILL.md"}, nil, true, "pickman/skills/x/SKILL.md"},
		{"derived: nothing the selection reads", true, []string{"pickman/src/a.luau", "z-nile/README.md"}, nil, false, ""},
		{"derived: z-nile or its module not in the run", false, changed, nil, false, ""},
		{"the caller says the Go stages run", true, []string{"z-nile/go/x/x.go"}, &yes, true, "z-nile/go/x/x.go"},
		{"the caller says they do not: no inputs", true, changed, &no, false, ""},
		{"the caller says they run with z-nile out of the run: no inputs to read", false, changed, &yes, true, ""},
	} {
		checks, inputs := goSelection(c.zGo, c.changed, c.override)
		if checks != c.checks || strings.Join(inputs, " ") != c.inputs {
			t.Errorf("%s: goSelection = %v %q, want %v %q", c.name, checks, inputs, c.checks, c.inputs)
		}
	}
}
