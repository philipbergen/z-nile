package trackerfmt

import (
	"strings"
	"testing"
)

func TestDefectIdeaProblem(t *testing.T) {
	t.Parallel()
	makeDoc := func(typ, problem string) string {
		return "---\nid: d0010\ntype: " + typ + "\n---\n# d0010\n\n## Problem\n" + problem + "\n\n## Solution\n- Fix it.\n"
	}

	// Rule 1: non-defects always pass.
	for _, typ := range []string{"feature", "chore", ""} {
		if got := DefectIdeaProblem(makeDoc(typ, "- No fields.")); got != "" {
			t.Errorf("type %q expected empty, got %q", typ, got)
		}
	}

	// Rules 2 & 3: defects require valid unfenced, uncommented Reproduction: (with backtick) and Root cause: (>=2 words).
	cases := []struct {
		name    string
		problem string
		want    []string
	}{
		{"valid bold bullets", "- **Reproduction**: `go test ./pkg` fails.\n- **Root cause**: bad check from c0001.", nil},
		{"valid plain lines", "Reproduction: `lune run tests/foo`\nRoot cause: missing guard", nil},
		{"valid star bullets bold colon", "* **Reproduction:** `cmd`\n* **Root cause:** introduced by c0002.", nil},
		{"missing both", "- Bug happens.", []string{"Reproduction:", "Root cause:"}},
		{"empty values", "Reproduction: \nRoot cause: ", []string{"Reproduction:", "Root cause:"}},
		{"html commented out", "<!--\n- **Reproduction**: `go test ./pkg`\n- **Root cause**: bad check.\n-->", []string{"Reproduction:", "Root cause:"}},
		{"fenced code ignored", "```md\n- **Reproduction**: `go test ./pkg`\n- **Root cause**: bad check.\n```", []string{"Reproduction:", "Root cause:"}},
		{"tilde fence ignored", "~~~\nReproduction: `go test ./pkg`\nRoot cause: bad check.\n~~~", []string{"Reproduction:", "Root cause:"}},
		{"repro no backticks", "Reproduction: go test fails\nRoot cause: bad check here.", []string{"Reproduction:"}},
		{"repro empty backticks", "Reproduction: `   `\nRoot cause: bad check here.", []string{"Reproduction:"}},
		{"root cause one word", "Reproduction: `go test`\nRoot cause: typo", []string{"Root cause:"}},
		{"placeholders rejected", "Reproduction: N/A\nRoot cause: TBD", []string{"Reproduction:", "Root cause:"}},
		{"angle placeholder", "Reproduction: `<cmd>`\nRoot cause: <why>", []string{"Root cause:"}},
		{"placeholder none and pending", "Reproduction: none\nRoot cause: pending", []string{"Reproduction:", "Root cause:"}},
		{"placeholder na todo dash question", "Reproduction: na\nRoot cause: todo", []string{"Reproduction:", "Root cause:"}},
	}
	for _, tc := range cases {
		got := DefectIdeaProblem(makeDoc("defect", tc.problem))
		if len(tc.want) == 0 {
			if got != "" {
				t.Errorf("%s: expected empty, got %q", tc.name, got)
			}
			continue
		}
		if got == "" {
			t.Errorf("%s: expected refusal containing %v, got empty", tc.name, tc.want)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: expected %q to contain %q", tc.name, got, w)
			}
		}
	}

	// IdeaDesignRefusal propagates DefectIdeaProblem.
	bad := "---\nid: d0010\ntype: defect\nidea: challenged\n---\n# d0010\n\n## Problem\n- Broken.\n\n## Open to the human\nnone\n"
	if got := IdeaDesignRefusal(bad, "# review\n\n## Verdict\napprove\n", true, "d0010"); !strings.Contains(got, "Reproduction:") || !strings.Contains(got, "Root cause:") {
		t.Errorf("IdeaDesignRefusal expected defect idea error, got %q", got)
	}
}

func TestDefectSiblingsProblem(t *testing.T) {
	t.Parallel()
	makeDoc := func(typ, design string) string {
		return "---\nid: d0020\ntype: " + typ + "\n---\n# d0020\n\n## Design\n" + design + "\n\n## Test plan\nnone\n"
	}

	// Rule 4: non-defects always pass.
	for _, typ := range []string{"feature", "chore", ""} {
		if got := DefectSiblingsProblem(makeDoc(typ, "No siblings line.")); got != "" {
			t.Errorf("type %q expected empty, got %q", typ, got)
		}
	}

	cases := []struct {
		name   string
		design string
		ok     bool
	}{
		{"valid backtick single token", "- **Siblings**: `foo.go`", true},
		{"valid two words", "Siblings: checked callers", true},
		{"valid full answer", "* **Siblings:** checked `foo.go` and `bar.go`; none share it.", true},
		{"missing", "Direct fix in bug.go.", false},
		{"empty", "Siblings:   ", false},
		{"one word no backtick", "Siblings: checked", false},
		{"placeholder none", "Siblings: none", false},
		{"placeholder n/a", "Siblings: N/A", false},
		{"placeholder na", "Siblings: na", false},
		{"placeholder tbd", "Siblings: TBD", false},
		{"placeholder todo", "Siblings: todo", false},
		{"placeholder pending", "Siblings: pending", false},
		{"placeholder angle", "Siblings: <list callers>", false},
		{"placeholder dash", "Siblings: -", false},
		{"placeholder question", "Siblings: ?", false},
		{"fenced", "```md\nSiblings: checked `foo.go`; none share it.\n```", false},
		{"html comment", "<!-- Siblings: checked `foo.go`; none share it. -->", false},
	}
	for _, tc := range cases {
		got := DefectSiblingsProblem(makeDoc("defect", tc.design))
		if tc.ok && got != "" {
			t.Errorf("%s: expected empty, got %q", tc.name, got)
		}
		if !tc.ok && !strings.Contains(got, "Siblings:") {
			t.Errorf("%s: expected Siblings refusal, got %q", tc.name, got)
		}
	}
}
