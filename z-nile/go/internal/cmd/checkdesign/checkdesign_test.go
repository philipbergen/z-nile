package checkdesign

import (
	"strings"
	"testing"
)

func TestCheckDesignRulesABCD(t *testing.T) {
	t.Parallel()
	doc := `---
id: c0010
type: chore
slug: demo
risk: normal
---
## Steelman
Simpler: direct check is simpler.

## Acceptance criteria
### Checked
- **AC1**: first check
- **AC2**: second check

## Design
### Test plan
- ` + "`acceptance/demo.spec.luau`" + ` :: runs ok -> AC1
### Regression guard
- Overrides: none

## Unknowns & experiments
- **E1** (run): checked via ` + "`./zn run --time 10 -- echo ok`" + `
`
	checkSh := `check "AC1: first" true` + "\n"
	acc := map[string]string{
		"demo.spec.luau": `it("runs ok", function() end)` + "\n",
	}
	probs := Problems(Input{
		ID:         "c0010",
		Doc:        doc,
		CheckSh:    checkSh,
		Acceptance: acc,
		Home:       "z-nile",
		Homes:      []string{"z-nile"},
	})
	if len(probs) != 1 || !strings.Contains(probs[0], `(a) AC2 is under ### Checked`) {
		t.Fatalf("expected AC2 mismatch only, got %v", probs)
	}

	// Fix check.sh to include AC2 -> clean.
	checkSh += `check "AC2: second" true` + "\n"
	probs = Problems(Input{
		ID:         "c0010",
		Doc:        doc,
		CheckSh:    checkSh,
		Acceptance: acc,
		Home:       "z-nile",
		Homes:      []string{"z-nile"},
	})
	if len(probs) != 0 {
		t.Fatalf("expected 0 problems, got %v", probs)
	}
}

func TestCommandPassesBareAndDotSlashZn(t *testing.T) {
	t.Parallel()
	homes := []string{"z-nile"}
	cases := []struct {
		cmd  string
		want bool
	}{
		{"./zn run --time 10 -- echo ok", true},
		{"zn run --time 10 -- echo ok", true},
		{"./zn status c0010", true},
		{"zn status c0010", true},
		{"./zn run echo ok", false},
		{"zn run echo ok", false},
		{"zn run --time abc -- echo ok", false},
		{"zn run --time 10 echo ok", false},
		{"zn run", false},
		{"zn_fake status c0010", false},
	}
	for _, c := range cases {
		if got := CommandPasses(c.cmd, homes); got != c.want {
			t.Errorf("CommandPasses(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}
