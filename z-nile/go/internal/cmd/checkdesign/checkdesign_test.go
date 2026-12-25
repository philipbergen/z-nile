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

func baseDocForPassAnchor() string {
	return `---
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

## Design
### Test plan
- demo :: ok -> AC1
### Regression guard
- Overrides: none

## Unknowns & experiments
- **E1** (run): checked via ` + "`./zn run --time 10 -- echo ok`" + `
`
}

func TestPassLineAnchorGuardRejections(t *testing.T) {
	t.Parallel()
	doc := baseDocForPassAnchor()
	cases := []struct {
		name     string
		checkSh  string
		wantVar  string
		wantLine string
	}{
		{
			name: "plain_strip_caret_with_anchored_test",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
			wantVar:  "want",
			wantLine: "line 4:",
		},
		{
			name: "crlf_line_endings_still_rejected",
			checkSh: strings.ReplaceAll(`#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest ^TestDemoAC1_Works$
finish
`, "\n", "\r\n"),
			wantVar:  "want",
			wantLine: "line 4:",
		},
		{
			name: "var_inside_anchored_test_pattern",
			checkSh: `#!/usr/bin/env bash
id=AC1
check "AC1: demo" go test -run "^Test${id}_Works$"
grep -qE -- "^--- PASS: ${pat#^}" "$LOG"
finish
`,
			wantVar:  "pat",
			wantLine: "line 4:",
		},
		{
			name: "single_quoted_non_strip_ignored",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want='${want%\$}'
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
			wantVar:  "want",
			wantLine: "line 5:",
		},
		{
			name: "grep_cE_split_flags_and_e",
			checkSh: `#!/usr/bin/env bash
check "AC1: demo" go test -run '^TestDemoAC1_Works$'
grep -cE -e "^--- PASS: ${pat#^}( |\$)" "$LOG"
finish
`,
			wantVar:  "pat",
			wantLine: "line 3:",
		},
		{
			name: "cross_function_reset_catches_second_helper",
			checkSh: `#!/usr/bin/env bash
good() {
  local want=$1 log=$2
  want="${want%\$}"
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
bad() {
  local want=$1 log=$2
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" bad '^TestDemoAC1_Works$' "$LOG"
finish
`,
			wantVar:  "want",
			wantLine: "line 9:",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			probs := Problems(Input{
				ID:      "c0010",
				Doc:     doc,
				CheckSh: tc.checkSh,
				Home:    "z-nile",
				Homes:   []string{"z-nile"},
			})
			if len(probs) != 1 {
				t.Fatalf("expected 1 problem, got %d: %v", len(probs), probs)
			}
			got := probs[0]
			for _, sub := range []string{"(e) check.sh " + tc.wantLine, `"^--- PASS: ${` + tc.wantVar + `#^}"`, "duration", `%\$}`, "( |$)"} {
				if !strings.Contains(got, sub) {
					t.Errorf("problem %q missing %q", got, sub)
				}
			}
		})
	}
}

func TestPassLineAnchorGuardAcceptances(t *testing.T) {
	t.Parallel()
	doc := baseDocForPassAnchor()
	cases := []struct {
		name    string
		checkSh string
	}{
		{
			name: "prefix_pattern_without_trailing_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_' "$LOG"
finish
`,
		},
		{
			name: "strip_percent_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want="${want%$}"
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "strip_percent_escaped_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want="${want%\$}"
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "strip_double_percent_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want="${want%%$}"
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "strip_double_percent_escaped_dollar",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want="${want%%\$}"
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "unquoted_strip_assignment",
			checkSh: `#!/usr/bin/env bash
gotest() {
  local want=$1 log=$2
  want=${want%\$}
  grep -qE -- "^--- PASS: ${want#^}" "$log"
}
check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
finish
`,
		},
		{
			name: "commented_out_grep_and_anchored_test",
			checkSh: `#!/usr/bin/env bash
# check "AC1: demo" gotest '^TestDemoAC1_Works$' "$LOG"
check "AC1: demo" go test -run '^TestDemoAC1_'
# grep -qE -- "^--- PASS: ${want#^}" "$LOG"
finish
`,
		},
		{
			name: "inline_comment_after_safe_command",
			checkSh: `#!/usr/bin/env bash
check "AC1: demo" go test -run '^TestDemoAC1_Works$' # not an issue
echo "safe" # grep -qE -- "^--- PASS: ${want#^}" "$LOG"
finish
`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			probs := Problems(Input{
				ID:      "c0010",
				Doc:     doc,
				CheckSh: tc.checkSh,
				Home:    "z-nile",
				Homes:   []string{"z-nile"},
			})
			if len(probs) != 0 {
				t.Fatalf("expected 0 problems, got %v", probs)
			}
		})
	}
}

func TestStripShellComment(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
	}{
		{`# full comment`, ``},
		{`echo ok # trailing comment`, `echo ok `},
		{`echo "a # b" # comment`, `echo "a # b" `},
		{`echo 'a # b' # comment`, `echo 'a # b' `},
		{`grep -qE -- "^--- PASS: ${want#^}" "$log"`, `grep -qE -- "^--- PASS: ${want#^}" "$log"`},
		{`echo \#notcomment # real`, `echo \#notcomment `},
		{`foo#bar`, `foo#bar`},
		{`echo ok;# comment`, `echo ok;`},
		{`echo "escaped \" # inside" # out`, `echo "escaped \" # inside" `},
	}
	for _, tc := range cases {
		if got := stripShellComment(tc.in); got != tc.want {
			t.Errorf("stripShellComment(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
