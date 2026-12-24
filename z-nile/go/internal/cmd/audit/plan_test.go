package audit

import (
	"strings"
	"testing"

	"znile/internal/gittest"
)

func TestRunPlans(t *testing.T) {
	t.Parallel()
	c := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":                          "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/tributaries.toml":             "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n",
		".trackers/z-nile/issues/f0010/f0010.md":        "---\nid: f0010\ntype: feature\n---\n",
		".trackers/z-nile/issues/done/f0020/f0020.md":   "---\nid: f0020\ntype: feature\n---\n",
		".trackers/z-nile/issues/f0030/f0030.md":        "---\nid: f0030\ntype: feature\nstatus: closed-a-b-c\nwont_do: dup\n---\n",
		".trackers/z-nile/rafts/retired/R0040/R0040.md": "---\nid: R0040\ntype: feature\nretired: R0050\n---\n",
		".trackers/z-nile/plans/alpha.toml":             "order = [\"f0010\", \"f0020\", \"f0030\"]\n",
	})
	if probs := RunPlans(c.Work); len(probs) != 0 {
		t.Fatalf("clean RunPlans got %+v, want none", probs)
	}
	c.Write(c.Work, map[string]string{
		".trackers/z-nile/plans/alpha.toml": "order = [\"f0999\", \"R0040\"]\n",
		".trackers/z-nile/plans/ghost.toml": "order = []\n",
	})
	probs := RunPlans(c.Work)
	var joined strings.Builder
	for _, p := range probs {
		joined.WriteString(Format(p) + "\n")
	}
	out := joined.String()
	for _, want := range []string{"f0999", "R0040", "ghost"} {
		if !strings.Contains(out, want) {
			t.Errorf("RunPlans output missing %q:\n%s", want, out)
		}
	}

	// Non-ErrNotExist ReadDir error (plans is a regular file) must be reported.
	c2 := gittest.NewCheckouts(t, map[string]string{
		"z-nile/projects.toml":              "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n",
		".trackers/z-nile/tributaries.toml": "[[tributary]]\nname = \"alpha\"\npurpose = \"Alpha.\"\n",
		".trackers/z-nile/plans":            "not a directory\n",
	})
	probs2 := RunPlans(c2.Work)
	if len(probs2) == 0 || !strings.Contains(Format(probs2[0]), ".trackers/z-nile/plans") {
		t.Fatalf("expected ReadDir error for non-directory plans, got %+v", probs2)
	}
}
